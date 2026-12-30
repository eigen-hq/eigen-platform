package controller

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/oci"
)

// installPass is one install of an app: what the steps before found out for
// those after them.
type installPass struct {
	*AppReconciler
	app    *cellv1.App
	target *backupTarget
	ns     string
	cfg    cell.Config

	// The app's addresses: the cell's own name for it, further hosts, the
	// company's names, and the one people see.
	host   string
	extra  []extraHost
	names  []string
	served ownServed
	addr   string

	// The network the cell stands in, for an app that reaches into it or
	// takes people from it; env has the rules' places and networks (E-545),
	// nil for an app without rules.
	cellNet  cellv1.Network
	inside   []string
	env      *cellv1.RuleEnv
	relayDNS *corev1.PodDNSConfig

	// data is what the manifest's templates read.
	data       map[string]any
	turnSecret []byte
	svc        string
	// callWait is why the call server does not answer yet. It holds up
	// nothing else of the app.
	callWait string
	// rests: nothing of the app runs, and nothing has to (stopped).
	rests bool

	// What leads people to the app: the routes the app made itself, the
	// hosts open to them, and what stands in front.
	own       networkingv1.IngressList
	ownTCP    unstructured.UnstructuredList
	open      []extraHost
	attack    cell.UnderAttack
	attacked  bool
	routes    []cellv1.WebRoute
	checks    bool
	published []*unstructured.Unstructured
	// holds is what the app's pod waits for by itself while the rest of the
	// app is made beside it (E-1236).
	holds string
}

// fresh is whether the app comes up for the first time: nobody uses it yet,
// so its parts start side by side instead of one after the other (E-1236).
func (p *installPass) fresh() bool { return p.app.Status.Version == "" }

// holdable is whether the app's pod waits for its database and cache by
// itself: a chart's pods know no gate.
func (p *installPass) holdable() bool {
	return p.fresh() && p.app.Spec.Source.Image != nil && GateImage != ""
}

func (r *AppReconciler) pass(app *cellv1.App, target *backupTarget) *installPass {
	return &installPass{AppReconciler: r, app: app, target: target, ns: Namespace(app.Name)}
}

// install brings every part of the app to its desired state, in order, and
// reports whether the app answers its health check, or what it waits for.
func (p *installPass) install(ctx context.Context) (bool, string, error) {
	app := p.app
	if wait, err := p.begin(ctx); err != nil || wait != "" {
		return false, wait, err
	}
	if app.Block() {
		return p.installBlock(ctx, app, p.cfg, p.target)
	}
	for _, step := range []func(context.Context) (string, error){
		p.claim, p.network, p.images, p.domains, p.backups,
		p.values, p.credentials, p.services, p.calls, p.certificate, p.mail, p.volumes, p.database, p.cache, p.computer, p.bucket, p.login,
		p.workload, p.service, p.ports, p.hosts, p.guard, p.publish, p.settle, p.answers,
	} {
		wait, err := step(ctx)
		if errors.Is(err, keycloak.ErrAway) {
			// A state, not an error: tried again soon, not after a growing pause.
			ctrl.LoggerFrom(ctx).Info("the app waits for the sign-in", "app", app.Name, "error", err.Error())
			wait, err = signInAway, nil
		}
		if err != nil || wait != "" {
			return false, wait, err
		}
	}
	if p.rests {
		return true, resting, nil
	}
	return true, "", nil
}

// runsOn tells whether people can use the app though the pass stopped at msg
// (E-1258): it ran in full as it is set up now, and it answers, with what
// holds its data behind it, which a health check may not ask for. What it waits
// for is away for the platform, such as the mail server during an update, and
// nobody who works in the app notices. A certificate has words of its own
// (E-477). An app that a change is under way for has to pass its health check
// first, unless it rests: nothing of it runs before the change or after.
func (p *installPass) runsOn(ctx context.Context, msg string, changing bool) bool {
	app := p.app
	changing = changing || app.Status.WellGeneration != app.Generation
	if app.Block() || p.host == "" || changing && !rested(app) ||
		strings.HasPrefix(msg, string(cell.PartHealth)) || strings.HasPrefix(msg, certPrefix) {
		return false
	}
	// The pass may have ended because its time was up.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	asked, done := context.WithTimeout(ctx, 5*time.Second)
	stop, err := p.stopped(asked, app)
	done()
	if err != nil {
		// Whether an assistant rests, the mail server says too: while it is
		// away the assistant does what it did before.
		stop = rested(app)
	}
	if stop {
		// Nothing of it runs that could answer.
		return isReady(app)
	}
	if changing {
		return false
	}
	needs := map[string][]string{} // services by namespace
	database := func(ns string, of *cellv1.App) {
		if of.Postgres() {
			needs[ns] = append(needs[ns], dbCluster+"-rw")
		} else if of.MySQL() {
			needs[ns] = append(needs[ns], mysqlName)
		}
	}
	database(p.ns, app)
	if name := app.Spec.Needs.SharedDatabase; name != "" {
		var block cellv1.App
		if err := p.Get(ctx, client.ObjectKey{Name: name}, &block); err != nil {
			return false
		}
		database(Namespace(name), &block)
	}
	if app.Spec.Needs.Cache != nil {
		needs[p.ns] = append(needs[p.ns], cacheName)
	}
	if proxied(app) && !app.Hidden() {
		needs[p.ns] = append(needs[p.ns], cell.LoginProxy)
	}
	if app.Spec.Needs.Bucket {
		needs[cell.SystemNamespace] = append(needs[cell.SystemNamespace], bucketBlock)
	}
	for ns, services := range needs {
		up, err := cell.Answering(ctx, p, ns)
		if err != nil || slices.ContainsFunc(services, func(svc string) bool { return !up[svc] }) {
			return false
		}
	}
	url, err := p.healthURL()
	if err != nil || p.probe(ctx, url, p.host) != nil {
		return false
	}
	p.calm.change(app.Name, func(a *calmApp) { a.url, a.host, a.silent = url, p.host, false })
	return true
}

