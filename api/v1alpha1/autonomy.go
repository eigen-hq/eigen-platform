package v1alpha1

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/api/equality"
)

// What an agent's change needs a person for (E-690, after E-643): what a
// person set, what deletes data for good or has no way back, and what
// widens rights or reach while nobody asked for it. Everything else
// applies itself: the operator backs up, checks and rolls back.

// WhyPerson says why a person decides on an agent's change s of app (nil
// while it is not installed), "" when it applies itself. AskedFor makes the
// person's request the yes for what only a person starts; the API checked it.
func (s ChangeRequestSpec) WhyPerson(app *App) string {
	if s.Replace != nil || s.Manifest != nil {
		return "it replaces everything the app is set up with"
	}
	asked := s.AskedFor != ""
	switch s.Action {
	case "restart", "call":
		// A call is only recorded when a rule covers it (E-608).
		return ""
	case "command":
		switch {
		case s.Command.ByItself():
			return ""
		case !asked:
			return "it runs a command in the app that nobody asked for"
		case s.Command.Effect == EffectDelete:
			return "the command deletes something in the app"
		case app == nil || app.Unbacked():
			return "the app has no backup to go back to after the command"
		}
		return ""
	case "install":
		return s.whyInstall(asked)
	case "remove":
		switch {
		case s.DeleteData:
			return "it deletes the app's data for good"
		case asked || app != nil && app.Spec.CopyOf != nil && app.Spec.CopyOf.Trial:
			return ""
		}
		return "nobody asked to remove the app"
	case "restore":
		// One file comes back next to the original (E-570).
		if asked || s.Path != "" {
			return ""
		}
		return "it puts older data in place of today's"
	case "update", "":
		return s.whyUpdate(app, asked)
	}
	return "only a person starts it"
}

// Delicate tells whether a person's yes to change s of app (nil while it is
// not installed) takes more than a sign-in from days ago (E-1142): it opens the
// app or lets it reach further, runs something in it, or leaves it without its
// backups. The API holds an install to the catalog and looks after what deletes
// the app's data.
func (s ChangeRequestSpec) Delicate(app *App) bool {
	switch {
	case s.Command != nil:
		return !s.Command.Reads()
	case s.Replace != nil, s.Manifest != nil, s.ForAdmin(app) != "":
		return true
	case app == nil:
		return false
	}
	next, writes, err := s.Next(app)
	if !writes {
		return false
	}
	cur, e := app.Spec.plain()
	if err != nil || e != nil {
		return true // what cannot be read may do anything
	}
	named, kinds := Widens(s.App, cur, next)
	return len(named)+len(kinds) > 0 || standing(cur, next) != ""
}

// whyInstall reads an install; the API holds it to the catalog.
func (s ChangeRequestSpec) whyInstall(asked bool) string {
	var spec AppSpec
	switch {
	case s.Patch == nil || json.Unmarshal(s.Patch.Raw, &spec) != nil:
		return "the spec it writes cannot be read"
	case len(spec.CommandRules) > 0:
		return "it lets commands run in the app without anyone deciding"
	case !asked && spec.Needs.Mailboxes:
		return "the app reads and sends people's mail"
	case !asked && spec.Needs.Traces != nil:
		return "the app reads what people and agents write to each other"
	case !asked && spec.TraceModels:
		return "it shows others what people write to the app's AI"
	case !asked && spec.Knowledge != nil && spec.Knowledge.Read && len(spec.Knowledge.Shared) == 0:
		return "everything in the app becomes findable for all who may open it"
	case !asked && len(spec.Access.AppTools) > 0:
		return "the app uses other apps' tools in people's names"
	}
	return ""
}

func (s ChangeRequestSpec) whyUpdate(app *App, asked bool) string {
	cur, next, why := s.updates(app)
	if why != "" {
		return why
	}
	if why := standing(cur, next); why != "" {
		return why
	}
	if asked {
		return ""
	}
	if keys := app.choices(cur, next); len(keys) > 0 {
		return "a person set " + inWords(keys)
	}
	if left := changedKeys(cur, settled(cur, next)); len(left) > 0 {
		return "nobody asked to change " + inWords(left)
	}
	return ""
}

