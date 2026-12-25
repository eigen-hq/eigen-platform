package api

import (
	"archive/tar"
	"bufio"
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/format"
	"github.com/eigen-hq/eigen-platform/internal/oci"
)

// Deploys (E-186): one entry for every way an app arrives. The API writes a
// deploy's spec, the operator its status and every change it leads to.

type deployView struct {
	Name      string                 `json:"name"`
	Input     deployInputView        `json:"input"`
	Requester requesterView          `json:"requester"`
	Start     *cellv1.DeployStart    `json:"start,omitempty"`
	Cancelled bool                   `json:"cancelled"`
	Updates   *cellv1.DeployUpdates  `json:"updates,omitempty"`
	Revision  int32                  `json:"revision"`
	Stage     string                 `json:"stage"`
	Summary   string                 `json:"summary" said:"mixed"`
	Question  string                 `json:"question,omitempty" said:"mixed"`
	Asks      []cellv1.Wish          `json:"asks,omitempty"`
	Proposed  string                 `json:"proposedName,omitempty"`
	Detected  *cellv1.DeployDetected `json:"detected,omitempty"`
	Commit    string                 `json:"commit,omitempty"`
	Source    string                 `json:"source,omitempty"`
	Job       string                 `json:"job,omitempty"`
	Image     string                 `json:"image,omitempty"`
	// AwaitsImage is the image it waits for or failed for (E-637).
	AwaitsImage string          `json:"awaitsImage,omitempty"`
	Manifest    json.RawMessage `json:"manifest"`
	// Found is the manifest in the setup's words, where a person starts
	// from (E-255).
	Found *cellv1.DeploySetup `json:"found,omitempty"`
	// Services are the services of its Compose file and what the app runs
	// of them (E-414), once it has a manifest.
	Services  []deployService      `json:"services,omitempty"`
	Task      string               `json:"task,omitempty"`
	Change    string               `json:"change,omitempty"`
	App       string               `json:"app,omitempty"`
	AppUID    string               `json:"appUID,omitempty"`
	URL       string               `json:"url,omitempty"`
	History   []cellv1.DeployEvent `json:"history"`
	CreatedAt time.Time            `json:"createdAt"`
	// Credentials are names, descriptions and whether each is set: never
	// a value.
	Credentials []cellv1.DeployCredential `json:"credentials"`
	// Malware is the check of its packages (E-463), absent before it ran.
	Malware *malwareView `json:"malware,omitempty"`
	// Purpose is what the packer read the app is for (E-464), absent
	// before it has.
	Purpose *readJobs `json:"purpose,omitempty"`
	// Adapts says its source is a changed copy of a project, and Fit how
	// the two went together (E-497).
	Adapts *cellv1.DeployAdapts `json:"adapts,omitempty"`
	Fit    *cellv1.DeployFit    `json:"fit,omitempty"`
	// WaitsFor: no-room, a step of it waits for memory. Room says how much
	// is missing and what makes room, on the deploy alone (E-912).
	WaitsFor string     `json:"waitsFor,omitempty"`
	Room     *roomCheck `json:"room,omitempty"`
	// GoesOn is for the agent of the conversation it was asked for in alone
	// (E-943).
	GoesOn string `json:"goesOn,omitempty"`
}

type deployInputView struct {
	Kind    string `json:"kind"`
	URL     string `json:"url,omitempty"`
	Ref     string `json:"ref,omitempty"`
	Path    string `json:"path,omitempty"`
	Text    string `json:"text,omitempty"`
	Catalog string `json:"catalog,omitempty"`
	App     string `json:"app,omitempty"`
	File    string `json:"file,omitempty"`
}

func viewDeploy(d *cellv1.Deploy) deployView {
	in := d.Spec.Input
	v := deployView{
		Name: d.Name, Requester: requesterView{Kind: d.Spec.Requester.Kind, Name: d.Spec.Requester.Name},
		Input:     deployInputView{Kind: in.Kind, URL: in.URL, Ref: in.Ref, Path: in.Path, Text: in.Text, Catalog: in.Catalog, App: in.App, File: in.File},
		Cancelled: d.Spec.Cancelled, Updates: d.Spec.Updates, Revision: d.Spec.Revision,
		Stage: d.Status.Stage, Summary: d.Status.Summary, Question: d.Status.Question, Asks: d.Status.Asks, Proposed: d.Status.Name,
		Detected: d.Status.Detected, Image: d.Status.Image, AwaitsImage: d.Status.AwaitsImage, Manifest: json.RawMessage("null"),
		Task: d.Status.Task, Job: d.Status.Job, Change: d.Status.Change, App: d.Status.App, AppUID: d.Status.AppUID, URL: d.Status.URL,
		History: d.Status.History, CreatedAt: d.CreationTimestamp.Time, Credentials: d.Status.Credentials,
		Malware: deployMalware(d),
	}
	if d.Status.NeedsMemory > 0 {
		v.WaitsFor = cellv1.CodeNoRoom
	}
	if d.Spec.Capabilities != nil {
		v.Purpose = new(deployJobs(d))
	}
	if a := d.Spec.Adapts; a != nil {
		v.Adapts = a.DeepCopy()
		v.Adapts.KeeperID = ""
	}
	if f := d.Status.Fit; f != nil {
		v.Fit = f.DeepCopy()
		v.Fit.Evidence = cell.WithholdText(f.Evidence)
	}
	if st := d.Spec.Start; st != nil {
		// The starter's account id stays in the cell's record: the API's
		// answers reach the model (E-234).
		start := *st
		start.ByID = ""
		v.Start = &start
	}
	if v.Credentials == nil {
		v.Credentials = []cellv1.DeployCredential{}
	}
	if v.Stage == "" {
		v.Stage = cellv1.DeployQueued
	}
	if v.History == nil {
		v.History = []cellv1.DeployEvent{}
	}
	if d.Status.Source != nil {
		v.Commit, v.Source = d.Status.Source.Commit, d.Status.Source.Artifact
	}
	if d.Status.Manifest != nil {
		v.Manifest = d.Status.Manifest.Raw
	}
	v.Found = foundSetup(v.Manifest)
	v.Services = appServices(d, v.Manifest)
	// A build has no manifest before its start: what its scan says for
	// sure is what the rules will give it (E-355).
	if det := d.Status.Detected; v.Found == nil && det != nil && (det.Kind == "dockerfile" || det.Kind == "language") {
		v.Found = det.Scan.Setup()
	}
	return v
}

// foundSetup is the setup a manifest makes, or nil without one.
func foundSetup(raw json.RawMessage) *cellv1.DeploySetup {
	var spec cellv1.AppSpec
	if len(raw) == 0 || string(raw) == "null" || json.Unmarshal(raw, &spec) != nil {
		return nil
	}
	return cellv1.SetupOf(&spec)
}

type deployRequest struct {
	Kind    string `json:"kind"`
	URL     string `json:"url"`
	Ref     string `json:"ref"`
	Path    string `json:"path"`
	Text    string `json:"text"`
	Catalog string `json:"catalog"`
	App     string `json:"app"`
	// Project is the repository a Git one is a changed copy of (E-497).
	Project string `json:"project"`
}

