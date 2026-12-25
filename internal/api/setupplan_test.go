package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/capability"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/room"
)

func shelfOf(apps ...string) []cellv1.App {
	var out []cellv1.App
	for _, a := range apps {
		f := strings.Fields(a) // name, memory, jobs
		out = append(out, cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: f[0], Annotations: map[string]string{cellv1.AnnotationCapabilities: f[2]}},
			Spec: cellv1.AppSpec{Title: f[0], Source: cellv1.Source{Image: &cellv1.ImageSource{Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse(f[1])}}}}}})
	}
	return out
}

// roomOf is one machine of 8 GB with so many bytes free.
func roomOf(free int64) *room.Machines {
	n := corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "m1"}, Status: corev1.NodeStatus{Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}}}}
	return room.Of([]corev1.Node{n}, nil, []cell.MachineRoom{{Name: "m1", Memory: 8 << 30, Requested: 8<<30 - free}}, nil)
}

// The plan is the fewest apps that do the jobs, the smaller one among
// equals; what does not fit and what nobody can do is said.
func TestSetupPlanOf(t *testing.T) {
	shelf := shelfOf("drive 512Mi file-storage,calendar", "suite 1Gi file-storage,office-editing", "board 64Mi projects", "tasks 128Mi projects", "pad 64Mi notes")
	show := func(p setupPlan) string {
		var out []string
		for _, a := range p.Apps {
			var jobs []string
			for _, n := range a.For {
				jobs = append(jobs, n.Because+":"+n.Capability)
			}
			fits := ""
			if !a.Fits {
				fits = "!"
			}
			out = append(out, a.Name+fits+"("+strings.Join(jobs, ",")+")")
		}
		for _, g := range p.Gaps {
			out = append(out, "-"+g.Capability)
		}
		return strings.Join(out, " ")
	}
	for _, c := range []struct {
		about  string
		more   []capability.Need
		picked []string
		free   int64
		want   string
	}{
		{"", nil, nil, 4 << 30, "drive(basic:file-storage,basic:calendar) board(basic:projects) suite(basic:office-editing)"},
		{"", nil, nil, 1 << 30, "drive(basic:file-storage,basic:calendar) board(basic:projects) suite!(basic:office-editing)"},
		{"We share files and write invoices", nil, nil, 4 << 30, "drive(said:file-storage) -invoices"},
		// No app is made for pictures alone: they lie with the files.
		{"Fotos und Angebote", nil, nil, 4 << 30, "drive(said:photos) -invoices"},
		{"We write invoices", nil, nil, 4 << 30, "drive(basic:file-storage,basic:calendar) board(basic:projects) suite(basic:office-editing) -invoices"},
		{"We are carpenters and lose track of tasks", nil, []string{"notes"}, 4 << 30, "board(said:projects) pad(picked:notes) drive(trade:file-storage,trade:calendar)"},
		// The model only adds: what the page named while they typed stays, and
		// a job it names twice is there once.
		{"We are carpenters", []capability.Need{{ID: "file-storage", Words: []string{"files"}}, {ID: "wiki", Words: []string{"rules"}}, {ID: "wiki"}, {ID: "office-editing", Trade: true}}, nil, 4 << 30,
			"drive(trade:file-storage,trade:calendar) board(trade:projects) suite(trade:office-editing) -wiki"},
		{"We do things", []capability.Need{{ID: "notes", Words: []string{"things"}}}, nil, 4 << 30, "pad(said:notes)"},
	} {
		if got := show(planOf(shelf, capability.Needs(c.about), c.more, c.picked, roomOf(c.free))); got != c.want {
			t.Errorf("%q\n got %s\nwant %s", c.about, got, c.want)
		}
	}
}