// updates is app's spec before and after the update s, or why a person has to
// look at any such update.
func (s ChangeRequestSpec) updates(app *App) (cur, next AppSpec, why string) {
	if app == nil {
		return cur, next, "the app is not installed"
	}
	next, ok, err := s.Next(app)
	if !ok || err != nil {
		return cur, next, "the spec it writes cannot be read"
	}
	if cur, err = app.Spec.plain(); err != nil {
		return cur, next, "the app's spec cannot be read"
	}
	if app.HasData() && !app.Backed() && cur.CopyOf == nil && MovesBuild(cur, next) {
		return cur, next, "a new version may change the app's data, which has no backup"
	}
	return cur, next, ""
}

// WhyPersonCatalog is WhyPerson of an agent's update s that the API made the
// catalog's: the version with what its entry brings (E-1250). Nobody has to
// have asked for each setting in it, as at night (E-1170); what the entry
// lets the app do more is no part of it.
func (s ChangeRequestSpec) WhyPersonCatalog(app *App) string {
	cur, next, why := s.updates(app)
	if why != "" {
		return why
	}
	if keys := app.choices(cur, next); s.AskedFor == "" && len(keys) > 0 {
		return "a person set " + inWords(keys)
	}
	return app.BeyondCatalog(next)
}

// standing says why next is a person's to decide also when one asked an
// agent for it: what stays given (commands that run by themselves, settings
// named safe), and what leaves the app without its data or its backups.
func standing(cur, next AppSpec) string {
	same := func(a, b any) bool {
		x, err1 := json.Marshal(a)
		y, err2 := json.Marshal(b)
		return err1 == nil && err2 == nil && string(x) == string(y)
	}
	switch {
	case cur.Owner != next.Owner || !same(cur.CopyOf, next.CopyOf) || !same(cur.Assistant, next.Assistant):
		return "it changes whose app it is"
	case AddsCommandRules(&cur, &next) || SetsReset(&cur, &next) || setsSetup(&cur, &next) || setsPersonKey(&cur, &next) || !same(cur.SafeConfig, next.SafeConfig):
		return "it changes what runs in the app without anyone deciding"
	case !same(cur.Backup, next.Backup):
		return "it changes how long the app's backups are kept"
	case movesData(cur, next):
		return "it changes where the app keeps its data"
	}
	return ""
}

// movesData tells whether next takes the app off data it has now or puts it
// on other data.
func movesData(cur, next AppSpec) bool {
	return cur.Needs.Database != nil && (next.Needs.Database == nil || cur.Needs.Database.Engine != next.Needs.Database.Engine) ||
		next.Needs.Database != nil && next.Needs.Database.CopyOf != nil && (cur.Needs.Database == nil || !equality.Semantic.DeepEqual(cur.Needs.Database.CopyOf, next.Needs.Database.CopyOf)) ||
		cur.Needs.SharedDatabase != next.Needs.SharedDatabase || cur.Needs.Bucket && !next.Needs.Bucket ||
		slices.ContainsFunc(cur.Needs.Volumes, func(v Volume) bool {
			return !slices.ContainsFunc(next.Needs.Volumes, func(n Volume) bool { return n.Name == v.Name })
		})
}

// settled is next with everything an agent changes by itself as in cur:
// what is left differs because of something a person starts. The app's name
// is a person's: a request says by it which app it means (E-690).
func settled(cur, next AppSpec) AppSpec {
	n := *next.DeepCopy()
	n.Version, n.Digests, n.Architectures, n.Words, n.Guests, n.Sealed = cur.Version, cur.Digests, cur.Architectures, cur.Words, cur.Guests, cur.Sealed
	// A site or trusted machines are a person's choice wherever they stand
	// (E-350): setting one is the agent's, moving off it is not.
	if cur.Placement.Site == "" {
		n.Placement.Site = ""
	}
	if n.Placement.Sensitive {
		n.Placement.Sensitive = cur.Placement.Sensitive
	}
	if c, i := cur.Source.Helm, n.Source.Helm; c != nil && i != nil {
		i.Version, i.Values = c.Version, sameRoom(c.Values, i.Values)
	}
	if c, i := cur.Source.Image, n.Source.Image; c != nil && i != nil {
		if plainTag(i.Tag) {
			i.Tag = c.Tag
		}
		i.Resources, i.Probes = c.Resources, probesBut(c.Probes, i.Probes)
		if configSafe(cur, next) {
			i.Env, i.Files = c.Env, c.Files
		}
		for k := range i.Containers {
			j := slices.IndexFunc(c.Containers, func(x Container) bool { return x.Name == i.Containers[k].Name })
			if j < 0 {
				continue
			}
			if plainTag(i.Containers[k].Tag) {
				i.Containers[k].Tag = c.Containers[j].Tag
			}
			i.Containers[k].Resources, i.Containers[k].Probes = c.Containers[j].Resources, probesBut(c.Containers[j].Probes, i.Containers[k].Probes)
		}
	}
	// More room only; the API checks that the disks have it.
	n = asRoomy(cur, n)
	// What lets in or reaches less (E-528, E-545, E-541).
	if cur.Narrows(next.Access.Reach) {
		n.Access.Reach = cur.Access.Reach
	}
	try := cur
	try.Rules = next.Rules
	if cur.RulesNarrow(&try) {
		n.Rules = cur.Rules
	}
	if cur.HoldsBack(next) {
		n.Access.Limits, n.Needs.Bandwidth = cur.Access.Limits, cur.Needs.Bandwidth
	}
	return n
}

