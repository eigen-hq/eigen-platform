package catalog

import (
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"

	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/capability"
)

// Every entry reads as the API reads it, under its folder's name.
func TestManifests(t *testing.T) {
	files, err := fs.Glob(FS, "*/manifest.yaml")
	if err != nil || len(files) == 0 {
		t.Fatalf("manifests %v: %v", files, err)
	}
	for _, f := range files {
		data, err := fs.ReadFile(FS, f)
		if err != nil {
			t.Fatal(err)
		}
		var app cellv1.App
		if err := yaml.UnmarshalStrict(data, &app); err != nil {
			t.Errorf("%s: %v", f, err)
		}
		if app.Name != path.Dir(f) || app.Spec.Digests[app.Spec.Version] == "" {
			t.Errorf("%s: name %q, version %q without a digest", f, app.Name, app.Spec.Version)
		}
		if app.Annotations[cellv1.AnnotationDescription] == "" || app.Annotations[cellv1.AnnotationCategory] == "" {
			t.Errorf("%s: the catalog shows a description and a category", f)
		}
		// Each admin command uses exactly its params, whose patterns compile
		// (E-531).
		if app.Spec.Admin != nil {
			for _, c := range app.Spec.Admin.Commands {
				var used []string
				for _, e := range c.Command {
					if name, ok := strings.CutPrefix(e, "{"); ok && strings.HasSuffix(name, "}") {
						used = append(used, strings.TrimSuffix(name, "}"))
					}
				}
				var params []string
				for _, p := range c.Params {
					params = append(params, p.Name)
					if _, err := regexp.Compile(p.Pattern); err != nil {
						t.Errorf("%s: command %s: pattern of %s: %v", f, c.Name, p.Name, err)
					}
				}
				if !slices.Equal(slices.Sorted(slices.Values(slices.Compact(slices.Sorted(slices.Values(used))))), slices.Sorted(slices.Values(params))) {
					t.Errorf("%s: command %s uses %v but has params %v", f, c.Name, used, params)
				}
			}
		}
		// What it is for, only by the fixed list (E-464).
		jobs := strings.Split(app.Annotations[cellv1.AnnotationCapabilities], ", ")
		if !slices.Equal(jobs, capability.Sort(jobs)) {
			t.Errorf("%s: capabilities %q are not ids of the list, in its order", f, jobs)
		}
	}
}