// healthURL is where the app answers its health check.
func (p *installPass) healthURL() (string, error) {
	return serviceURL(p.app, p.data, cmp.Or(p.app.Spec.Health.Path, "/"))
}

// begin reads the cell's config, and keeps an app that starts in a namespace
// of its own out of one another app left behind.
func (p *installPass) begin(ctx context.Context) (string, error) {
	// A changed spec shows its hosts once their routes and certificate are
	// ready: a host whose backend changes keeps its name and address.
	if p.app.Status.ObservedGeneration != p.app.Generation {
		p.app.Status.Hosts, p.app.Status.Domain, p.app.Status.Aliases = nil, nil, nil
	}
	var err error
	if p.cfg, err = cell.LoadConfig(ctx, p); err != nil {
		return "", err
	}
	if p.app.Spec.Owner != "" || p.app.Spec.CopyOf != nil {
		// A personal app or a copy starts in a namespace of its own, never
		// in one an app of the company or another person left behind
		// (E-189, E-318): its removal deletes the namespace.
		var cur corev1.Namespace
		err := p.Get(ctx, client.ObjectKey{Name: p.ns}, &cur)
		if err == nil && !madeNamespace(&cur, p.app) {
			return "another app left its data under the name " + p.app.Name + "; a personal app or a copy starts with nothing of others", nil
		}
		if client.IgnoreNotFound(err) != nil {
			return "", err
		}
	}
	return "", nil
}

// claim takes the app's addresses, so no other app gets one of them.
func (p *installPass) claim(ctx context.Context) (string, error) {
	p.host = p.cfg.AppHost(p.app.Spec.Access.Subdomain, p.app.Spec.Owner != "")
	// A changed port closes before any step of the change can hold it up.
	if err := p.closeChanged(ctx, p.app, p.cfg); err != nil {
		return "", err
	}
	// A taken host is a state, not an error: the app is checked again like
	// an unhealthy one instead of backing off for minutes.
	var wait string
	if p.extra, wait = extraHosts(p.app, p.cfg); wait != "" {
		return wait, nil
	}
	// The app's own names are claimed like its hosts once the cell can
	// serve them (E-330).
	p.names = ownNames(p.app, p.cfg)
	claim := p.extra
	if p.app.Spec.Needs.SFU != nil {
		claim = append(slices.Clone(p.extra), extraHost{Host: cellv1.Host{Subdomain: sfuSub(p.app)}, FQDN: p.cfg.Host(sfuSub(p.app))})
	}
	return p.claimHost(ctx, p.app, p.host, claim, p.names)
}

// network makes the app's namespace with its grants and opens what the app
// may reach, before anything of it runs.
func (p *installPass) network(ctx context.Context) (string, error) {
	cellCA, err := cell.LoadCA(ctx, p, p.cfg)
	if err != nil {
		return "", err
	}
	if _, err := p.apply(ctx, append([]client.Object{namespaceObj(p.app, false)}, grants(p.app)...)...); err != nil {
		return "", err
	}
	if err := p.around(ctx); err != nil {
		return "", err
	}
	p.ensureOfficeNames(ctx, p.app, p.cellNet)
	web, err := p.computerWeb(ctx, p.app)
	if err != nil {
		return "", err
	}
	frame := append(append(network(p.app, p.cellNet, p.env), caBundle(p.app, cellCA, p.SystemCAs)), appLimits(p.app)...)
	if p.app.Spec.Needs.Computer != nil { // one that was there keeps its rules until the app goes
		frame = append(frame, computerEgress(p.app, p.cellNet, p.env, web))
	}
	if _, err := p.apply(ctx, frame...); err != nil {
		return "", err
	}
	// The relay to the servers its rules name, which its pods then ask for
	// names (E-547).
	p.relayDNS, err = p.ensureRelay(ctx, p.app, p.cellNet)
	return "", err
}

// around reads the network the cell stands in, for an app that reaches into it
// or takes people from it: its machines, its addresses, the rules' places.
func (p *installPass) around(ctx context.Context) error {
	// A device in the company's network is reached without the cell's
	// machines (E-419).
	// An app open only in the company's network takes people from beside
	// the machines too (E-528).
	office := slices.ContainsFunc(p.app.Spec.Needs.Outbound, func(o cellv1.Outbound) bool { return o.Address != "" })
	if !office && p.app.Spec.Reach() != cellv1.AppReachNetwork && len(p.app.Spec.Rules) == 0 {
		return nil
	}
	var nodes corev1.NodeList
	if err := p.List(ctx, &nodes); err != nil {
		return err
	}
	n := cellv1.NetworkOf(nodes.Items)
	if office || len(p.app.Spec.Rules) > 0 {
		p.cellNet = n
	}
	a, err := netip.ParseAddr(p.cfg.Address)
	lan := err == nil && !oci.Public(a)
	p.inside = n.Inside(lan)
	if len(p.app.Spec.Rules) > 0 {
		places, err := readPlaces(ctx, p)
		if err != nil {
			return err
		}
		p.env = cell.RuleEnv(places, n, lan, p.cfg.Domain)
	}
	return nil
}