// probesBut are cur where next only asks a container at another path, port or
// pace, and next where it brings a command: that runs in the app like any
// other (E-531), again and again, so somebody must ask for it.
func probesBut(cur, next *Probes) *Probes {
	if anew(cur.commands(), next.commands()) {
		return next
	}
	return cur
}

func (p *Probes) commands() (all [][]string) {
	if p == nil {
		return nil
	}
	for _, x := range []*Probe{p.Start, p.Ready, p.Live} {
		if x != nil {
			all = append(all, x.Command)
		}
	}
	return all
}

// anew tells whether has holds a command that had does not.
func anew(had, has [][]string) bool {
	return slices.ContainsFunc(has, func(c []string) bool {
		return len(c) > 0 && !slices.ContainsFunc(had, func(h []string) bool { return slices.Equal(h, c) })
	})
}

// addsCommands tells whether next starts a container with a command, or
// checks one with it, that cur does not have.
func addsCommands(cur, next *AppSpec) bool {
	all := func(i *ImageSource) [][]string {
		if i == nil {
			return nil
		}
		out := append(i.Probes.commands(), slices.Concat(i.Command, i.Args))
		for _, c := range i.Containers {
			out = append(append(out, c.Probes.commands()...), slices.Concat(c.Command, c.Args))
		}
		return out
	}
	return anew(all(cur.Source.Image), all(next.Source.Image))
}

// setsSetup tells whether next makes the app's first admin with a command cur
// does not have: the operator runs it by itself.
func setsSetup(cur, next *AppSpec) bool {
	var f FirstSignIn
	if cur.FirstSignIn != nil {
		f = *cur.FirstSignIn
	}
	n := next.FirstSignIn
	return n != nil && len(n.Command) > 0 && (!slices.Equal(n.Command, f.Command) || n.Container != f.Container)
}

// setsPersonKey tells whether next makes people's keys for the app with a
// command cur does not have (E-1196): the operator runs it by itself, too.
func setsPersonKey(cur, next *AppSpec) bool {
	var k PersonKey
	if cur.Access.Auth.PersonKey != nil {
		k = *cur.Access.Auth.PersonKey
	}
	n := next.Access.Auth.PersonKey
	return n != nil && (!slices.Equal(n.Command, k.Command) || n.Container != k.Container)
}

// sameRoom is a chart's values next with the memory and processor they give
// its containers as in cur: every chart names them resources, with limits
// and requests as Kubernetes has them.
func sameRoom(cur, next *apiextensionsv1.JSON) *apiextensionsv1.JSON {
	if next == nil {
		return nil
	}
	var a, b map[string]any
	if cur != nil && json.Unmarshal(cur.Raw, &a) != nil || json.Unmarshal(next.Raw, &b) != nil {
		return next
	}
	var walk func(a, b map[string]any)
	walk = func(a, b map[string]any) {
		for k, v := range b {
			m, ok := v.(map[string]any)
			if !ok {
				continue
			}
			was, _ := a[k].(map[string]any)
			if k == "resources" && onlyRoom(m) && onlyRoom(was) {
				if delete(b, k); was != nil {
					b[k] = was
				}
				continue
			}
			if walk(was, m); len(m) == 0 && was == nil {
				delete(b, k)
			}
		}
	}
	walk(a, b)
	if len(b) == 0 && cur == nil {
		return nil
	}
	raw, err := json.Marshal(b)
	if err != nil {
		return next
	}
	return &apiextensionsv1.JSON{Raw: raw}
}

