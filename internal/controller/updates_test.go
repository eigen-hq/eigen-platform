package controller

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/catalog"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// An app takes the catalog's newer version of its image once a night,
// while it asks for it, and never one that rolled back (E-380).
func TestCatalogUpdate(t *testing.T) {
	entry := cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "memos"}, Spec: cellv1.AppSpec{Version: "26.11.3",
		Digests: map[string]cellv1.Digest{"26.11.3": "sha256:new"}, Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "neosmemo/memos"}}}}
	app := func(edit func(*cellv1.App)) *cellv1.App {
		a := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "notes", UID: "u1"}, Spec: cellv1.AppSpec{AutoUpdate: true, Version: "26.11.1",
			Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "neosmemo/memos"}}}, Status: cellv1.AppStatus{Phase: cellv1.PhaseReady}}
		if edit != nil {
			edit(a)
		}
		return a
	}
	entries := []cellv1.App{entry}
	if cell.CatalogUpdate(app(nil), nil, entries) == nil {
		t.Fatal("no update for an app that asks for it")
	}
	for why, edit := range map[string]func(*cellv1.App){
		"held":        func(a *cellv1.App) { a.Spec.AutoUpdate = false },
		"personal":    func(a *cellv1.App) { a.Spec.Owner = "anna" },
		"a copy":      func(a *cellv1.App) { a.Spec.CopyOf = &cellv1.CopyOf{App: "x"} },
		"not ready":   func(a *cellv1.App) { a.Status.Phase = cellv1.PhaseNeedsAttention },
		"newer":       func(a *cellv1.App) { a.Spec.Version = "26.12.0" },
		"other image": func(a *cellv1.App) { a.Spec.Source.Image.Repository = "other/memos" },
		"other tag":   func(a *cellv1.App) { a.Spec.Source.Image.Tag = "stable" },
		"a chart":     func(a *cellv1.App) { a.Spec.Source = cellv1.Source{Helm: &cellv1.HelmSource{Chart: "memos"}} },
	} {
		if cell.CatalogUpdate(app(edit), nil, entries) != nil {
			t.Errorf("update for an app that is %s", why)
		}
	}

	a := app(nil)
	change := func(phase cellv1.RunPhase, to string) cellv1.ChangeRequest {
		return cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{cell.LabelUpdateTo: to}},
			Spec: cellv1.ChangeRequestSpec{App: "notes"}, Status: cellv1.ChangeRequestStatus{Phase: phase}}
	}
	if !cell.UpdateDue(a, "26.11.3", []cellv1.ChangeRequest{change(cellv1.RunFailed, "26.11.3"), change(cellv1.RunRolledBack, "26.11.2")}) {
		t.Error("a failed backup or an older version that rolled back holds the update")
	}
	if cell.UpdateDue(a, "26.11.3", []cellv1.ChangeRequest{change(cellv1.RunRunning, "")}) || cell.UpdateDue(a, "26.11.3", []cellv1.ChangeRequest{change(cellv1.RunRolledBack, "26.11.3")}) {
		t.Error("an update while another change runs, or of a version that rolled back")
	}

	undid := change(cellv1.RunSucceeded, "")
	undid.Labels = map[string]string{cell.LabelUndone: "26.11.3"}
	if cell.UpdateDue(a, "26.11.3", []cellv1.ChangeRequest{undid}) || !cell.UpdateDue(a, "26.11.4", []cellv1.ChangeRequest{undid}) {
		t.Error("the version a person went back from comes again, or a newer one does not")
	}
	undid.Status.AppUID = "removed"
	if !cell.UpdateDue(a, "26.11.3", []cellv1.ChangeRequest{undid}) {
		t.Error("an app installed again waits for what was undone at the one before it")
	}

	now := time.Date(2026, 12, 6, 2, 0, 0, 0, time.UTC)
	cr := &cellv1.ChangeRequest{Spec: cellv1.ChangeRequestSpec{App: "notes", Action: actionUpdate,
		Patch:     &apiextensionsv1.JSON{Raw: []byte(`{"version":"26.11.3","digests":{"26.11.3":"sha256:new"}}`)},
		Requester: cellv1.Requester{Kind: "Operator", Name: operatorName},
		Approval:  cellv1.Approval{Required: true, Decision: "Approved", By: cellv1.PolicyUpdates, At: ptr(metav1.NewTime(now)), AppUID: "u1"}}}
	if why := updatePolicy(cr, false, a, now.Add(time.Minute)); why != "" {
		t.Fatalf("the operator's update refused: %s", why)
	}
	held := app(func(a *cellv1.App) { a.Spec.AutoUpdate = false })
	wider := cr.DeepCopy()
	wider.Spec.Patch.Raw = []byte(`{"version":"26.11.3","access":{"appTools":[{"app":"office"}]}}`)
	named := cr.DeepCopy()
	named.Spec.Patch.Raw = []byte(`{"version":"26.11.3","access":{"groups":["all"]}}`)
	agent := cr.DeepCopy()
	agent.Spec.Requester.Kind = "Agent"
	for why, c := range map[string]struct {
		cr  *cellv1.ChangeRequest
		app *cellv1.App
		at  time.Time
	}{
		"held since":        {cr, held, now},
		"it opens more":     {wider, a, now},
		"it moves people":   {named, a, now},
		"an agent's":        {agent, a, now},
		"it is out of date": {cr, a, now.Add(2 * time.Hour)},
	} {
		if updatePolicy(c.cr, false, c.app, c.at) == "" {
			t.Errorf("update by policy ran though %s", why)
		}
	}
}

