package controller

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"k8s.io/apimachinery/pkg/api/equality"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// base is the manifest a revision of d compares with: that of d's latest
// change still in place, else what the deploy d follows left (from).
func (r *DeployReconciler) base(ctx context.Context, d *cellv1.Deploy) ([]byte, error) {
	cr, _, err := r.inPlace(ctx, d, d.Spec.Start.AppUID)
	if err != nil {
		return nil, err
	}
	if cr != nil {
		return r.held(ctx, &cellv1.DeployBase{Change: cr.Name})
	}
	from := d.Status.From
	if from == nil {
		if from, err = r.from(ctx, d); err != nil {
			return nil, err
		}
	}
	return r.held(ctx, from)
}

// from names what holds the manifest the deploy d runs again left on d's
// app to compare with; nil when not known. One with a change still in
// place left its first manifest (the rules', or the packer's first of a
// build) when its first change took effect, so
// later fixes count as edits on top; else, and always for a Compose file,
// which the rules do not read, the manifest of that change. One that
// changed nothing names itself in its status.from, its status.manifest
// being what the app has, and one whose change did not take effect carries
// on there what it took from the deploy before it, so a row of failed runs
// does not lose it. Only deploys of d's app count: not another app's, nor
// an install of an app gone since.
func (r *DeployReconciler) from(ctx context.Context, d *cellv1.Deploy) (*cellv1.DeployBase, error) {
	uid, name := d.Spec.Start.AppUID, d.Spec.Start.Follows
	if uid == "" || name == "" {
		return nil, nil
	}
	var f cellv1.Deploy
	if err := r.Get(ctx, client.ObjectKey{Name: name}, &f); err != nil {
		return nil, client.IgnoreNotFound(err)
	}
	if f.Spec.Start == nil || f.Spec.Start.AppUID != "" && f.Spec.Start.AppUID != uid {
		return nil, nil
	}
	cr, first, err := r.inPlace(ctx, &f, uid)
	switch {
	case err != nil:
		return nil, err
	case cr != nil && first != nil && !compose(&f):
		return &cellv1.DeployBase{Change: first.Name}, nil
	case cr != nil:
		return &cellv1.DeployBase{Change: cr.Name}, nil
	case f.Spec.Start.AppUID == "":
		// An install that put nothing in place on d's app.
		return nil, nil
	case f.Status.From != nil:
		return f.Status.From.DeepCopy(), nil
	}
	return nil, nil
}

// held is the manifest what b names holds; nil when it is gone, which
// fails the run that compares with it.
func (r *DeployReconciler) held(ctx context.Context, b *cellv1.DeployBase) ([]byte, error) {
	switch {
	case b == nil:
	case b.Change != "":
		// Past the cache, which holds a change that ended without its long texts.
		var cr cellv1.ChangeRequest
		if err := r.Reader.Get(ctx, client.ObjectKey{Name: b.Change}, &cr); err != nil {
			return nil, client.IgnoreNotFound(err)
		}
		return manifestOf(&cr), nil
	case b.Deploy != "":
		var f cellv1.Deploy
		if err := r.Get(ctx, client.ObjectKey{Name: b.Deploy}, &f); err != nil || f.Status.Manifest == nil {
			return nil, client.IgnoreNotFound(err)
		}
		return f.Status.Manifest.Raw, nil
	}
	return nil, nil
}

// inPlace is the latest revision's change of f still in place on app uid,
// and f's first change when it took effect on it: the rules' (revision 0),
// or the packer's first manifest of a build it packed, which has none. A
// change took effect when it succeeded, or as an install that failed after
// it applied, which leaves the app as installed for diagnosis. An update
// that failed rolled the spec back.
func (r *DeployReconciler) inPlace(ctx context.Context, f *cellv1.Deploy, uid string) (*cellv1.ChangeRequest, *cellv1.ChangeRequest, error) {
	changes, err := r.changes(ctx, f)
	if err != nil {
		return nil, nil, err
	}
	var out, first *cellv1.ChangeRequest
	latest, lowest := int64(-1), int64(-1)
	for i, cr := range changes {
		rev, err := strconv.ParseInt(cr.Name[strings.LastIndex(cr.Name, "-r")+2:], 10, 32)
		if err != nil {
			continue
		}
		put := cr.Status.AppUID == uid && (cr.Status.Phase == cellv1.RunSucceeded ||
			cr.Spec.Action == actionInstall && cr.Status.Phase == cellv1.RunFailed && cr.Status.AppliedAt != nil)
		if lowest < 0 || rev < lowest {
			first, lowest = nil, rev
			if put {
				first = &changes[i]
			}
		}
		if put && rev > latest {
			out, latest = &changes[i], rev
		}
	}
	return out, first, nil
}

// manifestOf is the manifest change cr of a deploy put in place, nil when
// not known. Every update a deploy records carries its manifest: deploys and
// the field reach cells in one release, so no older change lacks it.
func manifestOf(cr *cellv1.ChangeRequest) []byte {
	switch {
	case cr == nil:
	case cr.Spec.Action == actionInstall && cr.Spec.Patch != nil:
		return cr.Spec.Patch.Raw
	case cr.Spec.Manifest != nil:
		return cr.Spec.Manifest.Raw
	}
	return nil
}