// onlyRoom tells whether resources hold only memory, processor and
// temporary storage, no device.
func onlyRoom(resources map[string]any) bool {
	for k, v := range resources {
		m, ok := v.(map[string]any)
		if k != "limits" && k != "requests" || !ok {
			return false
		}
		for name := range m {
			if name != "memory" && name != "cpu" && name != "ephemeral-storage" {
				return false
			}
		}
	}
	return true
}

// plainTag tells an image tag that reads nothing of the app but its version.
func plainTag(tag string) bool {
	return !strings.Contains(versionPlaceholder.ReplaceAllLiteralString(tag, ""), "{{")
}

// plain is the spec as the cluster stores it, to compare with a patched one.
func (s *AppSpec) plain() (AppSpec, error) {
	var out AppSpec
	raw, err := json.Marshal(s)
	if err == nil {
		err = json.Unmarshal(raw, &out)
	}
	return out, err
}

// MovesBuild tells whether next runs another build than cur: it may change
// the data on start, and the old one may not run on it again.
func MovesBuild(cur, next AppSpec) bool {
	return slices.ContainsFunc(changedKeys(cur, next), func(k string) bool {
		return k == "version" || strings.HasPrefix(k, "digests") || k == "source.image.tag" || k == "source.image.repository" ||
			strings.HasPrefix(k, "source.helm.") && !strings.Contains(k, ".resources.") || strings.HasPrefix(k, "source.image.containers.") && (strings.HasSuffix(k, ".tag") || strings.HasSuffix(k, ".repository"))
	})
}

// KeepsData tells whether a rollback of the change leaves the app's data
// as it is, given the app's spec before it: a pause or a start (E-569), and
// what an agent did by itself unless it moved the app to another build
// (E-205, E-690), and what never reaches the data (E-910).
func (s ChangeRequestSpec) KeepsData(before AppSpec) bool {
	if s.Patch != nil {
		if _, ok := PausePatch(s.Patch.Raw); ok {
			return true
		}
	}
	if s.AroundApp(before) {
		return true
	}
	if s.Approval.By != PolicyAutonomy || s.AskedFor != "" {
		return false
	}
	next, ok, err := s.Next(&App{Spec: before})
	return !ok || err != nil || !MovesBuild(before, next)
}

// AroundApp tells whether the change only sets what the platform does around
// the app: who may open it and from where, how much comes in, its name, more room,
// whether it updates by itself (E-910) and what of it is in Knowledge
// (E-920). The app's program and its data see
// nothing of it, so it needs no backup before and applies at once, also on a
// cell that has no place for backups yet.
func (s ChangeRequestSpec) AroundApp(before AppSpec) bool {
	if s.Action != "" && s.Action != "update" || s.Patch == nil {
		return false
	}
	next, ok, err := s.Next(&App{Spec: before})
	if !ok || err != nil {
		return false
	}
	// More room comes while the app runs, and what it holds stays where it
	// is: a full one does not wait for its backup (E-942).
	keys := changedKeys(before, asRoomy(before, next))
	return (len(keys) > 0 || len(Grown(before, next)) > 0) && !slices.ContainsFunc(keys, func(k string) bool {
		return !slices.ContainsFunc([]string{"title", "usedFor", "words", "guests", "sealed", "autoUpdate", "safeConfig", "rules", "knowledge", "access.groups", "access.reach", "access.limits"}, func(of string) bool {
			return k == of || strings.HasPrefix(k, of+".")
		})
	})
}

// NeedsCopy tells whether the change may only run on app after a backup of
// its data (E-910): one that moves it to another build or changes where its
// data lies, and whatever works on the data itself. Settings and a removal
// go back or end without one, so a cell without a place for backups is not
// stuck with an app as it is.
func (s ChangeRequestSpec) NeedsCopy(app *App) bool {
	switch s.Action {
	case "remove":
		return false
	case "", "update":
	default:
		return true
	}
	next, ok, err := s.Next(app)
	if !ok || err != nil {
		return true
	}
	return MovesBuild(app.Spec, next) || movesData(app.Spec, next)
}

