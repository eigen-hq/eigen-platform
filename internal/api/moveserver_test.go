package api

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/dnszone"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
)

// An admin starts the move once somebody has the page with the code, watches
// it and calls it off (E-1862).
func TestMoveToNewServer(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t, config(cell.MoveOut, nil), config(cell.CellEnd, nil), config(cell.BackupSettings, nil),
		config("cell-config", map[string]string{"domain": "example.org", "address": "192.0.2.1", "tls": "acme", "appsDomain": "example-apps.com"}),
		config(cell.OwnMail, map[string]string{"domain": "example.org", "address": "192.0.2.1", "selector": "mail", "dkim": "KEY"}))
	h.server.Mailboxes = &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{}}
	h.server.DNS = fakeDNS{
		"host:cell-move-check.example.org": {"192.0.2.1"}, "host:console.example.org": {"192.0.2.1"}, "host:cell-move-check.console.example.org": {"192.0.2.1"},
		"host:mail.example.org": {"192.0.2.1"}, "host:www.example.org": {"198.51.100.9"},
		"host:start.example.org": {"192.0.2.1"}, "host:cell-move-check.example-apps.com": {"192.0.2.1"}, "example.org": {"v=spf1 ip4:192.0.2.1 include:x.example -all"},
	}
	data := func() map[string]string {
		t.Helper()
		var cm corev1.ConfigMap
		if err := h.kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.MoveOut}, &cm); err != nil {
			t.Fatal(err)
		}
		return cm.Data
	}
	set := func(d map[string]any) {
		t.Helper()
		if err := h.server.patchConfig(ctx, cell.MoveOut, d); err != nil {
			t.Fatal(err)
		}
	}
	start := map[string]any{"domain": "example.org"}
	if code, body := h.do("POST", "/v0/move-out", "admin", start); code != 409 || !strings.Contains(fmt.Sprint(body), "no place for backups") {
		t.Errorf("without backups: %d %v", code, body)
	}
	for _, o := range []client.Object{config(cell.BackupTargetStatus, map[string]string{cell.BackupTargetStatusKey: `{"configured":true,"where":"s3.example"}`}),
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.BackupTargetSecret}, Data: map[string][]byte{"password": []byte("k"), "root": []byte("r")}}} {
		if err := h.kube.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
	}
	if code, body := h.do("POST", "/v0/move-out", "admin", start); code != 409 || field(body, "code") != "no-emergency-sheet" {
		t.Errorf("without the page: %d %v", code, body)
	}
	pageStep := func() string {
		t.Helper()
		f, err := h.server.outFacts(ctx, "move")
		if err != nil {
			t.Fatal(err)
		}
		p := outPlan(f)
		return p.Steps[slices.IndexFunc(p.Steps, func(s moveOutStep) bool { return s.ID == "sheet" })].State
	}
	// The sheet for a lost cell is not the page for a move.
	if code, _ := h.do("POST", "/v0/emergency-sheet", "admin", nil); code != 200 || pageStep() != "next" {
		t.Errorf("with the emergency sheet alone: %d, the page is %s", code, pageStep())
	}
	if code, body := h.do("POST", "/v0/move-out", "admin", start); code != 409 || field(body, "code") != "no-emergency-sheet" {
		t.Errorf("with the emergency sheet alone: %d %v", code, body)
	}
	for _, n := range []*corev1.Node{{ObjectMeta: metav1.ObjectMeta{Name: "box-1", Labels: map[string]string{"node-role.kubernetes.io/control-plane": "true"}}}, {ObjectMeta: metav1.ObjectMeta{Name: "box-2"}}} {
		if err := h.kube.Create(ctx, n); err != nil {
			t.Fatal(err)
		}
	}
	_, sheet := h.do("POST", "/v0/emergency-sheet?for=move", "admin", nil)
	if pageStep() != "done" {
		t.Error("the page is saved")
	}
	// Another DNS entry that leads here is not on it.
	dns := h.server.DNS.(fakeDNS)
	dns["host:auth.example.org"] = []string{"192.0.2.1"}
	if code, body := h.do("POST", "/v0/move-out", "admin", start); code != 409 || !strings.Contains(fmt.Sprint(body), "out of date") || pageStep() != "next" {
		t.Errorf("with an entry more: %d %v", code, body)
	}
	delete(dns, "host:auth.example.org")
	// One that does not answer just now changes nothing.
	mailHost := dns["host:mail.example.org"]
	delete(dns, "host:mail.example.org")
	if pageStep() != "done" {
		t.Error("with an entry less the page still does")
	}
	dns["host:mail.example.org"] = mailHost
	r, _ := sheet.(string)
	for _, want := range []string{"Your move to a new server", "<b>box-2</b>", "mail.example.org", "include:x.example", "sudo cell-remove --purge", "instead"} {
		if !strings.Contains(r, want) {
			t.Errorf("the page has no %q", want)
		}
	}
	for _, in := range []map[string]any{{"domain": "other.example"}, {"domain": "example.org", "address": "192.0.2.1"}, {"domain": "example.org", "address": "new"}} {
		if code, body := h.do("POST", "/v0/move-out", "admin", in); code != 400 || data()[cell.MoveAt] != "" {
			t.Errorf("%v: %d %v", in, code, body)
		}
	}
	// Only the entries that lead here: the wildcard, the one of people's own
	// apps, those of the mail server and the start page beside it, and who may
	// send.
	f, err := h.server.outFacts(ctx, "move")
	if err != nil {
		t.Fatal(err)
	}
	var entries []string
	for _, e := range f.entries {
		entries = append(entries, e.Type+" "+e.Name)
	}
	if want := []string{"A *.example.org", "A *.example-apps.com", "A mail.example.org", "A start.example.org", "TXT example.org"}; !slices.Equal(entries, want) {
		t.Errorf("entries %v, want %v", entries, want)
	}
	if code, body := h.do("DELETE", "/v0/move-out", "admin", nil); code != 409 {
		t.Errorf("nothing to call off: %d %v", code, body)
	}
	code, body := h.do("POST", "/v0/move-out", "admin", start)
	if code != 202 || field(field(body, "run"), "step") != "apps" || data()[cell.MoveBy] != "admin-user" {
		t.Fatalf("the start: %d %v", code, body)
	}
	if code, _ := h.do("POST", "/v0/move-out", "admin", start); code != 409 {
		t.Errorf("twice: %d", code)
	}
	set(map[string]any{cell.MoveStep: cell.MoveDoors, cell.MoveQuiet: "2026-12-30T10:00:00Z"})
	if code, _ := h.do("DELETE", "/v0/move-out", "admin", nil); code != 200 || data()[cell.MoveStop] == "" {
		t.Errorf("called off: %d %v", code, data())
	}
	set(map[string]any{cell.MoveAt: nil, cell.MoveStop: nil, cell.MoveStep: nil, cell.MoveQuiet: nil}) // as the operator does
	set(map[string]any{cell.MoveAt: "2026-12-30T10:00:00Z", cell.MoveStep: cell.MoveStops})
	if code, _ := h.do("DELETE", "/v0/move-out", "admin", nil); code != 409 {
		t.Errorf("too late to stop: %d", code)
	}
}

