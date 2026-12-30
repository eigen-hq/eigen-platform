package api

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/format"
)

// adasAssistant is somebody's assistant with a volume, as the catalog's is.
func adasAssistant() *cellv1.App {
	a := installed("assistant-ada", "oidc")
	a.Spec.Title, a.Spec.Owner, a.Spec.Assistant = "Mika", "ada", &cellv1.AssistantSettings{}
	a.Spec.Needs.Volumes = []cellv1.Volume{{Name: "data", MountPath: "/data"}}
	return a
}

// A person's assistant is backed up by hand and restored whole like any app
// of the company, and nobody reads in it on the way: neither an admin nor its
// person sees the names of its files (E-1669).
func TestAssistantBackups(t *testing.T) {
	done := metav1.NewTime(time.Date(2026, 11, 19, 3, 0, 0, 0, time.UTC))
	h := newHarness(t, adasAssistant(), &cellv1.Backup{ObjectMeta: metav1.ObjectMeta{Name: "assistant-ada-1"}, Spec: cellv1.BackupSpec{App: "assistant-ada"},
		Status: cellv1.BackupStatus{Phase: cellv1.RunCompleted, CompletedAt: &done, VolumesSnapshot: "s1", Claims: []string{"assistant-ada-data"}}})
	if code, body := h.do("POST", "/v0/apps/assistant-ada/backups", "admin", nil); code != 201 {
		t.Errorf("a backup by hand: %d %v", code, body)
	}
	if code, body := h.do("GET", "/v0/backups/assistant-ada-1/changes", "admin", nil); code != 403 || !strings.Contains(field(body, "error").(string), "belongs to one person") {
		t.Errorf("an admin looks into it: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/apps/assistant-ada/restore", "viewer", map[string]any{"backup": "assistant-ada-1"}); code != 403 && code != 404 {
		t.Errorf("somebody else restores it: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/apps/assistant-ada/restore", "admin", map[string]any{"backup": "assistant-ada-1"}); code >= 300 {
		t.Errorf("an admin restores it: %d %v", code, body)
	}
}

// Assistants move along, locked with what only the old cell's backup key
// opens: without it everything else comes in, with another cell's nothing
// begins, and with the right one, or the recovery code around it, it is
// installed and the operator finds what opens its part (E-1669).
func TestAssistantMoves(t *testing.T) {
	ctx := t.Context()
	const folder, key = "old.example.org-2026-11-19-110000", "the-old-cells-key"
	seal, err := cell.NewSeal(key, folder)
	if err != nil {
		t.Fatal(err)
	}
	moved := func(t *testing.T) *harness {
		h, s3, _ := halfMoved(t, func(v *moveShared) {
			ended := v.Run.Started
			v.Run.Ended, v.Run.Phase = &ended, string(cellv1.RunFailed)
		})
		manifest, err := yaml.Marshal(&cellv1.App{TypeMeta: metav1.TypeMeta{APIVersion: cellv1.GroupVersion.String(), Kind: "App"}, ObjectMeta: metav1.ObjectMeta{Name: "assistant-ada"}, Spec: adasAssistant().Spec})
		if err != nil {
			t.Fatal(err)
		}
		index, err := json.Marshal(cell.ExportIndex{Format: format.Current, Cell: "old.example.org", Folder: folder, Complete: true,
			Apps: []cellv1.ExportedApp{{Name: "assistant-ada", Title: "Mika", Phase: cellv1.RunCompleted, Volumes: []string{"assistant-ada-data"}, Seal: seal.Mark()}}})
		if err != nil {
			t.Fatal(err)
		}
		s3.buckets[folder]["apps/assistant-ada/app.yaml"], s3.buckets[folder]["export.json"] = manifest, index
		return h
	}
	installs := func(t *testing.T, h *harness) (out []cellv1.ChangeRequest) {
		var crs cellv1.ChangeRequestList
		if err := h.kube.List(ctx, &crs); err != nil {
			t.Fatal(err)
		}
		for _, cr := range crs.Items {
			if cr.Spec.App == "assistant-ada" {
				out = append(out, cr)
			}
		}
		return out
	}
	kept := func(t *testing.T, h *harness) map[string][]byte {
		var s corev1.Secret
		if err := h.kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.SealSecret}, &s); client.IgnoreNotFound(err) != nil {
			t.Fatal(err)
		}
		return s.Data
	}

	t.Run("in the console", func(t *testing.T) {
		h := moved(t)
		code, body := h.do("POST", "/v0/move-in/check", "admin", map[string]any{"folder": folder})
		if a := nth(field(body, "apps"), 0); code != 200 || field(a, "what") != "skip" || field(a, "sealed") != true {
			t.Fatalf("without the key: %d %v", code, body)
		}
		if code, body := h.do("POST", "/v0/move-in", "admin", map[string]any{"folder": folder}); code != 202 {
			t.Fatalf("everything else moves: %d %v", code, body)
		}
		waitMoved(t, h.server)
		if len(installs(t, h)) != 0 || len(kept(t, h)) != 0 {
			t.Error("it came without its key")
		}
		if code, body := h.do("POST", "/v0/move-in", "admin", map[string]any{"folder": folder, "key": "another-cells-key"}); code != 400 || field(body, "code") != wrongBackupKey {
			t.Errorf("another cell's key: %d %v", code, body)
		}
		if code, body := h.do("POST", "/v0/move-in", "admin", map[string]any{"folder": folder, "key": " " + key + "\n"}); code != 202 {
			t.Fatalf("with the key: %d %v", code, body)
		}
		waitMoved(t, h.server)
		if got := installs(t, h); len(got) != 1 || got[0].Labels[cellv1.LabelMovedIn] != folder || got[0].Spec.Approval.Decision != "Approved" {
			t.Errorf("installs %+v", got)
		}
		if s := kept(t, h); string(s[cell.SealKeyKey]) != string(seal) || string(s[cell.SealFolderKey]) != folder {
			t.Errorf("kept for the operator: %v", s)
		}
		// Nobody types it twice.
		if code, body := h.do("POST", "/v0/move-in/check", "admin", map[string]any{"folder": folder}); code != 200 || field(nth(field(body, "apps"), 0), "sealed") == true {
			t.Errorf("the same export again: %d %v", code, body)
		}
	})

	for name, c := range map[string]struct {
		given string
		came  int
	}{"by the installer": {key, 1}, "by the installer, with a wrong key": {"another-cells-key", 0}} {
		t.Run(name, func(t *testing.T) {
			h := moved(t)
			at := h.server.now().Format(time.RFC3339)
			for _, o := range []client.Object{config("cell-config", map[string]string{"domain": "old.example.org"}),
				config(cell.AskedMoveConfig, map[string]string{"export": folder, "asked": at}),
				&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.SealSecret}, Data: map[string][]byte{cell.SealGivenKey: []byte(c.given)}}} {
				if err := h.kube.Create(ctx, o); err != nil {
					t.Fatal(err)
				}
			}
			if err := h.server.askedMove(ctx); err != nil {
				t.Fatal(err)
			}
			if run := waitMoved(t, h.server); run.Steps[1].Phase != string(cellv1.RunCompleted) {
				t.Errorf("the people: %+v", run.Steps)
			}
			if got := installs(t, h); len(got) != c.came {
				t.Errorf("installs %+v", got)
			}
			if s := kept(t, h); len(s[cell.SealGivenKey]) != 0 {
				t.Error("the old backup key stays in the cell")
			}
		})
	}
}
