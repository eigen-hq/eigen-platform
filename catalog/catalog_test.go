package catalog

import (
	"io/fs"
	"path"
	"slices"
	"strings"
	"testing"

	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/capability"
	"github.com/eigen-hq/eigen-platform/internal/cell"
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
		// And says both in every language the platform speaks (E-1135).
		for _, lang := range cell.Languages[1:] {
			if w := app.Spec.Words[lang]; app.Spec.UsedFor == "" || w.UsedFor == "" || w.Description == "" {
				t.Errorf("%s: words.%s has its usedFor and its description", f, lang)
			}
		}
		// Who maintains an entry decides how far it follows its releases, for
		// each that updates by itself (E-640).
		if rule, err := cell.FollowRuleOf(&app); err != nil || app.Spec.AutoUpdate != (rule.Follows != "") {
			t.Errorf("%s: follows %q: %v", f, rule.Follows, err)
		}
		// A manifest never lets commands run by themselves: an admin's yes
		// on one does (E-531).
		if len(app.Spec.CommandRules) > 0 {
			t.Errorf("%s: commandRules come from an admin, never from the catalog", f)
		}
		// What it is for, only by the fixed list (E-464).
		jobs := strings.Split(app.Annotations[cellv1.AnnotationCapabilities], ", ")
		if !slices.Equal(jobs, capability.Sort(jobs)) {
			t.Errorf("%s: capabilities %q are not ids of the list, in its order", f, jobs)
		}
	}
}
