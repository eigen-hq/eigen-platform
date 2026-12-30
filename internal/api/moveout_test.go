package api

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The plan walks from the final export to the end of this cell, and says
// what it costs in the cell's own numbers (E-616).
func TestMoveOutPlan(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	done := metav1.NewTime(now.Add(-2 * time.Hour))
	began := metav1.NewTime(done.Add(-40 * time.Minute))
	export := &cellv1.Export{ObjectMeta: metav1.ObjectMeta{CreationTimestamp: began}, Spec: cellv1.ExportSpec{Folder: "acme.example-2026-12-21-0920"}, Status: cellv1.ExportStatus{
		Phase: cellv1.RunCompleted, StartedAt: &began, CompletedAt: &done,
		Apps:  []cellv1.ExportedApp{{Name: "nextcloud", Bytes: 30 << 30}, {Name: "memos", Bytes: 1 << 20}},
		Parts: []cellv1.ExportPart{{Name: "people", Count: 12}, {Name: "mail", Count: 11, Bytes: 2 << 30}},
	}}
	ids := func(p moveOutPlan) (out []string) {
		for _, s := range p.Steps {
			out = append(out, s.ID+":"+s.State)
		}
		return out
	}
	step := func(p moveOutPlan, id string) moveOutStep {
		return p.Steps[slices.IndexFunc(p.Steps, func(s moveOutStep) bool { return s.ID == id })]
	}

	// A company with its own domain moves to a new server.
	p := outPlan(outFacts{byHand: true, domain: "acme.example", mail: "acme.example", paused: began.Time, export: export, apps: 5, people: 3,
		machines: []string{"office-box", "server-1"}, installer: "https://get.example", now: now})
	if want := []string{"export:done", "server:next", "address:later", "install:later", "bring:later", "end:later"}; !slices.Equal(ids(p), want) {
		t.Errorf("steps %v, want %v", ids(p), want)
	}
	if p.Takes.Apps != 2 || p.Takes.People != 12 || p.Takes.Mailboxes != 11 || p.Takes.Bytes != 32<<30+1<<20 {
		t.Errorf("takes %+v: the export's numbers, not the cell's", p.Takes)
	}
	// 40 minutes of export, 20 of installation, 2 plus 32 GiB at 30 MiB/s.
	if bring := step(p, "bring").Minutes; p.Quiet != 40+20+bring || bring != 2+18 {
		t.Errorf("quiet %d, bring %d", p.Quiet, bring)
	}
	if c := step(p, "install").Command; c != "curl -fsSL https://get.example | CELL_DOMAIN=acme.example bash" {
		t.Errorf("install %q", c)
	}
	if e := step(p, "end"); e.Command != "sudo cell-remove --purge" || !slices.Equal(e.Machines, []string{"server-1"}) || !strings.Contains(e.Says, "machines that joined") {
		t.Errorf("end %+v", e)
	}
	if n := strings.Join(p.Notice, " "); !strings.Contains(n, "about 1 hour 20 minutes") || !strings.Contains(n, "12 people") || strings.Contains(n, "waits at the sender") {
		t.Errorf("notice %q", n)
	}
	if p.MailPaused == nil || !p.MailPaused.Equal(began.Time) || !strings.Contains(step(p, "export").Says, "take mail again") {
		t.Errorf("paused %v, export %q: the plan says that mail waits, and the way back", p.MailPaused, step(p, "export").Says)
	}
	// An export from before the pause lacks the mail that came since.
	p = outPlan(outFacts{byHand: true, domain: "acme.example", mail: "acme.example", export: export, installer: "https://get.example", now: now})
	if p.Steps[0].State != "next" || p.MailPaused != nil {
		t.Errorf("export %+v: without the pause it is no final one", p.Steps[0])
	}

	// A hosted cell with a name from the naming service: the name moves
	// with names.env, and the plan ends at the host.
	p = outPlan(outFacts{domain: "acme-x1y2z3.cells.example", named: true, plan: &planView{Name: "Example Hosting", URL: "https://example.com/account"},
		export: export, machines: []string{"server-1"}, installer: "https://get.example", now: now.Add(48 * time.Hour)})
	if want := []string{"export:next", "server:later", "address:later", "install:later", "bring:later", "plan:later"}; !slices.Equal(ids(p), want) {
		t.Errorf("steps %v, want %v: an export of two days ago is no final one, and the host ends its own servers", ids(p), want)
	}
	if a := step(p, "address"); a.Command != "sudo install -D -m 600 names.env /etc/cell/names.env" || step(p, "install").Command != "curl -fsSL https://get.example | bash" {
		t.Errorf("address %+v, install %q", a, step(p, "install").Command)
	}
	// The host's own storage ends with the plan: a target of the company's
	// own comes before the export (E-651).
	p = outPlan(outFacts{domain: "acme.example", plan: &planView{Name: "Example Hosting", URL: "https://example.com/account"}, hostsTo: true, now: now})
	if want := []string{"target:next", "export:later", "server:later", "address:later", "install:later", "bring:later", "plan:later"}; !slices.Equal(ids(p), want) ||
		!strings.Contains(p.Risks[0], "lost with your plan at Example Hosting") {
		t.Errorf("steps %v, want %v, risks %q", ids(p), want, p.Risks)
	}
	p = outPlan(outFacts{byHand: true, domain: "acme-x1y2z3.cells.example", named: true, export: export, now: now})
	if a := step(p, "address"); !strings.Contains(a.Says, "this one leaves it alone") || slices.ContainsFunc(p.Risks, func(r string) bool { return strings.Contains(r, "points its name back") }) {
		t.Errorf("address %q, risks %q: the name does not come back", a.Says, p.Risks)
	}

	// Leaving, before any export: the export measures the time, mail goes
	// elsewhere first, and a newer export that failed is named.
	p = outPlan(outFacts{leave: true, domain: "acme.example", mail: "acme.example", people: 3, apps: 4, failed: []string{"Paperless-ngx"},
		machines: []string{"server-1"}, now: now})
	if want := []string{"export:next", "keep:later", "mail:later", "end:later"}; !slices.Equal(ids(p), want) {
		t.Errorf("steps %v, want %v", ids(p), want)
	}
	if p.Quiet != 0 || p.Takes.Apps != 4 || p.Takes.People != 3 || p.Takes.Export != nil {
		t.Errorf("before an export: quiet %d, takes %+v", p.Quiet, p.Takes)
	}
	if r := strings.Join(p.Risks, " "); !strings.Contains(r, "Nobody can undo it") || !strings.Contains(r, "Paperless-ngx") {
		t.Errorf("risks %q", r)
	}
}

