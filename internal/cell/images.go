package cell

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/oci"
)

// AppRegistry is the registry host the images the cell builds are named
// under (E-188).
const AppRegistry = "apps.cell.internal"

// Resolve asks a registry about an image reference.
type Resolve func(context.Context, string) (*oci.Image, error)

// PlaceError says why an app's images run on none of the cell's machines.
type PlaceError struct{ Why string }

func (e PlaceError) Error() string { return e.Why }

// PinnedTag is a container tag that names its image by digest.
var PinnedTag = regexp.MustCompile(`@sha256:[0-9a-f]{64}$`)

// AppData is what an image name's placeholders may hold of app name.
func AppData(name string, s *cellv1.AppSpec) map[string]any {
	return map[string]any{"app": map[string]any{"name": name, "version": s.Version, "namespace": "app-" + name}}
}

// PinImages pins every image of an image manifest as the registry gives it
// now, so the app runs what was read (E-194, E-417): the app's by the
// digest of its version, a further container's by a digest after its tag.
// A digest s holds already is checked, not replaced. A tag may hold the
// app's placeholders ({{ .app.version }}); one it cannot fill is an error
// asking again does not change, and one that names the version stays a tag,
// so that container moves along when the app's version does. The images' platforms decide where the app
// runs (E-360): its architectures are those all of them run on, within
// what the manifest names; a PlaceError when none of the cell's machines
// (read from nodes) is one of them.
func PinImages(ctx context.Context, nodes client.Reader, resolve Resolve, name string, s *cellv1.AppSpec) error {
	img := s.Source.Image
	if img == nil || img.Repository == "" {
		return nil
	}
	var platforms [][]string
	look := func(ref string) (string, error) {
		got, err := resolve(ctx, ref)
		if err != nil {
			return "", err
		}
		platforms = append(platforms, got.Platforms)
		return got.Digest, nil
	}
	data := AppData(name, s)
	fill := func(v string) (string, error) {
		out, err := Render(v, data)
		if err != nil {
			return "", fmt.Errorf("%w %s: %v", oci.ErrPermanent, v, err)
		}
		return out, nil
	}
	tag, err := fill(cmp.Or(img.Tag, s.Version))
	if err != nil {
		return err
	}
	if s.Digests == nil {
		s.Digests = map[string]cellv1.Digest{}
	}
	// A tag that pins the app's image hands its digest to Digests, where
	// the workload reads it, so the image is named by one digest only.
	if m := PinnedTag.FindString(tag); m != "" {
		dg := cellv1.Digest(m[1:])
		if have := s.Digests[s.Version]; have != "" && have != dg {
			return fmt.Errorf("%w tag %s names another image than digest %s", oci.ErrPermanent, tag, have)
		}
		tag = strings.TrimSuffix(tag, m)
		s.Digests[s.Version], img.Tag = dg, tag
	}
	repo, err := fill(img.Repository)
	if err != nil {
		return err
	}
	// An image the cell built is placed by its build.
	if dg := s.Digests[s.Version]; dg == "" || !strings.HasPrefix(repo, AppRegistry+"/") {
		ref := repo + ":" + tag
		if dg != "" {
			ref += "@" + string(dg)
		}
		got, err := look(ref)
		if err != nil {
			return err
		}
		s.Digests[s.Version] = cellv1.Digest(got)
	}
	for i := range img.Containers {
		c := &img.Containers[i]
		if c.Tag == "" {
			continue // the app's image
		}
		follows := versionInTag.MatchString(c.Tag)
		tag, err := fill(c.Tag)
		if err != nil {
			return err
		}
		repo, err := fill(cmp.Or(c.Repository, img.Repository))
		if err != nil {
			return err
		}
		dg, err := look(repo + ":" + tag)
		if err != nil {
			return err
		}
		// A tag that names the app's version stays one: an update changes the
		// version alone, and this container has to come along (E-775).
		if follows {
			continue
		}
		if !PinnedTag.MatchString(tag) {
			tag += "@" + dg
		}
		c.Tag = tag
	}
	return place(ctx, nodes, s, platforms)
}

// place sets the architectures of s to those every image runs on, within
// those s names (E-360).
func place(ctx context.Context, nodes client.Reader, s *cellv1.AppSpec, platforms [][]string) error {
	// An image whose registry names no platform says nothing about where.
	platforms = slices.DeleteFunc(platforms, func(p []string) bool { return len(p) == 0 })
	if len(platforms) == 0 {
		return nil
	}
	var all []string
	for i, p := range platforms {
		if i == 0 {
			all = slices.Clone(p)
			continue
		}
		all = slices.DeleteFunc(all, func(x string) bool { return !slices.Contains(p, x) })
	}
	if len(s.Architectures) > 0 {
		all = slices.DeleteFunc(all, func(x string) bool {
			return !slices.ContainsFunc(s.Architectures, func(a cellv1.Architecture) bool { return x == "linux/"+string(a) })
		})
	}
	if len(all) == 0 && len(platforms) > 1 {
		var each []string
		for _, p := range platforms {
			each = append(each, strings.Join(p, ", "))
		}
		return PlaceError{"The app's images run on different platforms (" + strings.Join(each, "; ") + "): no machine runs them all."}
	}
	archs, why, err := Architectures(ctx, nodes, all)
	if err != nil {
		return err
	}
	if why != "" {
		return PlaceError{why}
	}
	s.Architectures = archs
	return nil
}

// MachinePlatforms is what the cell's machines run, as os/arch, sorted:
// the architectures the platform knows, each once.
func MachinePlatforms(ctx context.Context, nodes client.Reader) ([]string, error) {
	var list corev1.NodeList
	if err := nodes.List(ctx, &list); err != nil {
		return nil, err
	}
	var out []string
	for _, n := range list.Items {
		a := cellv1.Architecture(n.Status.NodeInfo.Architecture)
		if p := "linux/" + string(a); (a == "amd64" || a == "arm64") && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out, nil
}

// Architectures is what an image's platforms leave of the cell's machines:
// nil when it runs on every architecture the platform knows, or why it runs
// on none of the cell's machines.
func Architectures(ctx context.Context, nodes client.Reader, platforms []string) ([]cellv1.Architecture, string, error) {
	var runs []cellv1.Architecture
	for _, a := range []cellv1.Architecture{"amd64", "arm64"} {
		if slices.Contains(platforms, "linux/"+string(a)) {
			runs = append(runs, a)
		}
	}
	var list corev1.NodeList
	if err := nodes.List(ctx, &list); err != nil {
		return nil, "", err
	}
	var machines []string
	for _, n := range list.Items {
		a := n.Status.NodeInfo.Architecture
		if slices.Contains(runs, cellv1.Architecture(a)) {
			if len(runs) == 2 {
				return nil, "", nil
			}
			return runs, "", nil
		}
		if a != "" && !slices.Contains(machines, a) {
			machines = append(machines, a)
		}
	}
	if len(list.Items) == 0 {
		if len(runs) == 2 {
			return nil, "", nil
		}
		return runs, "", nil
	}
	return nil, fmt.Sprintf("The image runs on %s; the cell's machines are %s.", cmp.Or(strings.Join(platforms, ", "), "no known platform"), strings.Join(machines, ", ")), nil
}
