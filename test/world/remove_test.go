package world

import (
	"os"
	"path/filepath"
	"testing"
)

// The world deletes what an app kept, on the computer of whoever runs it: it
// must never reach beyond its own folder.
func TestRemoveStaysInTheWorld(t *testing.T) {
	outside := t.TempDir()
	w := &World{dir: filepath.Join(t.TempDir(), "world")}
	put := func(at string) string {
		t.Helper()
		if err := os.MkdirAll(at, 0o755); err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(at, "file")
		if err := os.WriteFile(file, []byte("kept"), 0o600); err != nil {
			t.Fatal(err)
		}
		return file
	}
	theirs, notes, wiki := put(outside), put(w.claim("app-notes", "data")), put(w.claim("app-wiki", "data"))
	if err := os.Symlink(outside, filepath.Join(w.dir, "claims", "app-notes", "data", "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(w.dir, "claims", "app-link")); err != nil {
		t.Fatal(err)
	}
	for _, parts := range [][]string{nil, {""}, {"claims", ""}, {"claims", "", "data"}, {"claims", "app-notes", ""}, {".."}, {"claims", "..", ".."}, {outside}, {"claims", "app-link", "file"}} {
		if err := w.remove(parts...); err == nil {
			t.Errorf("%q was deleted", parts)
		}
	}
	if err := w.remove("claims", "app-notes", "data"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(notes); err == nil {
		t.Error("the app's folder is still there")
	}
	for _, f := range []string{theirs, wiki} {
		if _, err := os.Stat(f); err != nil {
			t.Error(err)
		}
	}
}