// The question names each thing the app could do once somebody says yes, and
// nothing it may do already.
func TestNewRightsAreNamed(t *testing.T) {
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "crm"}, Spec: cellv1.AppSpec{Title: "CRM", Access: cellv1.Access{Groups: []string{"sales"}, AppTools: []cellv1.AppTools{{App: "office"}}},
		Needs: cellv1.Needs{Outbound: []cellv1.Outbound{{Port: 993, Purpose: "mailboxes"}}}}}
	titles := map[string]string{"office": "Eigen Office", "erp": "Eigen ERP"}
	next := app.Spec.DeepCopy()
	if says := moreRights(app, *next, titles); len(says) != 0 {
		t.Errorf("nothing new, and it says %q", says)
	}
	next.Access.AppTools = append(next.Access.AppTools, cellv1.AppTools{App: "erp"})
	next.Needs.Outbound = append(next.Needs.Outbound, cellv1.Outbound{Port: 465, Purpose: "the mail server"}, cellv1.Outbound{Port: 8443, Address: "203.0.113.7"}, cellv1.Outbound{Port: 5060})
	next.Access.PlatformAPI = []string{"createTask"}
	next.CommandRules = []cellv1.CommandRule{{Argv: []string{"crm", "reindex"}}}
	next.FirstSignIn = &cellv1.FirstSignIn{Reset: []string{"crm", "password"}}
	want := []string{"it uses Eigen ERP in the name of the person who works with it", "it reaches the mail server outside the cell", "it reaches 203.0.113.7 outside the cell", "it reaches port 5060 outside the cell",
		"it lets the app use the platform in people's names", "agents run more of its own commands without asking", "it makes a new admin password in another way"}
	if says := moreRights(app, *next, titles); !slices.Equal(says, want) {
		t.Errorf("says\n%s\nwant\n%s", strings.Join(says, "\n"), strings.Join(want, "\n"))
	}
}