// asRoomy is next with the volumes and the database it grows as large as in
// cur: what is left differs in something else.
func asRoomy(cur, next AppSpec) AppSpec {
	n := *next.DeepCopy()
	for k, v := range n.Needs.Volumes {
		for _, c := range cur.Needs.Volumes {
			if c.Name == v.Name && v.Size.Cmp(c.Size) > 0 {
				n.Needs.Volumes[k].Size = c.Size
			}
		}
	}
	if c, d := cur.Needs.Database, n.Needs.Database; c != nil && d != nil {
		if was, now := c.Room(), d.Room(); now.Cmp(was) > 0 {
			d.Size = c.Size
		}
	}
	return n
}

// OnlyGrows tells whether the change gives the app more room and does
// nothing else (E-942).
func (s ChangeRequestSpec) OnlyGrows(before AppSpec) bool {
	if s.Action != "" && s.Action != "update" || s.Patch == nil {
		return false
	}
	next, ok, err := s.Next(&App{Spec: before})
	return ok && err == nil && len(Grown(before, next)) > 0 && len(changedKeys(before, asRoomy(before, next))) == 0
}

// --- what a person set ------------------------------------------------------

// Chosen are the settings of the app a person set, by changedKeys' names.
func (a *App) Chosen() []string {
	var keys []string
	_ = json.Unmarshal([]byte(a.Annotations[AnnotationChosen]), &keys)
	return keys
}

// Choose adds what a person changes from the app's spec to next to Chosen.
// The version is none of it: holding one is autoUpdate.
func (a *App) Choose(next AppSpec) {
	cur, err := a.Spec.plain()
	if err != nil {
		return
	}
	keys := slices.DeleteFunc(changedKeys(cur, next), func(k string) bool {
		return k == "version" || k == "architectures" || strings.HasPrefix(k, "digests") || strings.HasSuffix(k, ".tag") || k == "source.helm.version"
	})
	if len(keys) == 0 {
		return
	}
	all := slices.Compact(slices.Sorted(slices.Values(append(slices.Clone(keys), a.Chosen()...))))
	// Taken back to unset, the second copy is the platform's again (E-1673);
	// unset and chosen is what an older drop left.
	if next.SecondCopy == nil && slices.Contains(keys, "secondCopy") {
		all = slices.DeleteFunc(all, func(k string) bool { return k == "secondCopy" })
	}
	raw, err := json.Marshal(all)
	if err != nil {
		return
	}
	if a.Annotations == nil {
		a.Annotations = map[string]string{}
	}
	a.Annotations[AnnotationChosen] = string(raw)
}

// ByPerson tells whether what the change sets is a person's choice: they
// made it, asked for it, or edited it as they approved it.
func (s ChangeRequestSpec) ByPerson() bool {
	return s.Requester.Kind == "Human" || s.AskedFor != "" || s.Proposed != nil
}

// Held tells whether a person holds the app at its version.
func (a *App) Held() bool {
	return !a.Spec.AutoUpdate && slices.Contains(a.Chosen(), "autoUpdate")
}

// choices are the keys next changes that a person set, and the version of
// an app a person holds at it. A size is none: who gave an app 10 GB wanted
// it to have room, not to stop when they are full (E-942).
func (a *App) choices(cur, next AppSpec) []string {
	chosen := a.Chosen()
	var out []string
	for _, k := range changedKeys(cur, asRoomy(cur, next)) {
		if k == "version" && a.Held() || slices.ContainsFunc(chosen, func(c string) bool {
			return c == k || strings.HasPrefix(k, c+".") || strings.HasPrefix(c, k+".")
		}) {
			out = append(out, k)
		}
	}
	return out
}

// changedKeys names what differs between two specs, by its path in the
// manifest: access.groups, source.image.env.LOG_LEVEL, needs.volumes.data.size.
// The entries of a list with names count one by one, any other list whole.
func changedKeys(cur, next AppSpec) []string {
	a, b := map[string]string{}, map[string]string{}
	for spec, into := range map[*AppSpec]map[string]string{&cur: a, &next: b} {
		raw, err := json.Marshal(spec)
		var v any
		if err != nil || json.Unmarshal(raw, &v) != nil {
			return []string{"spec"}
		}
		flatten("", v, into)
	}
	keys := map[string]bool{}
	for k, v := range a {
		if w, ok := b[k]; !ok || v != w {
			keys[k] = true
		}
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			keys[k] = true
		}
	}
	return slices.Sorted(maps.Keys(keys))
}

