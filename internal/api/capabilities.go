package api

import (
	"archive/tar"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/capability"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// The capability map (E-464): which jobs of the fixed list
// (internal/capability) each app does, where two do the same, and what the
// cell would do about it. A job comes from the catalog, from the packer's
// reading of a deploy or from an admin, in that order of growing weight.

// Where an app's jobs are from.
const (
	fromCatalog = "catalog" // set by us, for the catalog's image
	fromSource  = "source"  // the packer read its files
	fromDocs    = "docs"    // the packer knew only the image's docs and labels
	fromPerson  = "person"  // an admin said so
	fromNobody  = "none"
)

// job is a job of the list an app does, and the file that shows it.
type job struct {
	Capability string `json:"capability"`
	Title      string `json:"title" said:"platform"`
	File       string `json:"file,omitempty"`
}

// readJobs are the jobs of one app and where they are from.
type readJobs struct {
	Basis        string `json:"basis"`
	Capabilities []job  `json:"capabilities"`
	// Gaps are jobs the packer found that the list does not name.
	Gaps []cellv1.CapabilityGap `json:"gaps"`
	// By and At are the admin's who corrected them.
	By string     `json:"by,omitempty"`
	At *time.Time `json:"at,omitempty"`
	// Read is what the reading says when an admin said otherwise.
	Read []job `json:"read,omitempty"`
}

// seenBy is what c reads of them: people who do not run the cell learn what
// an app is for, not who said so, which files of its source show it or what
// the packer wrote beside the list (E-63).
func (r readJobs) seenBy(c *Caller) *readJobs {
	if !forViewer(c) {
		return &r
	}
	jobs := []job{}
	for _, j := range r.Capabilities {
		jobs = append(jobs, job{Capability: j.Capability, Title: j.Title})
	}
	return &readJobs{Basis: r.Basis, Capabilities: jobs, Gaps: []cellv1.CapabilityGap{}}
}

func (j readJobs) ids() []string {
	out := []string{}
	for _, p := range j.Capabilities {
		out = append(out, p.Capability)
	}
	return capability.Sort(out)
}

// saidJobs is an admin's correction as it is kept: for this installation of
// the app, so a later app of the same name starts anew.
type saidJobs struct {
	UID          types.UID `json:"uid"`
	Capabilities []string  `json:"capabilities"`
	By           string    `json:"by"`
	At           time.Time `json:"at"`
}

// jobs reads what every app does.
func (s *Server) jobs(ctx context.Context) (func(*cellv1.App) readJobs, error) {
	entries, err := s.catalog()
	if err != nil {
		return nil, err
	}
	var deploys cellv1.DeployList
	if err := s.Kube.List(ctx, &deploys); err != nil {
		return nil, err
	}
	var cm corev1.ConfigMap
	if err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.Capabilities}, &cm); client.IgnoreNotFound(err) != nil {
		return nil, err
	}
	return func(app *cellv1.App) readJobs {
		j := readingOf(app, entries, deploys.Items)
		var said saidJobs
		if json.Unmarshal([]byte(cm.Data[app.Name]), &said) == nil && said.UID == app.UID && app.UID != "" {
			read := j.Capabilities
			if j.Basis == fromNobody {
				read = nil
			}
			j = readJobs{Basis: fromPerson, Capabilities: jobsOf(said.Capabilities), Gaps: j.Gaps, By: said.By, At: &said.At, Read: read}
		}
		return j
	}, nil
}

// readingOf is what the catalog or the packer says app is for.
func readingOf(app *cellv1.App, entries []cellv1.App, deploys []cellv1.Deploy) readJobs {
	if app.Spec.CopyOf != nil {
		return readJobs{Basis: fromNobody, Capabilities: []job{}, Gaps: []cellv1.CapabilityGap{}}
	}
	for i := range entries {
		if jobs := catalogJobs(&entries[i]); len(jobs) > 0 && sameSource(&entries[i].Spec, &app.Spec) {
			return readJobs{Basis: fromCatalog, Capabilities: jobsOf(jobs), Gaps: []cellv1.CapabilityGap{}}
		}
	}
	// The newest deploy of this installation the packer read.
	var last *cellv1.Deploy
	for i := range deploys {
		d := &deploys[i]
		if d.Spec.Capabilities != nil && app.UID != "" && d.Status.AppUID == string(app.UID) &&
			(last == nil || last.CreationTimestamp.Before(&d.CreationTimestamp)) {
			last = d
		}
	}
	if last == nil {
		return readJobs{Basis: fromNobody, Capabilities: []job{}, Gaps: []cellv1.CapabilityGap{}}
	}
	return deployJobs(last)
}