// domains serves the names of the company's own and settles the app's address.
func (p *installPass) domains(ctx context.Context) (string, error) {
	var err error
	p.served, err = p.ensureDomains(ctx, p.app, p.cfg)
	if err != nil {
		return "", err
	}
	// A host's own name, once live, is the host's name (E-442).
	for i, h := range p.extra {
		if st := p.served.hosts[h.Name]; st != nil && st.State == cellv1.DomainLive {
			p.extra[i].Own = st.Name
		}
	}
	// The app's address: its own domain once that is served, else the
	// cell's. Apps that build links from it restart once when it moves.
	p.addr = cmp.Or(p.served.live, p.host)
	return "", nil
}

// backups gives the app its way to the backup target, or takes it away.
func (p *installPass) backups(ctx context.Context) (string, error) {
	switch {
	case p.target != nil && !p.app.Spec.OwnTrial():
		// Also one without data: a move of the cell takes its settings and
		// keys along in a backup (E-1862).
		if _, err := p.apply(ctx, backupResources(p.app, p.target)...); err != nil {
			return "", err
		}
	case p.app.Spec.Owner != "" && (p.app.Spec.Needs.Database == nil || p.app.Spec.Needs.Database.CopyOf == nil):
		// An own app keeps no backups (E-189), so it holds no key to them,
		// nor the cell's repository password: its code could read both
		// (E-493). One copying company data holds a read key until done.
		if err := p.dropReadKey(ctx, p.ns); err != nil {
			return "", err
		}
	}
	return "", nil
}

// fromCell notes what the app's pods carry of the settings for the whole cell.
// A new one restarts them, of every app at once, so an app people work in
// keeps what it has until the night; one that starts anyway takes it then
// (E-1247).
func (p *installPass) fromCell(ctx context.Context) error {
	// The company's name to show (#603) and its language (E-1130), "" while
	// unset.
	company, language, err := cell.ReadCompanyProfile(ctx, p.Client)
	if err != nil {
		return err
	}
	// Its zone (E-1742) is asked for only where the app names it.
	zone := ""
	if p.app.Spec.Names("timeZone") {
		at, err := cell.Zone(ctx, p.Client)
		if err != nil {
			return err
		}
		zone = at.String()
	}
	mbit, err := p.bandwidth(ctx, p.app)
	if err != nil {
		return err
	}
	st, set := &p.app.Status, cellv1.FromCell{Company: company, Language: language, TimeZone: zone, Bandwidth: mbit}
	has := st.FromCell
	st.FromCell = &set
	if has == nil || *has == set {
		return nil
	}
	// Asked past the cache: what it holds may be from before the app got well
	// a moment ago.
	var now cellv1.App
	if err := apiReader(p.Reader, p).Get(ctx, client.ObjectKeyFromObject(p.app), &now); client.IgnoreNotFound(err) != nil {
		return err
	}
	if now.Status.ObservedGeneration != p.app.Generation || !apimeta.IsStatusConditionTrue(now.Status.Conditions, condReady) {
		return nil
	}
	// What the app does not name restarts nothing.
	keep := set
	keep.Bandwidth = has.Bandwidth
	if p.app.Spec.Names("company") {
		keep.Company = has.Company
	}
	if p.app.Spec.Names("language") {
		keep.Language = has.Language
	}
	if p.app.Spec.Names("timeZone") {
		keep.TimeZone = has.TimeZone
	}
	if keep == set {
		return nil
	}
	night, err := cell.ReadUpdateWindow(ctx, p.Client)
	if err == nil && !night.Open(p.now()) {
		st.FromCell = &keep
	}
	return err
}

// values are what every manifest may name: the app, the cell, its addresses
// and its own secrets.
func (p *installPass) values(ctx context.Context) (string, error) {
	if err := p.fromCell(ctx); err != nil {
		return "", err
	}
	of := p.app.Status.FromCell
	p.data = map[string]any{
		"app":    map[string]any{"name": p.app.Name, "version": p.app.Spec.Version, "digest": versionDigest(p.app), "namespace": p.ns},
		"cell":   map[string]any{"domain": p.cfg.Domain, "caConfigMap": caConfigMap, "address": p.cfg.PublicAddress, "company": of.Company, "language": of.Language, "timeZone": of.TimeZone},
		"access": map[string]any{"host": p.addr, "url": "https://" + p.addr, "cellHost": p.host, "hosts": hostNames(p.extra)},
	}
	secrets := map[string]any{}
	for _, name := range p.app.Spec.Needs.Secrets {
		if _, err := p.ensureSecret(ctx, p.ns, "secret-"+name, corev1.SecretTypeOpaque, map[string]string{"password": token()}); err != nil {
			return "", err
		}
		secrets[name] = "secret-" + name
	}
	p.data["secrets"] = secrets
	if p.app.Spec.IsAssistant() {
		if err := p.assistantKey(ctx); err != nil {
			return "", err
		}
	}
	if k := p.app.Spec.Access.Auth.AdminKey; k != nil {
		// The key of the app's admin, made once (E-596): the app takes it
		// from the manifest, the API calls the app with it for admins.
		if _, err := p.ensureSecret(ctx, p.ns, cell.AppAdminKeySecret, corev1.SecretTypeOpaque, map[string]string{cell.AppAdminKey: k.Prefix + token()}); err != nil {
			return "", err
		}
		p.data["adminKey"] = map[string]any{"secretName": cell.AppAdminKeySecret}
	}
	if t := p.app.Spec.Needs.Traces; t != nil {
		// The API sends the agents' traces with this key (E-774).
		if _, err := p.ensureSecret(ctx, p.ns, cell.AppTracesSecret, corev1.SecretTypeOpaque, map[string]string{cell.AppTracesKey: t.Prefix + token()}); err != nil {
			return "", err
		}
		p.data["traces"] = map[string]any{"secretName": cell.AppTracesSecret}
	}
	p.data["firstSignIn"] = signInData(p.app, p.cfg.Domain)
	// What the app goes without is said anew each pass (E-444).
	p.app.Status.Without = nil
	return "", nil
}

