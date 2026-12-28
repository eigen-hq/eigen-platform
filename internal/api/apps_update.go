package api

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	jsonpatch "github.com/evanphx/json-patch/v5"
	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/inwords"
	"github.com/eigen-hq/eigen-platform/internal/oci"
)

type updateRequest struct {
	Patch  json.RawMessage `json:"patch"`
	Reason string          `json:"reason"`
	Checks []cellv1.Check  `json:"checks"`
	// pinned runs the change only on the app as it is now: its patch
	// was made from it.
	pinned bool
	// risk, when set, is the caller's rating, which knows the app.
	risk string
	// held are the new secrets whose values the cell has already: the app
	// does not wait for them.
	held []string
}

func (s *Server) updateApp(w http.ResponseWriter, r *http.Request, c *Caller) error {
	app, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	var req updateRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	// Refused with it, the update goes as the person asked for it.
	if with, form, err := s.withForm(r.Context(), c, app, req); err != nil {
		return err
	} else if form != "" {
		if pin, err := s.prepareUpdate(r.Context(), app, &with); err == nil {
			return s.recordUpdate(withFormName(r.Context(), form), w, c, app, with, pin)
		}
	}
	return s.update(w, r, c, app, req)
}

// updateFormKey carries the name of what an update brings from the catalog
// beside its version (cell.LabelUpdateForm).
type updateFormKey struct{}

func withFormName(ctx context.Context, form string) context.Context {
	return context.WithValue(ctx, updateFormKey{}, form)
}

// withFormOf is ctx while cr is judged again, which may be such an update.
func withFormOf(ctx context.Context, cr *cellv1.ChangeRequest) context.Context {
	return withFormName(ctx, cr.Labels[cell.LabelUpdateForm])
}

// formOf is the name of what the update in ctx brings, "" for nothing.
func formOf(ctx context.Context) string {
	form, _ := ctx.Value(updateFormKey{}).(string)
	return form
}

// withForm is an update of app to the catalog's version with what else that
// version's entry brings it (E-1170), and its name; "" for any other change.
// An agent's brings it too, and applies itself with it (E-1250): a new version
// without the mailboxes or tools it counts on fails people the same day.
func (s *Server) withForm(ctx context.Context, c *Caller, app *cellv1.App, req updateRequest) (updateRequest, string, error) {
	var asked struct {
		Version string                   `json:"version"`
		Digests map[string]cellv1.Digest `json:"digests"`
	}
	only := json.NewDecoder(bytes.NewReader(req.Patch))
	only.DisallowUnknownFields()
	if only.Decode(&asked) != nil || asked.Version == "" {
		return req, "", nil // it changes something else too
	}
	var deploys cellv1.DeployList
	var changes cellv1.ChangeRequestList
	if err := errors.Join(s.Kube.List(ctx, &deploys), s.Kube.List(ctx, &changes)); err != nil {
		return req, "", err
	}
	entries, _, err := s.updatesFrom(ctx, s.now())
	if err != nil {
		return req, "", err
	}
	entry := cell.CatalogOf(app, deploys.Items, entries)
	if entry == nil || entry.Spec.Version != asked.Version {
		return req, "", nil
	}
	for v, d := range asked.Digests {
		if v != asked.Version || d != entry.Spec.Digests[v] {
			return req, "", nil // another image than the catalog's
		}
	}
	form, name := cell.Form(app, entry, deploys.Items, changes.Items)
	if form == nil {
		return req, "", nil
	}
	// The form holds whole lists as they are now.
	req.pinned = true
	req.Patch, err = jsonpatch.MergeMergePatches(form, req.Patch)
	return req, name, err
}

type setupRequest struct {
	Setup  *cellv1.DeploySetup `json:"setup"`
	Reason string              `json:"reason"`
	// Values are those of new secrets in Setup, by name: write-only.
	Values map[string]string `json:"values"`
}

