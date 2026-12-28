package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// appName is what the App resource accepts as name.
var appName = regexp.MustCompile(`^[a-z]([a-z0-9-]{0,38}[a-z0-9])?$`)

// nameWorks refuses what an app cannot be called.
func nameWorks(name string) error {
	switch {
	case cellv1.PlatformName(name):
		return errorf(http.StatusBadRequest, "%q is a name of the platform itself | Its sign-in knows a part of it by that name, so no app can have it. | Take another, like my-app.", name)
	case !appName.MatchString(name):
		return errorf(http.StatusBadRequest, "%q does not work as a name | It becomes part of the address: small letters, digits and dashes, 40 at most, a letter first. | Try one like my-app.", name)
	}
	return nil
}

type installRequest struct {
	Catalog string `json:"catalog"`
	// Manifest is an app spec from elsewhere (an agent packaged it).
	Manifest json.RawMessage `json:"manifest"`
	// ManifestYAML is a manifest file as people write it and as the
	// catalog keeps it: an App with apiVersion, kind, metadata and spec.
	ManifestYAML string   `json:"manifestYaml"`
	Name         string   `json:"name"`
	Subdomain    string   `json:"subdomain"`
	Groups       []string `json:"groups"`
	Reason       string   `json:"reason"`
	// Checks the app must pass once installed (E-108).
	Checks []cellv1.Check `json:"checks"`
	// Database adds a database of the cell on its own under name (E-372):
	// no workload; apps use it by name in needs.sharedDatabase, clients
	// outside the cell by their logins (E-370).
	Database *cellv1.Database `json:"database"`
	// WhenRoom: where it does not fit it waits, and installs by itself once
	// there is room (E-791).
	WhenRoom bool `json:"whenRoom"`
	// Knowledge brings what is in it into Knowledge from its first day, or
	// keeps it out (E-1672); unset it is as the catalog says.
	Knowledge *bool `json:"knowledge"`
}

// reusesData warns an install's approvers, followed by the app's name, that
// data an earlier installation of the name left behind goes to the new app.
const reusesData = "; takes over the files, the database and the passwords left behind by an earlier "