// deployJobs is what the packer read of d, empty while it has not.
func deployJobs(d *cellv1.Deploy) readJobs {
	j := readJobs{Basis: fromNobody, Capabilities: []job{}, Gaps: []cellv1.CapabilityGap{}}
	c := d.Spec.Capabilities
	if c == nil {
		return j
	}
	j.Basis = fromDocs
	if d.Status.Source != nil {
		j.Basis = fromSource
	}
	// A job a later release took off the list is no longer one.
	for _, p := range c.Picks {
		if c, ok := capability.Get(p.Capability); ok {
			j.Capabilities = append(j.Capabilities, job{Capability: c.ID, Title: c.Title, File: p.File})
		}
	}
	j.Gaps = append(j.Gaps, c.Gaps...)
	return j
}

// catalogJobs are the jobs a catalog entry's manifest names.
func catalogJobs(e *cellv1.App) []string {
	return capability.Sort(strings.FieldsFunc(e.Annotations[cellv1.AnnotationCapabilities], func(r rune) bool { return r == ',' || r == ' ' }))
}

func jobsOf(ids []string) []job {
	out := []job{}
	for _, id := range capability.Sort(ids) {
		c, _ := capability.Get(id)
		out = append(out, job{Capability: id, Title: c.Title})
	}
	return out
}

// sameSource is whether app runs the catalog entry's image or chart, also
// in another version.
func sameSource(entry, app *cellv1.AppSpec) bool {
	if a, b := entry.Source.Helm, app.Source.Helm; a != nil && b != nil {
		return a.Repo == b.Repo && a.Chart == b.Chart
	}
	a, b := entry.Source.Image, app.Source.Image
	return a != nil && b != nil && a.Repository != "" && repo(a.Repository) == repo(b.Repository)
}

// mapped is whether the map shows app: a company's own, not a copy on
// trial, a database without a program, or somebody's personal app.
func mapped(app *cellv1.App) bool {
	return app.Spec.Owner == "" && app.Spec.CopyOf == nil && !app.Block() && app.DeletionTimestamp.IsZero()
}

// wanted reads ?for=, what a person wants to do or the app or product they
// name: whether an app does that job or is called so, also by a part of its
// title (E-845) or by what it is for, in any language (E-1135). nil without
// it.
func wanted(r *http.Request) func(*cellv1.App, []job, appWords) bool {
	asked := strings.TrimSpace(r.URL.Query().Get("for"))
	if asked == "" {
		return nil
	}
	ids := capability.For(asked)
	return func(a *cellv1.App, does []job, words appWords) bool {
		return slices.ContainsFunc(does, func(j job) bool { return slices.Contains(ids, j.Capability) }) ||
			capability.Names(asked, a.Name) || capability.Names(asked, a.Spec.Title) || capability.Called(asked, a.Name, a.Spec.Title) ||
			slices.ContainsFunc(words.all(a), func(w string) bool { return capability.Names(asked, w) || capability.Called(asked, w) })
	}
}

// --- the map ----------------------------------------------------------------

type mapApp struct {
	App   string `json:"app"`
	Title string `json:"title"`
	URL   string `json:"url,omitempty"`
	readJobs
	Use appUse `json:"use"`
}

// appUse is what the platform knows about an app's use. What it does not
// know is missing, with the reason in unknown; nothing is estimated.
type appUse struct {
	// MayOpen is how many people may open it; Open that anyone on the
	// internet may.
	MayOpen *int `json:"mayOpen,omitempty"`
	Open    bool `json:"open"`
	// SignedIn is how many different people signed in to it in the last 30
	// days.
	SignedIn *int `json:"signedIn,omitempty"`
	// Unknown is why SignedIn is missing.
	Unknown string `json:"unknown,omitempty" said:"platform"`
	// Memory it uses now and Storage it reserves, in bytes.
	Memory      *int64    `json:"memory,omitempty"`
	Storage     int64     `json:"storage"`
	InstalledAt time.Time `json:"installedAt"`

	who    map[string]bool // the accounts that may open it
	signed map[string]bool // the people of who who signed in
}