// setAppSetup changes a running app with the switches of a deploy's start
// (E-255, E-361): the setup becomes a merge patch on its manifest, which
// goes through the app's approval as any update does.
func (s *Server) setAppSetup(w http.ResponseWriter, r *http.Request, c *Caller) error {
	app, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	var req setupRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if req.Setup == nil {
		return errorf(http.StatusBadRequest, "setup: what to change")
	}
	if err := secretSettings(req.Setup); err != nil {
		return err
	}
	if l := req.Setup.Login; l != "" && l != app.Spec.Access.Auth.Mode && app.Spec.Owner == "" {
		// The CRD refuses a new login mode: a running app keeps its sign-in.
		return &Error{Status: http.StatusConflict, Code: "login-fixed",
			Msg:    fmt.Sprintf("%s keeps how people sign in", app.Name),
			Detail: "How people sign in is set when an app is installed and cannot change while it runs.",
			Next: []Step{{Text: "Leave sign-in as it is and change the rest."},
				{Text: "To put the cell's sign-in in front or take it away, or to open it only in the company network, choose its reach.", Operation: "setReach"},
				{Text: "To change the app's own sign-in, remove the app and install it again with the new sign-in.", Operation: "removeApp"}}}
	}
	secrets, err := newSecrets(c, app, &req)
	if err != nil {
		return err
	}
	next := app.Spec.DeepCopy()
	req.Setup.Apply(next)
	if next.Owner != "" {
		// A personal app stays one (E-189).
		(&cellv1.DeployStart{Owner: next.Owner, Name: next.Access.Subdomain}).Settle(next)
		next.KeepCopy(&app.Spec)
	}
	cur, err := json.Marshal(app.Spec)
	if err != nil {
		return err
	}
	want, err := json.Marshal(next)
	if err != nil {
		return err
	}
	patch, err := jsonpatch.CreateMergePatch(cur, want)
	if err != nil {
		return err
	}
	if string(patch) == "{}" {
		return errorf(http.StatusConflict, "Nothing to change | %s is set up like this already. | Change something first, then save.", app.Name)
	}
	// The values are there before the change, which may run at once. Nothing
	// reads them until the app declares their names.
	// ponytail: those of a change that is refused or declined stay, unread,
	// until the app goes or the name is entered again.
	if len(secrets) > 0 {
		if err := s.storeCredentials(r.Context(), app.Name, app.Spec.Owner, secrets); err != nil {
			return err
		}
	}
	// The patch holds whole lists (ports, settings, storage) as they are
	// now: on a changed app it would drop what another change added.
	return s.update(w, r, c, app, updateRequest{Patch: patch, Reason: cmp.Or(req.Reason, "change the setup of "+app.Name), pinned: true, held: slices.Collect(maps.Keys(secrets))})
}

// newSecrets are the values of the secrets req adds to the running app
// (E-800): what the person entered, else the value of the setting of the
// same name, which becomes the secret. Without either the app would stop
// and wait, so the request is refused.
func newSecrets(c *Caller, app *cellv1.App, req *setupRequest) (map[string][]byte, error) {
	if len(req.Values) > 0 {
		switch {
		case c.Role == RoleAgent:
			return nil, errorf(http.StatusForbidden, "An agent enters no secrets | Only a person types a password or a key. | Leave the value out: a setting that becomes a secret keeps its own. | raw: values")
		case app.Spec.Owner != "" && c.Username != app.Spec.Owner:
			return nil, errorf(http.StatusForbidden, "This is someone's own app | %s belongs to %s, and only they enter its keys. | Ask them.", app.Name, app.Spec.Owner)
		}
	}
	img := app.Spec.Source.Image
	out := map[string][]byte{}
	for _, e := range req.Setup.Secrets {
		if e.Remove || slices.ContainsFunc(app.Spec.Needs.Credentials, func(k cellv1.Credential) bool { return k.Name == e.Name }) {
			continue
		}
		if img == nil {
			return nil, errorf(http.StatusConflict, "%[2]s would not see %[1]s | It is installed from a package that says itself which values it reads. | Ask the Packer agent to add it.", e.Name, app.Name)
		}
		v := req.Values[e.Name]
		if v == "" {
			if at := slices.IndexFunc(img.Env, func(x corev1.EnvVar) bool {
				return x.Name == e.Name && x.ValueFrom == nil && !strings.Contains(x.Value, "{{") && !strings.Contains(x.Value, "$(")
			}); at >= 0 {
				v = img.Env[at].Value
			}
		}
		switch {
		case len(v) > maxCredential:
			return nil, errorf(http.StatusBadRequest, "The value for %s is too long | It takes %d characters at most. | Enter it as you got it.", e.Name, maxCredential)
		case v != "":
			out[e.Name] = []byte(v)
		case e.Optional == nil || !*e.Optional:
			return nil, errorf(http.StatusBadRequest, "%s has no value yet | %s would stop and wait for it. | Enter it with the name.", e.Name, app.Name)
		}
	}
	for name := range req.Values {
		if out[name] == nil {
			return nil, errorf(http.StatusBadRequest, "%s is no new secret | Its value can only come with a secret this change adds. | A key the app has already is replaced under Keys (setAppCredentials)", name)
		}
	}
	// Whoever adds the secret takes the setting away: both would show the
	// value to everyone who reads the setup.
	for name := range out {
		if slices.ContainsFunc(img.Env, func(x corev1.EnvVar) bool { return x.Name == name }) {
			req.Setup.Settings = slices.DeleteFunc(req.Setup.Settings, func(x cellv1.SetupSetting) bool { return x.Name == name })
			req.Setup.Settings = append(req.Setup.Settings, cellv1.SetupSetting{Name: name, Remove: true})
		}
	}
	return out, nil
}