// Only what the newest export lacks is missing from it: not what the one
// before lacked, and nothing when it failed at something other than an app.
func TestMoveOutNewestExport(t *testing.T) {
	export := func(name string, day int, failed string) *cellv1.Export {
		at := metav1.NewTime(time.Date(2026, 12, day, 12, 0, 0, 0, time.UTC))
		x := &cellv1.Export{ObjectMeta: metav1.ObjectMeta{Name: name, CreationTimestamp: at}, Status: cellv1.ExportStatus{Phase: cellv1.RunFailed, CompletedAt: &at}}
		for _, a := range []string{"Files", "Wiki"} {
			p := cellv1.RunCompleted
			if a == failed {
				p = cellv1.RunFailed
			}
			x.Status.Apps = append(x.Status.Apps, cellv1.ExportedApp{Name: strings.ToLower(a), Title: a, Phase: p})
		}
		return x
	}
	for failed, want := range map[string][]string{"Files": {"Files"}, "": nil} {
		h := newHarness(t, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"}, Data: map[string]string{"domain": "example.org"}},
			export("before", 20, "Wiki"), export("newest", 21, failed))
		f, err := h.server.outFacts(t.Context(), "move")
		if err != nil || !slices.Equal(f.failed, want) {
			t.Errorf("the newest export lacks %q: said %q, %v", failed, f.failed, err)
		}
	}
}

// An admin takes the cell's name along as the file the installer reads; no
// one else gets it, and a domain of the company's own has none (E-651).
func TestMoveOutName(t *testing.T) {
	names := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.NamesSecretNamespace, Name: cell.NamesSecret},
		Data: map[string][]byte{"url": []byte("https://names.example"), "label": []byte("acme-x1y2z3"), "token": []byte("t0ken")}}
	h := newHarness(t, names, config("cell-config", map[string]string{"domain": "acme.example"}))
	if code, _ := h.do("POST", "/v0/move-out/name", "viewer", nil); code != 403 {
		t.Errorf("not an admin: %d", code)
	}
	code, body := h.do("POST", "/v0/move-out/name", "admin", nil)
	if code != 409 {
		t.Errorf("a domain of its own: %d %v", code, body)
	}
	cm := config("cell-config", map[string]string{"domain": "acme-x1y2z3.cells.example", "wildcard": "true"})
	h = newHarness(t, names, cm)
	code, body = h.do("POST", "/v0/move-out/name", "admin", nil)
	if want := "CELL_NAMES_URL=https://names.example\nCELL_NAMES_LABEL=acme-x1y2z3\nCELL_NAMES_DOMAIN=" + cm.Data["domain"] + "\nCELL_NAMES_TOKEN=t0ken\n"; code != 200 || field(body, "file") != want {
		t.Errorf("the name: %d %v, want %q", code, body, want)
	}
	// An assistant gets a link its person opens, never the token.
	h.server.Domain = "cell.test"
	if code, body = h.do("POST", "/v0/operations/moveOutName", "assistant", map[string]any{}); code != 202 || field(body, "link") == nil || strings.Contains(fmt.Sprint(body), "t0ken") {
		t.Errorf("an assistant: %d %v", code, body)
	}
}
