package v1alpha1

import (
	"encoding/json"
	"slices"
	"strings"

	jsonpatch "github.com/evanphx/json-patch/v5"
	"k8s.io/apimachinery/pkg/api/equality"
	"k8s.io/apimachinery/pkg/api/resource"
)

// What a catalog entry brings an app that has its versions from there
// (E-1170): a new version may read a setting, need a volume or use another
// app, and says so in its manifest. An update brings that along.

// ownKeys are what the catalog leaves to the app: whose it is, what it is
// called, where it runs, who opens it, and the version, which updates bring.
// What it is for is the catalog's to say until a person says it (E-1250).
var ownKeys = []string{"owner", "copyOf", "assistant", "title", "version", "digests", "architectures", "autoUpdate", "paused", "placement", "secondCopy",
	"access.subdomain", "access.domain", "access.aliases", "access.groups", "access.reach"}

// Brings is what entry, the catalog's, has that app lacks, as merge patches
// of app's spec, nil for nothing. What itself holds comes with an update; what
// asks holds gives the app or anyone more than now, so an admin says yes to
// it once (Opens). kept are the settings that stay as they are on the app, by
// changedKeys' names: what a person set, and what changes of agents did.
//
// The app's own additions stay, room only grows, and nothing goes: a setting
// the catalog dropped does no harm. What would move the app's data is left to
// a person altogether.
//
// Either of them leaves an app the operator can run (Unfilled, E-1171). An
// entry whose settings read what this app does not have, such as the cell's
// sign-in in one installed without it, is for an app set up otherwise: it
// brings nothing at all.
func Brings(app, entry *App, kept []string) (itself, asks json.RawMessage, err error) {
	kept = slices.Concat(kept, app.Chosen(), ownKeys)
	if app.Spec.Access.Auth.Mode != entry.Spec.Access.Auth.Mode {
		kept = append(kept, "access.auth") // fixed once installed
	}
	if stays(kept, "usedFor", false) {
		kept = append(kept, "words") // a person's word holds in every language
	}
	var cur, want map[string]any
	base, err := asMap(app.Spec, &cur)
	if err != nil {
		return nil, nil, err
	}
	if _, err := asMap(entry.Spec, &want); err != nil {
		return nil, nil, err
	}
	full, _ := brought(cur, want, "", kept).(map[string]any)
	leaveOff(full, cur, kept)

	// Each part is judged alone, so one that waits holds up no other.
	var takes, waits [][]string
	for k, v := range full {
		parts := [][]string{{k}}
		if m, ok := v.(map[string]any); ok && (k == "needs" || k == "access") {
			parts = nil
			for sub := range m {
				parts = append(parts, []string{k, sub})
			}
		}
		for _, at := range parts {
			if equality.Semantic.DeepEqual(part(cur, at), part(full, at)) {
				continue
			}
			next, _, err := withParts(cur, full, at)
			switch {
			case err != nil:
				return nil, nil, err
			case movesData(app.Spec, next):
			case at[0] != "source" && Opens(app.Name, app.Spec, next):
				waits = append(waits, at)
			default:
				takes = append(takes, at)
			}
		}
	}
	runs := func(parts [][]string) bool {
		next, _, err := withParts(cur, full, parts...)
		return err == nil && (&App{Spec: next}).Unfilled() == ""
	}
	if !runs(takes) {
		// Settings that read what the app waits for would stop it: they wait
		// too.
		settings := func(at []string) bool { return at[0] == "source" }
		if i := slices.IndexFunc(takes, settings); i >= 0 && len(waits) > 0 {
			waits, takes = append(waits, takes[i]), slices.Delete(takes, i, i+1)
		}
		if !runs(takes) || !runs(slices.Concat(takes, waits)) {
			return nil, nil, nil
		}
	}
	if !runs(waits) {
		// Asked for before the rest came: the yes brings that too.
		waits = append(waits, takes...)
	}
	patch := func(parts [][]string) (json.RawMessage, error) {
		if len(parts) == 0 {
			return nil, nil
		}
		_, raw, err := withParts(cur, full, parts...)
		if err != nil {
			return nil, err
		}
		return jsonpatch.CreateMergePatch(base, raw)
	}
	if itself, err = patch(takes); err != nil {
		return nil, nil, err
	}
	asks, err = patch(waits)
	return itself, asks, err
}