// update records req as an update change of app, the way PATCH does.
func (s *Server) update(w http.ResponseWriter, r *http.Request, c *Caller, app *cellv1.App, req updateRequest) error {
	pin, err := s.prepareUpdate(r.Context(), app, &req)
	if err != nil {
		return err
	}
	return s.recordUpdate(r.Context(), w, c, app, req, pin)
}

// recordUpdate records req once prepared.
func (s *Server) recordUpdate(ctx context.Context, w http.ResponseWriter, c *Caller, app *cellv1.App, req updateRequest, pin []*cellv1.App) error {
	return s.record(ctx, c, w, cellv1.ChangeRequestSpec{App: app.Name, Action: "update", Reason: req.Reason, Risk: cmp.Or(req.risk, patchRisk(req.Patch)),
		Patch: &apiextensionsv1.JSON{Raw: req.Patch}, Checks: req.Checks}, pin...)
}

// prepareUpdate checks req's patch on app and makes it what the change
// writes: withheld values back, images pinned, the cost and a move in the
// reason. pin is the app when the change must run on it as read. A patch a
// person edits before their yes goes through it too (E-527).
func (s *Server) prepareUpdate(ctx context.Context, app *cellv1.App, req *updateRequest) ([]*cellv1.App, error) {
	// An agent read the spec with its secrets withheld (viewAppFor).
	cur, err := json.Marshal(app.Spec)
	if err != nil {
		return nil, err
	}
	sent := req.Patch
	if req.Patch, err = cell.RestoreWithheld(req.Patch, cur); err != nil {
		return nil, errorf(http.StatusBadRequest, "patch: %v", err)
	}
	// A value restored is the one read now: an admin who changes it
	// before this change applies must not get the old one back.
	var pin []*cellv1.App
	if req.pinned || !bytes.Equal(sent, req.Patch) {
		pin = append(pin, app)
	}
	if req.Patch, err = oneWord(app, req.Patch); err != nil {
		return nil, err
	}
	spec, err := checkPatch(app, req.Patch, req.held...)
	if err != nil {
		return nil, err
	}
	if err := growsOnly(app, spec); err != nil {
		return nil, err
	}
	if err := s.officeFree(ctx, &app.Spec, spec); err != nil {
		return nil, err
	}
	// Another image runs as the one its registry names now (E-417): the
	// change carries its digest, so a yes approves that image.
	if movesImage(&app.Spec, spec) {
		asked := spec.DeepCopy()
		if err := s.pinImages(ctx, app.Name, spec, true); err != nil {
			return nil, err
		}
		var whole bool
		if req.Patch, whole, err = withPins(req.Patch, asked, spec); err != nil {
			return nil, err
		}
		// A list it rewrites runs only on the app as it was read.
		if whole && len(pin) == 0 {
			pin = append(pin, app)
		}
	}
	if wants := func(s *cellv1.AppSpec) bool { return s.SecondCopy != nil && *s.SecondCopy }; wants(spec) && !wants(&app.Spec) {
		if req.Reason, err = s.secondCopy(ctx, app, spec, req.Reason); err != nil {
			return nil, err
		}
	}
	if cellv1.AddsModelTraces(&app.Spec, spec) {
		if err := s.canTraceModels(ctx, app, spec); err != nil {
			return nil, err
		}
	}
	if cellv1.ReadsMore(&app.Spec, spec) {
		if err := canRead(app, spec); err != nil {
			return nil, err
		}
	}
	if spec.Placement != app.Spec.Placement {
		if req.Reason, err = s.placementFits(ctx, app, spec, req.Reason); err != nil {
			return nil, err
		}
	}
	if err := checkPlatformAPI(spec); err != nil {
		return nil, err
	}
	// Reach rules hold on the app as it will be, its ports and reach too
	// (E-545).
	if err := s.rulesFit(ctx, app, spec); err != nil {
		return nil, err
	}
	if err := s.checkAppTools(ctx, app, spec); err != nil {
		return nil, err
	}
	if err := s.accessFits(ctx, app, spec.Access.Groups); err != nil {
		return nil, err
	}
	// Said before the change instead of stopping the app with it (E-1171).
	next := app.DeepCopy()
	next.Spec = *spec
	if at := next.Unfilled(); at != "" && app.Unfilled() == "" {
		name := cmp.Or(app.Spec.Title, app.Name)
		return nil, errorf(http.StatusBadRequest, "%s would stop with this change | One of its settings needs %s. %s does not have that. Nothing was changed. | Leave that setting out, or give %s what it needs in the same change. | raw: no value for %s", name, cellv1.Lacks(at), name, name, at)
	}
	// The cluster checks the changed app first (its ports, ...), so a
	// change it would refuse is refused before anyone approves it.
	// The operator writes the app's status meanwhile: a conflict checks
	// again on a fresh copy.
	err = retry.RetryOnConflict(retry.DefaultRetry, func() error {
		next.Spec = *spec
		err := s.Kube.Update(ctx, next, client.DryRunAll)
		if apierrors.IsConflict(err) {
			if err := s.Kube.Get(ctx, client.ObjectKeyFromObject(app), next); err != nil {
				return err
			}
			// Only the status may have moved: the patch was built on this spec.
			if next.UID != app.UID || next.Generation != app.Generation {
				return errorf(http.StatusConflict, "Someone changed this app at the same time | %s looks different by now. | Open it again, then save.", app.Name)
			}
		}
		return err
	})
	if apierrors.IsInvalid(err) || apierrors.IsBadRequest(err) {
		return nil, errorf(http.StatusBadRequest, "This change does not fit the app | One of the values is not possible. Nothing was changed. | Check what you entered. | raw: %v", err)
	} else if err != nil {
		return nil, err
	}
	if err := s.domainsFree(ctx, app.Name, &app.Spec, spec); err != nil {
		return nil, err
	}
	if subs := spec.Access.Subdomains(); !slices.Equal(subs, app.Spec.Access.Subdomains()) {
		if err := s.subdomainFree(ctx, app.Name, subs...); err != nil {
			return nil, err
		}
	}
	return pin, nil
}