// The plan of a move names what to rent, and each step's turn.
func TestMovePlan(t *testing.T) {
	ids := func(p moveOutPlan) (out []string) {
		for _, s := range p.Steps {
			out = append(out, s.ID+":"+s.State)
		}
		return out
	}
	f := outFacts{domain: "example.org", mail: "example.org", mailHost: "mail.example.org", needs: moveSize{Memory: 16, Disk: 80}, machines: []string{"z-box", "server-1"}, installer: "https://get.example"}
	for _, c := range []struct {
		target, sheet, moves bool
		tell                 int
		told                 bool
		want                 string
	}{
		{want: "target:next server:later sheet:later go:later address:later install:later end:later"},
		{target: true, want: "server:next sheet:next go:later address:later install:later end:later"},
		{target: true, tell: 2, want: "server:next sheet:next tell:next go:later address:later install:later end:later"},
		{target: true, sheet: true, tell: 2, told: true, want: "server:next sheet:done tell:done go:next address:later install:later end:later"},
		{target: true, sheet: true, want: "server:next sheet:done go:next address:later install:later end:later"},
		{target: true, sheet: true, moves: true, want: "server:done sheet:done go:next address:later install:later end:later"},
	} {
		f.target, f.sheet, f.run, f.tell, f.told = c.target, c.sheet, nil, c.tell, nil
		if c.told {
			f.told = &moveTold{}
		}
		if c.moves {
			f.run = readOutRun(map[string]string{cell.MoveAt: "2026-12-30T10:00:00Z"})
		}
		if got := strings.Join(ids(outPlan(f)), " "); got != c.want {
			t.Errorf("%+v: %s, want %s", c, got, c.want)
		}
	}
	f.named = true
	if p := outPlan(f); slices.ContainsFunc(p.Steps, func(s moveOutStep) bool { return s.ID == "address" }) || p.For != "move" || !strings.Contains(p.Steps[0].Says, "reverse DNS to mail.example.org") || p.Steps[0].ReverseDNS != "mail.example.org" {
		t.Errorf("a name of the naming service moves by itself: %+v", p)
	}
	node := func(gb string) corev1.Node {
		return corev1.Node{Status: corev1.NodeStatus{Capacity: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse(gb)}}}
	}
	if got := newServerSize([]corev1.Node{node("15900Mi")}, 9e9, 91e9); got != (moveSize{16, 100}) {
		t.Errorf("one machine: %+v", got)
	}
	if got := newServerSize([]corev1.Node{node("8Gi"), node("8Gi")}, 14e9, 20e9); got != (moveSize{24, 80}) {
		t.Errorf("two become one: %+v", got)
	}
}

