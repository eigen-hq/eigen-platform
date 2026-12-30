package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/catalog"
	"github.com/eigen-hq/eigen-platform/internal/inwords"
)

// An app that changes its source (E-641): from the catalog, an image or
// another repository to a repository it follows from then on. It is one
// update: the source brings its image and what is new in its manifest, and
// what the app has (data, settings, addresses, rights) stays.

// takesImage says whether d changes its app's image alone: a changed copy of
// its source (E-498), or a new source without an app manifest, whose rules
// know nothing of the app's data.
func takesImage(d *cellv1.Deploy) bool {
	st := d.Spec.Start
	return st.ImageOnly || st.Switch != "" && (d.Status.Detected == nil || d.Status.Detected.Kind != "manifest")
}

// switchBase is the manifest the app's settings are told from the old
// source's by: the catalog's entry of its image, which holds nothing people
// chose, else what the app's last deploy left, else the install. Without
// any, everything the app has counts as people's.
func (r *DeployReconciler) switchBase(ctx context.Context, app *cellv1.App, left, desired []byte) ([]byte, error) {
	entries, err := catalog.Entries(catalog.FS)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		a, b := app.Spec.Source.Image, e.Spec.Source.Image
		if a != nil && b != nil && a.Repository == b.Repository && a.Tag == b.Tag {
			return json.Marshal(e.Spec)
		}
	}
	if left != nil {
		return left, nil
	}
	var changes cellv1.ChangeRequestList
	if err := r.List(ctx, &changes); err != nil {
		return nil, client.IgnoreNotFound(err)
	}
	for _, cr := range changes.Items {
		if cr.Spec.Action == actionInstall && cr.Spec.Patch != nil && cr.Status.AppUID == string(app.UID) {
			whole, err := wholeChange(ctx, r.Reader, &cr)
			if err != nil {
				return nil, err
			}
			return whole.Spec.Patch.Raw, nil
		}
	}
	return desired, nil
}

// switchEdits puts a new source's manifest onto the app live, whose old
// source left base: where both changed something people's wins, as a switch
// changes where the app comes from and nothing they set. The image is the
// new source's whole, its containers' too.
func switchEdits(base, live, desired []byte) (out []byte, why string, err error) {
	var b, l, d cellv1.AppSpec
	for raw, s := range map[*[]byte]*cellv1.AppSpec{&base: &b, &live: &l, &desired: &d} {
		if err := json.Unmarshal(*raw, s); err != nil {
			return nil, "", err
		}
	}
	if l.Source.Image == nil || d.Source.Image == nil {
		return nil, "it or its new source is a Helm chart, which cannot change places with an image", nil
	}
	if b.Source.Image == nil {
		b.Source.Image = &cellv1.ImageSource{}
	}
	// The image the app has counts as the old source's, not as people's.
	b.Version, b.Digests, b.Architectures = l.Version, l.Digests, l.Architectures
	b.Source.Image.Repository, b.Source.Image.Tag = l.Source.Image.Repository, l.Source.Image.Tag
	if base, err = json.Marshal(b); err != nil {
		return nil, "", err
	}
	// The sides change places: keepEdits lets its last one win.
	merged, why, err := keepEdits(base, desired, live)
	if err != nil || why != "" {
		return nil, why, err
	}
	var m cellv1.AppSpec
	if err := json.Unmarshal(merged, &m); err != nil {
		return nil, "", err
	}
	m.Version, m.Digests, m.Architectures = d.Version, d.Digests, d.Architectures
	m.Source.Image.Repository, m.Source.Image.Tag = d.Source.Image.Repository, d.Source.Image.Tag
	for i := range m.Source.Image.Containers {
		c := &m.Source.Image.Containers[i]
		for _, n := range d.Source.Image.Containers {
			if n.Name == c.Name {
				c.Repository, c.Tag = n.Repository, n.Tag
			}
		}
	}
	// Who the app is, where people find it and who may in are not the
	// source's to say.
	a := l.Access
	m.Title, m.UsedFor, m.Words, m.Owner, m.Backup = l.Title, l.UsedFor, l.Words, l.Owner, l.Backup
	m.Access.Subdomain, m.Access.Domain, m.Access.Aliases = a.Subdomain, a.Domain, a.Aliases
	m.Access.Groups, m.Access.Reach, m.Access.Auth.Mode = a.Groups, a.Reach, a.Auth.Mode
	m.Access.Ports = withAll(m.Access.Ports, a.Ports, func(p cellv1.Port) string { return p.Name })
	m.Access.Hosts = withAll(m.Access.Hosts, a.Hosts, func(h cellv1.Host) string { return h.Name })
	// A generated secret may be the key the app's data is encrypted with:
	// a variable that reads one keeps reading that one.
	m.Needs.Secrets = withAll(m.Needs.Secrets, l.Needs.Secrets, func(s string) string { return s })
	for _, e := range l.Source.Image.Env {
		if ref := e.ValueFrom; ref == nil || ref.SecretKeyRef == nil || !strings.Contains(ref.SecretKeyRef.Name, ".secrets.") {
			continue
		}
		for i := range m.Source.Image.Env {
			if m.Source.Image.Env[i].Name == e.Name {
				m.Source.Image.Env[i] = e
			}
		}
	}
	out, err = json.Marshal(m)
	return out, "", err
}