// credentials brings the app what people entered for it.
func (p *installPass) credentials(ctx context.Context) (string, error) {
	if len(p.app.Spec.Needs.Credentials) > 0 {
		version, missing, err := p.ensureCredentials(ctx, p.app)
		if err != nil || missing != "" {
			return cell.PartCredentials.Waits(missing), err
		}
		p.data["credentials"] = map[string]any{"secretName": cell.AppCredentialsSecret, "version": version}
	} else if err := p.dropCopy(ctx, p.ns, p.app, cell.AppCredentialsSecret); err != nil {
		// An app that reads no credential keeps no copy; the store keeps
		// the values for a rollback (E-199).
		return "", err
	}
	return "", nil
}

// services brings the app its models, speech, the cell's knowledge and the
// malware scan.
func (p *installPass) services(ctx context.Context) (string, error) {
	if p.app.Spec.Needs.ModelKey() {
		// The gateway admits the key once the models reconcile has read it.
		if _, err := p.ensureSecret(ctx, p.ns, cell.AppModelsSecret, corev1.SecretTypeOpaque, map[string]string{cell.AppModelsKey: token()}); err != nil {
			return "", err
		}
	}
	if len(p.app.Spec.Needs.Models) > 0 {
		// The names stay when an admin points one at another model: the
		// app runs on unchanged (E-447).
		names := map[string]string{}
		for _, m := range p.app.Spec.Needs.Models {
			names[m.Name] = cell.AppModelName(p.app.Name, m.Name)
		}
		p.data["models"] = map[string]any{"url": cell.ModelsURL, "openaiUrl": cell.ModelsURL + "/v1", "mediaUrl": cell.MediaURL, "secretName": cell.AppModelsSecret, "names": names}
	}
	if p.app.Spec.Needs.Speech {
		p.data["speech"] = map[string]any{"url": cell.ModelsURL + "/v1", "secretName": cell.AppModelsSecret,
			"transcriptionModel": cell.TranscriptionModel, "speechModel": cell.SpeechModel}
	}
	if p.app.Spec.Needs.Context || p.app.Reads() {
		// The API reads the key from here at each write (E-239).
		if _, err := p.ensureSecret(ctx, p.ns, cell.AppContextSecret, corev1.SecretTypeOpaque, map[string]string{cell.AppContextKey: token()}); err != nil {
			return "", err
		}
	}
	if p.app.Spec.Needs.Context {
		p.data["context"] = map[string]any{"url": cell.AppDocumentsURL(p.app.Name), "secretName": cell.AppContextSecret}
	}
	if p.app.Spec.Needs.MalwareScan {
		host := cell.Scan + "." + cell.SystemNamespace + ".svc.cluster.local"
		p.data["malwareScan"] = map[string]any{"host": host, "icapPort": fmt.Sprint(cell.ScanICAP), "icapUrl": fmt.Sprintf("icap://%s:%d/scan", host, cell.ScanICAP),
			"clamdPort": fmt.Sprint(cell.ScanClamd)}
	}
	return "", nil
}

// calls brings the app the cell's TURN and a call server of its own.
func (p *installPass) calls(ctx context.Context) (string, error) {
	// The call server hands out credentials of the app's TURN secret too.
	if p.app.Spec.Needs.Turn || p.app.Spec.Needs.SFU != nil {
		turn, wait, err := p.ensureTurn(ctx, p.app, p.cfg)
		switch {
		case err != nil:
			return "", err
		case wait != "" && p.app.Spec.Needs.Turn:
			return wait, nil
		case wait == "":
			// None while the app runs without the cell's TURN (E-444).
			secret, _ := turn["secret"].(string)
			p.turnSecret = []byte(secret)
			delete(turn, "secret")
			if p.app.Spec.Needs.Turn {
				p.data["turn"] = turn
			}
		}
	} else if err := p.dropTurn(ctx, p.ns, p.app, p); err != nil {
		return "", err
	}
	if p.app.Spec.Needs.SFU != nil {
		sfu, err := p.ensureSFUKeys(ctx, p.app, p.cfg)
		if err != nil {
			return "", err
		}
		p.data["sfu"] = sfu
	} else if p.app.Spec.CopyOf == nil { // a copy never had one (copyWithout)
		if err := p.dropSFU(ctx, p.app); err != nil {
			return "", err
		}
	}
	return "", nil
}

// certificate brings the app the certificate it ends TLS with itself.
func (p *installPass) certificate(ctx context.Context) (string, error) {
	if p.app.Spec.Needs.Certificate {
		c, wait, err := p.ensureAppCert(ctx, p.app, p.cfg, append([]string{p.host}, p.served.names()...))
		if err != nil || wait != "" {
			return wait, err
		}
		p.data["certificate"] = c
	} else if err := p.dropAppCert(ctx, p.app); err != nil {
		return "", err
	}
	return "", nil
}

// mail brings the app its mail login, and an assistant its people's mailboxes.
func (p *installPass) mail(ctx context.Context) (string, error) {
	if p.app.Spec.Needs.Mail {
		mail, wait, err := p.ensureMail(ctx, p.app)
		if err != nil || wait != "" {
			return cell.PartMail.Waits(wait), err
		}
		p.data["mail"] = mail
	} else if err := p.dropMail(ctx, p.app); err != nil {
		return "", err
	}
	if p.app.Spec.IsAssistant() {
		a, err := p.assistantData(ctx, p.app, p.cfg)
		if err != nil {
			return "", err
		}
		p.data["assistant"] = a
	}
	if p.app.Spec.Needs.Mailboxes {
		mb, wait, err := p.ensureMailboxes(ctx, p.app, p.cfg)
		if err != nil || wait != "" {
			return cell.PartMailboxes.Waits(wait), err
		}
		p.data["mailboxes"] = mb
	} else {
		p.app.Status.Mailboxes = nil
	}
	return "", nil
}

