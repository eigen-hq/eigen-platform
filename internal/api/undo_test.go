package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	admv1 "k8s.io/api/admissionregistration/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/oci"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

func TestUndoChange(t *testing.T) {
	app := installed("notes", "oidc")
	app.Generation, app.UID, app.Spec.Version = 3, "notes-1", "1.1"
	before := installed("notes", "oidc").Spec
	before.Health.TimeoutSeconds = 30
	prev, err := json.Marshal(before)
	if err != nil {
		t.Fatal(err)
	}
	done := func(name string, gen int64) *cellv1.ChangeRequest {
		return &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: name},
			Spec: cellv1.ChangeRequestSpec{App: "notes", Action: "update", Patch: &apiextensionsv1.JSON{Raw: []byte(`{"version":"1.1"}`)}},
			Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunSucceeded, PreviousSpec: &apiextensionsv1.JSON{Raw: prev},
				AppliedGeneration: gen, AppUID: "notes-1"}}
	}
	h := newHarness(t, app, done("notes-update-a", 3), done("notes-update-old", 2))

	if code, _ := h.do("POST", "/v0/changes/notes-update-a/undo", "viewer", nil); code != 403 {
		t.Errorf("viewer undoes: %d", code)
	}
	if code, _ := h.do("POST", "/v0/changes/notes-update-old/undo", "admin", nil); code != 409 {
		t.Errorf("undo under a later change: %d", code)
	}
	code, body := h.do("POST", "/v0/changes/notes-update-a/undo", "admin", nil)
	if code != 202 || field(body, "action") != "update" || field(body, "patch", "version") != "1.0" ||
		field(body, "approval", "decision") != "Approved" || field(body, "approval", "by") != "admin-user" || field(body, "reason") != "Undo of notes-update-a" || field(body, "undoes") != "notes-update-a" {
		t.Fatalf("undo: %d %v", code, body)
	}
	if field(body, "patch", "health", "timeoutSeconds") != 30.0 || field(body, "replace") != nil {
		t.Errorf("undo patch: %v", body)
	}
	var undo cellv1.ChangeRequest
	if err := h.kube.Get(t.Context(), client.ObjectKey{Name: field(body, "name").(string)}, &undo); err != nil || undo.Labels[cell.LabelUndone] != "1.1" {
		t.Errorf("the next night does not learn that 1.1 was taken back: %v %v", undo.Labels, err)
	}
	if code, _ := h.do("POST", "/v0/changes/"+field(body, "name").(string)+"/undo", "admin", nil); code != 409 {
		t.Errorf("undo of a change that has not run: %d", code)
	}
}