func (s *Server) installApp(w http.ResponseWriter, r *http.Request, c *Caller) error {
	// A deploy's packer hands its manifest to the deploy, which installs it
	// as its person decided (E-187).
	if ref := taskOf(r.Context()); ref.Name != "" {
		t, err := s.task(r.Context(), ref.Name)
		if err != nil {
			return err
		}
		if d := t.Labels[cellv1.LabelDeploy]; d != "" {
			return errorf(http.StatusConflict, "task %s packages deploy %s: write the manifest with setDeployManifest, the deploy installs it", t.Name, d)
		}
	}
	var req installRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if req.ManifestYAML != "" {
		if len(req.Manifest) > 0 {
			return errorf(http.StatusBadRequest, "give manifest or manifestYaml, not both")
		}
		// Every key of the file is known: a typo or a wrong indent beside
		// spec would otherwise be dropped. The status of an exported App
		// is allowed and ignored.
		var doc struct {
			APIVersion string            `json:"apiVersion"`
			Kind       string            `json:"kind"`
			Metadata   metav1.ObjectMeta `json:"metadata"`
			Spec       json.RawMessage   `json:"spec"`
			Status     json.RawMessage   `json:"status"`
		}
		js, err := oneYAMLDocument(req.ManifestYAML)
		if err != nil {
			return unreadFile(err)
		}
		dec := json.NewDecoder(bytes.NewReader(js))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&doc); err != nil {
			return unreadFile(err)
		}
		if doc.APIVersion != cellv1.GroupVersion.String() || doc.Kind != "App" || len(doc.Spec) == 0 || string(doc.Spec) == "null" {
			return errorf(http.StatusBadRequest, "This file does not describe an app | An app's file starts like the ones in the catalog. | Take one of those as a start. | raw: expected apiVersion %s, kind App and a spec", cellv1.GroupVersion)
		}
		if req.Name == "" {
			req.Name = doc.Metadata.Name
		}
		req.Manifest = doc.Spec
	}
	var spec cellv1.AppSpec
	name, risk := req.Name, "low"
	switch {
	case req.Catalog != "" && len(req.Manifest) > 0, req.Database != nil && (req.Catalog != "" || len(req.Manifest) > 0):
		return errorf(http.StatusBadRequest, "give one of catalog, manifest or database")
	case req.Database != nil:
		if name == "" {
			return errorf(http.StatusBadRequest, "The name is missing | Every database needs one. | Type a name.")
		}
		port := int32(5432)
		switch req.Database.Engine {
		case "postgres":
		case "mariadb", "mysql":
			// The database's name is the app's, dashes as underscores (E-301).
			if db := strings.ReplaceAll(name, "-", "_"); slices.Contains([]string{"mysql", "sys", "information_schema", "performance_schema"}, db) {
				return errorf(http.StatusBadRequest, "%s is a name %s keeps for itself | A database cannot have it. | Pick another one, such as %s-data.", name, engineName(req.Database.Engine), name)
			}
			port = 3306
		default:
			return errorf(http.StatusBadRequest, "database: engine postgres, mariadb or mysql")
		}
		// No route serves it: its access only keeps the schema's shape.
		spec = cellv1.AppSpec{Title: name, Version: req.Database.Engine, Needs: cellv1.Needs{Database: req.Database},
			Access: cellv1.Access{Subdomain: "db-" + name, Port: port, Auth: cellv1.Auth{Mode: "none"}}}
		if req.Reason == "" {
			req.Reason = "add database " + name + ", for apps and clients to share"
		}
	case req.Catalog != "":
		entry, err := s.catalogEntry(req.Catalog)
		if err != nil {
			return err
		}
		if entry.Annotations[cellv1.AnnotationPerPerson] == "true" {
			return errorf(http.StatusConflict, "Everyone has their own copy of %s | So none is installed for all. | Each person switches theirs on under Your assistant. | raw: POST /v0/me/assistant", entry.Spec.Title)
		}
		spec = entry.Spec
		spec.Words = nil // the catalog knows them, and better ones come with it (E-1135)
		if name == "" {
			name = entry.Name
		}
		if req.Reason == "" {
			req.Reason = "install " + req.Catalog + " from the catalog"
		}
	case len(req.Manifest) > 0:
		// A value withheld from an agent has nothing to come back from.
		if _, err := cell.RestoreWithheld(req.Manifest, nil); err != nil {
			return errorf(http.StatusBadRequest, "manifest: %v", err)
		}
		if err := readManifest(req.Manifest, &spec); err != nil {
			return err
		}
		if name == "" {
			return errorf(http.StatusBadRequest, "The name is missing | Every app needs one. | Type a name.")
		}
		// Nobody maintains this manifest: approvers must read it.
		risk = "high"
		if req.Reason == "" {
			req.Reason = "install " + name + ", which is not in the catalog"
		}
	default:
		return errorf(http.StatusBadRequest, "give catalog (an entry of GET /v0/catalog) or manifest")
	}
	if err := agentApp(r.Context(), &name); err != nil {
		return err
	}
	if err := nameWorks(name); err != nil {
		return err
	}
	if _, err := s.app(r.Context(), name); err == nil {
		return nameTaken(name)
	}
	if req.Subdomain != "" {
		spec.Access.Subdomain = req.Subdomain
	}
	if req.Groups != nil {
		spec.Access.Groups = req.Groups
	}
	if spec.Owner != "" {
		return errorf(http.StatusBadRequest, "owner: personal apps come from a deploy (POST /v0/deploys)")
	}
	if spec.CopyOf != nil {
		return errorf(http.StatusBadRequest, "copyOf: a copy comes from POST /v0/apps/{name}/copy")
	}
	// An optional credential is entered on the app's page later (E-444).
	if slices.ContainsFunc(spec.Needs.Credentials, func(c cellv1.Credential) bool { return !c.Optional }) {
		return errorf(http.StatusBadRequest, "needs.credentials: people enter required ones on a deploy (POST /v0/deploys); optional ones on the app's page")
	}
	// Keys entered for an open deploy of the name are its app's, never one
	// installed here.
	if len(spec.Needs.Credentials) > 0 {
		var list cellv1.DeployList
		if err := s.Kube.List(r.Context(), &list); err != nil {
			return err
		}
		for _, d := range list.Items {
			ended := d.Spec.Cancelled || d.Status.Stage == cellv1.DeployCancelled || d.Status.Stage == cellv1.DeployFailed || d.Status.Stage == cellv1.DeployReady
			if st := d.Spec.Start; st != nil && st.Name == name && st.Owner == "" && !ended {
				return errorf(http.StatusConflict, "Another install of this app is under way | %[2]s is being installed. | Finish it, or stop it first. | raw: deploy %[1]s", d.Name, name)
			}
		}
	}
	if err := s.subdomainFree(r.Context(), name, spec.Access.Subdomains()...); err != nil {
		return err
	}
	if err := s.domainsFree(r.Context(), name, nil, &spec); err != nil {
		return err
	}
	if err := s.officeFree(r.Context(), nil, &spec); err != nil {
		return err
	}
	if on := req.Knowledge; on != nil {
		if spec.Knowledge == nil {
			spec.Knowledge = &cellv1.Knowledge{}
		}
		spec.Knowledge.Read = *on
		if *on {
			if err := canRead(&cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: spec}, &spec); err != nil {
				return err
			}
		}
	}
	// Nobody pinned or placed an own manifest's images yet (E-417).
	if len(req.Manifest) > 0 {
		if err := s.pinImages(r.Context(), name, &spec, false); err != nil {
			return err
		}
	}
	if err := checkPlatformAPI(&spec); err != nil {
		return err
	}
	// The cluster checks the app against its schema and rules without
	// creating it (the API's account may only do dry runs on apps), so a
	// wrong manifest is refused now, not after its approval.
	if err := s.Kube.Create(r.Context(), &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: spec}, client.DryRunAll); err != nil {
		switch {
		case apierrors.IsInvalid(err), apierrors.IsBadRequest(err):
			return errorf(http.StatusBadRequest, "The app cannot be installed as it is described | One of its settings does not fit. Nothing was installed. | Correct what the details name, or let an agent do it. | raw: %v", err)
		case apierrors.IsAlreadyExists(err):
			return nameTaken(name)
		}
		return err
	}
	if err := s.roomForInstall(r.Context(), name, &spec, req.WhenRoom); err != nil {
		return err
	}
	raw, err := json.Marshal(spec)
	if err != nil {
		return err
	}
	// Data an earlier installation of the name left behind goes to the new
	// app, whatever it is: approvers must see that.
	if left, err := s.leftData(r.Context(), name); err != nil {
		return err
	} else if left {
		risk = "high"
		req.Reason += reusesData + name
	}
	return s.record(r.Context(), c, w, cellv1.ChangeRequestSpec{App: name, Action: "install", Reason: req.Reason, Risk: risk,
		Patch: &apiextensionsv1.JSON{Raw: raw}, Checks: req.Checks})
}