// The page promises to change only what the cell changes by itself, also where
// it could reach the zone.
func TestMoveEntriesByItself(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t, config("cell-config", map[string]string{"domain": "example.org", "address": "192.0.2.1", "tls": "acme", "appsDomain": "example-apps.com"}),
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: dnszone.ZonesSecret}, Data: map[string][]byte{"zones.json": []byte(`[{"zone":"example-apps.com","server":"ns.example:53"},{"zone":"example.org","server":"ns.example:53"}]`)}})
	h.server.DNS = fakeDNS{"host:cell-move-check.example.org": {"192.0.2.1"}, "host:cell-move-check.example-apps.com": {"192.0.2.1"}, "host:start.example.org": {"192.0.2.1"}}
	cfg, err := cell.LoadConfig(ctx, h.kube)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := h.server.moveEntries(ctx, cfg, "")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Name+"="+e.Zone)
	}
	if want := []string{"*.example-apps.com=", "start.example.org=", "*.example.org=example.org"}; !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}

// In its own zone too the cell changes only what it set or owns, and only the
// IPv4 address: the page must not promise the rest.
func TestMoveEntriesLeftToThePerson(t *testing.T) {
	ctx := context.Background()
	own := func(name, domain string) *cellv1.App {
		return &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.AppSpec{Access: cellv1.Access{Domain: domain}},
			Status: cellv1.AppStatus{Domain: &cellv1.DomainStatus{Name: domain, Record: &cellv1.DNSRecord{Type: "A", Value: "192.0.2.1"}}}}
	}
	h := newHarness(t, config("cell-config", map[string]string{"domain": "example.org", "address": "192.0.2.1", "address6": "2001:db8::1", "tls": "acme"}),
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: dnszone.ZonesSecret}, Data: map[string][]byte{"zones.json": []byte(`[{"zone":"example.org","server":"ns.example:53"},{"zone":"example.com","server":"ns.example:53"}]`)}},
		config(dnszone.StatusConfigMap, map[string]string{"managed.json": `[{"type":"A","name":"shop.example.com"}]`}),
		own("shop", "shop.example.com"), own("wiki", "wiki.example.com"))
	h.server.DNS = fakeDNS{
		"host:cell-move-check.example.org": {"192.0.2.1", "2001:db8::1"},
		"host:shop.example.com":            {"192.0.2.1"},
		"host:wiki.example.com":            {"192.0.2.1"},
		"example.org":                      {"v=spf1 ip4:192.0.2.1 -all"},
	}
	cfg, err := cell.LoadConfig(ctx, h.kube)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := h.server.moveEntries(ctx, cfg, "example.org")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Type+" "+e.Name+"="+e.Zone)
	}
	slices.Sort(got)
	if want := []string{"A *.example.org=example.org", "A shop.example.com=example.com", "A wiki.example.com=", "AAAA *.example.org=", "TXT example.org="}; !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}