// volumes names the app's volumes and lets it reach the apps it works with.
func (p *installPass) volumes(ctx context.Context) (string, error) {
	volumes := map[string]any{}
	for _, v := range p.app.Spec.Needs.Volumes {
		volumes[v.Name] = map[string]any{"claim": v.Name}
	}
	p.data["volumes"] = volumes
	return "", p.ensureConnector(ctx, p.app, p.data, "https://"+p.addr)
}

// database brings the app its database: its own, a copy or a shared one.
func (p *installPass) database(ctx context.Context) (string, error) {
	// An app that stopped sharing a database keeps no login of it, and a
	// database of its own never takes that login over (E-372).
	if p.app.Spec.Needs.SharedDatabase == "" {
		if err := p.dropSharedLogin(ctx, p.ns); err != nil {
			return "", err
		}
	}
	if p.app.Postgres() {
		ready, msg, err := true, "", error(nil)
		if p.app.Spec.Needs.Database.CopyOf != nil {
			ready, msg, err = p.ensureDataCopy(ctx, p.app, p.target)
		}
		made := false
		if err == nil && ready {
			ready, msg, err = p.ensureDatabase(ctx, p.app, p.target)
			made = err == nil
		}
		if err != nil || !ready {
			p.condition(p.app, condDatabase, false, "Waiting", msg)
			if !made || !p.holdable() {
				return cell.PartDatabase.Waits(msg), err
			}
			p.holds = cell.PartDatabase.Waits(msg)
		} else {
			p.condition(p.app, condDatabase, true, "Ready", "")
		}
		p.data["database"] = map[string]any{
			"host": dbCluster + "-rw." + p.ns + ".svc.cluster.local", "port": "5432",
			"name": dbName(p.app), "user": dbName(p.app), "secretName": dbCredentials, "scheme": "postgresql",
		}
	}
	if p.app.Spec.Needs.SharedDatabase != "" {
		db, wait, err := p.ensureShared(ctx, p.app)
		if err != nil || wait != "" {
			p.condition(p.app, condDatabase, false, "Waiting", wait)
			return cell.PartDatabase.Waits(wait), err
		}
		p.condition(p.app, condDatabase, true, "Ready", "")
		p.data["database"] = db
	}
	db, wait, err := p.ensureMySQL(ctx, p.app)
	switch {
	case err != nil || wait != "":
		p.condition(p.app, condDatabase, false, "Waiting", wait)
		if err != nil || db == nil || !p.holdable() {
			return cell.PartDatabase.Waits(wait), err
		}
		p.holds = cell.PartDatabase.Waits(wait)
	case db != nil:
		p.condition(p.app, condDatabase, true, "Ready", "")
	}
	if db != nil {
		p.data["database"] = db
	}
	return "", nil
}

// cache brings the app its cache.
func (p *installPass) cache(ctx context.Context) (string, error) {
	if ready, msg, err := p.ensureCache(ctx, p.app); err != nil || !ready && !p.holdable() {
		return cell.PartCache.Waits(msg), err
	} else if !ready {
		p.holds = cmp.Or(p.holds, cell.PartCache.Waits(msg))
	}
	if p.app.Spec.Needs.Cache != nil {
		p.data["cache"] = map[string]any{"host": cacheName + "." + p.ns + ".svc.cluster.local", "port": fmt.Sprint(cachePort), "secretName": cacheName}
	}
	return "", nil
}

// computer brings the app its computer (E-1616).
func (p *installPass) computer(ctx context.Context) (string, error) {
	if ready, msg, err := p.ensureComputer(ctx, p.app, p.data); err != nil || !ready && !p.holdable() {
		return cell.PartComputer.Waits(msg), err
	} else if !ready {
		p.holds = cmp.Or(p.holds, cell.PartComputer.Waits(msg))
	}
	if m := p.app.Spec.Needs.Computer; m != nil {
		p.data["computer"] = map[string]any{"host": computerName + "." + p.ns + ".svc.cluster.local", "port": fmt.Sprint(computerPort),
			"user": computerUser, "home": computerHome(m), "secretName": computerName}
	}
	return "", nil
}

// bucket brings the app its bucket.
func (p *installPass) bucket(ctx context.Context) (string, error) {
	if p.app.Spec.Needs.Bucket {
		origins := []string{"https://" + p.host}
		if p.served.live != "" {
			origins = append(origins, "https://"+p.served.live)
		}
		for _, h := range p.extra {
			if h.Kind != "tcp" {
				origins = append(origins, "https://"+h.FQDN)
			}
		}
		bucket, wait, err := p.ensureBucket(ctx, p.app, p.cfg, origins)
		if err != nil || wait != "" {
			return cell.PartBucket.Waits(wait), err
		}
		p.data["bucket"] = bucket
	}
	// After the bucket: the route names it.
	return "", p.publicBucketHost(ctx, &p.cfg)
}

// login makes the app a client of the cell's sign-in.
func (p *installPass) login(ctx context.Context) (string, error) {
	// Sign-ins return to the domain once it is live: before, nothing has
	// proven the name leads here. Going live rewrites the client before
	// the route serves it (loginCurrent compares the launch address).
	hosts := []string{p.host}
	if p.served.live != "" {
		hosts = append(hosts, p.served.live)
	}
	err := p.ensureLogin(ctx, p.app, p.cfg, hosts, p.addr, p.data)
	if errors.Is(err, keycloak.ErrAway) && p.loginStands(p.app, p.addr) {
		ctrl.LoggerFrom(ctx).Info("the sign-in is away; the app keeps the login it has", "app", p.app.Name, "error", err.Error())
		p.condition(p.app, condLogin, true, "SignInAway", "the cell's sign-in does not answer right now; the app keeps the login it has")
		p.calm.by(p.app.Name, p.now().Add(time.Minute))
		return "", nil
	}
	if err != nil {
		p.condition(p.app, condLogin, false, "Error", err.Error())
		return "", fmt.Errorf("%s: %w", cell.PartLogin, err)
	}
	return "", nil
}