// createDeploy records what a person dropped in the box. Nothing runs yet:
// the operator reads it (resolves an image, fetches a repository, reads a
// file) and says what it found; building or installing waits for a start.
func (s *Server) createDeploy(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req deployRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	in := cellv1.DeployInput{Kind: req.Kind}
	var adapts *cellv1.DeployAdapts
	switch req.Kind {
	case "git":
		var err error
		if in, err = gitInput(req.URL, req.Ref, req.Path); err != nil {
			return err
		}
		// A changed copy of a project keeps its changes over the project's
		// updates (E-497): the person names the project, or the copy's host.
		if p := strings.TrimSpace(req.Project); p != "" {
			project, err := projectInput(p, in.URL)
			if err != nil {
				return err
			}
			adapts = &cellv1.DeployAdapts{Project: project.URL}
		} else if usesAccess(c) {
			adapts = s.adaptsFound(r.Context(), in.URL)
		}
	case "image":
		ref := strings.TrimSpace(req.URL)
		if ref == "" || strings.ContainsAny(ref, " \t\n") || strings.Contains(ref, "://") {
			return errorf(http.StatusBadRequest, "This is no app image | It looks like ghcr.io/owner/app:1.2. | Copy it from the project's page.")
		}
		in.URL = ref
	case "compose", "manifest":
		if err := deployText(req.Kind, req.Text); err != nil {
			return err
		}
		in.Text = req.Text
	case "catalog":
		entry, err := s.catalogEntry(req.Catalog)
		if err != nil {
			return err
		}
		// The operator has no catalog: the deploy carries the entry. Its words
		// in other languages stay here (E-1135).
		entry.Spec.Words = nil
		raw, err := yaml.Marshal(map[string]any{"apiVersion": cellv1.GroupVersion.String(), "kind": "App",
			"metadata": map[string]string{"name": entry.Name}, "spec": entry.Spec})
		if err != nil {
			return err
		}
		in.Catalog, in.Text = entry.Name, string(raw)
	case "app":
		a, err := s.app(r.Context(), req.App)
		if err != nil {
			return err
		}
		if a.Spec.Owner == "" {
			return errorf(http.StatusBadRequest, "%s is for the company already | There is nothing to change. | Nothing to do here.", a.Name)
		}
		// Sharing is the owner's act, or an admin's (E-500): the deploy
		// reads the app's whole manifest.
		if a.Spec.Owner != c.Username && c.Role != RoleAdmin {
			return errorf(http.StatusForbidden, "This is someone's own app | %s belongs to %s. | They or an admin can share it.", a.Name, a.Spec.Owner)
		}
		in.App, in.AppUID = a.Name, string(a.UID)
	case "upload":
		return errorf(http.StatusBadRequest, "upload: send the archive to POST /v0/deploys/upload")
	default:
		return errorf(http.StatusBadRequest, "kind: git, image, compose, manifest, catalog or app")
	}
	return s.newDeploy(w, r, c, metav1.ObjectMeta{GenerateName: "deploy-"}, cellv1.DeploySpec{Input: in, Adapts: adapts})
}

// deployText checks the file a compose or manifest deploy reads.
func deployText(kind, text string) error {
	if strings.TrimSpace(text) == "" {
		return errorf(http.StatusBadRequest, "The file is empty | Nothing can be made from it. | Paste its whole content. | raw: text of kind %s", kind)
	}
	if _, err := oneYAMLDocument(text); err != nil && kind == "manifest" {
		return errorf(http.StatusBadRequest, "This file cannot be read | Something in it is not written the way such a file has to be. | Copy it again, whole. | raw: %v", err)
	}
	return nil
}

var (
	gitRef     = regexp.MustCompile(`^[A-Za-z0-9._/-]+$`)
	folderName = regexp.MustCompile(`^[A-Za-z0-9._/-]*$`)
)

// folder checks the folder of an app inside a repository or an upload.
func folder(p string) (string, error) {
	p = strings.Trim(strings.TrimSpace(p), "/")
	if !folderName.MatchString(p) || slices.Contains(strings.Split(p, "/"), "..") {
		return "", errorf(http.StatusBadRequest, "This is no folder of the repository | It looks like apps/web, without a slash in front. | Check it for a typo.")
	}
	return p, nil
}

// usesAccess says whether c's deploys read with the cell's access to
// private repositories (E-499): an admin gave it, for the company's deploys.
// A person who asks for a source of their own reads as anyone outside would.
func usesAccess(c *Caller) bool { return c.Role == RoleAdmin && !forViewer(c) }

// newDeploy records a deploy for c. One with a start runs another deploy
// again (E-195) or an app from another source (E-498): the operator reads
// the input and goes on by itself.
func (s *Server) newDeploy(w http.ResponseWriter, r *http.Request, c *Caller, meta metav1.ObjectMeta, spec cellv1.DeploySpec) error {
	spec.Requester = cellv1.Requester{Kind: "Human", Name: c.Username, ID: c.ID}
	spec.Input.SignIn = spec.Input.Kind == "git" && usesAccess(c)
	d, in, start := &cellv1.Deploy{ObjectMeta: meta, Spec: spec}, spec.Input, spec.Start
	if err := s.keepTalk(r.Context(), d); err != nil {
		return err
	}
	if err := s.Kube.Create(r.Context(), d); err != nil {
		switch {
		case apierrors.IsInvalid(err):
			return notTaken(err)
		case apierrors.IsAlreadyExists(err) && start != nil && start.Follows != "":
			return errorf(http.StatusConflict, "This was started again already | There is a newer try. | Go on with the newer one. | raw: deploy %s for deploy %s", d.Name, start.Follows)
		case apierrors.IsAlreadyExists(err):
			return errorf(http.StatusConflict, "There is already an install of this name | %s is on its way or done. | Open it, or pick another name.", d.Name)
		}
		return err
	}
	affects(r.Context(), "deploy/"+d.Name)
	if start != nil {
		affects(r.Context(), "app/"+start.Name)
	}
	actionDetail(r.Context(), in.Kind)
	v, err := s.viewHere(r.Context(), c, d)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, v)
	return nil
}

// maxUpload is the largest archive of an app's files the API takes.
const maxUpload = 100 << 20

