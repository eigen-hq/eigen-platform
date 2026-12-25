package memlimit

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Go's own line lies below the container's, and every program that runs in
// a container of the cell keeps to it.
func TestPrograms(t *testing.T) {
	for limit, want := range map[string]int64{"268435456\n": 228170090, "max\n": 0, "": 0} {
		if got := of(limit); got != want {
			t.Errorf("under %q Go may hold %d, not %d", limit, got, want)
		}
	}
	raw, err := os.ReadFile("../../Dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	build := regexp.MustCompile(`-o /out/ (.+)`).FindStringSubmatch(string(raw))
	if build == nil {
		t.Fatal("the Dockerfile's build of the programs not found")
	}
	for _, dir := range strings.Fields(build[1]) {
		main, err := os.ReadFile(filepath.Join("../..", dir, "main.go"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(main), `_ "github.com/eigen-hq/eigen-platform/internal/memlimit"`) {
			t.Errorf("%s does not import internal/memlimit: the kernel ends it at its limit", dir)
		}
	}
}
