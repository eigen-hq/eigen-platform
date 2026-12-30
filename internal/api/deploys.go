package api

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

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
	Services []deployService `json:"services,omitempty"`
	Task     string          `json:"task,omitempty"`
	Change   string          `json:"change,omitempty"`
	App      string          `json:"app,omitempty"`
	AppUID   string          `json:"appUID,omitempty"`
	// Title is what the app is called today, once it is there.
	Title     string               `json:"title,omitempty"`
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
	// is missing and what makes room, on the deploy alone (E-912). no-ai: an
	// agent has the next step, and the cell has no AI yet (E-1870).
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
	} else if d.Status.AwaitsAI && !d.Spec.Cancelled {
		v.WaitsFor = cellv1.CodeNoAI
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
	if kind == "manifest" {
		js, err := oneYAMLDocument(text)
		if err != nil {
			return unreadFile(err)
		}
		// A manifest written for an earlier release still works (E-670).
		if js, err = format.AppJSON(js); err != nil {
			return unreadFile(err)
		}
		if js, err = cell.AppSpecJSON(js); err != nil {
			return unreadFile(err)
		}
		dec := json.NewDecoder(bytes.NewReader(js))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&cellv1.AppSpec{}); err != nil {
			return unreadFile(err)
		}
		return nil
	}
	if err := format.TooLarge([]byte(text)); err != nil {
		return unreadFile(err)
	}
	var doc struct {
		Services map[string]any `json:"services"`
	}
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		return unreadFile(err)
	}
	if len(doc.Services) == 0 {
		return errorf(http.StatusBadRequest, "This file starts nothing | A Compose file lists what it starts under services, and this one has nothing there. | Check whether all of it was copied.")
	}
	return nil
}

// unknownField is what the JSON decoder says of a field nobody defined.
var unknownField = regexp.MustCompile(`unknown field "([^"]+)"`)

// unreadFile is the answer to a file somebody wrote that err kept from being
// read: it names the place, so they find it without the details.
func unreadFile(err error) error {
	line := cell.YAMLLine(err)
	switch m := unknownField.FindStringSubmatch(err.Error()); {
	case m != nil:
		return errorf(http.StatusBadRequest, "There is a mistake in this file | It says %q, which means nothing in an app's file: a typo, or a line that is indented wrongly. | Correct it and send the file again. | raw: %v", m[1], err)
	case line > 0 && strings.Contains(err.Error(), "already defined"):
		return errorf(http.StatusBadRequest, "There is a mistake in this file | Line %d sets something a second time. | Keep one of the two and send the file again. | raw: %v", line, err)
	case line > 0:
		return errorf(http.StatusBadRequest, "There is a mistake in this file | It is in line %d or just before it. Often a colon or a quotation mark is missing there, or a line is indented wrongly. | Correct it and send the file again. | raw: %v", line, err)
	}
	return errorf(http.StatusBadRequest, "This file cannot be read | Something in it is not written the way such a file has to be. | Check whether all of it was copied. | raw: %v", err)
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
			return errorf(http.StatusBadRequest, "This app takes no new file | It does not come from a file. | Start it again without one.")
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
		return errorf(http.StatusBadRequest, "Nobody would read this note | The app was never started, so no agent works on it. | Start it first. | raw: deploy %s", old.Name)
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
	var apps cellv1.AppList
	if err := s.Kube.List(r.Context(), &apps); err != nil {
		return err
	}
	out := make([]deployView, 0, len(list.Items))
	for i := range list.Items {
		// A person who is no admin sees their own deploys (E-500).
		if c.Role != RoleAdmin && !memberOwns(&list.Items[i], c) {
			continue
		}
		v := viewDeployAs(c, &list.Items[i])
		for j := range apps.Items {
			v.name(&apps.Items[j])
		}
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
	v := s.viewDeployFor(r.Context(), c, d)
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
func (s *Server) viewDeployFor(ctx context.Context, c *Caller, d *cellv1.Deploy) deployView {
	v := viewDeployAs(c, d)
	var a cellv1.App
	if d.Status.App != "" && s.Kube.Get(ctx, client.ObjectKey{Name: d.Status.App}, &a) == nil {
		v.name(&a)
	}
	return v
}

// name gives the install the title of its app. Once the app is there it says
// itself what it is called: people rename it, and it has one name on every
// page. Without it the console takes the name from the manifest.
func (v *deployView) name(a *cellv1.App) {
	if v.App == a.Name && (v.AppUID == "" || v.AppUID == string(a.UID)) {
		v.Title = titleOf(a)
	}
}

func viewDeployAs(c *Caller, d *cellv1.Deploy) deployView {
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
	writeJSON(w, http.StatusAccepted, s.viewDeployFor(r.Context(), c, d))
	return nil
}