// uploadDeploy takes an app's files as a .tar.gz or .zip body
// (?file=<name>&path=<folder>) into the cell's registry and records a
// deploy of them; the operator unpacks and reads them as a repository.
func (s *Server) uploadDeploy(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if s.Registry == nil {
		return errorf(http.StatusServiceUnavailable, "This cell cannot build apps yet | The part that does it is missing. | Whoever set up this cell runs its installer once more: it adds what is missing.")
	}
	q := r.URL.Query()
	in := cellv1.DeployInput{Kind: "upload"}
	var err error
	if in.Path, err = folder(q.Get("path")); err != nil {
		return err
	}
	// ?again=<deploy> runs an upload deploy again with new files (E-195),
	// in the same folder unless the call names one.
	var start *cellv1.DeployStart
	name := "deploy-" + randomToken(5)
	if again := q.Get("again"); again != "" {
		old, err := s.deploy(r.Context(), again)
		if err != nil {
			return err
		}
		if old.Spec.Input.Kind != "upload" {
			return errorf(http.StatusBadRequest, "again: deploy %s is no upload: run it again with POST /v0/deploys/%s/again", old.Name, old.Name)
		}
		if start, err = s.followUp(r.Context(), old, c.Username, c.ID); err != nil {
			return err
		}
		if start != nil {
			if err := s.mayStartPersonal(r.Context(), c, start.Mode); err != nil {
				return err
			}
		}
		if !q.Has("path") {
			in.Path = old.Spec.Input.Path
		}
		name = followName(old)
	}
	if f := strings.TrimSpace(q.Get("file")); f != "" {
		if in.File = path.Base(f); len(in.File) > 200 {
			return errorf(http.StatusBadRequest, "This file's name is too long | 200 characters are the most. | Rename it and try again.")
		}
	}
	body := bufio.NewReader(http.MaxBytesReader(w, r.Body, maxUpload))
	magic, _ := body.Peek(4)
	media := ""
	switch {
	case bytes.HasPrefix(magic, []byte{0x1f, 0x8b}):
		media = oci.MediaTarGz
	case bytes.HasPrefix(magic, []byte("PK\x03\x04")):
		media = oci.MediaZip
	default:
		return errorf(http.StatusBadRequest, "This is no archive | An app comes as one .zip or .tar.gz file. | Pack its folder and send that.")
	}
	// The name first: the upload is stored under it, and only this
	// deploy's fetch takes it (E-188).
	// ponytail: an upload whose deploy is never created stays in the
	// registry; collect sources without a deploy once that weighs.
	if in.Source, err = s.Registry.PushSource(r.Context(), "sources/"+name, name+"-upload-"+randomToken(5), oci.UploadType, media, body, maxUpload); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) || errors.Is(err, oci.ErrPermanent) {
			return errorf(http.StatusRequestEntityTooLarge, "This is too large | %d MB is the most. | Send less at once.", maxUpload>>20)
		}
		return upstream(http.StatusBadGateway, err, "The cell could not take in your files")
	}
	return s.newDeploy(w, r, c, metav1.ObjectMeta{Name: name}, cellv1.DeploySpec{Input: in, Start: start})
}

type againRequest struct {
	// Text is a new version of the file a compose or manifest deploy read.
	Text string `json:"text"`
	// Ref is another branch, tag or commit for a Git deploy (E-363).
	Ref string `json:"ref"`
	// Note is what the person tells the packer for this run.
	Note string `json:"note"`
}

// againDeploy runs a deploy again (E-195): the same repository, image or
// app read anew, or a new version of a file. It updates the app the deploy
// made, settings changed since kept, or installs it again when it is gone.
func (s *Server) againDeploy(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req againRequest
	if r.ContentLength != 0 {
		if err := readJSON(r, &req); err != nil {
			return err
		}
	}
	old, err := s.deploy(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	in := old.Spec.Input
	switch in.Kind {
	case "upload":
		return errorf(http.StatusBadRequest, "upload: send the new files to POST /v0/deploys/upload?again=%s", old.Name)
	case "catalog":
		return errorf(http.StatusBadRequest, "This app gets its updates from the catalog | It needs no repository. | Nothing to do here.")
	case "compose", "manifest":
		if req.Text != "" {
			if err := deployText(in.Kind, req.Text); err != nil {
				return err
			}
			in.Text = req.Text
		}
	default:
		if req.Text != "" {
			return errorf(http.StatusBadRequest, "text: only a compose or manifest deploy takes a new file")
		}
	}
	if ref := strings.TrimSpace(req.Ref); ref != "" {
		if in.Kind != "git" || !gitRef.MatchString(ref) || strings.HasPrefix(ref, "-") {
			return errorf(http.StatusBadRequest, "This version does not exist there | It is the name of a branch, a release or a change in the repository. | Check it for a typo.")
		}
		in.Ref = ref
	}
	start, err := s.followUp(r.Context(), old, c.Username, c.ID)
	if err != nil {
		return err
	}
	note := strings.TrimSpace(req.Note)
	switch {
	case len(note) > 2000:
		return errorf(http.StatusBadRequest, "This note is too long | About 2000 characters are the most. | Make it shorter.")
	case note != "" && start == nil:
		return errorf(http.StatusBadRequest, "note: deploy %s was never started, so no packer reads it", old.Name)
	}
	if start != nil {
		if err := s.mayStartPersonal(r.Context(), c, start.Mode); err != nil {
			return err
		}
		start.Note = note
	}
	adapts := old.Spec.Adapts
	if adapts != nil {
		// A changed copy takes the project's newest version with it.
		var list cellv1.DeployList
		if err := s.Kube.List(r.Context(), &list); err != nil {
			return err
		}
		byName := deploysByName(list.Items)
		if err := s.lookAdapted(r.Context(), old, byName); err != nil {
			return unreadable("repository", err)
		}
		take := old.Spec.Adapts.Take
		if n := old.Spec.Adapts.Newest; old.Spec.Adapts.Branch != "" || newer(n, take) && newer(n, runsOn(ranBefore(old, byName))) {
			take = n
		}
		adapts = adaptsAgain(old, take)
	}
	return s.newDeploy(w, r, c, metav1.ObjectMeta{Name: followName(old)}, cellv1.DeploySpec{Input: in, Start: start, Updates: old.Spec.Updates, Adapts: adapts})
}

// followName is the name of the deploy that runs old again: one name for
// every way to run it again, so two at once make one follow-up (E-195).
func followName(old *cellv1.Deploy) string {
	sum := sha256.Sum256([]byte(old.Name + "/" + string(old.UID)))
	return "deploy-" + hex.EncodeToString(sum[:5])
}

// followUp is the start of a deploy by person by that runs old again. It
// pins the app old made: one installed since by someone else is not
// updated; a gone one is installed again. Nil for one that ended before it
// was started: it is read again and waits for its start.
func (s *Server) followUp(ctx context.Context, old *cellv1.Deploy, by, byID string) (*cellv1.DeployStart, error) {
	st := old.Spec.Start
	switch stage := old.Status.Stage; {
	case st == nil && stage != cellv1.DeployFailed && stage != cellv1.DeployCancelled:
		return nil, errorf(http.StatusConflict, "This was never started | So there is nothing to repeat. | Start it. | raw: deploy %s", old.Name)
	case st == nil:
		return nil, nil
	case stage != cellv1.DeployReady && stage != cellv1.DeployFailed && stage != cellv1.DeployCancelled:
		return nil, errorf(http.StatusConflict, "It is still being installed | Two at once would get in each other's way. | Wait until it is done. | raw: deploy %s", old.Name)
	case st.Mode == "personal" && by != st.Owner:
		return nil, errorf(http.StatusForbidden, "This is someone's own app | %s belongs to %s, and only they start it again. | Ask them.", st.Name, st.Owner)
	}
	var list cellv1.DeployList
	if err := s.Kube.List(ctx, &list); err != nil {
		return nil, err
	}
	for _, d := range list.Items {
		if d.Spec.Start != nil && d.Spec.Start.Follows == old.Name {
			return nil, errorf(http.StatusConflict, "This was started again already | There is a newer try. | Go on with the newer one. | raw: deploy %s for deploy %s", d.Name, old.Name)
		}
	}
	other, err := s.deployHolding(ctx, st.Name, "")
	if err != nil {
		return nil, err
	}
	if other != "" {
		return nil, nameInUse(other, st.Name)
	}
	next := &cellv1.DeployStart{By: by, ByID: byID, At: metav1.NewTime(s.now()), Name: st.Name, Mode: st.Mode, Owner: st.Owner, Port: st.Port, Follows: old.Name, Setup: st.Setup, Groups: st.Groups, Assistant: st.Assistant}
	var app cellv1.App
	switch err := s.Kube.Get(ctx, client.ObjectKey{Name: st.Name}, &app); {
	case apierrors.IsNotFound(err):
		if err := s.subdomainFree(ctx, st.Name, st.Name); err != nil {
			return nil, err
		}
		if st.Mode == "personal" {
			if err := s.ownAppsLeft(ctx, st.Owner, st.Name); err != nil {
				return nil, err
			}
		}
	case err != nil:
		return nil, err
	default:
		made, err := s.madeApp(ctx, old, string(app.UID))
		if err != nil {
			return nil, err
		}
		if !made {
			return nil, errorf(http.StatusConflict, "%s is another app by now | The one made here is gone, and a new one took its name. | Install this as a new app. | raw: %s", st.Name, old.Name)
		}
		next.AppUID, next.ImageOnly, next.Switch = string(app.UID), st.ImageOnly, st.Switch
		if st.Switch != "" && old.Status.Stage == cellv1.DeployReady {
			next.Switch = cellv1.SwitchDone
		}
	}
	return next, nil
}

// madeApp says whether deploy d updated or installed app uid: a deploy
// whose app was removed and installed again by a later revision made both.
func (s *Server) madeApp(ctx context.Context, d *cellv1.Deploy, uid string) (bool, error) {
	if d.Spec.Start != nil && d.Spec.Start.AppUID != "" {
		return d.Spec.Start.AppUID == uid, nil
	}
	var crs cellv1.ChangeRequestList
	if err := s.Kube.List(ctx, &crs, client.MatchingLabels{cellv1.LabelDeploy: d.Name}); err != nil {
		return false, err
	}
	for _, cr := range crs.Items {
		if cr.Spec.Action == "install" && cr.Status.AppUID == uid {
			return true, nil
		}
	}
	return false, nil
}

func (s *Server) deploy(ctx context.Context, name string) (*cellv1.Deploy, error) {
	var d cellv1.Deploy
	if err := s.Kube.Get(ctx, client.ObjectKey{Name: name}, &d); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, errorf(http.StatusNotFound, "This install is not there any more | The link is old, or it was cleared away. | See what is being installed under Apps (listApps) | raw: %q", name)
		}
		return nil, err
	}
	return &d, nil
}

