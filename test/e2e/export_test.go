//go:build e2e

package e2e

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Move out with all data (E-507), on a running cell without harm to its
// apps: an export of everything lands complete in the backup target, in
// open formats, with a README; the cell's move-in check sees its own apps
// as already here; the zip download is the same folder; and the export
// goes again with DELETE.
func TestExportEverything(t *testing.T) {
	tc := newTestCell(t)
	admin := tc.adminAPI(t)
	admin.installed(t, "forgejo", 15*time.Minute)
	m := marker{t: t, app: "forgejo"}
	m.write("in-the-export")

	ex := admin.do(t, http.MethodPost, "/v0/exports", nil, http.StatusCreated)
	folder := field(ex, "folder").(string)
	t.Cleanup(func() { admin.do(t, http.MethodDelete, "/v0/exports/"+folder, nil, http.StatusNoContent) })
	var got any
	waitFor(t, 45*time.Minute, func() error {
		got = admin.do(t, http.MethodGet, "/v0/exports/"+folder, nil, http.StatusOK)
		switch field(got, "phase") {
		case "Completed":
			return nil
		case "Failed":
			t.Fatalf("export failed: %v", got)
		}
		return fmt.Errorf("export %s: %v", folder, field(got, "message"))
	})
	for _, a := range field(got, "apps").([]any) {
		if field(a, "phase") != "Completed" {
			t.Errorf("app part %v", a)
		}
		if field(a, "name") == "forgejo" && (field(a, "database") != "postgres" || field(a, "files") == float64(0)) {
			t.Errorf("forgejo's part %v", a)
		}
	}
	if len(field(got, "left").([]any)) == 0 {
		t.Error("nothing is listed as left behind; passwords always are")
	}

	// The folder as the target holds it, read through the gateway.
	cat := func(path string) string {
		return kubectl(t, "-n", "cell-system", "exec", "deploy/backup-gateway", "--", "sh", "-c",
			`rclone cat --config /target/rclone.conf "target:$(dirname "$(cat /target/root)")/exports/`+folder+`/`+path+`"`)
	}
	var index struct {
		Complete bool `json:"complete"`
		Apps     []struct {
			Name string `json:"name"`
		} `json:"apps"`
	}
	if err := json.Unmarshal([]byte(cat("export.json")), &index); err != nil || !index.Complete || len(index.Apps) == 0 {
		t.Errorf("export.json: %+v %v", index, err)
	}
	if readme := cat("README.md"); !strings.Contains(readme, "not encrypted") || !strings.Contains(readme, "Forgejo") {
		t.Errorf("README:\n%s", readme)
	}
	if dump := cat("apps/forgejo/database/forgejo.sql"); !strings.Contains(dump, "in-the-export") && !strings.Contains(dump, "CREATE TABLE") {
		t.Errorf("forgejo's dump holds no tables: %.300s", dump)
	}
	if csv := cat("people/people.csv"); !strings.HasPrefix(csv, "username,name,email,groups,admin,locked") {
		t.Errorf("people.csv: %.300s", csv)
	}

	// On this cell every app is here already: a move would leave them.
	check := admin.do(t, http.MethodPost, "/v0/move-in/check", map[string]any{"folder": folder}, http.StatusOK)
	for _, a := range field(check, "apps").([]any) {
		if w := field(a, "what"); w != "here" && w != "skip" {
			t.Errorf("a move into its own cell would bring %v", a)
		}
	}

	// The download is the folder as a zip. It answers at once and then
	// streams every file, a gigabyte and more: no 15-second client, and
	// onto disk rather than into memory.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+tc.cfg.Host("api")+"/v0/exports/"+folder+"/download", nil)
	req.Header.Set("Authorization", "Bearer "+admin.bearer(t))
	long := *tc.hc
	long.Timeout = 0
	resp, err := long.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("download: %d", resp.StatusCode)
	}
	file, err := os.Create(filepath.Join(t.TempDir(), folder+".zip"))
	if err == nil {
		_, err = io.Copy(file, resp.Body)
	}
	_ = resp.Body.Close()
	if err != nil {
		t.Fatalf("download: %v", err)
	}
	_ = file.Close()
	zr, err := zip.OpenReader(file.Name())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = zr.Close() }()
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	if !names[folder+"/export.json"] || !names[folder+"/apps/forgejo/app.yaml"] {
		t.Errorf("zip lacks the index or forgejo's manifest: %d files", len(zr.File))
	}
	m.expect("in-the-export")
}