// workload runs the app itself.
func (p *installPass) workload(ctx context.Context) (string, error) {
	if err := p.copyWithout(ctx, p.app, p.data); err != nil {
		return "", err
	}
	if p.Gathered != nil {
		p.Gathered(p.app, p.data)
	}
	if err := p.clearVolumes(ctx, p.app); err != nil {
		return "", err
	}
	ready, msg, err := p.ensureWorkload(ctx, p.app, p.cfg, p.data, p.relayDNS)
	if err != nil || !ready {
		wait, err := p.workloadWaits(ctx, msg, err)
		if err == nil && p.fresh() {
			err = p.beside(ctx)
		}
		return cmp.Or(p.holds, wait), err
	}
	if p.holds != "" {
		return p.holds, nil
	}
	p.condition(p.app, condWorkload, true, "Ready", "")
	if err := p.ensureReader(ctx, p.app, p.data, "https://"+p.addr); err != nil {
		return "", err
	}
	if !relayed(p.app) {
		if err := p.dropRelay(ctx, p.app); err != nil {
			return "", err
		}
	}
	return "", nil
}

// beside makes what leads people to a new app while its program still comes
// up: its certificate and the login in front of it take a while of their own
// (E-1236). The steps run again once the program is up, and only then say
// what the app waits for. Its other ports stay closed until then: nothing says
// yet that the login stands before them.
func (p *installPass) beside(ctx context.Context) error {
	for _, step := range []func(context.Context) (string, error){p.service, p.hosts, p.guard, p.publish} {
		if wait, err := step(ctx); err != nil || wait != "" {
			return err
		}
	}
	return nil
}

// workloadWaits says why the app does not run: the app's own reason where it
// gives one.
func (p *installPass) workloadWaits(ctx context.Context, msg string, err error) (string, error) {
	reason := "Waiting"
	switch {
	case strings.HasPrefix(msg, fluxPrefix):
		reason = reasonFluxPending
	case strings.HasPrefix(msg, unfilled):
		p.condition(p.app, condWorkload, false, reasonUnfilled, msg)
		return cell.PartWorkload.Waits(msg), err
	}
	p.condition(p.app, condWorkload, false, reason, msg)
	if err == nil && p.app.Spec.Owner != "" {
		why, err := p.ownAppWhy(ctx, p.app)
		if err != nil {
			return "", err
		}
		if why != "" {
			p.condition(p.app, condWorkload, false, reasonOwnApp, why)
			return why, nil
		}
	}
	if err == nil {
		why, err := p.workloadWhy(ctx, p.app)
		if err != nil {
			return "", err
		}
		if why != "" {
			msg = why + cell.CauseDetails + msg
		}
	}
	return cell.PartWorkload.Waits(msg), err
}

// service names the service people are led to, and has an account ready for
// the certificate of its address.
func (p *installPass) service(ctx context.Context) (string, error) {
	var err error
	if p.svc, err = serviceName(p.app, p.data); err != nil {
		return err.Error(), nil
	}
	if p.app.Unaddressed() {
		return "", nil
	}
	return "", ensureACMEAccount(ctx, p.Client, p.cfg, p.host)
}

// ports opens the app beside the web: its call server, its ports, its clients
// outside the cell.
func (p *installPass) ports(ctx context.Context) (string, error) {
	// A call server that does not answer yet holds up nothing else of the
	// app: it waits once its address and ports stand.
	if p.app.Spec.Needs.SFU != nil {
		var err error
		if p.callWait, err = p.ensureSFU(ctx, p.app, p.cfg, p.data, p.turnSecret); err != nil {
			return "", err
		}
	}
	if err := p.ensurePorts(ctx, p.app, p.cfg, p.svc, p.env); err != nil {
		return "", err
	}
	return "", p.ensureOutside(ctx, p.app, p.cfg)
}

