package api

import (
	"context"
	"fmt"
	"github.com/eigen-hq/eigen-platform/internal/store"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// Answer blocks (E-126): an answer shows what its task's steps read with
// the console's own components, in the A2UI component shape (an id, the
// component, its properties). The catalog says which operations each
// component shows and which property it takes besides title.
var catalog = map[string]struct {
	ops  []string
	prop string
}{
	"UsageChart": {[]string{"appUsage", "nodeUsage"}, "figure"},
	"AppState":   {[]string{"getApp"}, ""},
	"Containers": {[]string{"listPods"}, "container"},
	"LogExcerpt": {[]string{"appLogs"}, "find"},
	"Events":     {[]string{"appEvents"}, "find"},
	"Change":     {[]string{"getChange"}, ""},
	"MailServer": {[]string{"getMail", "getMailDomain"}, ""},
	// A section of the platform's guide as a how-to (E-412).
	"Guide": {[]string{"getContextEntry"}, ""},
}

// The subject blocks (E-560): a block that names a thing of the cell
// instead of a step. The console reads the thing itself with the viewer's
// rights and acts on it the way its page does, so the model names no
// number and no button. of is what the subject is (none: the block takes
// no subject); reads are the calls through which an agent may know it,
// and the task's agent must be able to make one of them.
var subjects = map[string]struct {
	of    string
	reads []string
}{
	"App":      {"app", []string{"GET /v0/apps", "GET /v0/apps/{name}"}},
	"Address":  {"app", []string{"GET /v0/apps", "GET /v0/apps/{name}"}},
	"Update":   {"app", []string{"GET /v0/apps", "GET /v0/apps/{name}"}},
	"Access":   {"app", []string{"GET /v0/apps", "GET /v0/apps/{name}/access"}},
	"Restore":  {"app", []string{"GET /v0/backups", "GET /v0/apps/{name}/backups"}},
	"Database": {"app", []string{"GET /v0/databases"}},
	"Person":   {"person", []string{"GET /v0/users"}},
	"Password": {"person", []string{"GET /v0/users"}},
	"People":   {"group", []string{"GET /v0/groups"}},
	"Change":   {"change", []string{"GET /v0/changes/{name}", "GET /v0/changes"}},
	"Changes":  {"since", []string{"GET /v0/changes"}},
	// What the platform proves to an auditor since then (E-607).
	"Proof":     {"since", []string{"GET /v0/evidence"}},
	"Databases": {"", []string{"GET /v0/databases"}},
	"Storage":   {"", []string{"GET /v0/capacity", "GET /v0/nodes"}},
	"Copies":    {"", []string{"GET /v0/backup-target"}},
	"Budget":    {"", []string{"GET /v0/models/spend"}},
}

// The A2UI id rule (UAX #31), short.
var blockID = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,31}$`)

type blockRead struct {
	Operation string            `json:"operation"`
	Params    map[string]string `json:"params"`
	At        time.Time         `json:"at"`
}

type blockView struct {
	cellv1.TaskBlock
	// Read is what the step read, for the console to read again.
	Read *blockRead `json:"read,omitempty"`
}

type answerView struct {
	*cellv1.TaskAnswer
	Blocks []blockView `json:"blocks,omitempty"`
}

func viewAnswer(t *cellv1.Task) *answerView {
	a := t.Status.Answer
	if a == nil {
		return nil
	}
	v := &answerView{TaskAnswer: a}
	for _, b := range a.Blocks {
		bv := blockView{TaskBlock: b}
		if b.Call != "" && b.At != nil {
			bv.Read = readOf(b.Call, b.At.Time)
			bv.Call, bv.At = "", nil // shown as read, not twice
		}
		v.Blocks = append(v.Blocks, bv)
	}
	return v
}

// readOf is the operation a step read with its path and query values, or
// nil for a step that read nothing.
func readOf(call string, at time.Time) *blockRead {
	method, uri, _ := strings.Cut(call, " ")
	u, err := url.ParseRequestURI(uri)
	if method != http.MethodGet || err != nil {
		return nil
	}
	ops, err := operations()
	if err != nil {
		return nil
	}
	got := strings.Split(strings.Trim(u.EscapedPath(), "/"), "/")
	var best *blockRead
	most := -1
	for key, op := range ops {
		path, ok := strings.CutPrefix(key, "GET ")
		if !ok {
			continue
		}
		want := strings.Split(strings.Trim(path, "/"), "/")
		if len(want) != len(got) {
			continue
		}
		params, literal := map[string]string{}, 0
		for i, seg := range want {
			val, err := url.PathUnescape(got[i])
			if err != nil {
				literal = -1
				break
			}
			if name, ok := strings.CutPrefix(seg, "{"); ok {
				params[strings.TrimSuffix(name, "}")] = val
			} else if seg == val {
				literal++
			} else {
				literal = -1
				break
			}
		}
		// A literal segment beats a wildcard: /v0/apps/x/usage is no
		// /v0/apps/{name}/{y}.
		if literal > most {
			most, best = literal, &blockRead{Operation: op.ID, Params: params}
		}
	}
	if best == nil {
		return nil
	}
	for k, v := range u.Query() {
		if _, ok := best.Params[k]; !ok && len(v) > 0 {
			best.Params[k] = v[0]
		}
	}
	best.At = at.UTC()
	return best
}

// checkBlocks checks that each block shows a step of the task that read
// what its component shows, about the task's app.
// It keeps each block's call and time with it, so the answer shows without
// its steps.
func (s *Server) checkBlocks(ctx context.Context, t *cellv1.Task, blocks []cellv1.TaskBlock, steps []store.Step) error {
	hands := inTheirHands(t)
	bad := func(format string, args ...any) error { return errorf(http.StatusBadRequest, format, args...) }
	if len(blocks) > 6 {
		return bad("an answer has at most 6 blocks")
	}
	seen := map[string]bool{}
	for i, b := range blocks {
		if !blockID.MatchString(b.ID) {
			return bad("block %d: an id is a letter or _ and up to 31 letters, digits or _", i+1)
		}
		if seen[b.ID] {
			return bad("the answer has id %s twice", b.ID)
		}
		seen[b.ID] = true
		c, ok := catalog[b.Component]
		_, named := subjects[b.Component]
		if !ok && !named {
			names := slices.Concat(slices.Collect(maps.Keys(catalog)), slices.Collect(maps.Keys(subjects)))
			slices.Sort(names)
			return bad("block %s: component must be one of %s", b.ID, strings.Join(slices.Compact(names), ", "))
		}
		if b.Step == 0 && (named || b.Subject != "") {
			if err := s.checkSubject(ctx, t, b); err != nil {
				return err
			}
			continue
		}
		if !ok {
			return bad("block %s: %s names a thing by its subject, not a step", b.ID, b.Component)
		}
		if b.Subject != "" || b.Person != "" || b.Group != "" {
			return bad("block %s: %s shows a step's reading and takes no subject, person or group", b.ID, b.Component)
		}
		for _, p := range []struct{ name, value string }{{"figure", b.Figure}, {"container", b.Container}, {"find", b.Find}} {
			if p.value != "" && p.name != c.prop {
				return bad("block %s: %s takes no %s", b.ID, b.Component, p.name)
			}
		}
		for _, f := range []struct {
			name, value string
			most        int
		}{{"title", b.Title, 120}, {"container", b.Container, 63}, {"find", b.Find, 200}} {
			if n := utf8.RuneCountInString(f.value); n > f.most {
				return bad("block %s: the %s has %d characters, at most %d", b.ID, f.name, n, f.most)
			}
		}
		if b.Figure != "" && b.Figure != "memory" && b.Figure != "cpu" {
			return bad("block %s: figure must be memory or cpu", b.ID)
		}
		if b.Step < 1 || int(b.Step) > len(steps) {
			return bad("block %s names step %d; the task has steps 1 to %d", b.ID, b.Step, len(steps))
		}
		st := steps[b.Step-1]
		read := readOf(st.Call, st.At)
		if read == nil {
			return bad("block %s: step %d reads nothing", b.ID, b.Step)
		}
		if !slices.Contains(c.ops, read.Operation) {
			return bad("block %s: %s shows %s, step %d is %s", b.ID, b.Component, strings.Join(c.ops, " or "), b.Step, read.Operation)
		}
		// Checked before anything is looked up: a refused step must not
		// tell what the agent was refused.
		if code := st.Code; code < 200 || code > 299 {
			return bad("block %s: step %d did not succeed (status %d): show a reading that did", b.ID, b.Step, code)
		}
		// The same rule as for the agent's calls: what one app's
		// readings say must not end up in another's answer.
		switch read.Operation {
		case "nodeUsage", "getMail", "getMailDomain":
		case "getContextEntry":
			if !s.isGuide(ctx, read.Params["id"]) {
				return bad("block %s: step %d reads entry %s, which is no section of the platform's guide: show only a guide section as Guide", b.ID, b.Step, read.Params["id"])
			}
		case "getChange":
			var cr cellv1.ChangeRequest
			err := s.Kube.Get(ctx, client.ObjectKey{Name: read.Params["name"]}, &cr)
			if apierrors.IsNotFound(err) || apierrors.IsInvalid(err) {
				return bad("block %s: step %d reads change %s, which does not exist", b.ID, b.Step, read.Params["name"])
			}
			if err != nil {
				return err
			}
			if !hands && t.Spec.App != "" && cr.Spec.App != t.Spec.App {
				return bad("block %s: step %d reads change %s of app %s; the task is about %s", b.ID, b.Step, cr.Name, cr.Spec.App, t.Spec.App)
			}
		default:
			// A task about the cell shows any app it read: the call itself
			// was checked (E-780).
			if app := read.Params["name"]; !hands && t.Spec.App != "" && app != t.Spec.App {
				return bad("block %s: step %d reads app %s; the task is about %s", b.ID, b.Step, app, t.Spec.App)
			}
		}
		at := metav1.NewTime(st.At)
		blocks[i].Call, blocks[i].At = st.Call, &at
	}
	return nil
}

func renderBlocks(b *strings.Builder, blocks []cellv1.TaskBlock) {
	if len(blocks) > 0 {
		b.WriteString("\n\nShown:")
	}
	for _, bl := range blocks {
		name := bl.Title
		if name == "" {
			name = bl.Component
		}
		if bl.Step == 0 {
			about := strings.Join(slices.DeleteFunc([]string{bl.Subject, bl.Person, bl.Group}, func(s string) bool { return s == "" }), ", ")
			if about == "" {
				fmt.Fprintf(b, "\n- %s", name)
			} else {
				fmt.Fprintf(b, "\n- %s: %s", name, about)
			}
			continue
		}
		fmt.Fprintf(b, "\n- %s (step %d)", name, bl.Step)
	}
}

// checkSubject checks a subject block (E-560) deterministically: the thing
// it names exists, and the task's agent may read it. So the model cannot
// make up an app, a person or a change for the console to show.
func (s *Server) checkSubject(ctx context.Context, t *cellv1.Task, b cellv1.TaskBlock) error {
	hands := inTheirHands(t)
	bad := func(format string, args ...any) error {
		return errorf(http.StatusBadRequest, "block %s: "+format, append([]any{b.ID}, args...)...)
	}
	sc, ok := subjects[b.Component]
	if !ok {
		return bad("%s shows a step's reading: name its step, not a subject", b.Component)
	}
	if b.Figure != "" || b.Container != "" || b.Find != "" {
		return bad("%s takes no figure, container or find", b.Component)
	}
	if b.Title != "" && utf8.RuneCountInString(b.Title) > 120 {
		return bad("the title has %d characters, at most 120", utf8.RuneCountInString(b.Title))
	}
	if (b.Person != "" || b.Group != "") != (b.Component == "Access") || b.Person != "" && b.Group != "" {
		if b.Component == "Access" {
			return bad("Access names who it is about: a person or a group, one of the two")
		}
		return bad("%s takes no person or group", b.Component)
	}
	if sc.of == "" && b.Subject != "" {
		return bad("%s shows the whole cell and takes no subject", b.Component)
	}
	if sc.of != "" && b.Subject == "" {
		return bad("%s needs a subject: the %s it shows", b.Component, map[string]string{"app": "app", "person": "person's username", "group": "group", "change": "change", "since": "time since when, in RFC 3339"}[sc.of])
	}
	reads, app := sc.reads, ""
	switch sc.of {
	case "app":
		app = b.Subject
		var a cellv1.App
		err := s.Kube.Get(ctx, client.ObjectKey{Name: app}, &a)
		if apierrors.IsNotFound(err) || apierrors.IsInvalid(err) {
			// An app not set up yet is the catalog's, and only App sets it up.
			if _, cerr := s.catalogEntry(app); b.Component != "App" || cerr != nil {
				return bad("the cell has no app %s: name one listApps shows", app)
			}
			reads, app = []string{"GET /v0/catalog", "GET /v0/catalog/{name}"}, ""
		} else if err != nil {
			return err
		}
		// As for a step's reading: a task about one app shows that app, its
		// copy or one an admin gave its agent (E-462), whatever a list of
		// all apps told the agent.
		if !hands && t.Spec.App != "" && b.Subject != t.Spec.App && b.Subject != copyName(t.Spec.App) {
			ref := taskRef{App: t.Spec.App, Reads: true}
			if a := agentOf(ctx); a != nil {
				ref.Rights = callRights(a, t)
			}
			if !ref.reaches(b.Subject) {
				return bad("the task is about %s, not app %s", t.Spec.App, b.Subject)
			}
		}
	case "person":
		if err := s.mayAct(ctx, t, b.Component, b.Subject); err != nil {
			return bad("%v", err)
		}
	case "group":
		if err := s.findGroup(ctx, b.Subject); err != nil {
			return bad("%v", err)
		}
	case "change":
		var cr cellv1.ChangeRequest
		err := s.Kube.Get(ctx, client.ObjectKey{Name: b.Subject}, &cr)
		if apierrors.IsNotFound(err) || apierrors.IsInvalid(err) {
			return bad("there is no change %s: name one listChanges shows", b.Subject)
		}
		if err != nil {
			return err
		}
		// As for a step's change: one app's changes stay in its answers.
		if !hands && t.Spec.App != "" && cr.Spec.App != t.Spec.App {
			return bad("change %s is of app %s; the task is about %s", cr.Name, cr.Spec.App, t.Spec.App)
		}
	case "since":
		// The list holds every app's changes: a task about one app names
		// its changes one by one. The proof is the whole cell's too.
		if !hands && t.Spec.App != "" && b.Component == "Changes" {
			return bad("Changes lists the whole cell's changes; the task is about %s: show its changes one by one with Change", t.Spec.App)
		}
		if !hands && t.Spec.App != "" {
			return bad("%s shows the whole cell; the task is about %s", b.Component, t.Spec.App)
		}
		at, err := time.Parse(time.RFC3339, b.Subject)
		if err != nil || at.After(s.now()) {
			return bad("the subject of %s is the time since when, in RFC 3339 and not in the future, such as 2026-12-13T18:00:00Z", b.Component)
		}
		if b.Component == "Proof" && s.now().Sub(at) > evidenceMaxDays*24*time.Hour {
			return bad("Proof covers at most %d days: pick a since within the last year", evidenceMaxDays)
		}
	}
	if b.Person != "" {
		if err := s.mayAct(ctx, t, b.Component, b.Person); err != nil {
			return bad("%v", err)
		}
		reads = append(slices.Clone(reads), "GET /v0/users")
	}
	if b.Group != "" {
		if err := s.findGroup(ctx, b.Group); err != nil {
			return bad("%v", err)
		}
		reads = append(slices.Clone(reads), "GET /v0/groups")
	}
	// Each part must be readable: the thing, and who an Access is about.
	need := [][]string{reads}
	if b.Person != "" || b.Group != "" {
		need = [][]string{reads[:len(reads)-1], reads[len(reads)-1:]}
	}
	for _, part := range need {
		if err := s.agentMayRead(ctx, t, part, app); err != nil {
			return bad("%v", err)
		}
	}
	return nil
}

// mayAct finds the person a block acts on: a lock, a new password and
// access act on the account itself, so never on a script's or an agent's,
// nor on the asker's own, and a request or text the agent read cannot aim
// a click at them.
func (s *Server) mayAct(ctx context.Context, t *cellv1.Task, component, name string) error {
	u, err := s.findPerson(ctx, name)
	if err != nil {
		return err
	}
	if u.Machine {
		return fmt.Errorf("%s is a machine account: %s is for people only", u.Username, component)
	}
	if r := t.Spec.Requester; r.Kind == "Human" && (r.Name == u.Username || r.ID != "" && r.ID == u.UID) {
		return fmt.Errorf("%s asked this task: %s is never about the asker's own account", u.Username, component)
	}
	return nil
}

// findPerson finds a person's account by username.
func (s *Server) findPerson(ctx context.Context, name string) (*keycloak.User, error) {
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return nil, identityError(err)
	}
	i := slices.IndexFunc(users, func(u keycloak.User) bool { return u.Username == name })
	if i < 0 {
		return nil, fmt.Errorf("the cell has no person %s: name a username listUsers shows", name)
	}
	return &users[i], nil
}

// findGroup finds a group people are in; the platform's own are not shown.
func (s *Server) findGroup(ctx context.Context, name string) error {
	groups, err := s.Identity.ListGroups(ctx)
	if err != nil {
		return identityError(err)
	}
	if strings.HasPrefix(name, "cell-") || !slices.ContainsFunc(groups, func(g keycloak.Group) bool { return g.Name == name }) {
		return fmt.Errorf("the cell has no group %s: name one listGroups shows", name)
	}
	return nil
}

// agentMayRead tells whether the task's agent may make one of the calls,
// about app where a call's path names one: the rules of its own calls
// (server.go), its tools, the app its task is about, and the role of the
// person it works for (E-234).
func (s *Server) agentMayRead(ctx context.Context, t *cellv1.Task, calls []string, app string) error {
	a := agentOf(ctx)
	if a == nil {
		// A person who ends the task shows what their own role reads.
		return nil
	}
	ops, err := operations()
	if err != nil {
		return err
	}
	ref := taskRef{Name: t.Name, Kind: t.Spec.Kind, App: t.Spec.App, Requester: t.Spec.Requester, For: ranUnder(t), Rights: callRights(a, t)}
	role := ""
	if t.Spec.Requester.Kind == "Human" && ref.For != RoleAdmin {
		role = ref.For
	}
	var why error
	for _, call := range calls {
		method, path, _ := strings.Cut(call, " ")
		ref.Op, ref.Reads = ops[call].ID, method == http.MethodGet
		// What steers a request's or an alert's task bounds its blocks as
		// it bounds its calls (E-496, E-517).
		if t.Spec.Kind == cellv1.TaskRequest && !slices.Contains(cellv1.RequestCalls, ref.Op) || t.Spec.Kind == cellv1.TaskAlert && !slices.Contains(cellv1.AlertCalls, ref.Op) {
			why = fmt.Errorf("%s tasks do not call %s", t.Spec.Kind, ref.Op)
			continue
		}
		about := ref.App
		if pathApp(call) {
			about = ref.aboutApp(app)
		}
		err := mayCall(a, method, path, ref.holds(about))
		if err == nil && pathApp(call) && about != ref.App && !inTheirHands(t) && !ref.reaches(app) {
			err = fmt.Errorf("the task is about %s, not app %s", cellOr(ref.App), app)
		}
		if err == nil && role != "" {
			for _, rt := range s.routes() {
				if rt.method == method && rt.path == path && rank[role] < rank[rt.role] && !granted[role][call] && !asRequester[call] {
					err = fmt.Errorf("the person the task works for (role %s) may not read it", role)
				}
			}
		}
		if err == nil {
			return nil
		}
		why = err
	}
	return fmt.Errorf("you may not read what it shows: %v", why)
}
