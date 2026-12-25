package mailgate

import (
	"os"
	"path/filepath"
	"testing"
)

// On a cell with its own CA the server trusts it besides the public roots;
// elsewhere the roots stay as they are (E-446).
func TestTrust(t *testing.T) {
	dir := t.TempDir()
	system, ca := filepath.Join(dir, "roots.crt"), filepath.Join(dir, "ca.crt")
	if err := os.WriteFile(system, []byte("ROOTS"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := trust(ca, system, dir); err != nil || got != "" {
		t.Fatalf("without a cell CA: %q %v", got, err)
	}
	if err := os.WriteFile(ca, []byte("CELL"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := trust(ca, system, dir)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(got); err != nil || string(b) != "ROOTS\nCELL" {
		t.Fatalf("bundle %q: %q %v", got, b, err)
	}
}