type overlap struct {
	Capabilities []string `json:"capabilities"`
	// Keep is the app to keep for the job, and Why.
	Keep   string         `json:"keep"`
	Why    []string       `json:"why" said:"platform"`
	Others []overlapOther `json:"others"`
}

// What to do with the other app of an overlap.
const (
	adviseRemove = "remove" // the kept one does all it does, and nobody used it
	adviseMerge  = "merge"  // the kept one does all it does: move, then remove
	adviseAgree  = "agree"  // it does more: both stay, with one place for the job
)

type overlapOther struct {
	App    string   `json:"app"`
	Advice string   `json:"advice"`
	Why    []string `json:"why" said:"platform"`
}

type capabilityMap struct {
	Groups       []capability.Group      `json:"groups"`
	Capabilities []capability.Capability `json:"capabilities"`
	Apps         []mapApp                `json:"apps"`
	Overlaps     []overlap               `json:"overlaps"`
}

// aboutTheCell refuses an agent the company's apps in a task about one app,
// which reads no other (agentApp); an empty answer would read as none.
func aboutTheCell(ctx context.Context, c *Caller) error {
	if c.Role == RoleAgent && taskOf(ctx).only() != "" {
		return errorf(http.StatusForbidden, "this task is about app %s and reads no other: a task about the cell can", taskOf(ctx).App)
	}
	return nil
}

const usedWithin = 30 * 24 * time.Hour

func (s *Server) getCapabilityMap(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	if err := aboutTheCell(ctx, c); err != nil {
		return err
	}
	var list cellv1.AppList
	if err := s.Kube.List(ctx, &list); err != nil {
		return err
	}
	list.Items = slices.DeleteFunc(list.Items, func(a cellv1.App) bool { return !mapped(&a) })
	var users []keycloak.User
	var read func(*cellv1.App) readJobs
	var seen appsSeen
	if err := sideBySide(ctx,
		func(ctx context.Context) (err error) {
			if users, err = s.Identity.ListUsers(ctx); err != nil {
				return identityError(err)
			}
			return nil
		},
		func(ctx context.Context) (err error) { read, err = s.jobs(ctx); return },
		func(ctx context.Context) (err error) { seen, err = s.seen(ctx, list.Items); return },
	); err != nil {
		return err
	}
	uses := usesOf(list.Items, inside(users), seen)
	out := capabilityMap{Groups: capability.Groups, Capabilities: capability.List, Apps: []mapApp{}}
	for i := range list.Items {
		a := &list.Items[i]
		out.Apps = append(out.Apps, mapApp{App: a.Name, Title: cmp.Or(a.Spec.Title, a.Name), URL: a.Status.URL, readJobs: read(a), Use: uses[i]})
	}
	slices.SortFunc(out.Apps, func(x, y mapApp) int { return strings.Compare(strings.ToLower(x.Title), strings.ToLower(y.Title)) })
	out.Overlaps = overlaps(out.Apps, s.now())
	writeJSON(w, http.StatusOK, out)
	return nil
}

// inside are the people of the cell who may sign in: no agents, no support
// let in, no one from outside, nobody locked or removed, and not the installation's own account
// once an admin has one of their own.
func inside(users []keycloak.User) []keycloak.User {
	spare := spareAdmin(users)
	return slices.DeleteFunc(users, func(u keycloak.User) bool {
		return !u.Active || u.Machine || u.Removed != nil || u.Support != nil || isGuest(u.Groups) || spare && u.Username == "admin"
	})
}

// appsSeen is what the platform saw of the use of apps.
type appsSeen struct {
	// memory is what each app holds, by its namespace; empty while the
	// metrics store is away.
	memory map[string]float64
	// signed are the accounts that signed in to each app lately.
	signed map[string][]string
}