// take sets keys of to as from has them: absent where from lacks them.
// Nil maps take nothing.
func take(to, from map[string]any, keys ...string) {
	if to == nil || from == nil {
		return
	}
	for _, k := range keys {
		if v, ok := from[k]; ok {
			to[k] = v
		} else {
			delete(to, k)
		}
	}
}

// keepEdits puts what the source changed from base to desired onto live,
// the app as it is, so what people set on it since its last deploy stays
// (E-195); why says what both changed where neither can win.
func keepEdits(base, live, desired []byte) (out []byte, why string, err error) {
	// Numbers stay as written: a float would round a large integer.
	decode := func(raw []byte, v *any) error {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		return dec.Decode(v)
	}
	var b, l, d any
	if err := errors.Join(decode(base, &b), decode(live, &l), decode(desired, &d)); err != nil {
		return nil, "", err
	}
	// The app's image is one setting: a repository people moved, as to a
	// mirror, with another version from the source could pull a release
	// the repository lacks.
	ref := func(v any) []any {
		m, _ := v.(map[string]any)
		src, _ := m["source"].(map[string]any)
		img, _ := src["image"].(map[string]any)
		return []any{img["repository"], img["tag"], m["version"], m["digests"]}
	}
	same := equality.Semantic.DeepEqual
	rb, rl, rd := ref(b), ref(l), ref(d)
	if !same(rl[0], rb[0]) && !same(rb, rd) && !same(rl[0], rd[0]) {
		return nil, "source.image.repository changed on the app since its last deploy, and the new source brings another image", nil
	}
	// So does a container without a repository of its own: it pulls the
	// tag the source gives it from the app's moved repository.
	if !same(rl[0], rb[0]) && !same(ownTags(b), ownTags(d)) {
		return nil, "source.image.repository changed on the app since its last deploy, and the new source changes a container of the app's image", nil
	}
	if !same(rb, rl) && !same(rb, rd) {
		// Both changed the image: the source's comes whole, so a version
		// never meets another repository. Only the chosen version's pin
		// comes with it; pins people added for others merge as usual.
		lm, _ := l.(map[string]any)
		dm, _ := d.(map[string]any)
		take(lm, dm, "version")
		v, _ := dm["version"].(string)
		dd, _ := dm["digests"].(map[string]any)
		if ld, _ := lm["digests"].(map[string]any); ld != nil || dd[v] != nil {
			if ld == nil {
				ld = map[string]any{}
				lm["digests"] = ld
			}
			if dg, ok := dd[v]; ok {
				ld[v] = dg
			} else {
				delete(ld, v)
			}
		}
		ls, _ := lm["source"].(map[string]any)
		ds, _ := dm["source"].(map[string]any)
		li, _ := ls["image"].(map[string]any)
		di, _ := ds["image"].(map[string]any)
		take(li, di, "repository", "tag")
	}
	merged, why := merge3(b, l, d, "")
	if why != "" {
		return nil, why, nil
	}
	out, err = json.Marshal(merged)
	return out, "", err
}

// ownTags is the tags of an app's containers that pull from its repository,
// by name.
func ownTags(app any) map[string]any {
	out := map[string]any{}
	m, _ := app.(map[string]any)
	src, _ := m["source"].(map[string]any)
	img, _ := src["image"].(map[string]any)
	cs, _ := img["containers"].([]any)
	for _, c := range cs {
		if c, _ := c.(map[string]any); c["repository"] == nil {
			out[fmt.Sprint(c["name"])] = c["tag"]
		}
	}
	return out
}

// absent is a key a side does not have, unlike one set to null.
type missing struct{}

var absent any = missing{}