// An app takes with its update what the new version needs, and once it runs
// an admin is asked for what would let it do more: once, and without holding
// up the next update (E-1170).
func TestNewRights(t *testing.T) {
	ctx := context.Background()
	entries, err := catalog.Entries(catalog.FS)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(entries, func(e cellv1.App) bool { return e.Name == "hr" })
	app := entries[i].DeepCopy()
	want := app.Spec.Version
	app.UID, app.Spec.Version, app.Spec.Digests = "u1", "0.0.1", nil
	app.Spec.Access.AppTools, app.Spec.Backup, app.Spec.Needs.Volumes = nil, cellv1.BackupPolicy{}, nil // no backup needed here
	app.Spec.Source.Image.Env = app.Spec.Source.Image.Env[:1]
	app.Status = cellv1.AppStatus{Phase: cellv1.PhaseReady}
	office := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "office"}, Spec: cellv1.AppSpec{Title: "Eigen Office"}}
	c := fakeClient(app)
	u := &Updater{Client: c, Reader: c, Catalog: catalog.FS}
	now := time.Date(2026, 12, 25, 2, 0, 0, 0, time.UTC)
	changes := func() []cellv1.ChangeRequest {
		t.Helper()
		if err := u.askRights(ctx, now); err != nil {
			t.Fatal(err)
		}
		var list cellv1.ChangeRequestList
		if err := c.List(ctx, &list); err != nil {
			t.Fatal(err)
		}
		return list.Items
	}
	if n := len(changes()); n != 0 {
		t.Fatalf("%d questions before the update", n)
	}
	// A machine that is about to restart comes first (E-1674).
	m := machine("m1", corev1.ConditionTrue)
	m.Annotations = map[string]string{cell.RestartAnnotation: strconv.FormatInt(now.Add(time.Minute).Unix(), 10)}
	if err := errors.Join(c.Create(ctx, m), u.Update(ctx, now)); err != nil || len(changes()) != 0 {
		t.Fatalf("an update starts while a machine restarts: %v", err)
	}
	now = now.Add(5 * time.Minute)
	if err := u.Update(ctx, now); err != nil {
		t.Fatal(err)
	}
	crs := changes()
	if len(crs) != 1 || crs[0].Labels[cell.LabelUpdateTo] != want || crs[0].Labels[cell.LabelUpdateForm] == "" {
		t.Fatalf("changes: %+v", crs)
	}
	if why := updatePolicy(&crs[0], false, app, now); why != "" {
		t.Fatalf("refused: %s", why)
	}
	next, _, err := crs[0].Spec.Next(app)
	if err != nil {
		t.Fatal(err)
	}
	if next.Version != want || len(next.Source.Image.Env) != len(entries[i].Spec.Source.Image.Env) || len(next.Backup.Hooks) != len(entries[i].Spec.Backup.Hooks) || len(next.Access.AppTools) != 0 {
		t.Errorf("the update makes %+v", next)
	}

	// It went through. The other app is asked for once it is there.
	crs[0].Status.Phase = cellv1.RunSucceeded
	if err := c.Status().Update(ctx, &crs[0]); err != nil {
		t.Fatal(err)
	}
	app.Spec = next
	if err := c.Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if n := len(changes()); n != 1 {
		t.Fatalf("%d changes though Office is not there", n)
	}
	if err := c.Create(ctx, office); err != nil {
		t.Fatal(err)
	}
	asked := func() *cellv1.ChangeRequest {
		for _, cr := range changes() {
			if cr.Labels[cell.LabelNewRights] != "" {
				return &cr
			}
		}
		return nil
	}
	ask := asked()
	if ask == nil || ask.Spec.Approval.Decision != "" || string(ask.Spec.Patch.Raw) != `{"access":{"appTools":[{"app":"office"}]}}` {
		t.Fatalf("asked: %+v", ask)
	}
	if want := "The version of Eigen HR that runs now could do more if you allow it: it uses Eigen Office in the name of the person who works with it."; ask.Spec.Reason != want {
		t.Errorf("reason: %s", ask.Spec.Reason)
	}
	if !cell.UpdateDue(app, "9.0.0", []cellv1.ChangeRequest{*ask}) {
		t.Error("the question holds up the next update")
	}
	ask.Spec.Approval.Decision = "Approved"
	if cell.UpdateDue(app, "9.0.0", []cellv1.ChangeRequest{*ask}) {
		t.Error("an update while the yes is carried out")
	}

	// A no stands. What is asked for no longer goes.
	ask.Spec.Approval.Decision = "Rejected"
	ask.Status.Phase = cellv1.RunRejected
	if err := c.Update(ctx, ask); err != nil {
		t.Fatal(err)
	}
	if n := len(changes()); n != 2 {
		t.Errorf("%d changes after a no", n)
	}
	old := ask.DeepCopy()
	old.ObjectMeta = metav1.ObjectMeta{Name: "rights-hr-older", Labels: ask.Labels}
	old.Spec.Approval.Decision, old.Status = "", cellv1.ChangeRequestStatus{Phase: cellv1.RunWaitingForApproval}
	if err := c.Create(ctx, old); err != nil {
		t.Fatal(err)
	}
	if n := len(changes()); n != 2 {
		t.Errorf("%d changes with one nobody needs any more", n)
	}
}