// leftData is whether an earlier installation of the name left its data.
func (s *Server) leftData(ctx context.Context, name string) (bool, error) {
	err := s.Kube.Get(ctx, client.ObjectKey{Name: "app-" + name}, &corev1.Namespace{})
	return err == nil, client.IgnoreNotFound(err)
}

// subdomainFree refuses a subdomain another app serves, as its own or as an
// extra host (E-228). The deploy controller checks a deploy's manifest the
// same way, and the operator enforces it for changes approved side by side.
func (s *Server) subdomainFree(ctx context.Context, app string, subs ...string) error {
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return err
	}
	for _, a := range apps.Items {
		if a.Name == app {
			continue
		}
		for _, sub := range a.Spec.Access.Subdomains() {
			if slices.Contains(subs, sub) {
				return errorf(http.StatusConflict, "This address is taken | %s leads to the app %s. | Pick another one.", sub, a.Name)
			}
		}
	}
	return nil
}

// domainFree refuses an own domain (E-330) the cell cannot serve or
// another app has, before anyone approves it; the operator waits for DNS.
func (s *Server) domainFree(ctx context.Context, app, domain string) error {
	cfg, err := cell.LoadConfig(ctx, s.Kube)
	if err != nil {
		return err
	}
	if p := cfg.DomainProblem(domain); p != "" {
		return errorf(http.StatusConflict, "The address %s cannot be used | %s. | Choose another one.", domain, p)
	}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return err
	}
	for _, a := range apps.Items {
		if a.Name != app && slices.Contains(a.Spec.Access.Domains(), domain) {
			return errorf(http.StatusConflict, "This address is taken | %s leads to the app %s. | Pick another one, or free it there first.", domain, a.Name)
		}
	}
	return nil
}

