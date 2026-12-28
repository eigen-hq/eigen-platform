package api

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"sort"
	"strings"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/format"
)

// What changes on a deploy later: its updates, credentials and manifest.

type deployUpdatesRequest struct {
	Follow string `json:"follow"`
	// Apply: apply or wait; empty, as the cell's update settings say (E-385).
	Apply string `json:"apply"`
}

// setDeployUpdates says what a started Git deploy follows (E-363): hold
// (nothing), each new commit of its branch, or each new release. It takes
// the deploy its chain ends with, as running it again does; a personal
// app's is its owner's alone. Releases count from the newest one now, so
// switching them on from a branch moves nothing by itself; from a release
// tag, each newer release counts.
func (s *Server) setDeployUpdates(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req deployUpdatesRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	d, err := s.deploy(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	st := d.Spec.Start
	switch {
	case d.Spec.Input.Kind != "git":
		return errorf(http.StatusBadRequest, "This app follows no repository | It was made from files, so nothing new comes by itself. | Run it again with the new files. | raw: %s", d.Name)
	case st == nil:
		return errorf(http.StatusConflict, "This install does not run yet | Nobody started it. | Start it first. | raw: deploy %s", d.Name)
	case st.Mode == "personal" && c.Username != st.Owner:
		return errorf(http.StatusForbidden, "This is someone's own app | %s belongs to %s, and only they decide on its updates. | Ask them.", st.Name, st.Owner)
	case d.Spec.Cancelled:
		return errorf(http.StatusConflict, "This install was stopped | So it does not go on. | Start it again from its page. | raw: deploy %s", d.Name)
	}
	var list cellv1.DeployList
	if err := s.Kube.List(r.Context(), &list); err != nil {
		return err
	}
	for _, x := range list.Items {
		if x.Spec.Start != nil && x.Spec.Start.Follows == d.Name {
			return errorf(http.StatusConflict, "There is a newer try of this | Changes belong there. | Change the newer one. | raw: deploy %s for deploy %s", x.Name, d.Name)
		}
	}
	var updates *cellv1.DeployUpdates
	switch req.Follow {
	case "hold":
	case cellv1.FollowCommits, cellv1.FollowReleases:
		refs, err := s.refs(r.Context(), d.Spec.Input.URL)
		if err != nil {
			return upstream(http.StatusBadGateway, err, "The repository does not say which versions it has")
		}
		updates = &cellv1.DeployUpdates{Follow: req.Follow}
		ref := d.Spec.Input.Ref
		switch {
		case req.Follow == cellv1.FollowReleases && release(ref) != "":
			// It runs a release: each newer one counts.
			updates.Since = ref
		case req.Follow == cellv1.FollowReleases:
			// A branch or commit: releases from now on, never back.
			updates.Since, _ = newestRelease(refs)
		case !isBranch(refs, ref):
			return errorf(http.StatusBadRequest, "%s never changes | It is one fixed version, so there is nothing to follow. | Follow the releases, or start it again from a branch.", cmp.Or(ref, "the default branch"))
		}
	default:
		return errorf(http.StatusBadRequest, "follow: hold, commits or releases")
	}
	switch {
	case req.Apply != "" && req.Apply != cell.SourceApply && req.Apply != cell.SourceWait:
		return errorf(http.StatusBadRequest, "apply: apply or wait")
	case updates != nil:
		updates.Apply = req.Apply
	}
	err = retry.RetryOnConflict(retry.DefaultRetry, func() error {
		if d, err = s.deploy(r.Context(), d.Name); err != nil {
			return err
		}
		d.Spec.Updates = updates
		return s.Kube.Update(r.Context(), d)
	})
	if err != nil {
		return err
	}
	affects(r.Context(), "app/"+st.Name)
	actionDetail(r.Context(), req.Follow)
	writeJSON(w, http.StatusOK, viewDeployFor(c, d))
	return nil
}

type deployCredentialsRequest struct {
	Values map[string]string `json:"values"`
}

// setDeployCredentials takes what only the person knows for the app a
// deploy installs (E-199): written to the cell's store, never read back
// nor shown to an agent. A personal app's are its owner's alone. Any
// started deploy takes them, so a wrong value can be corrected.
func (s *Server) setDeployCredentials(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req deployCredentialsRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	d, err := s.deploy(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	st := d.Spec.Start
	switch {
	case st == nil || d.Spec.Cancelled || d.Status.Stage == cellv1.DeployCancelled:
		return errorf(http.StatusConflict, "This install does not run | It was stopped, or nobody started it. | Start it from its page. | raw: deploy %s", d.Name)
	case st.Mode == "personal" && c.Username != st.Owner:
		return errorf(http.StatusForbidden, "This is someone's own app | %s belongs to %s, and only they enter its keys. | Ask them.", st.Name, st.Owner)
	case len(req.Values) == 0:
		return errorf(http.StatusBadRequest, "Nothing is entered yet | All fields are empty. | Fill in one, then save.")
	}
	// Writes go to the deploy's own app: an app of the name must be the one
	// it installed or runs again, and one that runs again, ended or failed
	// needs its app. So the page of a removed app does not bring its store
	// back for a later app of the name, and a failed install that made the
	// app still takes a corrected value.
	var app cellv1.App
	switch err := s.Kube.Get(r.Context(), client.ObjectKey{Name: st.Name}, &app); {
	case err == nil:
		made, err := s.madeApp(r.Context(), d, string(app.UID))
		if err != nil {
			return err
		}
		if !made {
			return errorf(http.StatusConflict, "%s is another app by now | The one made here is gone, and a new one took its name. | Install this as a new app. | raw: %s", st.Name, d.Name)
		}
	case !apierrors.IsNotFound(err):
		return err
	case st.AppUID != "" || d.Status.Stage == cellv1.DeployReady || d.Status.Stage == cellv1.DeployFailed:
		return errorf(http.StatusConflict, "%s was removed | So there is nothing to change. | Install it again; its last backup can come back with it.", st.Name)
	}
	// A credential belongs to the app's newest deploy that did not fail and
	// asks for it: an older page still changes one the newer leaves out. One
	// the running app reads is the app's, so any of its pages rotates it,
	// also while an update waits for approval.
	reads := func(name string) bool {
		return slices.ContainsFunc(app.Spec.Needs.Credentials, func(c cellv1.Credential) bool { return c.Name == name })
	}
	var list cellv1.DeployList
	if err := s.Kube.List(r.Context(), &list); err != nil {
		return err
	}
	for _, e := range list.Items {
		gone := e.Spec.Cancelled || e.Status.Stage == cellv1.DeployCancelled || e.Status.Stage == cellv1.DeployFailed
		asks := slices.ContainsFunc(e.Status.Credentials, func(c cellv1.DeployCredential) bool { _, ok := req.Values[c.Name]; return ok && !reads(c.Name) })
		if o := e.Spec.Start; o != nil && !gone && asks && o.Name == st.Name && o.Owner == st.Owner && e.CreationTimestamp.After(d.CreationTimestamp.Time) {
			return errorf(http.StatusConflict, "There is a newer install of %[2]s | It is the one that waits for keys. | Enter them there. | raw: deploy %[1]s", e.Name, st.Name)
		}
	}
	// A company app's update (a run again or a repair) waits for an admin
	// (E-194): a value the running app reads changes with the update, not
	// before it; app is empty while none runs.
	// A new name entered for an update that ends without its change leaves
	// the store when it ends (the operator's dropCredentials).
	// ponytail: the store is one per app, so the person changes a value the
	// app reads once the update is applied. Stage values per deploy if that
	// hurts.
	// A failed deploy, its cleanup done, changes only what its app reads.
	// Once the approved change is written to the app, the app runs it, also
	// while the deploy repairs a failed check; one rolled back left the app
	// on what it ran before.
	stage := d.Status.Stage
	pending := st.Mode != "personal" && stage != cellv1.DeployCheck && stage != cellv1.DeployReady && stage != cellv1.DeployFailed
	if pending && d.Status.Change != "" {
		var cr cellv1.ChangeRequest
		if err := s.Kube.Get(r.Context(), client.ObjectKey{Name: d.Status.Change}, &cr); err != nil && !apierrors.IsNotFound(err) {
			return err
		}
		pending = cr.Status.AppliedAt == nil || cr.Status.Phase == cellv1.RunRolledBack
	}
	data := map[string][]byte{}
	var names []string
	for name, v := range req.Values {
		if !slices.ContainsFunc(d.Status.Credentials, func(c cellv1.DeployCredential) bool { return c.Name == name }) {
			return errorf(http.StatusBadRequest, "The app does not use this key any more | It changed since you opened the page. | Load the page again. | raw: %s, %q", st.Name, name)
		}
		if pending && reads(name) {
			return errorf(http.StatusConflict, "An update is on its way in | %s already gets %s with it. | Change it once the update is done (listChanges)", st.Name, name)
		}
		if stage == cellv1.DeployFailed && !reads(name) {
			return errorf(http.StatusConflict, "This install did not work, so nothing takes this key | %[2]s does not ask for %[3]s. | Install it again. | raw: deploy %[1]s", d.Name, st.Name, name)
		}
		if v == "" || len(v) > maxCredential {
			return errorf(http.StatusBadRequest, "The value for %s is empty or too long | It takes %d characters at most. | Enter it as you got it.", name, maxCredential)
		}
		data[name] = []byte(v)
		names = append(names, name)
	}
	if err := s.storeCredentials(r.Context(), st.Name, st.Owner, data); err != nil {
		return err
	}
	sort.Strings(names)
	actionDetail(r.Context(), strings.Join(names, ", "))
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// storeCredentials writes values into the credential store of app and
// owner (E-199); a nil value takes its name out.
func (s *Server) storeCredentials(ctx context.Context, app, owner string, data map[string][]byte) error {
	return s.upsertSecret(ctx, cell.CredentialsNamespace, cell.CredentialStore(app, owner), data)
}

// maxCredential is the most one credential holds: a key or a token, not
// a file.
const maxCredential = 8 << 10

type deployManifestRequest struct {
	// Manifest is the App spec as JSON; ManifestYAML an App file.
	Manifest     json.RawMessage `json:"manifest"`
	ManifestYAML string          `json:"manifestYaml"`
	Reason       string          `json:"reason"`
}

// setDeployManifest takes the packer's manifest for a deploy (E-187): the
// cluster checks it as the app it becomes, owner included, and the operator
// records the change. Each one is a revision; a deploy takes five.
func (s *Server) setDeployManifest(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req deployManifestRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	raw := []byte(req.Manifest)
	if req.ManifestYAML != "" {
		if len(raw) > 0 {
			return errorf(http.StatusBadRequest, "give manifest or manifestYaml, not both")
		}
		js, err := oneYAMLDocument(req.ManifestYAML)
		if err != nil {
			return errorf(http.StatusBadRequest, "The file of this app cannot be read | It has a typing mistake, or a line is indented wrongly. Nothing was installed. | Correct the place the details name. | raw: %v", err)
		}
		if js, err = format.AppJSON(js); err != nil {
			return errorf(http.StatusBadRequest, "The file of this app cannot be read | It has a typing mistake, or a line is indented wrongly. Nothing was installed. | Correct the place the details name. | raw: %v", err)
		}
		if raw, err = cell.AppSpecJSON(js); err != nil {
			return errorf(http.StatusBadRequest, "The file of this app cannot be read | It has a typing mistake, or a line is indented wrongly. Nothing was installed. | Correct the place the details name. | raw: %v", err)
		}
	}
	var d *cellv1.Deploy
	err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var err error
		if d, err = s.deploy(r.Context(), r.PathValue("name")); err != nil {
			return err
		}
		switch {
		case d.Spec.Start == nil:
			return errorf(http.StatusConflict, "This install does not run yet | Nobody started it. | Start it from its page. | raw: deploy %s", d.Name)
		case d.Spec.Cancelled:
			return errorf(http.StatusConflict, "This install was stopped | So it does not go on. | Start it again from its page. | raw: deploy %s", d.Name)
		case d.Status.Stage == cellv1.DeployReady || d.Status.Stage == cellv1.DeployFailed || d.Status.Stage == cellv1.DeployCancelled:
			return errorf(http.StatusConflict, "This install is over already | %[2]s. | Start it again from its page. | raw: deploy %[1]s", d.Name, d.Status.Stage)
		case d.Spec.Revision >= cellv1.MaxDeployRevisions:
			return errorf(http.StatusConflict, "deploy %s took %d manifests: no more, answer with what they showed", d.Name, cellv1.MaxDeployRevisions)
		// A deploy waiting for credentials has no change yet: a manifest
		// given then replaces the one waiting (a misspelled name).
		case d.Spec.Revision > d.Status.Revision && d.Status.Stage != cellv1.DeployWaitingForYou:
			return errorf(http.StatusConflict, "deploy %s has not recorded manifest %d yet: wait for its change", d.Name, d.Spec.Revision)
		}
		// An agent read the manifest with its secrets withheld
		// (viewDeployFor): what it sends back withheld comes from it.
		// A run again or an update has none yet: its packer read the app.
		// Concern (open): the agent never sees a restored value, but it may
		// change the command or image next to it, so the app could send it
		// out. A company app's change goes through its approval; a personal
		// app's runs at once. Asking a person when a container with a
		// restored value changes its command or image would close it.
		var installed []byte
		if d.Status.Manifest != nil {
			installed = d.Status.Manifest.Raw
		} else if st := d.Spec.Start; st.AppUID != "" {
			var app cellv1.App
			if err := s.Kube.Get(r.Context(), client.ObjectKey{Name: st.Name}, &app); client.IgnoreNotFound(err) != nil {
				return err
			} else if err == nil && string(app.UID) == st.AppUID {
				if installed, err = json.Marshal(app.Spec); err != nil {
					return err
				}
			}
		}
		full, err := cell.RestoreWithheld(raw, installed)
		if err != nil {
			return errorf(http.StatusBadRequest, "manifest: %v", err)
		}
		var spec cellv1.AppSpec
		dec := json.NewDecoder(bytes.NewReader(full))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&spec); err != nil {
			return errorf(http.StatusBadRequest, "The file of this app cannot be read | It has a typing mistake, or a line is indented wrongly. Nothing was installed. | Correct the place the details name. | raw: %v", err)
		}
		d.Spec.Start.Settle(&spec)
		// A domain the app holds already stays its own (E-330).
		var was *cellv1.AppSpec
		var app cellv1.App
		if err := s.Kube.Get(r.Context(), client.ObjectKey{Name: d.Spec.Start.Name}, &app); err == nil {
			was = &app.Spec
		} else if !apierrors.IsNotFound(err) {
			return err
		}
		if err := s.domainsFree(r.Context(), d.Spec.Start.Name, was, &spec); err != nil {
			return err
		}
		if err := s.officeFree(r.Context(), was, &spec); err != nil {
			return err
		}
		if err := checkPlatformAPI(&spec); err != nil {
			return err
		}
		if err := s.Kube.Create(r.Context(), &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: d.Spec.Start.Name}, Spec: spec}, client.DryRunAll); err != nil {
			switch {
			case apierrors.IsInvalid(err), apierrors.IsBadRequest(err):
				return errorf(http.StatusBadRequest, "The app cannot be installed as it is described | One of its settings does not fit. Nothing was installed. | Correct what the details name, or let an agent do it. | raw: %v", err)
			case !apierrors.IsAlreadyExists(err):
				return err
			}
		}
		js, err := json.Marshal(spec)
		if err != nil {
			return err
		}
		by := cellv1.Requester{Kind: "Human", Name: c.Username, ID: c.ID}
		if c.Role == RoleAgent {
			by = cellv1.Requester{Kind: "Agent", Name: agentOf(r.Context()).Name}
		}
		d.Spec.Manifest, d.Spec.Revision, d.Spec.ManifestBy = &apiextensionsv1.JSON{Raw: js}, d.Spec.Revision+1, &by
		return s.Kube.Update(r.Context(), d)
	})
	if err != nil {
		return err
	}
	affects(r.Context(), "app/"+d.Spec.Start.Name)
	actionDetail(r.Context(), "manifest")
	writeJSON(w, http.StatusAccepted, viewDeployFor(c, d))
	return nil
}

// deployOfTask refuses an agent a deploy its task is not about: the
// operator names the packer's task in the deploy's status. In a person's
// conversation it reaches every deploy they reach (E-880), and on its round
// all of the company's (E-891).
func (s *Server) deployOfTask(ctx context.Context, name string) error {
	task := taskOf(ctx)
	if task.everyApp() {
		return nil
	}
	d, err := s.deploy(ctx, name)
	if err != nil {
		return err
	}
	if d.Status.Task == "" || d.Status.Task != task.Name {
		return errorf(http.StatusForbidden, "task %s is not about deploy %s", task.Name, name)
	}
	return nil
}