// What the cell does itself is no gap, and its services go with the apps by
// rule (E-792): the malware scan where files come in, voice input where it
// has room, nothing an admin switched off.
func TestSetupPlanServices(t *testing.T) {
	p := planOf(shelfOf("drive 512Mi file-storage"), capability.Needs("We share files, need mail and write invoices"), nil, nil, roomOf(4<<30))
	if len(p.Own) != 1 || p.Own[0].Capability != "mail" || p.Own[0].Says == "" || len(p.Gaps) != 1 || p.Gaps[0].Capability != "invoices" {
		t.Errorf("own %v, gaps %v", p.Own, p.Gaps)
	}
	extras := []extraView{{Name: cell.MalwareScan, Mode: "auto", Phase: cell.ScanPhaseIdle, Need: 1536 << 20}, {Name: cell.VoiceInput, Mode: "auto", Phase: cell.ScanPhaseIdle, Need: 1 << 30}, {Name: cell.ReadAloud, Mode: "auto", Phase: cell.ScanPhaseIdle, Need: 256 << 20}}
	files := []planApp{{Name: "drive", scans: true}}
	for _, c := range []struct {
		apps []planApp
		off  string
		// chosen: an admin switched it off; else nobody asked for it yet.
		chosen bool
		free   int64 // beside the apps; a fifth of the 8 GB stays free
		want   string
	}{
		{files, "", false, 6 << 30, "malware-scan+ voice-input+ read-aloud"},
		{files, "", false, 4 << 30, "malware-scan+ voice-input! read-aloud"},
		{files, "", false, 2 << 30, "malware-scan+! voice-input! read-aloud"},
		{files, "", false, 1 << 30, "malware-scan+! voice-input! read-aloud!"},
		{files, cell.VoiceInput, true, 6 << 30, "malware-scan+ voice-input read-aloud"},
		{files, cell.VoiceInput, false, 6 << 30, "malware-scan+ voice-input+ read-aloud"},
		{[]planApp{{Name: "board"}}, "", false, 4 << 30, "voice-input+ read-aloud"},
	} {
		var out []string
		all := slices.Clone(extras)
		for i := range all {
			if all[i].Name == c.off {
				all[i].Mode, all[i].Chosen = cell.ScanOff, c.chosen
			}
		}
		for _, v := range servicesOf(c.apps, all, roomOf(c.free)) {
			s := v.Name
			if v.Recommended {
				s += "+"
			}
			if !v.Fits {
				s += "!"
			}
			out = append(out, s)
		}
		if got := strings.Join(out, " "); got != c.want {
			t.Errorf("free %d, off %q\n got %s\nwant %s", c.free, c.off, got, c.want)
		}
	}
}

