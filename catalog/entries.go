package catalog

import (
	"embed"
	"io/fs"
	"path"
	"sync"

	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// shipped are the entries of FS, which no running program changes: read once,
// as reading them all takes several milliseconds and many answers need them
// (E-991).
var shipped = sync.OnceValues(func() ([]cellv1.App, error) { return read(FS) })

// Entries are the entries of the catalog in fsys (FS, or a test's), each named
// after its folder. They are the caller's own.
func Entries(fsys fs.FS) ([]cellv1.App, error) {
	if own, ok := fsys.(embed.FS); !ok || own != FS {
		return read(fsys)
	}
	apps, err := shipped()
	if err != nil {
		return nil, err
	}
	out := make([]cellv1.App, len(apps))
	for i := range apps {
		apps[i].DeepCopyInto(&out[i])
	}
	return out, nil
}

func read(fsys fs.FS) ([]cellv1.App, error) {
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
