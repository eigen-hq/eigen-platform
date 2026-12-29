package catalog

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// The apps the console names on its empty pages are in the catalog, under
// this name and title, and those that keep records have a database (E-1741).
func TestConsoleExamples(t *testing.T) {
	src, err := os.ReadFile("../console/src/lib/firstapps.ts")
	if err != nil {
		t.Fatal(err)
	}
	apps := regexp.MustCompile(`const (\w+): FirstApp = \{ name: "([^"]+)", title: "([^"]+)"`).FindAllStringSubmatch(string(src), -1)
	records := regexp.MustCompile(`RECORD_APPS = \[(.*)\]`).FindStringSubmatch(string(src))
	if len(apps) == 0 || records == nil {
		t.Fatal("no examples found in firstapps.ts")
	}
	for _, a := range apps {
		manifest, err := os.ReadFile(a[2] + "/manifest.yaml")
		if err != nil {
			t.Errorf("%s is not in the catalog: %v", a[3], err)
			continue
		}
		if !strings.Contains(string(manifest), "\n  title: "+a[3]+"\n") {
			t.Errorf("the catalog calls %s something other than %s", a[2], a[3])
		}
		if strings.Contains(records[1], a[1]) && !strings.Contains(string(manifest), "\n    database:") {
			t.Errorf("%s keeps no database", a[3])
		}
	}
}