// movesImage tells whether next runs other images than was: another
// version, digest, repository, tag or container image.
func movesImage(was, next *cellv1.AppSpec) bool {
	a, b := was.Source.Image, next.Source.Image
	if b == nil || b.Repository == "" {
		return false
	}
	if a == nil || was.Version != next.Version || was.Digests[was.Version] != next.Digests[next.Version] ||
		a.Repository != b.Repository || a.Tag != b.Tag || len(a.Containers) != len(b.Containers) {
		return true
	}
	for i, c := range b.Containers {
		if c.Repository != a.Containers[i].Repository || c.Tag != a.Containers[i].Tag {
			return true
		}
	}
	return false
}

// resolve reads an image at its registry; the cell's built images where
// its machines pull them.
func (s *Server) resolve(ctx context.Context, ref string) (*oci.Image, error) {
	if s.Resolve != nil {
		return s.Resolve(ctx, ref)
	}
	res := &oci.Resolver{}
	if s.Registry != nil {
		res.Mirrors = map[string]string{cell.AppRegistry: cmp.Or(s.Registry.URL, oci.RegistryURL)}
	}
	return res.Resolve(ctx, ref)
}

// pinImages fixes the images of spec at their registries and places the app
// by them, as a deploy does (E-194, E-360, E-417), before anyone decides:
// what failed says what and what to try, and nothing is recorded. runs tells
// an app that runs already from one that is to be installed.
func (s *Server) pinImages(ctx context.Context, name string, spec *cellv1.AppSpec, runs bool) error {
	err := cell.PinImages(ctx, s.Kube, s.resolve, name, spec)
	var p cell.PlaceError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &p):
		return errorf(http.StatusConflict, "This app does not fit your machines | %s Nothing changed. | Take another version, or add a machine it runs on.", p.Why)
	case !runs && errors.Is(err, oci.ErrPermanent):
		return errorf(http.StatusConflict, "The cell cannot fetch this app | The place its images come from does not have them, or they are not public. Nothing was installed. | Check their names and tags. | raw: %v", err)
	case !runs:
		return errorf(http.StatusBadGateway, "The place this app comes from did not answer | It is busy or out of reach. Nothing was installed. | Try again in a minute. | raw: %v", err)
	case errors.Is(err, oci.ErrPermanent):
		return errorf(http.StatusConflict, "The cell cannot fetch version %s | The place it comes from does not have it, or it is not public. Nothing changed: it runs as before. | Check the version's name. | raw: %v", spec.Version, err)
	}
	return errorf(http.StatusBadGateway, "The place version %s comes from did not answer | It is busy or out of reach. Nothing changed: it runs as before. | Try again in a minute. | raw: %v", spec.Version, err)
}