// merge3 is the three-way merge of one value at path at: a value the
// source kept takes live's, one people kept takes the source's. Maps
// merge by key, and lists by each item's name or path, down to what both
// changed: there the source wins, but a list without such keys that both
// changed is a conflict, as is a value both changed differently where one
// side takes it from a reference (valueFrom).
// A key set to null stays, unlike one absent.
func merge3(base, live, desired any, at string) (any, string) {
	same := equality.Semantic.DeepEqual
	switch {
	case same(base, desired):
		return live, ""
	case same(base, live), same(live, desired):
		return desired, ""
	}
	if _, obj := base.(map[string]any); obj && desired == absent {
		// The source removed an object: all of it goes, what people added
		// inside too, as a part of it alone may not hold. A list's items
		// are whole, so those people added stay.
		return absent, ""
	}
	if _, obj := base.(map[string]any); obj && live == absent {
		// People removed an object the source changed: it comes back
		// whole, as the source has it.
		return desired, ""
	}
	if m, ok := asEach[map[string]any](base, live, desired); ok {
		get := func(m map[string]any, k string) any {
			if v, ok := m[k]; ok {
				return v
			}
			return absent
		}
		// A value and a valueFrom are one setting: both sides changed it,
		// one of them to a reference, is a conflict (a merged reference
		// could name a Secret and a ConfigMap at once).
		one := func(m map[string]any) []any { return []any{get(m, "value"), get(m, "valueFrom")} }
		from := func(p []any) bool { return p[1] != absent && p[1] != nil }
		if b, l, d := one(m[0]), one(m[1]), one(m[2]); !same(b, l) && !same(b, d) && !same(l, d) && (from(l) || from(d)) {
			return nil, at + " changed on the app since its last deploy, and the new source changes it too"
		}
		// So are a container's repository and tag, as for the app's image.
		img := func(m map[string]any) []any { return []any{get(m, "repository"), get(m, "tag")} }
		if b, l, d := img(m[0]), img(m[1]), img(m[2]); !same(l[0], b[0]) && !same(b, d) && !same(l[0], d[0]) {
			return nil, at + " changed on the app since its last deploy, and the new source changes it too"
		} else if !same(b, l) && !same(b, d) {
			take(m[1], m[2], "repository", "tag")
		}
		out := map[string]any{}
		for _, side := range m[1:] {
			for k := range side {
				if _, done := out[k]; done {
					continue
				}
				v, why := merge3(get(m[0], k), get(m[1], k), get(m[2], k), join(at, k))
				if why != "" {
					return nil, why
				}
				if v != absent {
					out[k] = v
				}
			}
		}
		return out, ""
	}
	if l, ok := asEach[[]any](base, live, desired); ok {
		return mergeList(l[0], l[1], l[2], at)
	}
	return desired, ""
}

// mergeList merges lists by each item's name or path: the source drops,
// changes and adds items, and what people added stays. An item people
// removed stays removed unless the source changed it. The order is the
// source's, or people's when only they moved items all three have; an item
// only the other side has goes after the item before it there. Both moving
// those items differently is a conflict, as is a key two items share.
func mergeList(base, live, desired []any, at string) (any, string) {
	index := func(list []any) (map[string]any, bool) {
		out := map[string]any{}
		for _, v := range list {
			k := itemKey(v)
			if _, dup := out[k]; k == "" || dup {
				return nil, false
			}
			out[k] = v
		}
		return out, true
	}
	b, okB := index(base)
	l, okL := index(live)
	d, okD := index(desired)
	if !okB || !okL || !okD {
		return nil, at + " changed on the app since its last deploy, and the new source changes it too"
	}
	keep := map[string]any{}
	for _, v := range live {
		k := itemKey(v)
		was, inBase := b[k]
		if !inBase {
			was = absent
		}
		now, inDesired := d[k]
		switch {
		case inDesired:
			m, why := merge3(was, v, now, at+"["+k+"]")
			if why != "" {
				return nil, why
			}
			keep[k] = m
		case !inBase:
			keep[k] = v
		}
	}
	for _, v := range desired {
		k := itemKey(v)
		was, inBase := b[k]
		if _, inLive := l[k]; !inLive && (!inBase || !equality.Semantic.DeepEqual(was, v)) {
			keep[k] = v
		}
	}
	shared := func(list []any) []string {
		var out []string
		for _, v := range list {
			k := itemKey(v)
			_, inB := b[k]
			_, inL := l[k]
			_, inD := d[k]
			if inB && inL && inD {
				out = append(out, k)
			}
		}
		return out
	}
	first, second, in := desired, live, d
	if sb, sl, sd := shared(base), shared(live), shared(desired); !slices.Equal(sl, sb) {
		if !slices.Equal(sd, sb) && !slices.Equal(sd, sl) {
			return nil, "the order of " + at + " changed on the app since its last deploy, and the new source changes it too"
		}
		first, second, in = live, desired, l
	}
	after, prev := map[string][]string{}, ""
	for _, v := range second {
		k := itemKey(v)
		if _, ok := in[k]; ok {
			prev = k
			continue
		}
		after[prev] = append(after[prev], k)
	}
	out := []any{}
	take := func(keys ...string) {
		for _, k := range keys {
			if v, ok := keep[k]; ok {
				out = append(out, v)
				delete(keep, k)
			}
		}
	}
	take(after[""]...)
	for _, v := range first {
		k := itemKey(v)
		take(k)
		take(after[k]...)
	}
	if len(out) == 0 && desired == nil {
		return absent, ""
	}
	return out, ""
}

// asEach gives vs as Ts, a missing value as the zero T; false unless each
// is a T or missing, and one is a T. A null is a value of its own: where
// one side has it, the source wins, and a null the source sets fails the
// update loudly (record).
func asEach[T any](vs ...any) ([]T, bool) {
	out, some := make([]T, len(vs)), false
	for i, v := range vs {
		if v == absent {
			continue
		}
		t, ok := v.(T)
		if !ok {
			return nil, false
		}
		out[i], some = t, true
	}
	return out, some
}

func join(at, k string) string {
	if at == "" {
		return k
	}
	return at + "." + k
}

func itemKey(v any) string {
	m, _ := v.(map[string]any)
	for _, f := range []string{"name", "path"} {
		if s, ok := m[f].(string); ok && s != "" {
			return f + "=" + s
		}
	}
	return ""
}
