package api

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"path"
	"slices"
	"sort"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	apidoc "github.com/eigen-hq/eigen-platform/api"
	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/modeltext"
)

// Apps call the platform for the person signed in to them (E-445): the
// app's own client exchanges the person's token for one of the platform,
// and the API takes it for the operations the app's manifest names in
// access.platformApi, with the person's rights on top.

// appMay refuses a call of an app that its manifest does not name. The
// App is read on every call, so a narrowed manifest counts at once.
func (s *Server) appMay(ctx context.Context, name string, rt route) error {
	op, err := operationOf(rt)
	if err != nil {
		return err
	}
	var app cellv1.App
	if err := s.Kube.Get(ctx, client.ObjectKey{Name: name}, &app); err != nil {
		if apierrors.IsNotFound(err) {
			return errorf(http.StatusForbidden, "This sign-in does not count here | It comes from a program the cell does not know. | Sign in to the console, or connect your assistant. | raw: client %s", name)
		}
		return err
	}
	if app.Spec.Access.Auth.Mode != "oidc" || !slices.Contains(app.Spec.Access.PlatformAPI, op.ID) {
		return errorf(http.StatusForbidden, "app %s may not call %s (%s %s): its manifest names %s in access.platformApi, and an admin approves that list",
			name, op.ID, rt.method, rt.path, opList(app.Spec.Access.PlatformAPI))
	}
	// The gateway's token for an app's tools can be exchanged too, so an
	// app reaches no more than an assistant would: its own tools, and what
	// the contract opens to apps (x-app).
	if !forApps(op) {
		return errorf(http.StatusForbidden, "app %s may not call %s: apps call only operations open to a person's assistant", name, op.ID)
	}
	return nil
}

// notForApps are assistants' tools no app calls: a person's decisions, and
// the two that reach every other operation (E-710).
var notForApps = map[string]bool{
	"approveChange": true, "rejectChange": true, "undoChange": true, "approveProposal": true, "answerRight": true, "answerTodo": true,
	"stopTask": true, "decideRequest": true, "findOperation": true, "callOperation": true, "getMyHandoff": true,
}

func forApps(op operation) bool { return (op.Assistant != nil || op.App) && !notForApps[op.ID] }

func opList(ids []string) string {
	if len(ids) == 0 {
		return "no operation"
	}
	return strings.Join(ids, ", ")
}

// operationOf is the contract's operation of a route.
func operationOf(rt route) (operation, error) {
	ops, err := operations()
	if err != nil {
		return operation{}, err
	}
	return ops[rt.method+" "+rt.path], nil
}

// checkPlatformAPI refuses a manifest whose access.platformApi names an
// operation the contract lacks or does not open to assistants or apps.
func checkPlatformAPI(spec *cellv1.AppSpec) error {
	if len(spec.Access.PlatformAPI) == 0 {
		return nil
	}
	ops, err := operations()
	if err != nil {
		return err
	}
	open := map[string]bool{}
	var names []string
	for _, op := range ops {
		if forApps(op) {
			open[op.ID] = true
			names = append(names, op.ID)
		}
	}
	sort.Strings(names)
	for _, id := range spec.Access.PlatformAPI {
		if !open[id] {
			return errorf(http.StatusBadRequest, "access.platformApi: %s is no operation an app may call; these are: %s", id, strings.Join(names, ", "))
		}
	}
	return nil
}

// platformOp is an operation an app calls for people, in the contract's
// words, as the console shows it to the admin who approves the app.
type platformOp struct {
	Operation string `json:"operation"`
	Method    string `json:"method"`
	Path      string `json:"path"`
	Says      string `json:"says" said:"platform"`
}

// platformOps describes the operations ids names; one the contract lacks
// keeps its id alone.
func platformOps(ids []string) []platformOp {
	out := []platformOp{}
	if len(ids) == 0 {
		return out
	}
	ops, _ := operations()
	for _, id := range ids {
		p := platformOp{Operation: id}
		for key, op := range ops {
			if op.ID == id {
				p.Method, p.Path, _ = strings.Cut(key, " ")
				p.Says = apidoc.InWords(op.Description)
			}
		}
		out = append(out, p)
	}
	return out
}

// platformOpsOf reads access.platformApi from a manifest or a patch.
func platformOpsOf(raw json.RawMessage) []platformOp {
	var m struct {
		Access struct {
			PlatformAPI []string `json:"platformApi"`
		} `json:"access"`
	}
	_ = json.Unmarshal(raw, &m) // a patch without access names none
	return platformOps(m.Access.PlatformAPI)
}

// firstSentence is a description's first sentence without the decisions
// it names, which an admin does not need.
func firstSentence(s string) string {
	s = strings.Join(strings.Fields(modeltext.Description(s)), " ")
	if i := strings.Index(s, ". "); i >= 0 {
		s = s[:i+1]
	}
	return s
}