// The rule reads what the company says; the cell's fast model reads it too
// once there is one, and its words count only where the text has them.
func TestSetupPlan(t *testing.T) {
	h := newHarness(t, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: cellSetup}})
	h.server.Catalog = fstest.MapFS{"drive/manifest.yaml": {Data: []byte("apiVersion: cell.internal/v1alpha1\nkind: App\nmetadata:\n  name: drive\n  annotations:\n    cell.internal/capabilities: file-storage, calendar, wiki\nspec:\n  title: Drive\n  version: \"1\"\n  source:\n    image: {repository: example/drive}\n")}}
	about := "We build houses and share plans."
	code, body := h.do("POST", "/v0/setup/plan", "admin", map[string]any{"about": about})
	if code != 200 || field(body, "read") != "rule" || field(body, "guess") != false || len(field(body, "apps").([]any)) == 0 {
		t.Fatalf("%d %v", code, body)
	}
	if code, _ = h.do("POST", "/v0/setup/plan", "agent", map[string]any{}); code != 403 {
		t.Errorf("agent: %d", code)
	}
	if code, _ = h.do("POST", "/v0/setup/plan", "admin", map[string]any{"jobs": []string{"magic"}}); code != 400 {
		t.Errorf("unknown job: %d", code)
	}

	var asked string
	names := `{"id":"wiki","words":["SHARE PLANS","made up"]},{"id":"nonsense","words":[]},{"id":"calendar","words":[]}`
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Model string `json:"model"`
		}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &in)
		asked = in.Model
		answer, _ := json.Marshal("Here:\n```json\n" + `{"jobs":[` + names + `]}` + "\n```")
		_, _ = fmt.Fprintf(w, `{"choices":[{"message":{"content":%s}}]}`, answer)
	}))
	defer gateway.Close()
	h.server.Models = gateway.URL
	view, _ := json.Marshal(cell.ModelsView{Configured: true, Providers: []cell.ProviderView{{Name: "acme", Provider: "openai", Model: "big", Fast: "small"}}})
	if err := h.kube.Create(t.Context(), &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: cell.ModelsStatus}, Data: map[string]string{cell.ModelsStatusKey: string(view)}}); err != nil {
		t.Fatal(err)
	}
	if _, body = h.do("POST", "/v0/setup/plan", "admin", map[string]any{"about": about, "quick": true}); field(body, "read") != "rule" || asked != "" {
		t.Errorf("quick asks no model: %v, asked %q", field(body, "read"), asked)
	}
	_, body = h.do("POST", "/v0/setup/plan", "admin", map[string]any{"about": about})
	said, _ := json.Marshal(field(body, "apps"))
	if field(body, "read") != "model" || asked != "acme/small" || !strings.Contains(string(said), `"share plans"`) || strings.Contains(string(said), "made up") {
		t.Errorf("read %v with %q: %s", field(body, "read"), asked, said)
	}
	// What the page names while they type is in the plan the model reads too.
	names = `{"id":"wiki","words":["bread"]}`
	bakes := "We bake bread."
	_, body = h.do("POST", "/v0/setup/plan", "admin", map[string]any{"about": bakes, "quick": true})
	quick := field(field(body, "apps").([]any)[0], "for").([]any)
	_, body = h.do("POST", "/v0/setup/plan", "admin", map[string]any{"about": bakes})
	if all := field(field(body, "apps").([]any)[0], "for").([]any); field(body, "read") != "model" || len(quick) == 0 || len(all) != len(quick)+1 {
		t.Errorf("typed %v, planned %v", quick, all)
	}
	// A model that names only what no app does leaves nobody without one.
	names = `{"id":"erp","words":["sell"]},{"id":"absences","words":[]}`
	for about, because := range map[string]string{"Wir backen nachts Brot und verkaufen es in drei Filialen.": "trade", "We do things and sell them.": "basic"} {
		_, body = h.do("POST", "/v0/setup/plan", "admin", map[string]any{"about": about})
		if said, _ = json.Marshal(field(body, "apps")); field(body, "read") != "model" || !strings.Contains(string(said), `"because":"`+because+`"`) {
			t.Errorf("%q: read %v: %s", about, field(body, "read"), said)
		}
	}
	gateway.Close()
	if code, body = h.do("POST", "/v0/setup/plan", "admin", map[string]any{"about": about}); code != 200 || field(body, "read") != "rule" {
		t.Errorf("without an answer the rule's reading stands: %d %v", code, body)
	}
}

// Where the company's mail is today, by the mail servers of its domain.
func TestSetupFindsTheMail(t *testing.T) {
	h := newHarness(t, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: cellSetup}})
	id := h.server.Identity.(*fakeIdentity)
	for domain, want := range map[string]string{"a.de": "Microsoft 365 smtp.office365.com:587", "b.de": "mx.b.de :0", "c.de": "", "notgoogle.de": "mx.notgoogle.com :0"} {
		h.server.DNS = fakeDNS{"mx:a.de": {"a-de.mail.protection.outlook.com."}, "mx:b.de": {"mx.b.de."}, "mx:notgoogle.de": {"mx.notgoogle.com."}}
		u := id.users["admin-user"]
		u.Email = "anna@" + domain
		id.users["admin-user"] = u
		_, body := h.do("GET", "/v0/setup", "admin", nil)
		got := ""
		for _, x := range field(body, "steps").([]any) {
			if f := field(x, "found"); f != nil {
				server, port := field(f, "server"), field(f, "port")
				if server == nil {
					server, port = "", 0
				}
				got = fmt.Sprintf("%v %v:%v", field(f, "at"), server, port)
			}
		}
		if got != want {
			t.Errorf("%s: %q, want %q", domain, got, want)
		}
	}
	id.setMail(keycloak.Mail{Host: "smtp.example.org", From: "it@example.org"})
	if _, body := h.do("GET", "/v0/setup", "admin", nil); strings.Contains(fmt.Sprint(body), "found") {
		t.Error("looked although mail goes out already")
	}
}
