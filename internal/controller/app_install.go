package controller

import (
	"cmp"
	"context"
	"fmt"
	"net/netip"
	"slices"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/oci"
)

// install brings every part of the app to its desired state, in order, and
// reports whether the app answers its health check.
func (r *AppReconciler) install(ctx context.Context, app *cellv1.App, target *backupTarget) (bool, string, error) {
	// A changed spec shows its hosts once their routes and certificate are
	// ready: a host whose backend changes keeps its name and address.
	if app.Status.ObservedGeneration != app.Generation {
		app.Status.Hosts, app.Status.Domain, app.Status.Aliases = nil, nil, nil
	}
	cfg, err := cell.LoadConfig(ctx, r)
	if err != nil {
		return false, "", err
	}
	ns := Namespace(app.Name)
	if app.Spec.Owner != "" || app.Spec.CopyOf != nil {
		// A personal app or a copy starts in a namespace of its own, never
		// in one an app of the company or another person left behind
		// (E-189, E-318): its removal deletes the namespace.
		var cur corev1.Namespace
		err := r.Get(ctx, client.ObjectKey{Name: ns}, &cur)
		if err == nil && !madeNamespace(&cur, app) {
			return false, "namespace " + ns + " holds what another app left behind; a personal app or a copy starts in a fresh one", nil
		}
		if client.IgnoreNotFound(err) != nil {
			return false, "", err
		}
	}
	if app.Block() {
		return r.installBlock(ctx, app, cfg, target)
	}
	host := cfg.AppHost(app.Spec.Access.Subdomain, app.Spec.Owner != "")
	// A changed port closes before any step of the change can hold it up.
	if err := r.closeChanged(ctx, app, cfg); err != nil {
		return false, "", err
	}
	// A taken host is a state, not an error: the app is checked again like
	// an unhealthy one instead of backing off for minutes.
	extra, wait := extraHosts(app, cfg)
	if wait != "" {
		return false, wait, nil
	}
	// The app's own names are claimed like its hosts once the cell can
	// serve them (E-330).
	names := ownNames(app, cfg)
	claim := extra
	if app.Spec.Needs.SFU != nil {
		claim = append(slices.Clone(extra), extraHost{Host: cellv1.Host{Subdomain: sfuSub(app)}, FQDN: cfg.Host(sfuSub(app))})
	}
	if wait, err := r.claimHost(ctx, app, host, claim, names); err != nil || wait != "" {
		return false, wait, err
	}
	cellCA, err := cell.LoadCA(ctx, r, cfg)
	if err != nil {
		return false, "", err
	}
	if _, err := r.apply(ctx, append([]client.Object{namespaceObj(app, false)}, grants(app)...)...); err != nil {
		return false, "", err
	}
	// A device in the company's network is reached without the cell's
	// machines (E-419).
	// An app open only in the company's network takes people from beside
	// the machines too (E-528).
	var cellNet cellv1.Network
	var inside []string
	// The rules' places and networks (E-545): nil for an app without rules.
	var env *cellv1.RuleEnv
	office := slices.ContainsFunc(app.Spec.Needs.Outbound, func(o cellv1.Outbound) bool { return o.Address != "" })
	if office || app.Spec.Reach() == cellv1.AppReachNetwork || len(app.Spec.Rules) > 0 {
		var nodes corev1.NodeList
		if err := r.List(ctx, &nodes); err != nil {
			return false, "", err
		}
		n := cellv1.NetworkOf(nodes.Items)
		if office || len(app.Spec.Rules) > 0 {
			cellNet = n
		}
		a, err := netip.ParseAddr(cfg.Address)
		lan := err == nil && !oci.Public(a)
		inside = n.Inside(lan)
		if len(app.Spec.Rules) > 0 {
			places, err := readPlaces(ctx, r)
			if err != nil {
				return false, "", err
			}
			env = cell.RuleEnv(places, n, lan, cfg.Domain)
		}
	}
	app.Status.OfficeNames = r.officeNames(ctx, app, cellNet)
	if _, err := r.apply(ctx, append(append(network(app, cellNet, env), caBundle(app, cellCA, r.SystemCAs)), appLimits(app)...)...); err != nil {
		return false, "", err
	}
	// The relay to the servers its rules name, which its pods then ask for
	// names (E-547).
	relayDNS, err := r.ensureRelay(ctx, app, cellNet)
	if err != nil {
		return false, "", err
	}
	served, err := r.ensureDomains(ctx, app, cfg)
	if err != nil {
		return false, "", err
	}
	live, aliases := served.live, served.aliases
	// A host's own name, once live, is the host's name (E-442).
	for i, h := range extra {
		if st := served.hosts[h.Name]; st != nil && st.State == cellv1.DomainLive {
			extra[i].Own = st.Name
		}
	}
	// The app's address: its own domain once that is served, else the
	// cell's. Apps that build links from it restart once when it moves.
	addr := cmp.Or(live, host)
	switch {
	case target != nil && (app.Backed() || app.Spec.CopyOf != nil):
		if _, err := r.apply(ctx, backupResources(app, target)...); err != nil {
			return false, "", err
		}
	case app.Spec.Owner != "" && (app.Spec.Needs.Database == nil || app.Spec.Needs.Database.CopyOf == nil):
		// An own app keeps no backups (E-189), so it holds no key to them,
		// nor the cell's repository password: its code could read both
		// (E-493). One copying company data holds a read key until done.
		if err := r.dropReadKey(ctx, ns); err != nil {
			return false, "", err
		}
	}

	// The company's name to show, "" while unset (#603).
	company, err := cell.ReadCompany(ctx, r.Client)
	if err != nil {
		return false, "", err
	}
	data := map[string]any{
		"app":    map[string]any{"name": app.Name, "version": app.Spec.Version, "digest": versionDigest(app), "namespace": ns},
		"cell":   map[string]any{"domain": cfg.Domain, "caConfigMap": caConfigMap, "address": cfg.PublicAddress, "company": company},
		"access": map[string]any{"host": addr, "url": "https://" + addr, "cellHost": host, "hosts": hostNames(extra)},
	}
	secrets := map[string]any{}
	for _, name := range app.Spec.Needs.Secrets {
		if _, err := r.ensureSecret(ctx, ns, "secret-"+name, corev1.SecretTypeOpaque, map[string]string{"password": token()}); err != nil {
			return false, "", err
		}
		secrets[name] = "secret-" + name
	}
	data["secrets"] = secrets
	if k := app.Spec.Access.Auth.AdminKey; k != nil {
		// The key of the app's admin, made once (E-596): the app takes it
		// from the manifest, the API calls the app with it for admins.
		if _, err := r.ensureSecret(ctx, ns, cell.AppAdminKeySecret, corev1.SecretTypeOpaque, map[string]string{cell.AppAdminKey: k.Prefix + token()}); err != nil {
			return false, "", err
		}
		data["adminKey"] = map[string]any{"secretName": cell.AppAdminKeySecret}
	}
	if t := app.Spec.Needs.Traces; t != nil {
		// The API sends the agents' traces with this key (E-774).
		if _, err := r.ensureSecret(ctx, ns, cell.AppTracesSecret, corev1.SecretTypeOpaque, map[string]string{cell.AppTracesKey: t.Prefix + token()}); err != nil {
			return false, "", err
		}
		data["traces"] = map[string]any{"secretName": cell.AppTracesSecret}
	}
	data["firstSignIn"] = signInData(app, cfg.Domain)
	// What the app goes without is said anew each pass (E-444).
	app.Status.Without = nil
	if len(app.Spec.Needs.Credentials) > 0 {
		version, missing, err := r.ensureCredentials(ctx, app)
		if err != nil || missing != "" {
			return false, "credentials: " + missing, err
		}
		data["credentials"] = map[string]any{"secretName": cell.AppCredentialsSecret, "version": version}
	} else if err := r.dropCopy(ctx, ns, app, cell.AppCredentialsSecret); err != nil {
		// An app that reads no credential keeps no copy; the store keeps
		// the values for a rollback (E-199).
		return false, "", err
	}
	if app.Spec.Needs.ModelKey() {
		// The gateway admits the key once the models reconcile has read it.
		if _, err := r.ensureSecret(ctx, ns, cell.AppModelsSecret, corev1.SecretTypeOpaque, map[string]string{cell.AppModelsKey: token()}); err != nil {
			return false, "", err
		}
	}
	if len(app.Spec.Needs.Models) > 0 {
		// The names stay when an admin points one at another model: the
		// app runs on unchanged (E-447).
		names := map[string]string{}
		for _, m := range app.Spec.Needs.Models {
			names[m.Name] = cell.AppModelName(app.Name, m.Name)
		}
		data["models"] = map[string]any{"url": cell.ModelsURL, "openaiUrl": cell.ModelsURL + "/v1", "secretName": cell.AppModelsSecret, "names": names}
	}
	if app.Spec.Needs.Speech {
		data["speech"] = map[string]any{"url": cell.ModelsURL + "/v1", "secretName": cell.AppModelsSecret,
			"transcriptionModel": cell.TranscriptionModel, "speechModel": cell.SpeechModel}
	}
	if app.Spec.Needs.Context || app.Reads() {
		// The API reads the key from here at each write (E-239).
		if _, err := r.ensureSecret(ctx, ns, cell.AppContextSecret, corev1.SecretTypeOpaque, map[string]string{cell.AppContextKey: token()}); err != nil {
			return false, "", err
		}
	}
	if app.Spec.Needs.Context {
		data["context"] = map[string]any{"url": cell.AppDocumentsURL(app.Name), "secretName": cell.AppContextSecret}
	}
	if app.Spec.Needs.MalwareScan {
		host := cell.Scan + "." + cell.SystemNamespace + ".svc.cluster.local"
		data["malwareScan"] = map[string]any{"host": host, "icapPort": fmt.Sprint(cell.ScanICAP), "icapUrl": fmt.Sprintf("icap://%s:%d/scan", host, cell.ScanICAP),
			"clamdPort": fmt.Sprint(cell.ScanClamd)}
	}
	// The call server hands out credentials of the app's TURN secret too.
	var turnSecret []byte
	if app.Spec.Needs.Turn || app.Spec.Needs.SFU != nil {
		turn, wait, err := r.ensureTurn(ctx, app, cfg)
		switch {
		case err != nil:
			return false, "", err
		case wait != "" && app.Spec.Needs.Turn:
			return false, wait, nil
		case wait == "":
			// None while the app runs without the cell's TURN (E-444).
			secret, _ := turn["secret"].(string)
			turnSecret = []byte(secret)
			delete(turn, "secret")
			if app.Spec.Needs.Turn {
				data["turn"] = turn
			}
		}
	} else if err := r.dropTurn(ctx, ns, app, r); err != nil {
		return false, "", err
	}
	if app.Spec.Needs.SFU != nil {
		sfu, err := r.ensureSFUKeys(ctx, app, cfg)
		if err != nil {
			return false, "", err
		}
		data["sfu"] = sfu
	} else if app.Spec.CopyOf == nil { // a copy never had one (copyWithout)
		if err := r.dropSFU(ctx, app); err != nil {
			return false, "", err
		}
	}
	if app.Spec.Needs.Certificate {
		c, wait, err := r.ensureAppCert(ctx, app, cfg, append([]string{host}, served.names()...))
		if err != nil || wait != "" {
			return false, wait, err
		}
		data["certificate"] = c
	} else if err := r.dropAppCert(ctx, app); err != nil {
		return false, "", err
	}
	if app.Spec.Needs.Mail {
		mail, wait, err := r.ensureMail(ctx, app)
		if err != nil || wait != "" {
			return false, "mail: " + wait, err
		}
		data["mail"] = mail
	} else if err := r.dropMail(ctx, app); err != nil {
		return false, "", err
	}
	if app.Spec.IsAssistant() {
		a, err := r.assistantData(ctx, app, cfg)
		if err != nil {
			return false, "", err
		}
		data["assistant"] = a
	}
	if app.Spec.Needs.Mailboxes {
		mb, wait, err := r.ensureMailboxes(ctx, app, cfg)
		if err != nil || wait != "" {
			return false, "mailboxes: " + wait, err
		}
		data["mailboxes"] = mb
	} else {
		app.Status.Mailboxes = nil
	}
	volumes := map[string]any{}
	for _, v := range app.Spec.Needs.Volumes {
		volumes[v.Name] = map[string]any{"claim": v.Name}
	}
	data["volumes"] = volumes
	if err := r.ensureConnector(ctx, app, data, "https://"+addr); err != nil {
		return false, "", err
	}

	// An app that stopped sharing a database keeps no login of it, and a
	// database of its own never takes that login over (E-372).
	if app.Spec.Needs.SharedDatabase == "" {
		if err := r.dropSharedLogin(ctx, ns); err != nil {
			return false, "", err
		}
	}
	if app.Postgres() {
		ready, msg, err := true, "", error(nil)
		if app.Spec.Needs.Database.CopyOf != nil {
			ready, msg, err = r.ensureDataCopy(ctx, app, target)
		}
		if err == nil && ready {
			ready, msg, err = r.ensureDatabase(ctx, app, target)
		}
		if err != nil || !ready {
			r.condition(app, condDatabase, false, "Waiting", msg)
			return false, "database: " + msg, err
		}
		r.condition(app, condDatabase, true, "Ready", "")
		data["database"] = map[string]any{
			"host": dbCluster + "-rw." + ns + ".svc.cluster.local", "port": "5432",
			"name": dbName(app), "user": dbName(app), "secretName": dbCredentials, "scheme": "postgresql",
		}
	}
	if app.Spec.Needs.SharedDatabase != "" {
		db, wait, err := r.ensureShared(ctx, app)
		if err != nil || wait != "" {
			r.condition(app, condDatabase, false, "Waiting", wait)
			return false, "database: " + wait, err
		}
		r.condition(app, condDatabase, true, "Ready", "")
		data["database"] = db
	}
	if db, wait, err := r.ensureMySQL(ctx, app); err != nil || wait != "" {
		r.condition(app, condDatabase, false, "Waiting", wait)
		return false, "database: " + wait, err
	} else if db != nil {
		r.condition(app, condDatabase, true, "Ready", "")
		data["database"] = db
	}
	if ready, msg, err := r.ensureCache(ctx, app); err != nil || !ready {
		return false, "cache: " + msg, err
	}
	if app.Spec.Needs.Cache != nil {
		data["cache"] = map[string]any{"host": cacheName + "." + ns + ".svc.cluster.local", "port": fmt.Sprint(cachePort), "secretName": cacheName}
	}
	if app.Spec.Needs.Bucket {
		origins := []string{"https://" + host}
		if live != "" {
			origins = append(origins, "https://"+live)
		}
		for _, h := range extra {
			if h.Kind != "tcp" {
				origins = append(origins, "https://"+h.FQDN)
			}
		}
		bucket, wait, err := r.ensureBucket(ctx, app, cfg, origins)
		if err != nil || wait != "" {
			return false, "bucket: " + wait, err
		}
		data["bucket"] = bucket
	}
	// After the bucket: the route names it.
	if err := r.publicBucketHost(ctx, &cfg); err != nil {
		return false, "", err
	}

	// Sign-ins return to the domain once it is live: before, nothing has
	// proven the name leads here. Going live rewrites the client before
	// the route serves it (loginCurrent compares the launch address).
	hosts := []string{host}
	if live != "" {
		hosts = append(hosts, live)
	}
	if err := r.ensureLogin(ctx, app, cfg, hosts, addr, data); err != nil {
		r.condition(app, condLogin, false, "Error", err.Error())
		return false, "login: " + err.Error(), err
	}

	if err := r.copyWithout(ctx, app, data); err != nil {
		return false, "", err
	}
	if err := r.clearVolumes(ctx, app); err != nil {
		return false, "", err
	}
	ready, msg, err := r.ensureWorkload(ctx, app, cfg, data, relayDNS)
	if err != nil || !ready {
		reason := "Waiting"
		if strings.HasPrefix(msg, fluxPrefix) {
			reason = reasonFluxPending
		}
		r.condition(app, condWorkload, false, reason, msg)
		if err == nil && app.Spec.Owner != "" {
			why, err := r.ownAppWhy(ctx, app)
			if err != nil {
				return false, "", err
			}
			if why != "" {
				r.condition(app, condWorkload, false, reasonOwnApp, why)
				return false, why, nil
			}
		}
		if err == nil {
			why, err := r.workloadWhy(ctx, app)
			if err != nil {
				return false, "", err
			}
			if why != "" {
				msg = why + cell.CauseDetails + msg
			}
		}
		return false, "workload: " + msg, err
	}
	r.condition(app, condWorkload, true, "Ready", "")
	if err := r.ensureReader(ctx, app, data, "https://"+addr); err != nil {
		return false, "", err
	}
	if !relayed(app) {
		if err := r.dropRelay(ctx, app); err != nil {
			return false, "", err
		}
	}
	svc, err := serviceName(app, data)
	if err != nil {
		return false, err.Error(), nil
	}
	// A call server that does not answer yet holds up nothing else of the
	// app: it waits once its address and ports stand.
	callWait := ""
	if app.Spec.Needs.SFU != nil {
		if callWait, err = r.ensureSFU(ctx, app, cfg, data, turnSecret); err != nil {
			return false, "", err
		}
	}
	if err := r.ensurePorts(ctx, app, cfg, svc, env); err != nil {
		return false, "", err
	}
	if err := r.ensureOutside(ctx, app, cfg); err != nil {
		return false, "", err
	}
	if !app.Hidden() {
		if err := ensureACMEAccount(ctx, r.Client, cfg, host); err != nil {
			return false, "", err
		}
	}
	keep := []string{"host-" + app.Spec.Access.Subdomain}
	if app.Spec.Needs.SFU != nil {
		keep = append(keep, "host-"+sfuSub(app))
	}
	for _, n := range names {
		keep = append(keep, "domain-"+n)
	}
	var own networkingv1.IngressList
	if err := r.List(ctx, &own, client.InNamespace(ns)); err != nil {
		return false, "", err
	}
	var ownTCP unstructured.UnstructuredList
	ownTCP.SetGroupVersionKind(gvkRouteTCP.GroupVersion().WithKind(gvkRouteTCP.Kind + "List"))
	if err := r.List(ctx, &ownTCP, client.InNamespace(ns)); err != nil && !apimeta.IsNoMatchError(err) {
		return false, "", err
	}
	for i, h := range extra {
		if err := ensureACMEAccount(ctx, r.Client, cfg, h.FQDN); err != nil {
			return false, "", err
		}
		keep = append(keep, "host-"+h.Subdomain)
		// The health check reaches only the web service: a host whose
		// service or TCP port is missing fails the app instead of routing
		// nowhere.
		var s corev1.Service
		if err := r.Get(ctx, client.ObjectKey{Namespace: ns, Name: h.Service}, &s); err != nil {
			if apierrors.IsNotFound(err) {
				return false, fmt.Sprintf("host %s: the app has no service %s", h.Name, h.Service), nil
			}
			return false, "", err
		}
		at := slices.IndexFunc(s.Spec.Ports, func(p corev1.ServicePort) bool { return p.Port == h.Port && p.Protocol == corev1.ProtocolTCP })
		if at < 0 {
			return false, fmt.Sprintf("host %s: service %s has no TCP port %d", h.Name, h.Service, h.Port), nil
		}
		// Traefik takes the first port of a number, UDP too (TURN serves
		// DTLS on its TLS port): a named port of the app's service is
		// reached by its name. The operator's services hold one port of a
		// number, and the name of the web port moves with it: by number.
		if s.Labels["app.kubernetes.io/managed-by"] != "cell-operator" {
			extra[i].PortName = s.Spec.Ports[at].Name
		}
		// Traefik prefers an HTTPS router of a name to a TCP route of it and
		// picks among routes of a name by rule length, so a host has the
		// app's one route on 443; certificate challenges stay on port 80,
		// and the routes of its limited paths take a longer rule (E-541).
		for _, ing := range own.Items {
			if ing.Name != app.Name && ing.Labels[edgeLabel] != "true" && ing.Annotations["traefik.ingress.kubernetes.io/router.entrypoints"] != "web" && slices.ContainsFunc(ing.Spec.Rules, func(r networkingv1.IngressRule) bool { return r.Host == h.FQDN }) {
				return false, fmt.Sprintf("host %s: ingress %s of the app serves %s over HTTPS", h.Name, ing.Name, h.FQDN), nil
			}
		}
		for _, rt := range ownTCP.Items {
			if rt.GetName() != hostRoutes && matchesSNI(rt, h.FQDN) {
				return false, fmt.Sprintf("host %s: TCP route %s of the app serves %s", h.Name, rt.GetName(), h.FQDN), nil
			}
		}
	}
	// Extra hosts skip the login proxy: they open once the setup is done
	// (E-440).
	open := extra
	if app.Spec.Guarded() {
		open = nil
	}
	// Under attack, the check stands in front (E-541); its key is made once
	// and goes with it.
	var attacks corev1.ConfigMap
	if err := r.Get(ctx, system(cell.UnderAttackConfig), &attacks); client.IgnoreNotFound(err) != nil {
		return false, "", err
	}
	attack, attacked := cell.UnderAttackOf(attacks.Data, app.Name, r.now())
	attacked = attacked && !app.Hidden()
	// The rules' routes (E-545): nil keeps the app's own as they were.
	routes, err := app.Spec.WebRoutes(env, rulePaths(app, attack, attacked))
	if err != nil {
		return false, "", fmt.Errorf("reach rules: %w", err)
	}
	checks := routes != nil && app.Spec.RulesCheck() && !app.Hidden()
	if attacked || checks {
		if _, err := r.ensureSecret(ctx, ns, anubis, corev1.SecretTypeOpaque, map[string]string{"key": randomHex(32)}); err != nil {
			return false, "", err
		}
	}
	objs := ingress(app, host, svc, open, live, inside, attack, attacked)
	if len(aliases) > 0 {
		objs = append(objs, aliasRoute(app, svc, aliases, addr)...)
	} else {
		for _, o := range []client.Object{&networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: aliasRoutes}}, obj(gvkMiddleware, ns, aliasRoutes)} {
			if err := r.deleteOwn(ctx, o); err != nil {
				return false, "", err
			}
		}
	}
	if proxied(app) {
		objs = append(objs, loginProxyObjects(app, host, live, cfg.Host("auth"))...)
	} else if err := r.dropSetupGuard(ctx, app); err != nil {
		return false, "", err
	}
	if routes != nil {
		ruled, err := r.ruleObjects(ctx, app, routes, slices.DeleteFunc([]string{host, live}, func(h string) bool { return h == "" }), svc, attack, attacked, proxied(app))
		if err != nil {
			return false, "", err
		}
		if checks && !attacked {
			ruled = append(ruled, anubisObjects(app, svc)...)
		}
		objs = uniqueObjects(append(objs, ruled...))
	}
	// The wildcard covers the cell's domain only: an own app under the
	// second one keeps a certificate of its own (E-500).
	if cfg.Wildcard && cell.InDomain(host, cfg.Domain) {
		objs = onWildcard(app, objs)
		// Its own certificate from before goes; the wildcard serves it.
		if err := r.deleteOwn(ctx, obj(gvkCertificate, ns, app.Name+"-tls")); err != nil {
			return false, "", err
		}
	}
	if app.Hidden() {
		// Nobody opens a restore test's copy: no route, no certificate and
		// no login in front of it (E-476).
		objs = nil
	}
	if err := r.takeCertificates(ctx, objs...); err != nil {
		return false, "", err
	}
	published, err := r.apply(ctx, objs...)
	if err != nil {
		return false, "", err
	}
	// A middleware the app's reach no longer takes goes once no route
	// names it (E-528).
	for _, name := range []string{insideMiddle, stripMiddle} {
		if !slices.ContainsFunc(published, func(o *unstructured.Unstructured) bool { return o.GetKind() == "Middleware" && o.GetName() == name }) {
			if err := r.deleteOwn(ctx, obj(gvkMiddleware, ns, name)); err != nil {
				return false, "", err
			}
		}
	}
	if err := r.dropEdge(ctx, app, published, attacked || checks); err != nil {
		return false, "", err
	}
	// A tcp host, or a host's own name, that went: its route goes.
	for _, rt := range ownTCP.Items {
		name := rt.GetName()
		if (name == hostRoutes || strings.HasPrefix(name, hostRoutes+"-")) && !slices.ContainsFunc(published, func(o *unstructured.Unstructured) bool {
			return o.GetKind() == "IngressRouteTCP" && o.GetName() == name
		}) {
			if err := r.deleteOwn(ctx, &rt); err != nil {
				return false, "", err
			}
		}
	}
	// The routes left any earlier host: let it go.
	if err := r.release(ctx, hostLabel, app.Name, keep...); err != nil {
		return false, "", err
	}
	if !app.Hidden() {
		app.Status.URL = "https://" + addr
	}
	if c := findKind(published, "Certificate"); c != nil {
		if ok, msg, err := r.issued(ctx, c); err != nil || !ok {
			return false, certPrefix + msg, err
		}
	}
	app.Status.Hosts = hostStates(open, served.hosts)

	if stop, err := r.stopped(ctx, app); err != nil || stop {
		// Nothing runs to answer the health check (E-506).
		return stop, "", err
	}
	path := app.Spec.Health.Path
	if path == "" {
		path = "/"
	}
	url := fmt.Sprintf("http://%s.%s.svc.cluster.local:%d%s", svc, ns, app.Spec.Access.Port, path)
	if err := r.probe(ctx, url, host); err != nil {
		return false, "health check: " + err.Error(), nil
	}
	if callWait != "" {
		return false, callWait, nil
	}
	app.Status.MCPEndpoint = ""
	if app.Spec.MCP != nil {
		app.Status.MCPEndpoint = fmt.Sprintf("http://%s.%s.svc.cluster.local:%d%s", svc, ns, app.Spec.Access.Port, app.Spec.MCP.Path)
	}
	if proxied(app) && !app.Hidden() {
		var d appsv1.Deployment
		if err := runtime.DefaultUnstructuredConverter.FromUnstructured(findKind(published, "Deployment").Object, &d); err != nil {
			return false, "", err
		}
		if !rolledOut(&d) {
			return false, loginProxyPrefix + "starting", nil
		}
		// The one before still answers, by the rule before: the change is
		// done once only the new one does.
		if leaving, err := r.loginLeaving(ctx, ns); err != nil || leaving {
			return false, loginProxyPrefix + "restarting", err
		}
	}
	// Healthy: what the app hands its first admin can be read (E-420).
	return true, "", r.ensureFirstSignIn(ctx, app, data)
}