// withPins adds to patch what pinning made of asked in pinned: the
// version's digest, a container's tag@digest, the architectures. whole
// tells whether it rewrites more than the digests (a list goes whole).
func withPins(patch json.RawMessage, asked, pinned *cellv1.AppSpec) (json.RawMessage, bool, error) {
	from, err := json.Marshal(asked)
	if err != nil {
		return nil, false, err
	}
	to, err := json.Marshal(pinned)
	if err != nil {
		return nil, false, err
	}
	delta, err := jsonpatch.CreateMergePatch(from, to)
	if err != nil {
		return nil, false, err
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(delta, &keys); err != nil {
		return nil, false, err
	}
	delete(keys, "digests")
	out, err := jsonpatch.MergeMergePatches(patch, delta)
	return out, len(keys) > 0, err
}

// growsOnly refuses a smaller volume or database, which would lose data,
// and a larger one where the cell cannot grow it: on one machine's own
// disk (no Longhorn, the operator reports no data) (E-383).
func growsOnly(app *cellv1.App, spec *cellv1.AppSpec) error {
	if shrunk := cellv1.Grown(*spec, app.Spec); len(shrunk) > 0 {
		return errorf(http.StatusBadRequest, "This can only get larger | In a smaller one data would be lost. | Take %s or more.", strings.Join(shrunk, ", "))
	}
	if grown := cellv1.Grown(app.Spec, *spec); len(grown) > 0 && app.Status.Data == nil {
		return errorf(http.StatusConflict, "This disk cannot grow | %s keeps its data on one machine's own disk. | Ask whoever set up this cell: the storage its installer brings can do it.", app.Name)
	}
	return nil
}

// secondCopy checks that the app's data can have a second copy (E-244): a
// cell with Longhorn storage (the operator reports the app's data only
// there) and a second machine the app can run on. It adds the cost to the
// change's reason, so whoever approves or reads the change log sees it.
func (s *Server) secondCopy(ctx context.Context, app *cellv1.App, spec *cellv1.AppSpec, reason string) (string, error) {
	if app.Spec.Owner != "" {
		return "", errorf(http.StatusConflict, "Personal apps keep one copy of their data | %s belongs to one person. | Make it a company app first; then it can have a second copy.", app.Name)
	}
	if app.Status.Data == nil {
		return "", errorf(http.StatusConflict, "A second copy is not possible yet | %s keeps its data on one machine's own disk. | Ask whoever set up this cell: the storage its installer brings can do it.", app.Name)
	}
	if app.Status.Data.Volumes == 0 {
		return "", errorf(http.StatusConflict, "There is nothing to copy | %s keeps no files. | Install it a second time instead.", app.Name)
	}
	n, err := cell.Machines(ctx, s.Kube, spec)
	if err != nil {
		return "", err
	}
	if n < 2 {
		return "", errorf(http.StatusConflict, "A second copy needs a second machine | It protects %s when a machine fails, so it must lie on another one. Machines that fit now: %d. | Add a machine first (listNodes)", app.Name, n)
	}
	return fmt.Sprintf("%s (second copy: another %s of disk on a second machine, every write goes to both)", reason, inwords.Size(app.Status.Data.Size.Value())), nil
}

// placementFits checks that a ready machine may run the app with its new
// placement (E-350), two with a second copy, and says in the change's
// reason where it moves, so whoever approves sees it.
func (s *Server) placementFits(ctx context.Context, app *cellv1.App, spec *cellv1.AppSpec, reason string) (string, error) {
	n, err := cell.Machines(ctx, s.Kube, spec)
	if err != nil {
		return "", err
	}
	p := spec.Placement
	where := "a machine"
	switch {
	case p.Site != "" && p.Sensitive:
		where = "a trusted machine in site " + p.Site
	case p.Site != "":
		where = "a machine in site " + p.Site
	case p.Sensitive:
		where = "a trusted machine"
	}
	switch {
	case n == 0:
		return "", errorf(http.StatusConflict, "No machine fits this choice | %s needs %s. | Say under Machines where a machine stands or that you trust it (listNodes)", app.Name, where)
	case spec.SecondCopy != nil && *spec.SecondCopy && n < 2:
		return "", errorf(http.StatusConflict, "Two machines are needed for this | %s keeps a second copy of its data on another machine, and only one here fits: %s. | Add a machine, or give up the second copy first (listNodes)", app.Name, where)
	}
	on, err := s.running(ctx)
	if err != nil {
		return "", err
	}
	said, err := cell.ReadMachines(ctx, s.Kube)
	if err != nil {
		return "", err
	}
	var nodes corev1.NodeList
	if err := s.Kube.List(ctx, &nodes); err != nil {
		return "", err
	}
	for _, node := range nodes.Items {
		if slices.Contains(on[node.Name], app.Name) && !cell.Allows(spec, &node, said[node.Name]) {
			move := fmt.Sprintf(" (moves from %s to %s", node.Name, where)
			if d := app.Status.Data; d != nil && d.Volumes > 0 {
				move += "; its data, up to " + inwords.Size(d.Size.Value()) + ", is copied there"
			}
			return reason + move + ")", nil
		}
	}
	return reason, nil
}

// patchRisk rates an update by what it touches, so the requester cannot
// play it down: who may use the app and what it is called for is low, a new version medium, anything
// else (source, values, needs, subdomain, ...) high.
func patchRisk(patch json.RawMessage) string {
	var obj map[string]json.RawMessage
	if json.Unmarshal(patch, &obj) != nil {
		return "high"
	}
	// A version comes with its own digest (E-417); a digest of another
	// version changes what a later move to it runs.
	var version string
	var digests map[string]json.RawMessage
	if json.Unmarshal(obj["version"], &version) == nil && json.Unmarshal(obj["digests"], &digests) == nil && len(digests) == 1 && digests[version] != nil {
		delete(obj, "digests")
	}
	// What the app is called for is a label (E-562), one word in several
	// languages (E-1135).
	if _, ok := obj["usedFor"]; ok {
		delete(obj, "words")
	}
	if len(obj) != 1 {
		return "high"
	}
	if _, ok := obj["version"]; ok {
		return "medium"
	}
	if obj["usedFor"] != nil || obj["words"] != nil {
		return "low"
	}
	// A pause or a start changes no data and the other undoes it (E-569).
	if _, ok := obj["paused"]; ok {
		return "low"
	}
	var access map[string]json.RawMessage
	if json.Unmarshal(obj["access"], &access) == nil && len(access) == 1 && access["groups"] != nil {
		return "low"
	}
	return "high"
}

// checkPatch catches what is wrong with a patch before anyone approves it:
// not an object, or a field the manifest does not have. The API server
// validates the rest when the change runs.
func checkPatch(app *cellv1.App, patch json.RawMessage, held ...string) (*cellv1.AppSpec, error) {
	var obj map[string]any
	if err := json.Unmarshal(patch, &obj); err != nil || obj == nil {
		return nil, errorf(http.StatusBadRequest, "patch must be a JSON object")
	}
	cur, err := json.Marshal(app.Spec)
	if err != nil {
		return nil, err
	}
	next, err := jsonpatch.MergePatch(cur, patch)
	if err != nil {
		return nil, errorf(http.StatusBadRequest, "patch: %v", err)
	}
	dec := json.NewDecoder(bytes.NewReader(next))
	dec.DisallowUnknownFields()
	var spec cellv1.AppSpec
	if err := dec.Decode(&spec); err != nil {
		return nil, errorf(http.StatusBadRequest, "This change does not fit the app | One of the values is not possible. Nothing was changed. | Check what you entered. | raw: %v", err)
	}
	if len(spec.Access.Groups) > 0 && spec.Open() {
		return nil, errorf(http.StatusBadRequest, "%s is open to everyone | Without a sign-in nobody can tell who comes. | Put the cell's sign-in in front first.", app.Name)
	}
	// A new name whose value the cell does not hold would leave the running
	// app waiting (E-199); the setup takes both at once (E-800).
	for _, n := range spec.Needs.Credentials {
		if !n.Optional && !slices.Contains(held, n.Name) && !slices.ContainsFunc(app.Spec.Needs.Credentials, func(c cellv1.Credential) bool { return c.Name == n.Name }) {
			return nil, errorf(http.StatusBadRequest, "needs.credentials: %s is new: a new required one comes with its value in the app's setup (setAppSetup) or on a deploy (POST /v0/deploys); mark it optional to enter it on the app's page", n.Name)
		}
	}
	return &spec, nil
}