// withAll is list with those of have it lacks, by key.
func withAll[T any](list, have []T, key func(T) string) []T {
	for _, h := range have {
		if !slices.ContainsFunc(list, func(x T) bool { return key(x) == key(h) }) {
			list = append(list, h)
		}
	}
	return list
}

// keepData lets an update from source touch no data (E-641): volumes and the
// database never shrink, as a rollback keeps them (KeepSizes), and an app
// whose source changed keeps each volume under the name its data has, and
// its database. kept says what stays larger than the source asks; why, what
// cannot go together.
func keepData(merged []byte, live *cellv1.AppSpec, switched string) (out []byte, kept []string, why string, err error) {
	var m cellv1.AppSpec
	if err := json.Unmarshal(merged, &m); err != nil {
		return nil, nil, "", err
	}
	before, err := json.Marshal(m)
	if err != nil {
		return nil, nil, "", err
	}
	renamed := map[string]string{}
	if switched != "" {
		n, l := &m.Needs, live.Needs
		for _, v := range l.Volumes {
			n.Volumes = slices.DeleteFunc(n.Volumes, func(x cellv1.Volume) bool {
				same := x.Name != v.Name && x.MountPath != "" && x.MountPath == v.MountPath
				if same {
					renamed[x.Name] = v.Name
				}
				return same
			})
		}
		n.Volumes = withAll(n.Volumes, l.Volumes, func(v cellv1.Volume) string { return v.Name })
		if n.Database == nil {
			n.Database = l.Database
		}
		if l.Database != nil && n.Database.Engine != l.Database.Engine {
			return nil, nil, fmt.Sprintf("its data is in %s, and the new source works with %s", l.Database.Engine, n.Database.Engine), nil
		}
		if l.SharedDatabase != "" {
			n.Database, n.SharedDatabase = nil, l.SharedDatabase
		}
		n.Bucket = n.Bucket || l.Bucket
	}
	asks := *m.DeepCopy()
	m.KeepSizes(*live)
	for _, v := range m.Needs.Volumes {
		for _, a := range asks.Needs.Volumes {
			if a.Name == v.Name && v.Size.Cmp(a.Size) > 0 {
				kept = append(kept, fmt.Sprintf("volume %s at %s (the source asks for %s)", v.Name, inwords.Size(v.Size.Value()), inwords.Size(a.Size.Value())))
			}
		}
	}
	if a, d := asks.Needs.Database, m.Needs.Database; a != nil && d != nil {
		if was, now := a.Room(), d.Room(); now.Cmp(was) > 0 {
			kept = append(kept, fmt.Sprintf("the database at %s (the source asks for %s)", inwords.Size(now.Value()), inwords.Size(was.Value())))
		}
	}
	if out, err = json.Marshal(m); err != nil {
		return nil, nil, "", err
	}
	if string(out) == string(before) {
		// Untouched as merged, with the nulls the source sets.
		return merged, nil, "", nil
	}
	text := string(out)
	for _, from := range slices.Sorted(maps.Keys(renamed)) {
		to := renamed[from]
		text = strings.ReplaceAll(text, ".volumes."+from+".", ".volumes."+to+".")
	}
	if len(renamed) > 0 {
		m = cellv1.AppSpec{}
		if err := json.Unmarshal([]byte(text), &m); err != nil {
			return nil, nil, "", err
		}
		if m.Source.Image != nil {
			for i := range m.Source.Image.Containers {
				for j := range m.Source.Image.Containers[i].Mounts {
					mt := &m.Source.Image.Containers[i].Mounts[j]
					if to, ok := renamed[mt.Volume]; ok {
						mt.Volume = to
					}
				}
			}
		}
		out, err = json.Marshal(m)
		return out, kept, "", err
	}
	return out, kept, "", nil
}

// switchReason says what a change of source does, for who decides.
func switchReason(d *cellv1.Deploy, onlyImage bool) string {
	what := d.Spec.Input.URL
	if d.Spec.Input.Ref != "" {
		what += " at " + d.Spec.Input.Ref
	}
	s := "Takes " + d.Spec.Start.Name + " from its repository " + what + " from now on. Its data, settings, addresses and who may open it stay."
	if onlyImage {
		s += " The repository does not say how the app is set up, so only the image changes."
	}
	switch u := d.Spec.Updates; {
	case u == nil:
		s += " It then holds its version."
	case u.Follow == cellv1.FollowReleases:
		s += " It then follows each new release."
	default:
		s += " It then follows every new commit."
	}
	return s
}