// hosts checks that each further host of the app leads to something, and to
// nothing else of the app.
func (p *installPass) hosts(ctx context.Context) (string, error) {
	if err := p.List(ctx, &p.own, client.InNamespace(p.ns)); err != nil {
		return "", err
	}
	p.ownTCP.SetGroupVersionKind(gvkRouteTCP.GroupVersion().WithKind(gvkRouteTCP.Kind + "List"))
	if err := p.List(ctx, &p.ownTCP, client.InNamespace(p.ns)); err != nil && !apimeta.IsNoMatchError(err) {
		return "", err
	}
	for i, h := range p.extra {
		if err := ensureACMEAccount(ctx, p.Client, p.cfg, h.FQDN); err != nil {
			return "", err
		}
		// The health check reaches only the web service: a host whose
		// service or TCP port is missing fails the app instead of routing
		// nowhere.
		var s corev1.Service
		if err := p.Get(ctx, client.ObjectKey{Namespace: p.ns, Name: h.Service}, &s); err != nil {
			if apierrors.IsNotFound(err) {
				return cell.PartAddress.Waits(fmt.Sprintf("%s: the app has no service %s", h.Name, h.Service)), nil
			}
			return "", err
		}
		at := slices.IndexFunc(s.Spec.Ports, func(p corev1.ServicePort) bool { return p.Port == h.Port && p.Protocol == corev1.ProtocolTCP })
		if at < 0 {
			return cell.PartAddress.Waits(fmt.Sprintf("%s: service %s has no TCP port %d", h.Name, h.Service, h.Port)), nil
		}
		// Traefik takes the first port of a number, UDP too (TURN serves
		// DTLS on its TLS port): a named port of the app's service is
		// reached by its name. The operator's services hold one port of a
		// number, and the name of the web port moves with it: by number.
		if s.Labels["app.kubernetes.io/managed-by"] != "cell-operator" {
			p.extra[i].PortName = s.Spec.Ports[at].Name
		}
		// Traefik prefers an HTTPS router of a name to a TCP route of it and
		// picks among routes of a name by rule length, so a host has the
		// app's one route on 443; certificate challenges stay on port 80,
		// and the routes of its limited paths take a longer rule (E-541).
		for _, ing := range p.own.Items {
			if ing.Name != p.app.Name && ing.Labels[edgeLabel] != "true" && ing.Annotations["traefik.ingress.kubernetes.io/router.entrypoints"] != "web" && slices.ContainsFunc(ing.Spec.Rules, func(r networkingv1.IngressRule) bool { return r.Host == h.FQDN }) {
				return cell.PartAddress.Waits(fmt.Sprintf("%s: ingress %s of the app serves %s over HTTPS", h.Name, ing.Name, h.FQDN)), nil
			}
		}
		for _, rt := range p.ownTCP.Items {
			if rt.GetName() != hostRoutes && matchesSNI(rt, h.FQDN) {
				return cell.PartAddress.Waits(fmt.Sprintf("%s: TCP route %s of the app serves %s", h.Name, rt.GetName(), h.FQDN)), nil
			}
		}
	}
	return "", nil
}

// guard settles what stands in front of the app: the login, the reach rules,
// the check while it is under attack.
func (p *installPass) guard(ctx context.Context) (string, error) {
	// Extra hosts skip the login proxy: they open once the setup is done
	// (E-440).
	p.open = p.extra
	if p.app.Spec.Guarded() {
		p.open = nil
	}
	// Under attack, the check stands in front (E-541); its key is made once
	// and goes with it.
	var attacks corev1.ConfigMap
	if err := p.Get(ctx, system(cell.UnderAttackConfig), &attacks); client.IgnoreNotFound(err) != nil {
		return "", err
	}
	p.attack, p.attacked = cell.UnderAttackOf(attacks.Data, p.app.Name, p.now())
	p.attacked = p.attacked && !p.app.Hidden()
	if p.attacked {
		p.calm.by(p.app.Name, p.now()) // it ends by the clock
	}
	// The rules' routes (E-545): nil keeps the app's own as they were.
	var err error
	p.routes, err = p.app.Spec.WebRoutes(p.env, rulePaths(p.app, p.attack, p.attacked))
	if err != nil {
		return "", fmt.Errorf("reach rules: %w", err)
	}
	p.checks = p.routes != nil && p.app.Spec.RulesCheck() && !p.app.Hidden()
	if p.attacked || p.checks {
		if _, err := p.ensureSecret(ctx, p.ns, anubis, corev1.SecretTypeOpaque, map[string]string{"key": randomHex(32)}); err != nil {
			return "", err
		}
	}
	return "", nil
}

// routeObjects are the objects that lead people to the app.
func (p *installPass) routeObjects(ctx context.Context) ([]client.Object, error) {
	objs := ingress(p.app, p.host, p.svc, p.open, p.served.live, p.inside, p.attack, p.attacked)
	if len(p.served.aliases) > 0 {
		objs = append(objs, aliasRoute(p.app, p.svc, p.served.aliases, p.addr)...)
	} else {
		for _, o := range []client.Object{&networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Namespace: p.ns, Name: aliasRoutes}}, obj(gvkMiddleware, p.ns, aliasRoutes)} {
			if err := p.deleteOwn(ctx, o); err != nil {
				return nil, err
			}
		}
	}
	if proxied(p.app) {
		objs = append(objs, loginProxyObjects(p.app, p.host, p.served.live, p.cfg.Host("auth"))...)
	}
	if p.routes != nil {
		ruled, err := p.ruleObjects(ctx, p.app, p.routes, slices.DeleteFunc([]string{p.host, p.served.live}, func(h string) bool { return h == "" }), p.svc, p.attack, p.attacked, proxied(p.app))
		if err != nil {
			return nil, err
		}
		if p.checks && !p.attacked {
			ruled = append(ruled, anubisObjects(p.app, p.svc)...)
		}
		objs = uniqueObjects(append(objs, ruled...))
	}
	// The wildcard covers the cell's domain only: an own app under the
	// second one keeps a certificate of its own (E-500).
	if p.cfg.Wildcard && cell.InDomain(p.host, p.cfg.Domain) {
		objs = onWildcard(p.app, objs)
		// Its own certificate from before goes; the wildcard serves it.
		if err := p.deleteOwn(ctx, obj(gvkCertificate, p.ns, p.app.Name+"-tls")); err != nil {
			return nil, err
		}
	}
	if p.app.Unaddressed() {
		// No route, no certificate and no login in front of it (E-476).
		objs = nil
	}
	if p.app.Spec.IsAssistant() {
		// One from before E-1629 had an address.
		for _, o := range []client.Object{&networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Namespace: p.ns, Name: p.app.Name}}, obj(gvkCertificate, p.ns, p.app.Name+"-tls")} {
			if err := p.deleteOwn(ctx, o); err != nil {
				return nil, err
			}
		}
	}
	return objs, nil
}