// seen reads what the platform saw of the use of apps.
func (s *Server) seen(ctx context.Context, apps []cellv1.App) (appsSeen, error) {
	var out appsSeen
	var ask []string
	for i := range apps {
		if !apps[i].Spec.Open() {
			ask = append(ask, apps[i].Name)
		}
	}
	err := sideBySide(ctx,
		func(ctx context.Context) error {
			memory, err := s.current(ctx, func(m map[string]string) string { return m["namespace"] },
				`sum by (namespace) (last_over_time(container_memory_working_set_bytes{namespace=~"app-.+"}[1m]))`)
			if err != nil {
				s.log().Warn("the capability map has no memory figures", "error", err)
				return nil
			}
			out.memory = memory[0]
			return nil
		},
		func(ctx context.Context) (err error) {
			if out.signed, err = s.Identity.SignedIn(ctx, ask, s.now().Add(-usedWithin)); err != nil {
				return identityError(err)
			}
			return nil
		},
	)
	return out, err
}

// usesOf is what the platform knows about the use of apps by the people
// inside, in the apps' order.
func usesOf(apps []cellv1.App, users []keycloak.User, seen appsSeen) []appUse {
	people := map[string]bool{}
	for _, u := range users {
		people[u.UID] = true
	}
	out := make([]appUse, len(apps))
	for i := range apps {
		a, u := &apps[i], &out[i]
		u.InstalledAt, u.who = a.CreationTimestamp.UTC(), map[string]bool{}
		for _, v := range a.Spec.Needs.Volumes {
			u.Storage += v.Size.Value()
		}
		if d := a.Spec.Needs.Database; d != nil {
			u.Storage += d.Size.Value()
		}
		if b, ok := seen.memory["app-"+a.Name]; ok {
			m := int64(b)
			u.Memory = &m
		}
		if a.Spec.Open() {
			u.Open, u.Unknown = true, "it has no sign-in with the cell's accounts"
			continue
		}
		open := cell.OpensTo(&a.Spec)
		for _, p := range users {
			if len(open) == 0 || slices.ContainsFunc(open, func(g string) bool { return slices.Contains(p.Groups, g) }) {
				u.who[p.UID] = true
			}
		}
		u.MayOpen = new(len(u.who))
		u.signed = map[string]bool{}
		for _, id := range seen.signed[a.Name] {
			if people[id] {
				u.signed[id] = true
			}
		}
		u.SignedIn = new(len(u.signed))
	}
	return out
}

// overlaps are the jobs more than one app does, each set of apps once, with
// the app to keep and what to do with the others. Only rules over what the
// platform knows: what is inside the apps it does not know, so moving and
// removing stay with a person.
func overlaps(apps []mapApp, now time.Time) []overlap {
	type shared struct {
		ids  []string
		apps []*mapApp
	}
	var all []*shared
	by := map[string]*shared{}
	for _, c := range capability.List {
		var on []*mapApp
		var key []string
		for i := range apps {
			if slices.Contains(apps[i].ids(), c.ID) {
				on, key = append(on, &apps[i]), append(key, apps[i].App)
			}
		}
		if len(on) < 2 {
			continue
		}
		k := strings.Join(key, " ")
		if by[k] == nil {
			by[k] = &shared{apps: on}
			all = append(all, by[k])
		}
		by[k].ids = append(by[k].ids, c.ID)
	}
	out := []overlap{}
	for _, o := range all {
		keep := slices.MaxFunc(o.apps, better)
		v := overlap{Capabilities: o.ids, Keep: keep.App, Why: whyKeep(keep, o.apps), Others: []overlapOther{}}
		for _, a := range o.apps {
			if a != keep {
				v.Others = append(v.Others, adviceFor(a, keep, now))
			}
		}
		out = append(out, v)
	}
	// What can go comes first.
	rank := func(o overlap) int {
		n := 2
		for _, x := range o.Others {
			n = min(n, slices.Index([]string{adviseRemove, adviseMerge, adviseAgree}, x.Advice))
		}
		return n
	}
	slices.SortStableFunc(out, func(a, b overlap) int { return rank(a) - rank(b) })
	return out
}

// better is positive when x is rather the one to keep than y: more people
// sign in to it, more may open it, we keep it up to date, it does more, it
// is here longer.
func better(x, y *mapApp) int {
	num := func(n *int) int {
		if n == nil {
			return -1
		}
		return *n
	}
	b2i := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}
	signed := 0
	if x.Use.SignedIn != nil && y.Use.SignedIn != nil {
		signed = cmp.Compare(*x.Use.SignedIn, *y.Use.SignedIn)
	}
	return cmp.Or(signed, cmp.Compare(num(x.Use.MayOpen), num(y.Use.MayOpen)), cmp.Compare(b2i(x.Basis == fromCatalog), b2i(y.Basis == fromCatalog)),
		cmp.Compare(len(x.Capabilities), len(y.Capabilities)), y.Use.InstalledAt.Compare(x.Use.InstalledAt), strings.Compare(y.App, x.App))
}