// leaveOff takes the variables out of full, what an app is to become, that it
// does not have yet and that read a need a person switched off: they stay off
// with it, as when the person did it (DeploySetup).
func leaveOff(full, cur map[string]any, kept []string) {
	var next App
	if raw, err := json.Marshal(full); err != nil || json.Unmarshal(raw, &next.Spec) != nil {
		return // read before and after: it always reads
	}
	values := next.Values()
	image := func(spec map[string]any) map[string]any {
		m, _ := part(spec, []string{"source", "image"}).(map[string]any)
		return m
	}
	clean := func(of, was map[string]any) {
		env, _ := of["env"].([]any)
		old, _ := was["env"].([]any)
		had := itemNames(old)
		names := itemNames(env)
		var left []any
		for i, e := range env {
			p := unfilled(e, values)
			need, _, _ := strings.Cut(strings.TrimPrefix(p, "."), ".")
			if p == "" || names == nil || slices.Contains(had, names[i]) || !stays(kept, "needs."+need, true) {
				left = append(left, e)
			}
		}
		if len(left) < len(env) {
			of["env"] = left
		}
	}
	img, was := image(full), image(cur)
	if img == nil {
		return
	}
	clean(img, was)
	more, _ := img["containers"].([]any)
	before, _ := was["containers"].([]any)
	names, had := itemNames(more), itemNames(before)
	for i, c := range more {
		c, _ := c.(map[string]any)
		var old map[string]any
		if names != nil {
			if j := slices.Index(had, names[i]); j >= 0 {
				old, _ = before[j].(map[string]any)
			}
		}
		clean(c, old)
	}
}

// Opens tells whether next gives the app, or anyone through it, something
// cur does not: what only an admin allows.
func Opens(app string, cur, next AppSpec) bool {
	n := *next.DeepCopy()
	n.Source = cur.Source
	named, kinds := Widens(app, cur, n)
	return len(named)+len(kinds) > 0 || AddsCommandRules(&cur, &n) || SetsReset(&cur, &n)
}

// BeyondCatalog says why next is more than an update from the catalog does
// to app by itself, "" for nothing more.
func (a *App) BeyondCatalog(next AppSpec) string {
	cur, err := a.Spec.plain()
	if err != nil {
		return "the app's spec cannot be read"
	}
	own := slices.DeleteFunc(changedKeys(cur, next), func(k string) bool {
		return k == "version" || strings.HasPrefix(k, "digests") || !stays(ownKeys, k, false)
	})
	switch {
	case len(own) > 0:
		return "it changes " + inWords(own)
	case movesData(cur, next):
		return "it changes where the app keeps its data"
	case Opens(a.Name, cur, next):
		return "it lets the app do more than before"
	}
	return ""
}

// Sets are the settings the change set as it went through, by changedKeys'
// names.
func (cr *ChangeRequest) Sets() []string {
	var prev AppSpec
	if cr.Status.Phase != RunSucceeded || cr.Status.PreviousSpec == nil || json.Unmarshal(cr.Status.PreviousSpec.Raw, &prev) != nil {
		return nil
	}
	next, ok, err := cr.Spec.Next(&App{Spec: prev})
	if !ok || err != nil {
		return nil
	}
	return changedKeys(prev, next)
}

func asMap(spec AppSpec, into *map[string]any) ([]byte, error) {
	raw, err := json.Marshal(spec)
	if err != nil {
		return nil, err
	}
	return raw, json.Unmarshal(raw, into)
}

// part is what m holds at a path of one or two keys.
func part(m map[string]any, at []string) any {
	if len(at) == 1 {
		return m[at[0]]
	}
	sub, _ := m[at[0]].(map[string]any)
	return sub[at[1]]
}

// withParts is cur with parts as in full.
func withParts(cur, full map[string]any, parts ...[]string) (spec AppSpec, raw []byte, err error) {
	out := map[string]any{}
	for k, v := range cur {
		out[k] = v
	}
	for _, at := range parts {
		if len(at) == 1 {
			out[at[0]] = full[at[0]]
			continue
		}
		was, _ := out[at[0]].(map[string]any)
		sub := map[string]any{at[1]: part(full, at)}
		for k, v := range was {
			if k != at[1] {
				sub[k] = v
			}
		}
		out[at[0]] = sub
	}
	if raw, err = json.Marshal(out); err == nil {
		err = json.Unmarshal(raw, &spec)
	}
	return spec, raw, err
}