// publish leads people to the app, and takes away what led there before.
func (p *installPass) publish(ctx context.Context) (string, error) {
	objs, err := p.routeObjects(ctx)
	if err != nil {
		return "", err
	}
	if err := p.takeCertificates(ctx, objs...); err != nil {
		return "", err
	}
	// What the routes name comes before them, and goes once no route names it
	// (E-528, E-1249).
	var routes, first []client.Object
	for _, o := range objs {
		if leads(o) {
			routes = append(routes, o)
		} else {
			first = append(first, o)
		}
	}
	if p.published, err = p.apply(ctx, first...); err != nil {
		return "", err
	}
	if wait, err := p.frontWaits(routes); err != nil || wait != "" {
		return wait, err
	}
	led, err := p.apply(ctx, routes...)
	if err != nil {
		return "", err
	}
	p.published = append(p.published, led...)
	p.named(p.app, p.published)
	if !proxied(p.app) {
		if err := p.dropSetupGuard(ctx, p.app); err != nil {
			return "", err
		}
	}
	for _, name := range []string{insideMiddle, stripMiddle} {
		if slices.ContainsFunc(p.published, func(o *unstructured.Unstructured) bool {
			return o.GetKind() == gvkMiddleware.Kind && o.GetName() == name
		}) {
			continue
		}
		mw := obj(gvkMiddleware, p.ns, name)
		if err := p.Get(ctx, client.ObjectKeyFromObject(mw), mw); client.IgnoreNotFound(err) != nil {
			return "", err
		} else if err == nil && p.letGo(p.app, gvkMiddleware.Kind, name) {
			if err := p.deleteOwn(ctx, mw); err != nil {
				return "", err
			}
		}
	}
	if err := p.dropEdge(ctx, p.app, p.published, p.attacked || p.checks); err != nil {
		return "", err
	}
	// A tcp host, or a host's own name, that went: its route goes.
	for _, rt := range p.ownTCP.Items {
		name := rt.GetName()
		if (name == hostRoutes || strings.HasPrefix(name, hostRoutes+"-")) && !slices.ContainsFunc(p.published, func(o *unstructured.Unstructured) bool {
			return o.GetKind() == "IngressRouteTCP" && o.GetName() == name
		}) {
			if err := p.deleteOwn(ctx, &rt); err != nil {
				return "", err
			}
		}
	}
	return "", nil
}

// settle lets go of the app's earlier addresses and shows the ones it has.
func (p *installPass) settle(ctx context.Context) (string, error) {
	keep := []string{"host-" + p.app.Spec.Access.Subdomain}
	if p.app.Spec.Needs.SFU != nil {
		keep = append(keep, "host-"+sfuSub(p.app))
	}
	for _, h := range p.extra {
		keep = append(keep, "host-"+h.Subdomain)
	}
	for _, n := range p.names {
		keep = append(keep, "domain-"+n)
	}
	// The routes left any earlier host: let it go.
	if err := p.release(ctx, hostLabel, p.app.Name, keep...); err != nil {
		return "", err
	}
	switch {
	case p.app.Spec.IsAssistant():
		p.app.Status.URL = ""
	case !p.app.Hidden():
		p.app.Status.URL = "https://" + p.addr
	}
	if c := findKind(p.published, "Certificate"); c != nil {
		if ok, msg, err := p.issued(ctx, p.app, c); err != nil || !ok {
			return certPrefix + msg, err
		}
		if r := apimeta.FindStatusCondition(p.app.Status.Conditions, condReady); r == nil || r.Status != metav1.ConditionTrue || r.ObservedGeneration < p.app.Generation {
			names, _, _ := unstructured.NestedStringSlice(c.Object, "spec", "dnsNames")
			p.shown(ctx, names)
		}
	}
	p.app.Status.Hosts = hostStates(p.open, p.served.hosts)
	return "", nil
}

// answers checks that the app answers, and that its login proxy does.
func (p *installPass) answers(ctx context.Context) (string, error) {
	if stop, err := p.stopped(ctx, p.app); err != nil || stop {
		// Nothing runs to answer the health check (E-506).
		if p.rests = stop; stop && err == nil {
			// A mail server that is away does not make it broken.
			if err := p.tellSignedOut(ctx, p.app); err != nil {
				log.FromContext(ctx).Error(err, "its person is told later")
				p.calm.by(p.app.Name, p.now().Add(time.Minute))
			}
		}
		return "", err
	}
	url, err := p.healthURL()
	if err != nil {
		return err.Error(), nil
	}
	err = p.probe(ctx, url, p.host)
	p.calm.change(p.app.Name, func(a *calmApp) { a.url, a.host, a.silent = url, p.host, err != nil })
	if err != nil {
		return cell.PartHealth.Waits(err.Error()), nil
	}
	if p.callWait != "" {
		return p.callWait, nil
	}
	p.app.Status.MCPEndpoint = ""
	if p.app.Spec.MCP != nil {
		p.app.Status.MCPEndpoint = fmt.Sprintf("http://%s.%s.svc.cluster.local:%d%s", p.svc, p.ns, p.app.Spec.Access.Port, p.app.Spec.MCP.Path)
	}
	if proxied(p.app) && !p.app.Hidden() {
		var d appsv1.Deployment
		if err := runtime.DefaultUnstructuredConverter.FromUnstructured(findKind(p.published, "Deployment").Object, &d); err != nil {
			return "", err
		}
		if !rolledOut(&d) {
			return loginProxyPrefix + "starting", nil
		}
		// The one before still answers, by the rule before: the change is
		// done once only the new one does.
		if leaving, err := p.loginLeaving(ctx, p.ns); err != nil || leaving {
			return loginProxyPrefix + "restarting", err
		}
	}
	// Healthy: what the app hands its first admin can be read (E-420).
	return "", p.ensureFirstSignIn(ctx, p.app, p.data)
}