func flatten(at string, v any, into map[string]string) {
	in := func(k string) string {
		if at == "" {
			return k
		}
		return at + "." + k
	}
	switch v := v.(type) {
	case map[string]any:
		for k, x := range v {
			flatten(in(k), x, into)
		}
		return
	case []any:
		if names := entryNames(v); names != nil {
			for i, x := range v {
				flatten(in(names[i]), x, into)
			}
			return
		}
	}
	raw, _ := json.Marshal(v)
	into[at] = string(raw)
}

// entryNames are the names (or paths) of a list's entries, nil when one has
// none or two share one.
func entryNames(list []any) []string {
	var names []string
	for _, x := range list {
		m, _ := x.(map[string]any)
		name, ok := m["name"].(string)
		if !ok {
			name, ok = m["path"].(string)
		}
		if !ok || name == "" || slices.Contains(names, name) {
			return nil
		}
		names = append(names, name)
	}
	return names
}

// inWords says what keys are, for the person who decides.
func inWords(keys []string) string {
	words := []struct{ prefix, says string }{
		{"access.groups", "who may open the app"}, {"access.reach", "from where people reach the app"}, {"rules", "from where people reach the app"},
		{"access.limits", "how much the app takes on"}, {"access.platformApi", "what the app may do in the platform"}, {"access.platformEvents", "what the app may do in the platform"},
		{"access.appTools", "which other apps it uses"}, {"access", "how people reach the app"},
		{"needs.volumes", "how much room the app has"}, {"needs.database", "how much room the app has"}, {"needs.outbound", "what the app reaches outside"},
		{"needs.internet", "what the app reaches outside"}, {"needs.mailboxes", "whether the app reads people's mail"}, {"needs.bandwidth", "how much the app sends"}, {"needs", "what the app gets from the cell"},
		{"placement", "where the app runs"}, {"paused", "whether the app runs"}, {"traceModels", "who sees what people write to the app's AI"}, {"knowledge", "what of the app goes to Knowledge"}, {"version", "the version it stays at"}, {"digests", "the version it stays at"}, {"autoUpdate", "whether it updates by itself"},
		{"title", "the app's name"}, {"usedFor", "the app's name"}, {"words", "the app's name"}, {"guests", "what it says of people from outside"}, {"sealed", "who can open what a person keeps in the app"}, {"secondCopy", "whether it keeps a second copy"}, {"health", "how the platform checks the app"},
		{"source.image.env", "the app's settings"}, {"source.image.files", "the app's settings"}, {"source.helm.values", "the app's settings"},
		{"source", "what the app runs"},
	}
	var says []string
	for _, k := range keys {
		w := "the setting " + k
		if i := slices.IndexFunc(words, func(x struct{ prefix, says string }) bool { return k == x.prefix || strings.HasPrefix(k, x.prefix+".") }); i >= 0 {
			w = words[i].says
		}
		if strings.Contains(k, ".resources.") {
			w = "how much memory and processor it gets"
		}
		if !slices.Contains(says, w) {
			says = append(says, w)
		}
	}
	if n := len(says); n > 1 {
		return strings.Join(says[:n-1], ", ") + " and " + says[n-1]
	}
	return strings.Join(says, "")
}

// The kinds of Widens: what a change opens that has no name of its own.
const (
	// ToEveryone is for an app whose last group goes: it is open to everyone
	// in the cell then.
	ToEveryone    = "it opens the app to everyone"
	ToMorePlaces  = "it lets people reach the app from more places"
	ToComeIn      = "it opens another way in from the internet"
	ToInternet    = "it lets the app reach the internet"
	ToMail        = "it lets the app read people's mail"
	ToTraces      = "it reads what people and agents write to each other"
	ToModelTraces = "it shows others what people write to the app's AI"
	ToSearch      = "everything in the app becomes findable for all who may open it"
	// ToSearchShared is ToSearch for an app that says what everyone sees in
	// it (E-1194).
	ToSearchShared = "what everyone sees in the app becomes findable for all who may open it"
	ToPlatform     = "it lets the app use the platform in people's names"
	ToSignIn       = "it changes how people sign in"
	ToCommand      = "it runs another command in the app"
	ToSettings     = "it changes settings the app does not name safe"
)

