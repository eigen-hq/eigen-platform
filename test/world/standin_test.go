package world

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Whoever stands in for the AI (make problems) is told to stop, also when a run that was broken off
// left its mark: "call again" kept one asking for hours (E-1326).
func TestStandinEnds(t *testing.T) {
	silent := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("[]")) }))
	defer silent.Close()
	dir := t.TempDir()
	program, err := os.ReadFile("../../console/problems/standin.py")
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"standin.py": string(program), "active/V1-3": "", "shown.json": "[]"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("python3", filepath.Join(dir, "standin.py"))
	cmd.Env = append(os.Environ(), "STANDIN_WAIT=1", "WORLD_CONTROL="+silent.URL)
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.HasPrefix(string(out), "END") || !strings.Contains(string(out), "V1-3") {
		t.Errorf("a stand-in nobody asks goes on: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "shown.json")); err == nil {
		t.Error("the next stand-in does not see what this one was shown")
	}
}