// officeFree refuses, in words, an address of spec's needs.outbound that
// stays closed whatever a manifest says (E-419): outside the company's
// network, the cell's own network or one of its machines. A name the app
// held in was (nil for a new app) is not looked up again: the operator
// follows it and keeps its addresses while it does not resolve (E-424),
// so an office DNS that is down blocks no other change to the app.
func (s *Server) officeFree(ctx context.Context, was, spec *cellv1.AppSpec) error {
	if !slices.ContainsFunc(spec.Needs.Outbound, func(o cellv1.Outbound) bool { return o.Address != "" }) {
		return nil
	}
	var nodes corev1.NodeList
	if err := s.Kube.List(ctx, &nodes); err != nil {
		return err
	}
	cellNet := cellv1.NetworkOf(nodes.Items)
	lookup := s.Lookup
	if lookup == nil {
		lookup = net.DefaultResolver.LookupNetIP
	}
	for _, o := range spec.Needs.Outbound {
		if _, why := o.Office(cellNet); o.Address != "" && why != "" {
			return errorf(http.StatusBadRequest, "The app cannot reach this address in your network | This is what stands in the way: %s. | Change the address, then try again.", why)
		}
		// A name is looked up now, so a name the cell cannot resolve or
		// one that points at what stays closed is refused at once (E-424).
		if !o.IsName() || was != nil && slices.ContainsFunc(was.Needs.Outbound, func(h cellv1.Outbound) bool { return h.Address == o.Address }) {
			continue
		}
		at, cancel := context.WithTimeout(ctx, 3*time.Second)
		addrs, err := cellv1.LookupAddrs(at, lookup, o.Address, cellNet.IPv6)
		cancel()
		if err != nil {
			return errorf(http.StatusBadRequest, "The app cannot reach this address in your network | This is what stands in the way: %s. | Change the address, then try again.", o.NotFound())
		}
		if why := o.Checked(addrs, cellNet); why != "" {
			return errorf(http.StatusBadRequest, "The app cannot reach this address in your network | This is what stands in the way: %s. | Change the address, then try again.", why)
		}
		at, cancel = context.WithTimeout(ctx, 5*time.Second)
		public, err := s.publicLookup(at, o.Address)
		cancel()
		if err != nil {
			return &Error{Status: http.StatusBadGateway, Code: "outbound-name-unchecked", Msg: "The cell could not ask public DNS whether " + o.Address + " is a public name",
				Detail: "A device's name is followed only when the office's own DNS answers it, not public DNS: whoever runs a public name could point it at another device in your office.",
				Next:   []Step{{Text: "Try again in a minute."}, {Text: "Or give the device's address, and reserve that address for it in your router."}}, Raw: err.Error()}
		}
		if why := o.PublicName(addrs, public); why != "" {
			return &Error{Status: http.StatusBadRequest, Code: "outbound-public-name", Msg: "needs.outbound: " + why}
		}
	}
	return nil
}

// publicLookup looks name up in public DNS (E-538).
func (s *Server) publicLookup(ctx context.Context, name string) ([]netip.Addr, error) {
	if s.Public != nil {
		return s.Public(ctx, name)
	}
	cfg, err := cell.LoadConfig(ctx, s.Kube)
	if err != nil {
		return nil, err
	}
	return cfg.PublicAddrs(ctx, name)
}

// domainsFree checks with domainFree the domain and aliases of spec that
// app did not hold in was (nil for a new app).
func (s *Server) domainsFree(ctx context.Context, app string, was, spec *cellv1.AppSpec) error {
	var had []string
	if was != nil {
		had = was.Access.Domains()
	}
	for _, d := range spec.Access.Domains() {
		if !slices.Contains(had, d) {
			if err := s.domainFree(ctx, app, d); err != nil {
				return err
			}
		}
	}
	return nil
}

// readManifest reads an app's spec strictly: a field in the wrong place
// would be dropped, and with it what the app asks for.
func readManifest(raw json.RawMessage, spec *cellv1.AppSpec) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(spec); err != nil {
		return errorf(http.StatusBadRequest, "The description of this app cannot be read | It does not have the form the platform knows. | Check it, or take the app from the catalog. | raw: manifest: %v", err)
	}
	return nil
}