// brought is has, the app's value at a path, with what the catalog wants.
func brought(has, want any, at string, kept []string) any {
	if holds(has, want, at) {
		return has
	}
	in := func(k string) string { return strings.TrimPrefix(at+"."+k, ".") }
	switch want := want.(type) {
	case map[string]any:
		was, ok := has.(map[string]any)
		if !ok || whole(at, want) {
			return want
		}
		out := map[string]any{}
		for k, v := range was {
			out[k] = v
		}
		for k, v := range want {
			_, there := was[k]
			if m, _ := v.(map[string]any); !stays(kept, in(k), !there || whole(in(k), m)) {
				out[k] = brought(was[k], v, in(k), kept)
			}
		}
		return out
	case []any:
		was, _ := has.([]any)
		names, had := itemNames(want), itemNames(was)
		var out []any
		switch {
		case ordered(at):
			return want
		case names == nil || had == nil && len(was) > 0:
			out = slices.Clone(was)
			for _, v := range want {
				if !slices.ContainsFunc(was, func(w any) bool { return holds(w, v, at) }) {
					out = append(out, v)
				}
			}
			return out
		}
		// The catalog's order, as one setting may read another before it.
		for i, v := range want {
			j := slices.Index(had, names[i])
			m, _ := v.(map[string]any)
			switch {
			case stays(kept, in(names[i]), j < 0 || whole(in(names[i]), m)):
				if j >= 0 {
					out = append(out, was[j])
				}
			case j >= 0:
				out = append(out, brought(was[j], v, in(names[i]), kept))
			case at == "needs.credentials":
				// The app does not wait for a key nobody has entered yet:
				// its page asks for it.
				m["optional"] = true
				out = append(out, m)
			default:
				out = append(out, v)
			}
		}
		for j, v := range was {
			if !slices.Contains(names, had[j]) {
				out = append(out, v)
			}
		}
		return out
	}
	if roomy(at) {
		if bigger, ok := larger(has, want); ok {
			return bigger
		}
	}
	return want
}

// stays tells whether one of kept holds the setting at a path, or, where the
// catalog's would come whole, one inside it.
func stays(kept []string, at string, whole bool) bool {
	return slices.ContainsFunc(kept, func(k string) bool {
		return k == at || strings.HasPrefix(at, k+".") || whole && strings.HasPrefix(k, at+".")
	})
}

// whole tells whether the map at a path is one setting, whose parts do not
// mix with the app's: a variable is a value or a reference, a probe asks a
// path or runs a command.
func whole(at string, m map[string]any) bool {
	up := strings.Split(at, ".")
	_, value := m["value"]
	_, from := m["valueFrom"]
	return value || from || len(up) > 1 && up[len(up)-2] == "probes"
}

// ordered tells a list that says one thing as a whole: a command.
func ordered(at string) bool {
	return strings.HasSuffix(at, ".command") || strings.HasSuffix(at, ".args") || strings.HasSuffix(at, ".reset")
}

// holds tells whether has covers want already: the cluster adds defaults, the
// app may have more room, and a word that only explains changes nothing.
func holds(has, want any, at string) bool {
	switch want := want.(type) {
	case map[string]any:
		was, ok := has.(map[string]any)
		if !ok {
			return has == nil && len(want) == 0
		}
		for k, v := range want {
			if slices.Contains([]string{"description", "purpose", "why"}, k) {
				continue
			}
			if !holds(was[k], v, at+"."+k) {
				return false
			}
		}
		return true
	case []any:
		was, _ := has.([]any)
		if names, had := itemNames(want), itemNames(was); names != nil && had != nil {
			for i, v := range want {
				if j := slices.Index(had, names[i]); j < 0 || !holds(was[j], v, at+"."+names[i]) {
					return false
				}
			}
			return true
		}
		if ordered(at) {
			return equality.Semantic.DeepEqual(was, want)
		}
		return !slices.ContainsFunc(want, func(v any) bool {
			return !slices.ContainsFunc(was, func(w any) bool { return holds(w, v, at) })
		})
	}
	if roomy(at) {
		if bigger, ok := larger(has, want); ok {
			return bigger == has
		}
	}
	return equality.Semantic.DeepEqual(has, want)
}

// roomy tells whether the setting at a path is memory, processor or space:
// that only grows.
func roomy(at string) bool {
	return strings.Contains(at, ".resources.") || strings.HasPrefix(at, "needs.") && (strings.HasSuffix(at, ".size") || strings.HasSuffix(at, ".memory"))
}

// larger is the larger of two amounts, has where they are equal; none given
// is the smallest.
func larger(has, want any) (any, bool) {
	w, ok := want.(string)
	if !ok {
		return nil, false
	}
	b, err := resource.ParseQuantity(w)
	if err != nil {
		return nil, false
	}
	h, _ := has.(string)
	a, err := resource.ParseQuantity(h)
	if err != nil && has != nil {
		return nil, false
	}
	if has == nil && !b.IsZero() || b.Cmp(a) > 0 {
		return want, true
	}
	return has, true
}

// itemNames are the names of a list's entries (entryNames), that of another
// app it uses with them.
func itemNames(list []any) []string {
	named := make([]any, len(list))
	for i, x := range list {
		m, _ := x.(map[string]any)
		if app, ok := m["app"].(string); ok {
			x = map[string]any{"name": app}
		}
		named[i] = x
	}
	return entryNames(named)
}
