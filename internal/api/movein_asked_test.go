package api

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// A new cell brings in the export its installation names (E-650): first the
// people with the accounts apps know them by, then the first person's
// invite, then the apps, and with them everyone else's invite.
func TestAskedMove(t *testing.T) {
	ctx := context.Background()
	asked := func(t *testing.T, export string) (*harness, *fakeS3, func() map[string]string) {
		h, s3, v := halfMoved(t, func(v *moveShared) {
			// The try before failed as a whole: it is not taken for the one asked for.
			ended := v.Run.Started
			v.Run.Ended, v.Run.Phase = &ended, string(cellv1.RunFailed)
			v.People = nil
		})
		id := h.server.Identity.(*fakeIdentity)
		clear(id.users)
		id.setMail(keycloak.Mail{Host: "smtp.example.com", Port: 587, From: "cell@example.com"})
		raw, err := json.Marshal([]exportPerson{{Username: "ada", ID: "uid-ada", Email: "ada@example.com"}, {Username: "bob", ID: "uid-bob", Email: "bob@example.com"},
			{Username: "eve", ID: "uid-eve", Email: "eve@example.org"}, {Username: "gus", ID: "uid-gus", Email: "gus@example.com", Locked: true}})
		if err != nil {
			t.Fatal(err)
		}
		s3.buckets[v.Run.Folder]["people/people.json"] = raw
		h.server.Domain = "old.example.org"
		at := h.server.now().Format(time.RFC3339)
		for _, o := range []client.Object{config("cell-config", map[string]string{"domain": "old.example.org"}),
			config(cell.AskedMoveConfig, map[string]string{"export": export, "asked": at}),
			config(cell.FirstAdminConfig, map[string]string{"email": "ada@example.com", "name": "Ada Example", "asked": at}),
			&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.MailSettings}, Data: cell.Mail{Host: "smtp.example.com", Port: 587, From: "cell@example.com"}.Data()}} {
			if err := h.kube.Create(ctx, o); err != nil {
				t.Fatal(err)
			}
		}
		return h, s3, func() map[string]string { return configData(t, h, cell.AskedMoveConfig) }
	}

	t.Run("people, invite, apps, the other invites", func(t *testing.T) {
		const folder = "old.example.org-2026-11-19-110000"
		h, _, status := asked(t, folder)
		id, mem := h.server.Identity.(*fakeIdentity), &store.Memory{}
		h.server.Actions = mem
		var mails []string
		h.server.Send = func(_ context.Context, _ cell.Mail, to []string, subject, body string) error {
			mails = append(mails, strings.Join(to, ",")+"|"+subject+"|"+body)
			return nil
		}
		if err := h.server.askedMove(ctx); err != nil || status()["started"] != status()["asked"] || status()["folder"] != folder {
			t.Fatalf("begin: %v %v", err, status())
		}
		if run := waitMoved(t, h.server); run.By != byInstallation || run.Steps[1].Phase != string(cellv1.RunCompleted) || run.Steps[1].Done != 4 {
			t.Fatalf("the move: %+v", run)
		}
		// The app is still coming in: the people are here, nobody but the
		// first person is invited.
		if err := h.server.askedMove(ctx); err != nil || status()["people"] != status()["asked"] || status()["done"] == "true" || status()["invited"] != "" {
			t.Fatalf("with an app on its way: %v %v", err, status())
		}
		if err := h.server.inviteFirst(ctx); err != nil {
			t.Fatal(err)
		}
		if a := id.users["ada"]; a.UID != "uid-ada" || !slices.Contains(id.groups[GroupAdmins], "ada") || configData(t, h, cell.FirstAdminConfig)["username"] != "ada" {
			t.Errorf("the first person: %+v, admins %v", a, id.groups[GroupAdmins])
		}
		ada := id.users["ada"]
		ada.Groups = []string{GroupAdmins} // as the identity lists them
		id.users["ada"] = ada
		var crs cellv1.ChangeRequestList
		if err := h.kube.List(ctx, &crs); err != nil || len(crs.Items) != 1 {
			t.Fatalf("installs: %v %v", crs.Items, err)
		}
		crs.Items[0].Status.Phase = cellv1.RunFailed
		crs.Items[0].Status.Message = "no room"
		if err := h.kube.Update(ctx, &crs.Items[0]); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if err := h.server.askedMove(ctx); err != nil {
				t.Fatal(err)
			}
		}
		if s := status(); s["done"] != "true" || s["invited"] != "bob" || s["error"] != "" {
			t.Errorf("at the end: %v", s)
		}
		if len(mails) != 1 || !strings.HasPrefix(mails[0], "ada@example.com|Your cell has moved, but something is missing") || !strings.Contains(mails[0], "Notes: no room") ||
			!strings.Contains(mails[0], "before they first sign in: eve.") {
			t.Errorf("the admins hear: %q", mails)
		}
		// The page shows the way in only behind these two.
		if n := strings.Count(strings.Join(mails, ""), "Backups, Restore something, Everything, Move or bring a cell here"); n != 2 {
			t.Errorf("the way to what is missing and to the invites is named %d times, want 2: %q", n, mails)
		}
		var did []string
		for _, a := range actionsOf(t, mem) {
			if a.Actor != operator {
				t.Errorf("%s by %s", a.Action, a.Actor)
			}
			did = append(did, a.Action+" "+strings.Join(a.Targets, ","))
		}
		if !slices.Contains(did, "startMoveIn export/"+folder) || !slices.Contains(did, "inviteUser user/bob") || slices.Contains(did, "inviteUser user/eve") {
			t.Errorf("the record: %v", did)
		}
	})

	t.Run("without the people nobody is invited", func(t *testing.T) {
		h, s3, status := asked(t, "old.example.org-2026-11-19-110000")
		s3.buckets["old.example.org-2026-11-19-110000"]["people/people.json"] = []byte("[]")
		if err := h.server.askedMove(ctx); err != nil {
			t.Fatal(err)
		}
		waitMoved(t, h.server)
		v, err := h.server.lastMove(ctx)
		if err != nil {
			t.Fatal(err)
		}
		v.Run.Steps[1].Phase, v.Run.Steps[1].Message = string(cellv1.RunFailed), "the sign-in is away"
		h.server.putMove(*v)
		if err := h.server.askedMove(ctx); err == nil || status()["people"] != "" || status()["done"] != "true" || !strings.Contains(status()["error"], "the sign-in is away") {
			t.Errorf("%v %v", err, status())
		}
	})

	t.Run("the newest export of this domain, and a fresh one", func(t *testing.T) {
		h, s3, status := asked(t, cell.NewestExport)
		const folder = "old.example.org-2026-11-19-110000"
		index := func(done time.Time) {
			t.Helper()
			var x cell.ExportIndex
			s3.mu.Lock()
			defer s3.mu.Unlock()
			if err := json.Unmarshal(s3.buckets[folder]["export.json"], &x); err != nil {
				t.Fatal(err)
			}
			x.Completed = done
			raw, err := json.Marshal(x)
			if err != nil {
				t.Fatal(err)
			}
			s3.buckets[folder]["export.json"] = raw
		}
		h.server.Domain = "another.example.org"
		if err := h.server.askedMove(ctx); err == nil || !strings.Contains(status()["error"], "none of another.example.org") || status()["started"] != "" {
			t.Errorf("another domain: %v %v", err, status())
		}
		h.server.Domain = "old.example.org"
		index(h.server.now().Add(-3 * 24 * time.Hour))
		if err := h.server.askedMove(ctx); err == nil || !strings.Contains(status()["error"], "Make the final export on the old cell first") {
			t.Errorf("an old export: %v %v", err, status())
		}
		index(h.server.now().Add(-time.Hour))
		if err := h.server.askedMove(ctx); err != nil || status()["folder"] != folder || status()["error"] != "" {
			t.Errorf("a fresh one: %v %v", err, status())
		}
		waitMoved(t, h.server)
	})
}
