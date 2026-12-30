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

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
)

// An admin starts the move once somebody has the page with the code, watches
// it and calls it off; mail waits only while the doors are shut (E-1862).
func TestMoveToNewServer(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t, config(cell.MoveOut, nil), config(cell.CellEnd, nil), config(cell.BackupSettings, nil),
		config("cell-config", map[string]string{"domain": "example.org", "address": "192.0.2.1", "tls": "acme"}),
		config(cell.OwnMail, map[string]string{"domain": "example.org", "address": "192.0.2.1", "selector": "mail", "dkim": "KEY"}))
	h.server.Mailboxes = &fakeMailboxes{boxes: map[string]*stalwart.Mailbox{}}
	h.server.DNS = fakeDNS{
		"host:cell-move-check.example.org": {"192.0.2.1"}, "host:console.example.org": {"192.0.2.1"}, "host:cell-move-check.console.example.org": {"192.0.2.1"},
		"host:mail.example.org": {"192.0.2.1"}, "host:www.example.org": {"198.51.100.9"}, "example.org": {"v=spf1 ip4:192.0.2.1 include:x.example -all"},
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
	paused := func() bool {
		t.Helper()
		if err := h.server.followMoveOut(ctx); err != nil {
			t.Fatal(err)
		}
		o, err := h.server.ownMail(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return !o.paused.IsZero()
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
	_, sheet := h.do("POST", "/v0/emergency-sheet?for=move", "admin", nil)
	r, _ := sheet.(string)
	for _, want := range []string{"Your move to a new server", "mail.example.org", "include:x.example", "sudo cell-remove --purge", "instead"} {
		if !strings.Contains(r, want) {
			t.Errorf("the page has no %q", want)
		}
	}
	for _, in := range []map[string]any{{"domain": "other.example"}, {"domain": "example.org", "address": "192.0.2.1"}, {"domain": "example.org", "address": "new"}} {
		if code, body := h.do("POST", "/v0/move-out", "admin", in); code != 400 || data()[cell.MoveAt] != "" {
			t.Errorf("%v: %d %v", in, code, body)
		}
	}
	// Only the entries that lead here: the wildcard, the one of the mail server
	// beside it, and who may send.
	f, err := h.server.outFacts(ctx, "move")
	if err != nil {
		t.Fatal(err)
	}
	var entries []string
	for _, e := range f.entries {
		entries = append(entries, e.Type+" "+e.Name)
	}
	if want := []string{"A *.example.org", "A mail.example.org", "TXT example.org"}; !slices.Equal(entries, want) {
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
	if paused() {
		t.Error("mail waits while everyone still works")
	}
	set(map[string]any{cell.MoveStep: cell.MoveDoors, cell.MoveQuiet: "2026-12-30T10:00:00Z"})
	if !paused() || data()[cell.MoveMail] != cell.MoveMailWaits {
		t.Errorf("the doors are shut: %v", data())
	}
	if code, _ := h.do("DELETE", "/v0/move-out", "admin", nil); code != 200 || data()[cell.MoveStop] == "" {
		t.Errorf("called off: %d %v", code, data())
	}
	set(map[string]any{cell.MoveAt: nil, cell.MoveStop: nil, cell.MoveStep: nil, cell.MoveQuiet: nil}) // as the operator does
	if paused() || data()[cell.MoveMail] != "" {
		t.Errorf("mail comes in again: %v", data())
	}
	// Mail an admin had wait before stays so.
	if _, err := h.server.pauseMail(ctx); err != nil {
		t.Fatal(err)
	}
	set(map[string]any{cell.MoveAt: "2026-12-30T10:00:00Z", cell.MoveStep: cell.MoveDoors, cell.MoveQuiet: "2026-12-30T10:00:00Z"})
	paused()
	set(map[string]any{cell.MoveAt: nil, cell.MoveStep: nil, cell.MoveQuiet: nil})
	if !paused() || data()[cell.MoveMail] != "" {
		t.Errorf("the pause was not the move's: %v", data())
	}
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
		want                 string
	}{
		{want: "target:next server:later sheet:later go:later address:later install:later end:later"},
		{target: true, want: "server:next sheet:next go:later address:later install:later end:later"},
		{target: true, sheet: true, want: "server:next sheet:done go:next address:later install:later end:later"},
		{target: true, sheet: true, moves: true, want: "server:done sheet:done go:next address:later install:later end:later"},
	} {
		f.target, f.sheet, f.run = c.target, c.sheet, nil
		if c.moves {
			f.run = readOutRun(map[string]string{cell.MoveAt: "2026-12-30T10:00:00Z"})
		}
		if got := strings.Join(ids(outPlan(f)), " "); got != c.want {
			t.Errorf("%+v: %s, want %s", c, got, c.want)
		}
	}
	f.named = true
	if p := outPlan(f); slices.ContainsFunc(p.Steps, func(s moveOutStep) bool { return s.ID == "address" }) || p.For != "move" || !strings.Contains(p.Steps[0].Says, "reverse DNS to mail.example.org") {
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