func whyKeep(keep *mapApp, all []*mapApp) []string {
	why := []string{}
	most := func(n func(*mapApp) *int) bool {
		return n(keep) != nil && !slices.ContainsFunc(all, func(a *mapApp) bool { return a != keep && (n(a) == nil || *n(a) >= *n(keep)) })
	}
	if most(func(a *mapApp) *int { return a.Use.SignedIn }) {
		why = append(why, "Most people use it.")
	}
	if most(func(a *mapApp) *int { return a.Use.MayOpen }) {
		why = append(why, fmt.Sprintf("Most people may open it: %d.", *keep.Use.MayOpen))
	}
	if keep.Basis == fromCatalog && slices.ContainsFunc(all, func(a *mapApp) bool { return a.Basis != fromCatalog }) {
		why = append(why, "It is from the catalog, so it was tested and gets its updates by itself.")
	}
	if len(why) == 0 && !slices.ContainsFunc(all, func(a *mapApp) bool { return a != keep && len(a.Capabilities) >= len(keep.Capabilities) }) {
		why = append(why, "It does more jobs than the others.")
	}
	if len(why) == 0 {
		why = append(why, "Nothing the platform knows speaks for one of them: this one is here the longest. You may know better.")
	}
	return why
}

func adviceFor(a, keep *mapApp, now time.Time) overlapOther {
	v := overlapOther{App: a.App, Advice: adviseMerge, Why: []string{}}
	var more []string
	for _, id := range a.ids() {
		if !slices.Contains(keep.ids(), id) {
			c, _ := capability.Get(id)
			more = append(more, c.Title)
		}
	}
	unused := a.Use.SignedIn != nil && *a.Use.SignedIn == 0 && now.Sub(a.Use.InstalledAt) > usedWithin
	switch {
	case len(more) > 0:
		v.Advice = adviseAgree
		v.Why = append(v.Why, fmt.Sprintf("It also does what %s does not: %s.", keep.Title, strings.Join(more, ", ")))
	case unused:
		v.Advice = adviseRemove
		v.Why = append(v.Why, keep.Title+" does every job it does.")
	default:
		v.Why = append(v.Why, keep.Title+" does every job it does.")
	}
	// How many do use it stands in its numbers.
	switch {
	case a.Use.SignedIn == nil:
		v.Why = append(v.Why, "Ask around first: the platform cannot tell whether people use it.")
	case unused:
		v.Why = append(v.Why, "Nobody signed in to it within 30 days.")
	case a.Use.SignedIn != nil && *a.Use.SignedIn == 0:
		v.Why = append(v.Why, "Nobody signed in to it yet, but it is here for less than 30 days.")
	}
	// Who would lose the job when only the kept one stays.
	if !keep.Use.Open && !a.Use.Open {
		out := 0
		for id := range a.Use.who {
			if !keep.Use.who[id] {
				out++
			}
		}
		if out > 0 {
			v.Why = append(v.Why, count(out, "person", "people")+" who may open it may not open "+keep.Title+" yet.")
		}
	}
	return v
}

func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// --- corrections and readings -----------------------------------------------