// myApp is an app as a person who may use it sees it: where to open it.
type myApp struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	// Named says that the company gave it its title: that is what people here
	// call it, before any word for what it is for (E-1250).
	Named bool   `json:"named,omitempty"`
	URL   string `json:"url,omitempty"`
	// Closed says that it runs but is not open to them (E-937): only in an
	// answer to `for` or for one they named to the agent that asks (E-945), so
	// that nobody reads "not there" out of its absence.
	Closed bool `json:"closed,omitempty"`
	// UsedFor is the short word for what it is for, the same everyone who
	// runs the cell reads (E-562), in the caller's language (E-1135).
	UsedFor string `json:"usedFor,omitempty"`
	// Capabilities are the jobs it does (E-464).
	Capabilities []job `json:"capabilities"`
	// Personal says that it is the caller's own, which they can ask to
	// share with the company (E-494).
	Personal bool `json:"personal,omitempty"`
	// Down says that it has a problem for everyone right now (E-981).
	Down bool `json:"down,omitempty"`
	// State says why they cannot use it right now, empty for one that runs
	// (E-1061).
	State string `json:"state,omitempty"`
	// Logo is the product's name its logo is filed under (E-981).
	Logo string `json:"logo,omitempty"`
}

// logoOf names the product an app runs, as its chart or image does.
func logoOf(a *cellv1.App) string {
	if h := a.Spec.Source.Helm; h != nil && h.Chart != "" {
		return h.Chart
	}
	if i := a.Spec.Source.Image; i != nil {
		name, _, _ := strings.Cut(path.Base(i.Repository), ":")
		return name
	}
	return ""
}

// listMyApps answers which apps the caller may open (E-445): each the
// check of its login lets them in, reachable and not leaving. With ?for=
// only those that do what the words ask for, so nobody asks for a second
// app where one is there (E-464). An agent asks for the person its task
// works for.
func (s *Server) listMyApps(w http.ResponseWriter, r *http.Request, c *Caller) error {
	username := c.Username
	if err := aboutTheCell(r.Context(), c); err != nil {
		return err
	}
	if c.Role == RoleAgent {
		of := taskOf(r.Context()).Requester
		if of.Kind != "Human" {
			return errorf(http.StatusForbidden, "this task works for no person: getCapabilityMap has the company's apps")
		}
		username = of.Name
	}
	jobs, err := s.jobs(r.Context())
	if err != nil {
		return err
	}
	entries, err := s.catalog()
	if err != nil {
		return err
	}
	words, asks := appWords(entries), wanted(r)
	named, err := s.namedHere(r.Context())
	if err != nil {
		return err
	}
	var list cellv1.AppList
	if err := s.Kube.List(r.Context(), &list); err != nil {
		return err
	}
	out := []myApp{}
	for i := range list.Items {
		a := &list.Items[i]
		// A copy is the admins' test of an app, not one to work in.
		// A person's assistant is reached by mail, not on a page (E-502).
		if a.Status.URL == "" || !a.DeletionTimestamp.IsZero() || a.Spec.CopyOf != nil || a.Block() || a.Spec.IsAssistant() ||
			a.Spec.Open() && (len(a.Spec.Access.Groups) > 0 || isGuest(c.Groups)) && !a.Spec.Guarded() {
			continue
		}
		m := myApp{Name: a.Name, Title: cmp.Or(a.Spec.Title, a.Name), Named: slices.Contains(a.Chosen(), "title"), URL: a.Status.URL, UsedFor: words.usedFor(a, languageOf(r.Context())), Capabilities: jobs(a).seenBy(c).Capabilities, Personal: a.Spec.Owner == username,
			Down: isDown(a), State: awayState(a), Logo: logoOf(a)}
		byName := named(a)
		if asks != nil && !asks(a, m.Capabilities, words) && !byName {
			continue
		}
		ok, err := s.mayUse(r.Context(), username, a)
		if aboutOne(err) {
			// Whoever works in it reads that it is being changed, instead of
			// not finding it.
			who := c
			if c.Role == RoleAgent {
				if who, err = s.asker(r.Context(), taskOf(r.Context())); err != nil {
					return err
				}
			}
			ok, err = s.meantFor(r.Context(), a, username, who.Groups), nil
			m.State = cmp.Or(m.State, appUpdating)
		}
		if err != nil {
			return err
		}
		switch {
		case ok:
			out = append(out, m)
		case !isGuest(c.Groups) && (byName || asks != nil && (nameable(a) || calledSo(r, a))):
			m.URL, m.Closed = "", true
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Title) < strings.ToLower(out[j].Title) })
	writeJSON(w, http.StatusOK, out)
	return nil
}
