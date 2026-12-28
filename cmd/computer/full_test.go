package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLargest(t *testing.T) {
	dir := t.TempDir()
	put := func(name, text string) {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// The browser itself, a page of it, the desktop, and one that is over.
	put("20001/statm", "900000 120000 1 1 0 1 0")
	put("20001/oom_score_adj", "0\n")
	put("20002/statm", "900000 60000 1 1 0 1 0")
	put("20002/oom_score_adj", "300\n")
	put("20003/statm", "900000 50000 1 1 0 1 0")
	put("20004/statm", "0 0 0 0 0 0 0")
	put("20004/oom_score_adj", "1000\n")
	put("uptime", "1")
	if got := largest(dir, 1536<<20); got != 20002 {
		t.Errorf("%d ends, not the page", got)
	}
	if got := memoryHeld(dir); got != 0 {
		t.Errorf("holds %d where nothing says so", got)
	}
	put("memory.current", "7\n")
	if got := memoryHeld(dir); got != 7 {
		t.Errorf("holds %d, not 7", got)
	}
	put("memory/memory.usage_in_bytes", "8\n")
	if got := memoryHeld(dir); got != 8 {
		t.Errorf("holds %d, not 8", got)
	}
}

// What ran beside it and failed for a reason of its own hears nothing of it.
func TestOutOfMemory(t *testing.T) {
	ranOut.Store(time.Now().UnixNano())
	defer ranOut.Store(0)
	if got := outOfMemory(1536<<20, 137); !strings.Contains(got, "1536 MB") {
		t.Errorf("the one that ended: %q", got)
	}
	if got := outOfMemory(1536<<20, 1); got != "" {
		t.Errorf("another one: %q", got)
	}
}