// More room stays (E-383): a change that only gave it has no undo, and one
// before it is undone all the same, with the room it got since (E-942).
func TestUndoKeepsRoom(t *testing.T) {
	gi := resource.MustParse
	spec := func(version, size string) cellv1.AppSpec {
		s := installed("notes", "oidc").Spec
		s.Version, s.Needs.Volumes = version, []cellv1.Volume{{Name: "data", Size: gi(size), MountPath: "/data"}}
		return s
	}
	raw := func(s cellv1.AppSpec) *apiextensionsv1.JSON {
		b, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		return &apiextensionsv1.JSON{Raw: b}
	}
	app := installed("notes", "oidc")
	app.Generation, app.UID, app.Spec = 5, "notes-1", spec("1.1", "3Gi")
	done := func(name string, gen int64, by, patch string, before cellv1.AppSpec) *cellv1.ChangeRequest {
		return &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: name},
			Spec: cellv1.ChangeRequestSpec{App: "notes", Action: "update", Patch: &apiextensionsv1.JSON{Raw: []byte(patch)}, Approval: cellv1.Approval{By: by}, Risk: "low",
				Requester: cellv1.Requester{Kind: "Operator", Name: "cell-operator"}},
			Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunSucceeded, PreviousSpec: raw(before), AppliedGeneration: gen, AppUID: "notes-1"}}
	}
	more := func(size string) string {
		return `{"needs":{"volumes":[{"name":"data","size":"` + size + `","mountPath":"/data"}]}}`
	}
	h := newHarness(t, app, done("notes-update", 3, "admin-user", `{"version":"1.1"}`, spec("1.0", "1Gi")),
		done("room-notes-2", 5, cellv1.PolicyRoom, more("3Gi"), spec("1.1", "2Gi")))
	code, body := h.do("POST", "/v0/changes/room-notes-2/undo", "admin", nil)
	if code != 409 || field(body, "code") != "no-undo" || !strings.Contains(field(body, "error").(string), "keeps the room") {
		t.Errorf("undo of more room: %d %v", code, body)
	}
	if _, body := h.do("GET", "/v0/changes/room-notes-2", "admin", nil); field(body, "rollback", "kind") != "stays" {
		t.Errorf("the change says %v", field(body, "rollback"))
	}
	// The log says it too: its Undo button would only be refused.
	_, body = h.do("GET", "/v0/changes", "admin", nil)
	for _, x := range body.([]any) {
		if more := field(x, "name") != "notes-update"; more != (field(x, "rollback", "kind") == "stays") {
			t.Errorf("the log says of %v: %v", field(x, "name"), field(x, "rollback"))
		}
	}
	// The one between left the cluster (E-1057), and so did one of the app
	// that had the name before.
	left := func(uid string) {
		cr := done("notes-more", 4, "admin-user", more("2Gi"), spec("1.1", "1Gi"))
		cr.Status.AppUID = uid
		b, _ := json.Marshal(cr)
		if err := h.server.History.KeepPast(t.Context(), []store.Past{{Kind: store.PastChange, UID: uid, Name: cr.Name, App: "notes", Object: b}}, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	h.server.History = &store.Memory{}
	left("notes-0")
	if code, _ := h.do("POST", "/v0/changes/notes-update/undo", "admin", nil); code != 409 {
		t.Errorf("undo under a change nobody knows: %d", code)
	}
	left("notes-1")
	code, body = h.do("POST", "/v0/changes/notes-update/undo", "admin", nil)
	if code != 202 || field(body, "patch", "version") != "1.0" || field(body, "patch", "needs") != nil {
		t.Errorf("undo of what was before: %d %v", code, body)
	}
}

// The cell's admission rule on decisions (deploy/base/change-approval.yaml)
// lets an undo through, one that patches the app and one that writes its
// manifest whole: against a real API server, as the API's own account.
func TestUndoPassesAdmission(t *testing.T) {
	if os.Getenv("KUBEBUILDER_ASSETS") == "" {
		t.Skip("KUBEBUILDER_ASSETS is not set (make test-pkg PKG=./internal/api RUN=TestUndoPassesAdmission runs this)")
	}
	ctx := context.Background()
	env := &envtest.Environment{CRDDirectoryPaths: []string{"../../deploy/crd"}, ErrorIfCRDPathMissing: true}
	cfg, err := env.Start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = env.Stop() })
	h := newHarness(t)
	as := func(user string) client.WithWatch {
		c := rest.CopyConfig(cfg)
		c.Impersonate = rest.ImpersonationConfig{UserName: user, Groups: []string{"system:masters", "system:authenticated"}}
		k, err := client.NewWithWatch(c, client.Options{Scheme: h.kube.Scheme()})
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	admin := as("ada")
	raw, err := os.ReadFile("../../deploy/base/change-approval.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for doc := range strings.SplitSeq(string(raw), "\n---\n") {
		var o client.Object = &admv1.ValidatingAdmissionPolicy{}
		if strings.Contains(doc, "kind: ValidatingAdmissionPolicyBinding") {
			o = &admv1.ValidatingAdmissionPolicyBinding{}
		}
		if err := errors.Join(yaml.UnmarshalStrict([]byte(doc), o), admin.Create(ctx, o)); err != nil {
			t.Fatal(err)
		}
	}
	change := func(app, name string) *cellv1.ChangeRequest {
		return &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.ChangeRequestSpec{
			App: app, Action: "update", Patch: &apiextensionsv1.JSON{Raw: []byte(`{"version":"1.1"}`)},
			Requester: cellv1.Requester{Kind: "Human", Name: "ada"}, Approval: cellv1.Approval{Required: true}}}
	}
	// The policy takes a moment to apply.
	deadline := time.Now().Add(30 * time.Second)
	decided := change("notes", "decided")
	decided.Spec.Approval.Decision, decided.Spec.Approval.By = "Approved", "ada"
	for admin.Create(ctx, decided.DeepCopy(), client.DryRunAll) == nil {
		if time.Now().After(deadline) {
			t.Fatal("a change recorded with a person's decision is accepted")
		}
		time.Sleep(200 * time.Millisecond)
	}
	h.server.Kube = as("system:serviceaccount:cell-system:cell-api")
	for _, name := range []string{"notes", "wiki"} {
		app := installed(name, "oidc")
		// An old manifest with a null is written whole, not as a patch.
		whole := name == "wiki"
		if whole {
			app.Spec.Source = cellv1.Source{Helm: &cellv1.HelmSource{Repo: "https://charts.example.com", Chart: "wiki", Version: "1",
				Values: &apiextensionsv1.JSON{Raw: []byte(`{"ingress":"off"}`)}}}
		}
		if err := admin.Create(ctx, app); err != nil {
			t.Fatal(err)
		}
		prev, err := json.Marshal(app.Spec)
		if err != nil {
			t.Fatal(err)
		}
		prev = bytes.Replace(prev, []byte(`"ingress":"off"`), []byte(`"ingress":null`), 1)
		app.Spec.Version = "1.1"
		if err := admin.Update(ctx, app); err != nil {
			t.Fatal(err)
		}
		cr := change(name, name+"-update-a")
		if err := admin.Create(ctx, cr); err != nil {
			t.Fatal(err)
		}
		cr.Status = cellv1.ChangeRequestStatus{Phase: cellv1.RunSucceeded, PreviousSpec: &apiextensionsv1.JSON{Raw: prev},
			AppliedGeneration: app.Generation, AppUID: string(app.UID)}
		if err := admin.Status().Update(ctx, cr); err != nil {
			t.Fatal(err)
		}
		code, body := h.do("POST", "/v0/changes/"+cr.Name+"/undo", "admin", nil)
		if code != 202 {
			t.Errorf("undo of %s: %d %v", name, code, body)
			continue
		}
		var undo cellv1.ChangeRequest
		if err := admin.Get(ctx, client.ObjectKey{Name: field(body, "name").(string)}, &undo); err != nil {
			t.Fatal(err)
		}
		if a := undo.Spec.Approval; a.Decision != "Approved" || a.By != "admin-user" || a.ByID != "uid-admin-user" || (undo.Spec.Replace != nil) != whole {
			t.Errorf("undo of %s: %+v", name, undo.Spec)
		}
	}

	// E-527: the undo of a restore, an approval with an edited patch, and a
	// change set aside for a revision, as the API writes them.
	api := h.server.Kube
	files := installed("files", "oidc")
	if err := admin.Create(ctx, files); err != nil {
		t.Fatal(err)
	}
	restored := change("files", "files-restore-a")
	restored.Spec.Action, restored.Spec.Patch, restored.Spec.Backup = "restore", nil, "files-nightly"
	if err := admin.Create(ctx, restored); err != nil {
		t.Fatal(err)
	}
	finished := metav1.Now()
	restored.Status = cellv1.ChangeRequestStatus{Phase: cellv1.RunSucceeded, Backup: "files-restore-a-pre", AppUID: string(files.UID), FinishedAt: &finished}
	if err := admin.Status().Update(ctx, restored); err != nil {
		t.Fatal(err)
	}
	pre := &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "files-restore-a-pre"}, Spec: cellv1.BackupSpec{App: "files"}}
	if err := admin.Create(ctx, pre); err != nil {
		t.Fatal(err)
	}
	pre.Status.Phase = cellv1.RunCompleted
	if err := admin.Status().Update(ctx, pre); err != nil {
		t.Fatal(err)
	}
	if code, body := h.do("POST", "/v0/changes/files-restore-a/undo", "admin", nil); code != 202 || field(body, "restores") != "files-restore-a-pre" || field(body, "approval", "decision") != "Approved" {
		t.Errorf("undo of a restore: %d %v", code, body)
	}

	proposed := change("files", "files-update-b")
	if err := admin.Create(ctx, proposed); err != nil {
		t.Fatal(err)
	}
	proposed.Status.Phase = cellv1.RunWaitingForApproval
	if err := admin.Status().Update(ctx, proposed); err != nil {
		t.Fatal(err)
	}
	edited := proposed.DeepCopy()
	edited.Spec.Patch = &apiextensionsv1.JSON{Raw: []byte(`{"version":"1.3"}`)}
	if err := api.Update(ctx, edited, client.DryRunAll); err == nil || !strings.Contains(err.Error(), "patch changes only in the approval") {
		t.Errorf("a patch edited without a decision: %v", err)
	}
	h.server.Resolve = func(context.Context, string) (*oci.Image, error) { return &oci.Image{Digest: pinDigest}, nil }
	_, body := h.do("GET", "/v0/changes/files-update-b", "admin", nil)
	code, body := h.do("POST", "/v0/changes/files-update-b/approve", "admin", map[string]any{"revision": field(body, "revision"), "patch": map[string]any{"version": "1.3"}})
	if code != 200 || field(body, "patch", "version") != "1.3" || field(body, "proposed", "version") != "1.1" {
		t.Errorf("approve with an edit: %d %v", code, body)
	}

	earlier := change("files", "files-update-c")
	if err := admin.Create(ctx, earlier); err != nil {
		t.Fatal(err)
	}
	revision := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "files-update-d"}, Spec: cellv1.ChangeRequestSpec{App: "files"}}
	if err := h.server.setAsideRevised(ctx, revision, time.Now().Add(time.Minute)); err != nil {
		t.Fatalf("set aside: %v", err)
	}
	if err := admin.Get(ctx, client.ObjectKeyFromObject(earlier), earlier); err != nil || earlier.Spec.Approval.By != cellv1.PolicyRevised {
		t.Errorf("set aside: %v %+v", err, earlier.Spec.Approval)
	}
}
