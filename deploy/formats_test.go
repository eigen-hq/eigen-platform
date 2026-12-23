package deploy

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"sigs.k8s.io/yaml"

	"github.com/eigen-hq/eigen-platform/api"
	"github.com/eigen-hq/eigen-platform/internal/format"
	"github.com/eigen-hq/eigen-platform/internal/format/formattest"
)

// What every cell stores or runs keeps its form, or a step in
// internal/format brings older ones along (E-670). The settings and an
// export's files: internal/api, TestFormats.
func TestFormats(t *testing.T) {
	crds, err := filepath.Glob("crd/*.yaml")
	if err != nil || len(crds) == 0 {
		t.Fatalf("no CRDs: %v", err)
	}
	for _, f := range crds {
		var crd struct {
			Spec struct {
				Names    struct{ Kind string }
				Versions []struct {
					Schema struct {
						OpenAPIV3Schema struct {
							Properties map[string]map[string]any
						}
					}
				}
			}
		}
		if err := yaml.Unmarshal([]byte(read(t, f)), &crd); err != nil {
			t.Fatal(err)
		}
		if len(crd.Spec.Versions) != 1 {
			t.Fatalf("%s: one version, whose form the steps bring up to date", f)
		}
		s := formattest.Shape{}
		for _, part := range []string{"spec", "status"} {
			if p := crd.Spec.Versions[0].Schema.OpenAPIV3Schema.Properties[part]; p != nil {
				maps.Copy(s, formattest.Schema(part, p))
			}
		}
		formattest.Keep(t, crd.Spec.Names.Kind, s)
	}

	// The objects of every cell: one that is gone from here still runs in
	// the cells that have it.
	files, err := filepath.Glob("base/*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	// The operator makes it now (E-866): it stays in every cell.
	objects := []string{"Cluster/cell-system/identity-db"}
	head := regexp.MustCompile(`(?m)^(kind|  name|  namespace): *"?([^\s"#]+)`)
	for _, f := range files {
		for doc := range strings.SplitSeq(read(t, f), "\n---\n") {
			o := map[string]string{"  namespace": "-"}
			for _, m := range head.FindAllStringSubmatch(doc, -1) {
				if _, ok := o[m[1]]; !ok || m[1] == "  namespace" && o[m[1]] == "-" {
					o[m[1]] = m[2]
				}
			}
			if o["kind"] == "" || o["  name"] == "" {
				t.Fatalf("%s: a document without a kind or a name:\n%.200s", f, doc)
			}
			objects = append(objects, o["kind"]+"/"+o["  namespace"]+"/"+o["  name"])
		}
	}
	formattest.Keep(t, format.Base, formattest.Names(objects...))

	// The installer's saved settings.
	saved := regexp.MustCompile(`(?m)^saved=\(([^)]*)\)`).FindStringSubmatch(read(t, "install.sh"))
	if saved == nil {
		t.Fatal("install.sh: no saved=(...)")
	}
	formattest.Keep(t, format.Settings, formattest.Names(strings.Fields(saved[1])...))
	renamed := regexp.MustCompile(`(?m)^renamed_settings="([^"]*)"`).FindStringSubmatch(read(t, "lib.sh"))
	if renamed == nil {
		t.Fatal("lib.sh: no renamed_settings")
	}
	inShell := map[string]string{}
	for _, r := range strings.Fields(renamed[1]) {
		from, to, _ := strings.Cut(r, "=")
		inShell[from] = to
	}
	if want := format.Renamed(format.Settings); !maps.Equal(inShell, want) {
		t.Errorf("lib.sh: renamed_settings is %v, the steps say %v", inShell, want)
	}

	// The tools agents are given or refused by name.
	var doc struct {
		Paths map[string]map[string]any
	}
	if err := yaml.Unmarshal(api.OpenAPI, &doc); err != nil {
		t.Fatal(err)
	}
	var tools []string
	for _, methods := range doc.Paths {
		for _, m := range methods {
			if op, ok := m.(map[string]any); ok && op["x-agent"] == true {
				tools = append(tools, op["operationId"].(string))
			}
		}
	}
	formattest.Keep(t, format.Operation, formattest.Names(tools...))

	// Every step is about a format there is: a kind misspelled would do
	// nothing.
	shapes, err := os.ReadDir("../internal/format/shapes")
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range format.Kinds() {
		name := strings.NewReplacer("/", "~", "*", "each").Replace(k) + ".txt"
		if !slices.ContainsFunc(shapes, func(e os.DirEntry) bool { return e.Name() == name }) {
			t.Errorf("internal/format/steps.go names %q, which nothing stores: see internal/format/shapes", k)
		}
	}
}