// A person's assistant takes how the catalog runs it by now, in the update
// window and without a new version; what its person set stays, and a form
// that rolled back or was undone does not come back (E-944).
func TestAssistantForm(t *testing.T) {
	ctx := context.Background()
	entries, err := catalog.Entries(catalog.FS)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(entries, func(e cellv1.App) bool { return e.Name == "hermes" })
	now := time.Date(2026, 12, 24, 2, 0, 0, 0, time.UTC)
	older := func(name string, edit func(*cellv1.App)) *cellv1.App {
		a := entries[i].DeepCopy()
		a.ObjectMeta = metav1.ObjectMeta{Name: name, UID: types.UID("u-" + name)}
		a.Spec.Owner, a.Spec.Title, a.Spec.Assistant = name, "Ada", &cellv1.AssistantSettings{QuietFrom: "21:00"}
		a.Spec.Needs.Volumes = nil // no backup needed here
		a.Spec.Source.Image.Files[0].Content = "the start script of an older release"
		a.Spec.Source.Image.Resources.Limits = corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("1Gi")}
		a.Status = cellv1.AppStatus{Phase: cellv1.PhaseReady}
		if edit != nil {
			edit(a)
		}
		return a
	}
	first := older("anna", nil)
	current := older("current", func(a *cellv1.App) { a.Spec.Source = *entries[i].Spec.Source.DeepCopy() })
	paused := older("paused", func(a *cellv1.App) { a.Status.Phase = cellv1.PhaseInstalling })
	behind := older("behind", func(a *cellv1.App) { a.Spec.Version = "1.0.1" })
	// The catalog runs it from another image of the same program by now, and
	// gave it a computer: without a new version, and with one.
	tag := func(a *cellv1.App) { a.Spec.Source.Image.Tag, a.Spec.Needs.Computer = "v{{ .app.version }}", nil }
	retagged := older("retagged", tag)
	both := older("both", func(a *cellv1.App) { tag(a); a.Spec.Version = "1.0.1" })
	// The room somebody gave one stays.
	current.Spec.Source.Image.Resources.Limits = corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("4Gi")}
	c := fakeClient(first, current, paused, behind, retagged, both)
	u := &Updater{Client: c, Reader: c, Catalog: catalog.FS}
	changes := func(at time.Time) map[string]*cellv1.ChangeRequest {
		t.Helper()
		if err := u.Update(ctx, at); err != nil {
			t.Fatal(err)
		}
		var list cellv1.ChangeRequestList
		if err := c.List(ctx, &list); err != nil {
			t.Fatal(err)
		}
		out := map[string]*cellv1.ChangeRequest{}
		for i := range list.Items {
			name := list.Items[i].Name // without what it brings
			out[name[:strings.LastIndex(name, "-20")+len("-20261224")]] = &list.Items[i]
		}
		return out
	}
	crs := changes(now)
	cr := crs["update-anna-20261224"]
	if len(crs) != 4 || cr == nil || crs["update-behind-20261224"] == nil {
		t.Fatalf("changes: %v", slices.Collect(maps.Keys(crs)))
	}
	if why := updatePolicy(cr, false, first, now); why != "" {
		t.Errorf("refused: %s", why)
	}
	// One that breaks minutes later goes back too (E-1052).
	if !slices.Equal(cr.Spec.Checks, []cellv1.Check{{Kind: "noRestarts", For: 600}}) {
		t.Errorf("checks %+v", cr.Spec.Checks)
	}
	spec := func(a *cellv1.App, cr *cellv1.ChangeRequest) cellv1.AppSpec {
		t.Helper()
		raw, err := json.Marshal(a.Spec)
		if err != nil {
			t.Fatal(err)
		}
		next, err := patched(raw, cr.Spec.Patch.Raw)
		if err != nil {
			t.Fatal(err)
		}
		return next
	}
	next := spec(first, cr)
	if !equality.Semantic.DeepEqual(next.Source, entries[i].Spec.Source) || next.Title != "Ada" || next.Assistant.QuietFrom != "21:00" || next.Version != first.Spec.Version {
		t.Errorf("after it: %+v", next)
	}
	for _, a := range []*cellv1.App{retagged, both} {
		cr := crs["update-"+a.Name+"-20261224"]
		if cr == nil {
			t.Fatalf("%s takes no update once the catalog tags its image otherwise", a.Name)
		}
		if why := updatePolicy(cr, false, a, now); why != "" {
			t.Errorf("%s refused: %s", a.Name, why)
		}
		if next := spec(a, cr); next.Version != entries[i].Spec.Version || !equality.Semantic.DeepEqual(next.Source, entries[i].Spec.Source) || next.Needs.Computer == nil {
			t.Errorf("%s after it: %s %s %v", a.Name, next.Version, next.Source.Image.Tag, next.Needs.Computer)
		}
	}
	// With a new version it comes along in one go.
	if next := spec(behind, crs["update-behind-20261224"]); next.Version != entries[i].Spec.Version || !equality.Semantic.DeepEqual(next.Source, entries[i].Spec.Source) {
		t.Errorf("with a new version: %s", next.Version)
	}

	// What failed waits for the next night, and what is new since does not
	// (E-1608): each is a change of its own, so each has its own backup.
	of := func(at time.Time) []string {
		t.Helper()
		if err := u.Update(ctx, at); err != nil {
			t.Fatal(err)
		}
		var list cellv1.ChangeRequestList
		if err := c.List(ctx, &list); err != nil {
			t.Fatal(err)
		}
		var names []string
		for i := range list.Items {
			if x := &list.Items[i]; x.Spec.App == "anna" {
				names = append(names, x.Name)
				x.Status.Phase = cellv1.RunFailed
				if err := c.Status().Update(ctx, x); err != nil {
					t.Fatal(err)
				}
			}
		}
		return names
	}
	of(now)
	if again := of(now.Add(10 * time.Minute)); len(again) != 1 {
		t.Errorf("one that failed runs again the same night: %v", again)
	}
	newer, err := catalog.Entries(catalog.FS)
	if err != nil {
		t.Fatal(err)
	}
	newer[i].Spec.Source.Image.Files[0].Content = "a start script that came later the same night"
	raw, err := yaml.Marshal(newer[i])
	if err != nil {
		t.Fatal(err)
	}
	u.Catalog = fstest.MapFS{"hermes/manifest.yaml": {Data: raw}}
	if both := of(now.Add(20 * time.Minute)); len(both) != 2 {
		t.Errorf("a newer one the same night: %v", both)
	}
	if next := of(now.Add(24 * time.Hour)); len(next) != 3 {
		t.Errorf("the night after: %v", next)
	}
	if n := len(updateName(strings.Repeat("a", 40), "20261224", raw)); n > 63 {
		t.Errorf("a name of %d letters is no label", n)
	}

	// A release of its program that went back holds up nothing else: the
	// catalog's form for the version it has comes all the same (E-1606).
	// One the catalog does not start new assistants with yet, whatever it has.
	ahead := entries[i].Spec.Version[:strings.LastIndex(entries[i].Spec.Version, ".")] + ".99"
	raw, err = json.Marshal(map[string]cell.Followed{"hermes": {LookedAt: now, Releases: []cell.Release{{Version: ahead, Digest: "sha256:" + cellv1.Digest(strings.Repeat("a", 64)), SeenAt: now.AddDate(0, 0, -9)}}}})
	if err != nil {
		t.Fatal(err)
	}
	released := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Releases}, Data: map[string]string{cell.ReleasesKey: string(raw)}}
	back := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "update-anna-20261223", Labels: map[string]string{cell.LabelUpdateTo: ahead, cell.LabelUpdateForm: cr.Labels[cell.LabelUpdateForm]}},
		Spec: cellv1.ChangeRequestSpec{App: "anna"}, Status: cellv1.ChangeRequestStatus{Phase: cellv1.RunRolledBack}}
	c = fakeClient(older("anna", nil), older("ahead", func(a *cellv1.App) { a.Spec.Version = ahead }), released, back)
	u = &Updater{Client: c, Reader: c, Catalog: catalog.FS}
	crs = changes(now)
	for _, name := range []string{"anna", "ahead"} {
		if cr := crs["update-"+name+"-20261224"]; cr == nil || cr.Labels[cell.LabelUpdateTo] != "" || cr.Labels[cell.LabelUpdateForm] == "" {
			t.Errorf("%s after a release that went back: %+v", name, cr)
		}
	}

	for phase, again := range map[cellv1.RunPhase]bool{cellv1.RunFailed: true, cellv1.RunRolledBack: false, cellv1.RunSucceeded: false, cellv1.RunRunning: false} {
		past := cr.DeepCopy()
		past.Status.Phase = phase
		if got := cell.FormUpdate(first, nil, entries, []cellv1.ChangeRequest{*past}) != nil; got != again {
			t.Errorf("after one that is %s: again %v", phase, got)
		}
	}
}