// WholeImage is image ref with the registry people leave out: anyone may take
// a free name such as marketing/team at Docker's. One of Docker's own, such as
// nginx, is its name alone.
func WholeImage(ref string) string {
	if ref == "" {
		return ""
	}
	ref = strings.TrimPrefix(strings.TrimPrefix(ref, "docker.io/"), "library/")
	if host, _, ok := strings.Cut(ref, "/"); ok && !strings.ContainsAny(host, ".:") && host != "localhost" {
		return "docker.io/" + ref
	}
	return ref
}

// Widens names what next opens past cur, for the API to look for in the
// words of the person who asked (E-690): named are the values their words
// must hold (a group, a domain, an address, a port, another app, an image),
// kinds what has no name of its own, such as reaching the internet.
func Widens(app string, cur, next AppSpec) (named, kinds []string) {
	add := func(list *[]string, v string) {
		if v != "" && !slices.Contains(*list, v) {
			*list = append(*list, v)
		}
	}
	for _, g := range next.Access.Groups {
		if !slices.Contains(cur.Access.Groups, g) {
			add(&named, g)
		}
	}
	if len(cur.Access.Groups) > 0 && len(next.Access.Groups) == 0 {
		add(&kinds, ToEveryone)
	}
	for _, d := range next.Access.Domains() {
		if !slices.Contains(cur.Access.Domains(), d) {
			add(&named, d)
		}
	}
	for _, o := range next.Needs.Outbound {
		o.Purpose = ""
		if slices.ContainsFunc(cur.Needs.Outbound, func(c Outbound) bool { c.Purpose = ""; return c == o }) {
			continue
		}
		if o.Address != "" {
			add(&named, o.Address)
		} else {
			add(&named, strconv.Itoa(int(o.Port)))
		}
	}
	for _, t := range next.Access.AppTools {
		if GrantsAppTools(cur.Access, Access{AppTools: []AppTools{t}}) != "" {
			add(&named, t.App)
			for _, g := range t.Groups {
				add(&named, g)
			}
		}
	}
	before := len(named)
	// An image or a chart counts by all of its name: anyone may call theirs
	// evil.example/x/notes.
	if i, c := next.Source.Image, cur.Source.Image; i != nil {
		if c == nil || c.Repository != i.Repository {
			add(&named, WholeImage(i.Repository))
		}
		for _, x := range i.Containers {
			if c == nil || !slices.ContainsFunc(c.Containers, func(y Container) bool { return y.Repository == x.Repository }) {
				add(&named, WholeImage(x.Repository))
			}
		}
	}
	if h, c := next.Source.Helm, cur.Source.Helm; h != nil && (c == nil || c.Chart != h.Chart || c.Repo != h.Repo) {
		add(&named, h.Chart)
		if c == nil || c.Repo != h.Repo {
			add(&named, h.Repo)
		}
	}
	another := len(named) > before
	if WidensReach(&cur, &next) {
		add(&kinds, ToMorePlaces)
	}
	if OpensPorts(app, cur.Access, next.Access) || AddsSFU(&cur, &next) || next.Needs.BucketPublic && !cur.Needs.BucketPublic {
		add(&kinds, ToComeIn)
	}
	if next.Needs.Internet != nil && *next.Needs.Internet && (cur.Needs.Internet == nil || !*cur.Needs.Internet) {
		add(&kinds, ToInternet)
	}
	if AddsMailboxes(&cur, &next) {
		add(&kinds, ToMail)
	}
	if AddsTraces(&cur, &next) {
		add(&kinds, ToTraces)
	}
	if AddsModelTraces(&cur, &next) {
		add(&kinds, ToModelTraces)
	}
	if ReadsMore(&cur, &next) {
		if len(next.Knowledge.Shared) > 0 {
			add(&kinds, ToSearchShared)
		} else {
			add(&kinds, ToSearch)
		}
	}
	if GrantsPlatformAPI(cur.Access, next.Access) {
		add(&kinds, ToPlatform)
	}
	if cur.Access.Auth.Mode != "" && cur.Access.Auth.Mode != next.Access.Auth.Mode {
		add(&kinds, ToSignIn)
	}
	switch {
	case another: // brings its own command and settings
	case addsCommands(&cur, &next):
		add(&kinds, ToCommand)
	case len(named) == 0 && slices.ContainsFunc(changedKeys(cur, settled(cur, next)), func(k string) bool { return strings.HasPrefix(k, "source.") }):
		add(&kinds, ToSettings)
	}
	return named, kinds
}
