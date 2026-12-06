package catalog

import (
	"io/fs"
	"path"

	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// Entries reads the catalog in fsys (FS, or a test's), each entry named
// after its folder.
func Entries(fsys fs.FS) ([]cellv1.App, error) {
	files, err := fs.Glob(fsys, "*/manifest.yaml")
	if err != nil {
		return nil, err
	}
	var apps []cellv1.App
	for _, f := range files {
		data, err := fs.ReadFile(fsys, f)
		if err != nil {
			return nil, err
		}
		var app cellv1.App
		if err := yaml.UnmarshalStrict(data, &app); err != nil {
			return nil, err
		}
		app.Name = path.Dir(f)
		apps = append(apps, app)
	}
	return apps, nil
}