// setAppCapabilities takes an admin's word on what an app does. It holds
// for this installation and stays when a later version is read (E-464).
func (s *Server) setAppCapabilities(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		Capabilities []string `json:"capabilities"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	app, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	if !mapped(app) {
		return errorf(http.StatusConflict, "This app is not on the map | It is somebody's own app, a copy or a database. | Choose one of the company's apps. | raw: %s", app.Name)
	}
	for _, id := range req.Capabilities {
		if _, ok := capability.Get(id); !ok {
			return errorf(http.StatusBadRequest, "%q is no capability of the list", id)
		}
	}
	raw, err := json.Marshal(saidJobs{UID: app.UID, Capabilities: capability.Sort(req.Capabilities), By: c.Username, At: s.now().UTC()})
	if err != nil {
		return err
	}
	return s.correct(w, r, app, new(string(raw)))
}

// resetAppCapabilities goes back to what the catalog or the packer says.
func (s *Server) resetAppCapabilities(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	app, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	return s.correct(w, r, app, nil)
}

func (s *Server) correct(w http.ResponseWriter, r *http.Request, app *cellv1.App, said *string) error {
	if err := s.patchConfig(r.Context(), cell.Capabilities, map[string]*string{app.Name: said}); err != nil {
		return err
	}
	affects(r.Context(), "app/"+app.Name)
	read, err := s.jobs(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, read(app))
	return nil
}

// setDeployCapabilities takes the packer's reading of what the app of its
// deploy is for: only jobs of the list, each with the file it rests on, and
// what fits none as a gap.
func (s *Server) setDeployCapabilities(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if c.Role != RoleAgent {
		return errorf(http.StatusForbidden, "the agent that packs a deploy says what its app is for; an admin corrects an app's jobs with PUT /v0/apps/{name}/capabilities")
	}
	var req struct {
		Capabilities []cellv1.CapabilityPick `json:"capabilities"`
		Gaps         []cellv1.CapabilityGap  `json:"gaps"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	var d *cellv1.Deploy
	err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var err error
		if d, err = s.deploy(r.Context(), r.PathValue("name")); err != nil {
			return err
		}
		seen := map[string]bool{}
		var files []*string
		for i := range req.Capabilities {
			p := &req.Capabilities[i]
			if _, ok := capability.Get(p.Capability); !ok {
				return errorf(http.StatusBadRequest, "%q is no capability of the list: name what it does in gaps", p.Capability)
			}
			if seen[p.Capability] {
				return errorf(http.StatusBadRequest, "%s is named twice", p.Capability)
			}
			seen[p.Capability], files = true, append(files, &p.File)
		}
		for i := range req.Gaps {
			g := &req.Gaps[i]
			if g.What = strings.TrimSpace(g.What); g.What == "" {
				return errorf(http.StatusBadRequest, "a gap says what the app does in a few words")
			}
			files = append(files, &g.File)
		}
		if err := s.restOn(r.Context(), d, files); err != nil {
			return err
		}
		d.Spec.Capabilities = &cellv1.AppCapabilities{Picks: req.Capabilities, Gaps: req.Gaps, By: agentOf(r.Context()).Name, At: metav1.NewTime(s.now())}
		err = s.Kube.Update(r.Context(), d)
		if apierrors.IsInvalid(err) {
			return errorf(http.StatusBadRequest, "capabilities: %v", err)
		}
		return err
	})
	if err != nil {
		return err
	}
	actionDetail(r.Context(), "what it is for")
	writeJSON(w, http.StatusOK, s.viewDeployFor(r.Context(), c, d))
	return nil
}

// restOn checks that files, the ones picks rest on, are in the source of d,
// and writes them from its top. An image's app has no files: its picks rest
// on the docs and labels.
func (s *Server) restOn(ctx context.Context, d *cellv1.Deploy, files []*string) error {
	if d.Status.Source == nil || d.Status.Source.Artifact == "" {
		for _, f := range files {
			*f = ""
		}
		return nil
	}
	if s.Registry == nil {
		return errorf(http.StatusServiceUnavailable, "This cell cannot build apps yet | The part that does it is missing. | Whoever set up this cell runs its installer once more: it adds what is missing.")
	}
	missing := map[string]bool{}
	for _, f := range files {
		*f = strings.TrimPrefix(path.Clean("/"+*f), "/")
		if *f == "" {
			return errorf(http.StatusBadRequest, "name the file of the source each pick and gap rests on")
		}
		missing[*f] = true
	}
	if err := s.Registry.Walk(ctx, d.Status.Source.Artifact, func(name string, h *tar.Header, _ io.Reader) error {
		if h.Typeflag == tar.TypeReg {
			delete(missing, strings.TrimPrefix(name, "/"))
		}
		return nil
	}); err != nil {
		return upstream(http.StatusBadGateway, err, "The source could not be read")
	}
	if len(missing) > 0 {
		return errorf(http.StatusBadRequest, "the source has no file %s: listDeployFiles lists them", strings.Join(slices.Sorted(maps.Keys(missing)), ", "))
	}
	return nil
}