func (s *Server) listDeploys(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var list cellv1.DeployList
	if err := s.Kube.List(r.Context(), &list); err != nil {
		return err
	}
	out := make([]deployView, 0, len(list.Items))
	for i := range list.Items {
		// A person who is no admin sees their own deploys (E-500).
		if c.Role != RoleAdmin && !memberOwns(&list.Items[i], c) {
			continue
		}
		v := viewDeployFor(c, &list.Items[i])
		// A list stays light: the scan is on the deploy's own page.
		if v.Detected != nil && v.Detected.Scan != nil {
			det := *v.Detected
			det.Scan = nil
			v.Detected = &det
		}
		v.Manifest = specInList(v.Manifest)
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) getDeploy(w http.ResponseWriter, r *http.Request, c *Caller) error {
	d, err := s.deploy(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	v := viewDeployFor(c, d)
	if v.Room, err = s.stepRoom(r.Context(), c, d); err != nil {
		return err
	}
	if v.GoesOn, err = s.goesOn(r.Context(), d); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// viewDeployFor is d as c reads it: what an agent reads reaches the model
// provider, so a secret's value in the text given stays back (E-103).
func viewDeployFor(c *Caller, d *cellv1.Deploy) deployView {
	v := viewDeploy(d)
	if c.toModel() {
		v.Input.Text = cell.WithholdText(v.Input.Text)
		v.Manifest = cell.WithholdJSON(v.Manifest)
		v.Found = foundSetup(v.Manifest)
		// The settings a person typed at the start, and their note for the
		// packer, may hold a secret.
		if v.Start != nil {
			v.Start.Note = cell.WithholdText(v.Start.Note)
		}
		if v.Start != nil && v.Start.Setup != nil {
			raw, err := json.Marshal(v.Start.Setup)
			var setup cellv1.DeploySetup
			if err == nil && json.Unmarshal(cell.WithholdJSON(raw), &setup) == nil {
				v.Start.Setup = &setup
			} else {
				v.Start.Setup = nil
			}
		}
	}
	return v
}

const (
	// maxFileText is the most of one source file an agent reads: its answer,
	// JSON-escaped, fits what the agent keeps of one call (30000 bytes).
	maxFileText = 16 << 10
	// maxFolder is the most entries of a folder listed, for the same.
	maxFolder = 250
	// maxAnswer is the most of a file's answer, as JSON: escaping can grow
	// a text, as XML's < and > to six bytes each.
	maxAnswer = 29000
)

type deployFile struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Size   int64  `json:"size,omitempty"`
	Target string `json:"target,omitempty"`
}

type deployFiles struct {
	Path      string       `json:"path"`
	Files     []deployFile `json:"files,omitempty"`
	Text      *string      `json:"text,omitempty"`
	Binary    bool         `json:"binary,omitempty"`
	Truncated bool         `json:"truncated,omitempty"`
	Withheld  string       `json:"withheld,omitempty" said:"platform"`
}

// What the packer reads reaches the cell's model provider: a file that
// holds credentials by its kind or names them stays back, an env file gives
// only its names, and other files lose the values of names of secrets.
var (
	credentialFile = regexp.MustCompile(`(?i)^(id_(rsa|dsa|ecdsa|ed25519)(_sk)?|\.npmrc|\.pypirc|\.netrc|\.git-credentials|\.pgpass|\.htpasswd)$|\.(pem|key|p12|pfx|jks|keystore)$`)
	// secretPath is a file whose path names secrets, as Compose's secret
	// files mostly do.
	secretPath = regexp.MustCompile(`(?i)secret|credential|passw|token|api[-_]?key|(^|/)\.ssh/|(^|/)\.docker/config\.json$`)
	envFile    = regexp.MustCompile(`(?i)^\.env(\..*)?$|\.env$`)
	envName    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.]*$`)
	// kubeSecret is a Kubernetes Secret, in YAML or JSON: its data holds
	// values under any name, so the whole file is withheld.
	kubeSecret = regexp.MustCompile(`(?m)^\s*(?:-\s*)?kind:\s*["']?Secret["']?\s*(?:#.*)?$|"kind"\s*:\s*"Secret"`)
)

// envNames is the names an env file sets, each as NAME=, without values;
// lines of a quoted value that goes on over lines are no names.
func envNames(text string) string {
	var names []string
	var open byte
	for _, line := range strings.Split(text, "\n") {
		if open != 0 {
			if strings.IndexByte(line, open) >= 0 {
				open = 0
			}
			continue
		}
		k, v, ok := strings.Cut(strings.TrimPrefix(strings.TrimSpace(line), "export "), "=")
		if v = strings.TrimSpace(v); v != "" && (v[0] == '"' || v[0] == '\'') && strings.IndexByte(v[1:], v[0]) < 0 {
			open = v[0]
		}
		if k = strings.TrimSpace(k); ok && envName.MatchString(k) {
			names = append(names, k+"=")
		}
	}
	return strings.Join(names, "\n")
}

// withheldNames is the files of a deploy's source that read as secrets and
// as env files beside those their own names make so: what its Compose file
// names so, and where links named so lead, each where it really is.
func (s *Server) withheldNames(ctx context.Context, d *cellv1.Deploy) (secrets, envs map[string]bool, err error) {
	// The Compose file, and an override file beside it, which Compose
	// merges by itself. Beside an app found by another file, a Compose
	// file there names its secrets all the same.
	// ponytail: Compose files in other folders are not read; the names
	// that read as secrets still hold there.
	var want []string
	compose := false
	if det := d.Status.Detected; det != nil {
		cp := path.Clean("/" + det.Path)
		if compose = det.Kind == "compose"; compose {
			want = []string{cp}
		}
		for _, o := range []string{"compose.yaml", "compose.yml", "docker-compose.yaml", "docker-compose.yml",
			"compose.override.yaml", "compose.override.yml", "docker-compose.override.yaml", "docker-compose.override.yml"} {
			if p := path.Join(path.Dir(cp), o); !slices.Contains(want, p) {
				want = append(want, p)
			}
		}
	}
	texts := map[string][]byte{}
	links := map[string]string{}
	walk := func(names []string) error {
		return s.Registry.Walk(ctx, d.Status.Source.Artifact, func(name string, h *tar.Header, rd io.Reader) (err error) {
			switch {
			case h.Typeflag == tar.TypeReg && slices.Contains(names, name):
				texts[name], err = io.ReadAll(io.LimitReader(rd, 1<<20))
			case h.Typeflag == tar.TypeSymlink:
				links[name] = h.Linkname
			}
			return err
		})
	}
	if err := walk(want); err != nil {
		return nil, nil, unreadSource(d, err)
	}
	// A file, or its folder, behind a link: read where it really is.
	reals, real := map[string]string{}, []string{}
	for _, n := range want {
		if texts[n] != nil {
			continue
		}
		r, err := oci.Resolve(links, n)
		if err != nil {
			return nil, nil, errorf(http.StatusConflict, "A file of this app cannot be read | It points to something outside, or is damaged. | Fix it where the app comes from, then run it again. | raw: %s: %v", d.Name, err)
		}
		if r != n {
			reals[n], real = r, append(real, r)
		}
	}
	if len(real) > 0 {
		if err := walk(real); err != nil {
			return nil, nil, unreadSource(d, err)
		}
		for n, r := range reals {
			texts[n] = texts[r]
		}
	}
	secrets, envs = map[string]bool{}, map[string]bool{}
	for i, n := range want {
		if (i > 0 || !compose) && texts[n] == nil {
			continue
		}
		if err := composeNames(texts[n], path.Dir(n), secrets, envs); err != nil {
			return nil, nil, errorf(http.StatusConflict, "deploy %s: the Compose file %s %v", d.Name, n[1:], err)
		}
	}
	for l := range links {
		switch {
		case credentialFile.MatchString(path.Base(l)) || secretPath.MatchString(l):
			secrets[l] = true
		case envFile.MatchString(path.Base(l)):
			envs[l] = true
		}
	}
	for _, set := range []map[string]bool{secrets, envs} {
		for n := range set {
			real, err := oci.Resolve(links, n)
			if err != nil {
				return nil, nil, errorf(http.StatusConflict, "A file of this app cannot be read | It points to something outside, or is damaged. | Fix it where the app comes from, then run it again. | raw: %s: %v", d.Name, err)
			}
			set[real] = true
		}
	}
	return secrets, envs, nil
}

// within says whether p, or a folder it is in, is in set: a folder a link
// named as secrets leads to keeps all its files back.
func within(set map[string]bool, p string) bool {
	for ; p != "/" && p != "."; p = path.Dir(p) {
		if set[p] {
			return true
		}
	}
	return false
}

// composeNames puts the files Compose file text in folder dir names as
// secrets and as env files into secrets and envs; it fails for a Compose
// file whose names the platform cannot know: one behind a link, one that
// does not parse, includes others, extends a service of another file or
// names a file by a variable.
func composeNames(text []byte, dir string, secrets, envs map[string]bool) error {
	if text == nil {
		return errors.New("is no file the platform can read")
	}
	if err := format.TooLarge(text); err != nil {
		return err
	}
	var c struct {
		Include  any `json:"include"`
		Services map[string]struct {
			EnvFile any `json:"env_file"`
			Extends any `json:"extends"`
		} `json:"services"`
		Secrets map[string]struct {
			File string `json:"file"`
		} `json:"secrets"`
	}
	if err := yaml.Unmarshal(text, &c); err != nil {
		return fmt.Errorf("does not parse: %w", err)
	}
	if c.Include != nil {
		return errors.New("includes other Compose files, whose secrets the platform does not read")
	}
	name := func(set map[string]bool, f any) error {
		if f, ok := f.(string); ok && f != "" {
			if strings.Contains(f, "$") {
				return fmt.Errorf("names %s by a variable, which the platform does not resolve", f)
			}
			set[path.Join(dir, f)] = true
		}
		return nil
	}
	for _, sec := range c.Secrets {
		if err := name(secrets, sec.File); err != nil {
			return err
		}
	}
	for _, svc := range c.Services {
		if ext, ok := svc.Extends.(map[string]any); ok && ext["file"] != nil {
			return errors.New("extends a service of another Compose file, whose secrets the platform does not read")
		}
		// env_file is a path, a list of paths or a list of {path: ...}.
		list, ok := svc.EnvFile.([]any)
		if !ok {
			list = []any{svc.EnvFile}
		}
		for _, e := range list {
			if m, ok := e.(map[string]any); ok {
				e = m["path"]
			}
			if err := name(envs, e); err != nil {
				return err
			}
		}
	}
	return nil
}

// unreadSource says why the files deploy d fetched cannot be read: they are
// damaged, or the operator let go of them (ImageKeeper, E-1057).
func unreadSource(d *cellv1.Deploy, err error) error {
	switch {
	case errors.Is(err, oci.ErrGone):
		e := errorf(http.StatusGone, "The files of this version are no longer kept | The cell keeps the files of an app's last builds, and those of a removed app for a while. This version is older. Nothing that runs is affected. | Open the app to look into the version it runs now (listApps) | The original is where the files came from: in the repository, or with whoever sent them. | raw: %s: %v", d.Name, err)
		e.Code = "files-gone"
		return e
	case errors.Is(err, oci.ErrPermanent):
		return errorf(http.StatusConflict, "A file of this app cannot be read | It points to something outside, or is damaged. | Fix it where the app comes from, then run it again. | raw: %s: %v", d.Name, err)
	}
	return err
}

// maxTree is the most entries of a source's tree the console gets.
const maxTree = 20000

type treeEntry struct {
	Path string `json:"path"`
	Kind string `json:"kind"`
	Size int64  `json:"size,omitempty"`
}

// getDeployTree lists every file and folder of the source a deploy
// fetched, as paths from its top: the console's file tree. A file's text
// comes one at a time from listDeployFiles.
func (s *Server) getDeployTree(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	d, err := s.deploy(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	if d.Status.Source == nil || d.Status.Source.Artifact == "" {
		return errorf(http.StatusConflict, "There are no files to show | The platform never got the app's files, so it has nothing to look into. | Run it again. | raw: %s", d.Name)
	}
	if s.Registry == nil {
		return errorf(http.StatusServiceUnavailable, "This cell cannot build apps yet | The part that does it is missing. | Whoever set up this cell runs its installer once more: it adds what is missing.")
	}
	out := struct {
		Files     []treeEntry `json:"files"`
		Truncated bool        `json:"truncated,omitempty"`
	}{Files: []treeEntry{}}
	seen := map[string]bool{}
	add := func(p, kind string, size int64) {
		switch {
		case p == "" || p == "." || seen[p]:
		case len(out.Files) == maxTree:
			out.Truncated = true
		default:
			seen[p] = true
			out.Files = append(out.Files, treeEntry{Path: p, Kind: kind, Size: size})
		}
	}
	err = s.Registry.Walk(r.Context(), d.Status.Source.Artifact, func(name string, h *tar.Header, _ io.Reader) error {
		p := strings.Trim(path.Clean("/"+name), "/")
		// Folders an archive names only through their files.
		for dir := path.Dir(p); dir != "." && !seen[dir]; dir = path.Dir(dir) {
			add(dir, "folder", 0)
		}
		switch h.Typeflag {
		case tar.TypeDir:
			add(p, "folder", 0)
		case tar.TypeReg:
			add(p, "file", h.Size)
		case tar.TypeSymlink:
			add(p, "link", 0)
		}
		return nil
	})
	if err != nil {
		return unreadSource(d, err)
	}
	sort.Slice(out.Files, func(i, j int) bool { return out.Files[i].Path < out.Files[j].Path })
	writeJSON(w, http.StatusOK, out)
	return nil
}

// listDeployFiles lists a folder of the source a deploy fetched, or reads
// one file of it: what the packer needs beside the file it packages
// (E-195).
// ponytail: reads the archive from its start on every call.
func (s *Server) listDeployFiles(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	d, err := s.deploy(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	if d.Status.Source == nil || d.Status.Source.Artifact == "" {
		return errorf(http.StatusConflict, "There are no files to show | The platform never got the app's files, so it has nothing to look into. | Run it again. | raw: %s", d.Name)
	}
	if s.Registry == nil {
		return errorf(http.StatusServiceUnavailable, "This cell cannot build apps yet | The part that does it is missing. | Whoever set up this cell runs its installer once more: it adds what is missing.")
	}
	p := path.Clean("/" + r.URL.Query().Get("path"))
	out := deployFiles{Path: strings.TrimPrefix(p, "/")}
	secrets, envs, err := s.withheldNames(r.Context(), d)
	if err != nil {
		return err
	}
	dir := strings.TrimSuffix(p, "/") + "/"
	seen := map[string]bool{}
	found := false
	err = s.Registry.Walk(r.Context(), d.Status.Source.Artifact, func(name string, h *tar.Header, rd io.Reader) error {
		switch {
		case name == p && h.Typeflag == tar.TypeReg && (credentialFile.MatchString(path.Base(p)) || secretPath.MatchString(p) || within(secrets, p)):
			found, out.Withheld = true, "The file may hold credentials, which do not go to the model: ask for what the app needs as credentials."
		case name == p && h.Typeflag == tar.TypeReg:
			// Read past the preview: a Secret can name its kind after a
			// long data block.
			b, err := io.ReadAll(io.LimitReader(rd, 1<<20))
			if err != nil {
				return err
			}
			found = true
			if kubeSecret.Match(b) {
				out.Withheld = "The file is a Kubernetes Secret, whose values do not go to the model: ask for what the app needs as credentials."
				return nil
			}
			// A whole JSON file goes by its keys, before the cut: also a
			// key's list of values.
			isJSON, jsonWithheld := json.Valid(b), false
			if isJSON {
				if t := cell.WithholdJSON(b); bytes.Contains(t, []byte("<withheld")) {
					b, jsonWithheld = t, true
				}
			}
			out.Truncated = len(b) > maxFileText
			b = b[:min(len(b), maxFileText)]
			if out.Truncated {
				// Drop a character the cut split.
				for i := len(b) - 1; i >= 0 && i >= len(b)-utf8.UTFMax; i-- {
					if utf8.RuneStart(b[i]) {
						if !utf8.FullRune(b[i:]) {
							b = b[:i]
						}
						break
					}
				}
			}
			if !utf8.Valid(b) {
				out.Binary = true
				return nil
			}
			text := string(b)
			if envFile.MatchString(path.Base(p)) || envs[p] {
				text, out.Withheld = envNames(text), "Only the names: the values of an env file do not go to the model."
			} else if isJSON {
				if jsonWithheld {
					out.Withheld = "Values set under names of secrets, URL passwords and private keys do not go to the model: ask for what the app needs as credentials."
				}
			} else if t, ok := cell.WithholdSecrets(text); ok {
				text, out.Withheld = t, "Values set under names of secrets, URL passwords and private keys do not go to the model: ask for what the app needs as credentials."
			}
			out.Text = &text
		case name == p && h.Typeflag == tar.TypeSymlink:
			found = true
			out.Files = []deployFile{{Name: path.Base(p), Kind: "link", Target: h.Linkname}}
		case name == p && h.Typeflag == tar.TypeDir:
			found = true
		case strings.HasPrefix(name, dir) && name != p:
			child, deeper, _ := strings.Cut(name[len(dir):], "/")
			f := deployFile{Name: child, Kind: "folder"}
			switch {
			case deeper != "" || h.Typeflag == tar.TypeDir:
			case h.Typeflag == tar.TypeReg:
				f.Kind, f.Size = "file", h.Size
			case h.Typeflag == tar.TypeSymlink:
				f.Kind, f.Target = "link", h.Linkname
			default:
				return nil
			}
			if seen[child] {
				return nil
			}
			seen[child] = true
			if len(out.Files) == maxFolder {
				out.Truncated = true
				return nil
			}
			out.Files = append(out.Files, f)
		}
		return nil
	})
	if err != nil {
		return unreadSource(d, err)
	}
	if !found && len(seen) == 0 && p != "/" {
		return errorf(http.StatusNotFound, "This file is not there | The app's files have no such path. | Go back to the list and pick one. | raw: %s has no %s", d.Name, out.Path)
	}
	sort.Slice(out.Files, func(i, j int) bool { return out.Files[i].Name < out.Files[j].Name })
	for {
		b, err := json.Marshal(out)
		if err != nil {
			return err
		}
		if len(b) <= maxAnswer || out.Text == nil && len(out.Files) == 0 {
			break
		}
		if out.Text == nil {
			// Long names: fewer entries.
			out.Files, out.Truncated = out.Files[:len(out.Files)*(maxAnswer-100)/len(b)], true
			continue
		}
		// Cut in proportion to how much the escaping grew the text.
		t := *out.Text
		keep := min(len(t)*(maxAnswer-100)/len(b), len(t)-1)
		for keep > 0 && !utf8.RuneStart(t[keep]) {
			keep--
		}
		t, out.Truncated = t[:keep], true
		out.Text = &t
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

type startRequest struct {
	Name  string              `json:"name"`
	Mode  string              `json:"mode"`
	Port  int32               `json:"port"`
	Setup *cellv1.DeploySetup `json:"setup"`
	// Note is what the person tells the packer (E-414), as on run again.
	Note string `json:"note"`
	// Groups are who opens the company app (E-496); none: what its manifest
	// says. An adjusted deploy that names no field keeps its own.
	Groups []string `json:"groups"`
}

// startDeploy is the person's go: the name, and "Just me" (personal, E-189)
// or "The company". For a personal deploy it is the decision on every change
// the deploy leads to (E-190): the operator records them decided by policy.
func (s *Server) startDeploy(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req startRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if err := checkStart(c, &req); err != nil {
		return err
	}
	if err := s.mayStartPersonal(r.Context(), c, req.Mode); err != nil {
		return err
	}
	var d *cellv1.Deploy
	err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var err error
		if d, err = s.deploy(r.Context(), r.PathValue("name")); err != nil {
			return err
		}
		switch {
		case d.Spec.Start != nil:
			return errorf(http.StatusConflict, "This is someone else's install | %[2]s started it. | Ask them, or an admin. | raw: deploy %[1]s", d.Name, d.Spec.Start.By)
		case d.Spec.Cancelled:
			return errorf(http.StatusConflict, "This install was stopped | So it does not go on. | Start it again from its page. | raw: deploy %s", d.Name)
		case d.Status.Stage == cellv1.DeployFailed:
			return errorf(http.StatusConflict, "This install did not work | %[2]s. | Start it again once the cause is fixed. | raw: deploy %[1]s", d.Name, d.Status.Summary)
		case d.Status.Stage != cellv1.DeployUnderstood:
			return errorf(http.StatusConflict, "I am still reading it | I do not know yet what it needs. | Start it once it says what I found. | raw: deploy %s", d.Name)
		case len(d.Status.Malware.Open(d.Accepts())) > 0:
			return errorf(http.StatusConflict, "I will not install this | It brings %[2]s, which is known to be malicious. | Let me replace it, or have an admin decide that it is a false alarm. | raw: deploy %[1]s",
				d.Name, d.Status.Malware.Open(d.Accepts())[0].Name)
		}
		if err := s.startFits(r.Context(), c, d, &req, d.Name); err != nil {
			return err
		}
		d.Spec.Start = newStart(c, &req, s.now())
		if err := s.keepTalk(r.Context(), d); err != nil {
			return err
		}
		if a := d.Spec.Adapts; a != nil {
			// Whoever started it looks after the changes, and the project's
			// new versions come by themselves.
			a.Keeper, a.KeeperID = c.Username, c.ID
			d.Spec.Updates = cmp.Or(d.Spec.Updates, &cellv1.DeployUpdates{Follow: cellv1.FollowReleases})
		}
		return s.Kube.Update(r.Context(), d)
	})
	if err != nil {
		if apierrors.IsInvalid(err) {
			return notTaken(err)
		}
		return err
	}
	affects(r.Context(), "app/"+req.Name)
	actionDetail(r.Context(), req.Mode)
	v, err := s.viewHere(r.Context(), c, d)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusAccepted, v)
	return nil
}

// checkStart checks a start on its own: mode, name, port, and no secret
// typed as a setting.
func checkStart(c *Caller, req *startRequest) error {
	if req.Mode != "personal" && req.Mode != "company" {
		return errorf(http.StatusBadRequest, "mode: personal (just me) or company")
	}
	if err := nameWorks(req.Name); err != nil {
		return err
	}
	if req.Port < 0 || req.Port > 65535 {
		return errorf(http.StatusBadRequest, "This is no port | It is a number between 1 and 65535. | The program's documentation names it.")
	}
	if len(req.Groups) > 0 && req.Mode != "company" {
		return errorf(http.StatusBadRequest, "A personal app is for one person | Groups cannot open it. | Make it a company app first.")
	}
	if req.Note = strings.TrimSpace(req.Note); len(req.Note) > 2000 {
		return errorf(http.StatusBadRequest, "This note is too long | About 2000 characters are the most. | Make it shorter.")
	}
	return secretSettings(req.Setup)
}

// secretSettings refuses a secret typed as a setting: it would stand in the
// manifest, the change and the app for everyone who reads them (E-257).
func secretSettings(set *cellv1.DeploySetup) error {
	if set == nil {
		return nil
	}
	for _, e := range set.Settings {
		if !e.Remove && e.Value != "" && cell.SecretName(e.Name) {
			return errorf(http.StatusBadRequest, "%s looks like a password | Settings can be read by others, secrets cannot. | Add it under secrets; its value comes after the start.", e.Name)
		}
	}
	return nil
}

// startFits checks a start against deploy d and the cell: the port, and a
// name no app, no other deploy than self and no subdomain holds.
func (s *Server) startFits(ctx context.Context, c *Caller, d *cellv1.Deploy, req *startRequest, self string) error {
	if d.Spec.Input.Kind == "app" && req.Mode != "company" {
		return errorf(http.StatusBadRequest, "Sharing makes %s an app for the company | It cannot stay personal then. | Choose company. | raw: mode company", d.Spec.Input.App)
	}
	if req.Mode != "personal" && c.Role != RoleAdmin {
		return errorf(http.StatusForbidden, "Only an admin adds apps for everyone | You can try it for yourself first. | Start it as your own app. | raw: mode personal")
	}
	if req.Mode == "personal" {
		if err := s.ownAppsLeft(ctx, c.Username, req.Name); err != nil {
			return err
		}
	}
	if set := req.Setup; req.Mode == "personal" && set != nil && set.Models != nil && set.Models.Use {
		if err := s.ownModelsOpen(ctx, c.Username); err != nil {
			return err
		}
	}
	if det := d.Status.Detected; det != nil && det.Port == 0 && req.Port == 0 && det.Kind != "compose" && det.Kind != "unknown" {
		// The packer looks up the port of an image that names none when an
		// agent runs (E-355).
		agent := false
		if det.Kind == "image" {
			v, _, err := s.models(ctx)
			if err != nil {
				return err
			}
			agent = len(v.Providers) > 0
		}
		if !agent {
			return errorf(http.StatusBadRequest, "The number of the app's port is missing | The app does not say it itself. | Its documentation names it, often 80, 3000 or 8080.")
		}
	}
	if _, err := s.app(ctx, req.Name); err == nil {
		return nameTaken(req.Name)
	}
	// ponytail: two starts at once may both pass; the second install's
	// change then fails on the first one's app.
	other, err := s.deployHolding(ctx, req.Name, self)
	if err != nil {
		return err
	}
	if other != "" {
		return nameInUse(other, req.Name)
	}
	return s.subdomainFree(ctx, req.Name, req.Name)
}

func newStart(c *Caller, req *startRequest, now time.Time) *cellv1.DeployStart {
	st := &cellv1.DeployStart{By: c.Username, ByID: c.ID, At: metav1.NewTime(now), Name: req.Name, Mode: req.Mode, Port: req.Port, Setup: req.Setup, Note: req.Note, Groups: req.Groups, Assistant: c.Via == ViaApp}
	if req.Mode == "personal" {
		st.Owner = c.Username
	}
	return st
}

// adjustDeploy starts what deploy name prepared again with another name,
// mode or setup (E-355): the person looked at what it would install and
// changed it. A new deploy of the same input runs with the new start, and
// this one ends, its waiting change with it. An install only: an update
// runs again from the app's page.
func (s *Server) adjustDeploy(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req startRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if err := checkStart(c, &req); err != nil {
		return err
	}
	if err := s.mayStartPersonal(r.Context(), c, req.Mode); err != nil {
		return err
	}
	old, err := s.deploy(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	switch st := old.Spec.Start; {
	case st == nil:
		return errorf(http.StatusConflict, "This has not started yet | There is nothing to run again. | Start it with this setup. | raw: %s", old.Name)
	case st.Mode == "personal" && c.Username != st.Owner:
		return errorf(http.StatusForbidden, "This is someone's own app | %s belongs to %s, and only they change it. | Ask them.", st.Name, st.Owner)
	case st.AppUID != "" || st.Follows != "":
		return errorf(http.StatusConflict, "This belongs to an app that runs | It is an update of %[2]s. | Start it again on the app's page. | raw: deploy %[1]s", old.Name, st.Name)
	case old.Spec.Cancelled || old.Status.AppUID != "" || old.Status.Stage == cellv1.DeployFailed || old.Status.Stage == cellv1.DeployCancelled || old.Status.Stage == cellv1.DeployReady ||
		old.Status.Stage == cellv1.DeployStartStage || old.Status.Stage == cellv1.DeployCheck:
		return errorf(http.StatusConflict, "It is too late to change this | The install is through: %[2]s. | Change the app on its page. | raw: deploy %[1]s", old.Name, old.Status.Summary)
	}
	if req.Groups == nil && req.Mode == "company" {
		req.Groups = old.Spec.Start.Groups
	}
	// Nothing changed: what it prepared stays, ready to install.
	if st := old.Spec.Start; req.Note == "" && slices.Equal(req.Groups, st.Groups) && req.Name == st.Name && req.Mode == st.Mode && req.Port == st.Port && equality.Semantic.DeepEqual(st.Setup.Merged(req.Setup), st.Setup) {
		writeJSON(w, http.StatusOK, viewDeployFor(c, old))
		return nil
	}
	if err := s.startFits(r.Context(), c, old, &req, old.Name); err != nil {
		return err
	}
	in := old.Spec.Input
	if in.Kind == "upload" {
		in.From = cmp.Or(in.From, old.Name)
	}
	in.SignIn = in.Kind == "git" && usesAccess(c)
	// The console sends what differs from what this deploy prepared, which
	// holds what the person chose before.
	req.Setup = old.Spec.Start.Setup.Merged(req.Setup)
	start := newStart(c, &req, s.now())
	start.Assistant = start.Assistant || old.Spec.Start.Assistant
	// The new deploy first: one the cluster refuses leaves this one as it was.
	d := &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{GenerateName: "deploy-"},
		Spec: cellv1.DeploySpec{Input: in, Requester: cellv1.Requester{Kind: "Human", Name: c.Username, ID: c.ID}, Start: start, Updates: old.Spec.Updates, Adapts: old.Spec.Adapts}}
	if err := s.Kube.Create(r.Context(), d); err != nil {
		if apierrors.IsInvalid(err) {
			return notTaken(err)
		}
		return err
	}
	if err := s.movedTo(r.Context(), old.Name, d.Name); err != nil {
		return err
	}
	err = retry.RetryOnConflict(retry.DefaultRetry, func() error {
		cur, err := s.deploy(r.Context(), old.Name)
		if err != nil || cur.Spec.Cancelled {
			return err
		}
		cur.Spec.Cancelled = true
		return s.Kube.Update(r.Context(), cur)
	})
	if err != nil {
		return fmt.Errorf("deploy %s runs with the new setup, and deploy %s does not end: cancel it: %w", d.Name, old.Name, err)
	}
	affects(r.Context(), "deploy/"+d.Name)
	affects(r.Context(), "app/"+req.Name)
	actionDetail(r.Context(), req.Mode)
	writeJSON(w, http.StatusCreated, viewDeployFor(c, d))
	return nil
}

// nameTaken refuses a name an app of the cell has.
func nameTaken(name string) *Error {
	return &Error{Status: http.StatusConflict, Code: "name-taken", Msg: fmt.Sprintf("App %q is already installed", name),
		Detail:   "The name is the app's address, so each app needs its own.",
		Next:     []Step{{Text: "Give this one another name, such as " + name + "-2."}},
		Evidence: "/v0/apps/" + name}
}

// nameInUse refuses a name another install is setting up right now.
func nameInUse(deploy, name string) *Error {
	return &Error{Status: http.StatusConflict, Code: "name-taken", Msg: fmt.Sprintf("Another install is setting up %s right now", name),
		Detail:   "The name is the app's address, so two apps cannot share it.",
		Next:     []Step{{Text: "Look at the other install and wait until it ends, or stop it."}, {Text: "Or give this one another name."}},
		Evidence: "/v0/deploys/" + deploy}
}

// deployHolding is a deploy other than self that is installing app name.
// One that is ready no longer holds it: the app does, while it exists. A
// cancelled one holds it until the operator cleaned up its credentials.
func (s *Server) deployHolding(ctx context.Context, name, self string) (string, error) {
	var list cellv1.DeployList
	if err := s.Kube.List(ctx, &list); err != nil {
		return "", err
	}
	for _, d := range list.Items {
		st := d.Status.Stage
		if d.Name != self && d.Spec.Start != nil && d.Spec.Start.Name == name &&
			st != cellv1.DeployReady && st != cellv1.DeployFailed && st != cellv1.DeployCancelled {
			return d.Name, nil
		}
	}
	return "", nil
}

// mayStartPersonal is gate 1 of E-191: personal apps are for admins until
// an admin opens them to everyone (E-500).
func (s *Server) mayStartPersonal(ctx context.Context, c *Caller, mode string) error {
	if c.Role == RoleAdmin {
		return nil
	}
	if mode == "company" {
		return errorf(http.StatusForbidden, "Only an admin adds apps for everyone | You can try it for yourself first. | Start it as your own app, or ask an admin.")
	}
	if p, err := s.ownPolicy(ctx); err != nil || p.Who != "everyone" {
		return cmp.Or(err, error(errorf(http.StatusForbidden, "Only an admin adds apps here | %s", onlyAdminsStart)))
	}
	return nil
}

// cancelDeploy stops a deploy: the operator takes back its changes that did
// not start and stops its packer, then marks it cancelled. Cancelling it
// again answers the same.
func (s *Server) cancelDeploy(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var d *cellv1.Deploy
	err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var err error
		if d, err = s.deploy(r.Context(), r.PathValue("name")); err != nil {
			return err
		}
		if d.Spec.Cancelled {
			return nil
		}
		switch d.Status.Stage {
		case cellv1.DeployReady, cellv1.DeployFailed:
			return errorf(http.StatusConflict, "This install is over already | %[2]s. | Start it again from its page. | raw: deploy %[1]s", d.Name, d.Status.Stage)
		}
		d.Spec.Cancelled, d.Spec.CancelledBy = true, c.Username
		return s.Kube.Update(r.Context(), d)
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusAccepted, viewDeployFor(c, d))
	return nil
}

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
			return errorf(http.StatusBadRequest, "app %s asks for no credential %q", st.Name, name)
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
			return errorf(http.StatusBadRequest, "manifest: %v", err)
		}
		if js, err = format.AppJSON(js); err != nil {
			return errorf(http.StatusBadRequest, "manifest: %v", err)
		}
		if raw, err = cell.AppSpecJSON(js); err != nil {
			return errorf(http.StatusBadRequest, "manifest: %v", err)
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
			return errorf(http.StatusBadRequest, "manifest: an App spec: %v", err)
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
				return errorf(http.StatusBadRequest, "manifest: %v", err)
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
