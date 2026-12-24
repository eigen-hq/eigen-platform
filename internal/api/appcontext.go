package api

import (
	"bytes"
	"cmp"
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/connector"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// An own app writes what it holds to the context index (E-239), with the
// key in its Secret cell.AppContextSecret: documents, tickets, people
// and companies, by its own ids. Its word decides who wrote an entry and who reads it.
type appDocument struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`
	// Author is the username of the person who wrote it; empty or unknown,
	// or an app that does not sign in with the cell's accounts, makes it the
	// app's own.
	Author string `json:"author"`
	// Readers are *, group:<name> and user:<username>, as in the app;
	// none, or only unknown ones, keep it to its author.
	Readers []string `json:"readers"`
	// Refs are the ids of the app's other documents it names.
	Refs []string `json:"refs"`
	// Check, for an app that cannot say who reads a document, has the app
	// answer at each read whether the person may (E-241): its contextCheck.
	// Readers are then ignored; the app's access bounds who is asked.
	Check bool `json:"check"`
	// Version is the app's own word for this state of it, such as when it
	// last changed: listAppDocuments answers it back (E-480).
	Version string `json:"version"`
}

type appDocuments struct {
	Documents []appDocument `json:"documents"`
	// Deleted are the ids of the documents deleted in the app.
	Deleted []string `json:"deleted"`
	// Report says how bringing them here goes (E-480).
	Report appReport `json:"report"`
}

// appReport is what the app's page tells the admin about it.
type appReport struct {
	// Total is how many documents the app has.
	Total int `json:"total"`
	// Problem keeps the rest from coming, one of appProblems; empty for
	// none. Detail is the error behind it.
	Problem string `json:"problem"`
	Detail  string `json:"detail"`
	// Places are what an app the platform reads itself is made of (E-920);
	// without them those of the last report stay.
	Places []connector.Place `json:"places"`
}

// appProblems: the app does not answer, it refuses the connector, or
// something else went wrong.
var appProblems = []string{"", "away", "refused", "failed"}

const (
	maxAppDocuments = 100
	maxAppDeleted   = 1000
	maxAppRefs      = 50
	maxAppID        = 200
	maxAppDetail    = 500
	// maxAppCall is 1 MiB of documents or the places of a large app.
	maxAppCall = 2 << 20
)

var appKinds = []string{"document", "ticket", "person", "company"}

func appID(id string) bool {
	return id != "" && len(id) <= maxAppID && !strings.ContainsFunc(id, func(r rune) bool { return r < 0x20 || r == 0x7f })
}

// appOwner is the owner of what an app writes without a known author.
func appOwner(app string) string { return "app:" + app }

// putAppDocuments takes what an app writes; the key, not a caller, says
// which app it is.
func (s *Server) putAppDocuments(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ix, err := s.contextIndex()
	if err != nil {
		return err
	}
	name := r.PathValue("name")
	app, err := s.writingApp(r.Context(), name, r.Header.Get("Authorization"))
	if err != nil {
		return err
	}
	var req appDocuments
	if err := readJSONUpTo(r, &req, maxAppCall); err != nil {
		return err
	}
	if len(req.Documents) > maxAppDocuments || len(req.Deleted) > maxAppDeleted {
		return errorf(http.StatusBadRequest, "at most %d documents and %d deleted ids per call", maxAppDocuments, maxAppDeleted)
	}
	for _, id := range req.Deleted {
		if !appID(id) {
			return errorf(http.StatusBadRequest, "deleted id %q: 1 to %d bytes on one line", id, maxAppID)
		}
	}
	if req.Report.Total < 0 || !slices.Contains(appProblems, req.Report.Problem) {
		return errorf(http.StatusBadRequest, "report: a total of 0 or more, a problem of away, refused or failed, or none")
	}
	es, err := s.appEntries(r.Context(), app, req.Documents)
	if err != nil {
		return err
	}
	n, err := ix.PutAppEntries(r.Context(), name, es, req.Deleted)
	if err != nil {
		return err
	}
	rep := req.Report
	var places json.RawMessage
	if app.Reads() && len(rep.Places) > 0 {
		if places, err = json.Marshal(rep.Places); err != nil {
			return err
		}
	}
	if err := ix.ReportApp(r.Context(), name, store.AppWriting{Total: rep.Total, Places: places, Problem: rep.Problem, Detail: cutTo(strings.ToValidUTF8(strings.ReplaceAll(rep.Detail, "\x00", ""), ""), maxAppDetail, "")}); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]int64{"written": int64(len(es)), "deleted": n})
	return nil
}

// listAppDocuments lists the ids an app's entries have in the index, each
// with its version, so the app sends what changed and deletes what it no
// longer holds (E-241), without keeping a list of its own (E-480).
func (s *Server) listAppDocuments(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ix, err := s.contextIndex()
	if err != nil {
		return err
	}
	name := r.PathValue("name")
	if _, err := s.writingApp(r.Context(), name, r.Header.Get("Authorization")); err != nil {
		return err
	}
	versions, err := ix.AppVersions(r.Context(), name)
	if err != nil {
		return err
	}
	ids := slices.AppendSeq(make([]string, 0, len(versions)), maps.Keys(versions))
	slices.Sort(ids)
	writeJSON(w, http.StatusOK, map[string]any{"ids": ids, "versions": versions})
	return nil
}

// writingApp is app name, if it may write to the index and auth is its key.
func (s *Server) writingApp(ctx context.Context, name, auth string) (*cellv1.App, error) {
	denied := errorf(http.StatusUnauthorized, "not the key of an app %q with needs.context", name)
	key, ok := strings.CutPrefix(auth, "Bearer ")
	if !ok || key == "" || !appName.MatchString(name) {
		return nil, denied
	}
	// What is not there is denied; a cluster that does not answer is an
	// error of the API, logged, not a wrong key.
	var app cellv1.App
	if err := s.Kube.Get(ctx, client.ObjectKey{Name: name}, &app); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, denied
		}
		return nil, err
	}
	if !app.WritesContext() {
		return nil, denied
	}
	var sec corev1.Secret
	if err := s.Kube.Get(ctx, client.ObjectKey{Namespace: "app-" + name, Name: cell.AppContextSecret}, &sec); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, denied
		}
		return nil, err
	}
	if want := sec.Data[cell.AppContextKey]; len(want) == 0 || subtle.ConstantTimeCompare(want, []byte(key)) != 1 {
		return nil, denied
	}
	return &app, nil
}

// appCheckClient asks an app what a person may read: briefly, and it does
// not follow redirects.
var appCheckClient = &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// asker is whom an app is asked about: by their account's id, the sub of
// their tokens, which is how most apps know them, by username, and with
// their groups, for one who never signed in to the app (E-480).
type asker struct {
	ID     string   `json:"id"`
	User   string   `json:"user"`
	Groups []string `json:"groups"`
	// reads are the readers they count as (principals): themselves, their
	// groups and the groups above.
	reads []string
}

// checked leaves out the entries their app checks per person (E-241) that
// it does not let as read. No one to ask, or an app that does not answer,
// leaves them all out.
func (s *Server) checked(ctx context.Context, es []store.ContextEntry, as *asker) []store.ContextEntry {
	ask := map[string][]string{}
	for _, e := range es {
		if as != nil && slices.Contains(e.Readers, store.ReadersCheck) {
			ask[e.App] = append(ask[e.App], e.ExternalID)
		}
	}
	// All at once: one that is slow to answer holds up no other.
	var wg sync.WaitGroup
	var mu sync.Mutex
	may := map[string]map[string]bool{}
	for app, ids := range ask {
		wg.Go(func() {
			ok, err := s.askApp(ctx, app, *as, ids)
			if err != nil {
				s.log().Warn("context index: an app's check", "app", app, "error", err)
			}
			mu.Lock()
			defer mu.Unlock()
			may[app] = ok
		})
	}
	wg.Wait()
	return slices.DeleteFunc(es, func(e store.ContextEntry) bool {
		return slices.Contains(e.Readers, store.ReadersCheck) && !may[e.App][e.ExternalID]
	})
}

// askApp asks app which of ids as may read, at the address its manifest
// names or its connector's, never one an entry names, with the app's
// context key.
func (s *Server) askApp(ctx context.Context, name string, as asker, ids []string) (map[string]bool, error) {
	var app cellv1.App
	if err := s.Kube.Get(ctx, client.ObjectKey{Name: name}, &app); err != nil {
		return nil, err
	}
	c := app.Spec.ContextCheck
	if !app.WritesContext() || c == nil && app.Spec.Connector == nil {
		return nil, fmt.Errorf("the app names no contextCheck and no connector")
	}
	// Whom the app is open to now, not when the entry was written: it may
	// know nothing of that.
	if open := app.Spec.Access.Groups; len(open) > 0 && !slices.ContainsFunc(open, func(g string) bool { return slices.Contains(as.reads, store.Group(g)) }) {
		return nil, nil
	}
	base, path := s.Apps, cell.ConnectorCheckPath
	if c != nil {
		path = c.Path
	}
	switch {
	case base != "":
	case c == nil:
		base = cell.ConnectorURL(name)
	default:
		svc, err := cellv1.ServiceName(app.Spec.Access.Service, name)
		if err != nil {
			return nil, err
		}
		base = fmt.Sprintf("http://%s.app-%s.svc.cluster.local:%d", svc, name, cmp.Or(c.Port, app.Spec.Access.Port))
	}
	res, err := s.postApp(ctx, appCheckClient, name, base+path, struct {
		asker
		IDs []string `json:"ids"`
	}{as, ids})
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("answered %s", res.Status)
	}
	var out struct {
		IDs []string `json:"ids"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&out); err != nil {
		return nil, err
	}
	// Only what was asked: an app answers for its own entries.
	may := map[string]bool{}
	for _, id := range out.IDs {
		may[id] = slices.Contains(ids, id)
	}
	return may, nil
}

// postApp posts body to the app name at url, with its context key.
func (s *Server) postApp(ctx context.Context, by *http.Client, name, url string, body any) (*http.Response, error) {
	var sec corev1.Secret
	if err := s.Kube.Get(ctx, client.ObjectKey{Namespace: "app-" + name, Name: cell.AppContextSecret}, &sec); err != nil {
		return nil, err
	}
	key := sec.Data[cell.AppContextKey]
	if len(key) == 0 {
		return nil, fmt.Errorf("no context key")
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+string(key))
	return by.Do(req)
}

// appEntries checks the documents as entries and turns the app's names
// into the index's: an author into an account id, readers into accounts and
// groups of the cell. Everyone in an app with access groups is those groups.
func (s *Server) appEntries(ctx context.Context, app *cellv1.App, docs []appDocument) ([]store.ContextEntry, error) {
	if len(docs) == 0 {
		return nil, nil
	}
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return nil, identityError(err)
	}
	ids := map[string]string{}
	for _, u := range users {
		if u.UID != "" && !u.Machine {
			ids[u.Username] = u.UID
		}
	}
	all, err := s.Identity.ListGroups(ctx)
	if err != nil {
		return nil, identityError(err)
	}
	groups := map[string]bool{}
	for _, g := range all {
		groups[g.Name] = true
	}
	// Only an app that signs people in with the cell's accounts names them as
	// the cell does; another app's names are its own, and one of them may be
	// an admin's: its entries are its own and read by everyone or nobody.
	cellNames := app.Spec.Access.Auth.Mode == "oidc" || app.Spec.Access.Auth.Mode == "proxy" && app.Spec.CellLogin()
	es := make([]store.ContextEntry, 0, len(docs))
	for i, d := range docs {
		bad := func(format string, args ...any) error {
			return errorf(http.StatusBadRequest, "documents[%d]: %s", i, fmt.Sprintf(format, args...))
		}
		if !appID(d.ID) {
			return nil, bad("id: 1 to %d bytes on one line", maxAppID)
		}
		if !slices.Contains(appKinds, d.Kind) {
			return nil, bad("kind: one of %s", strings.Join(appKinds, ", "))
		}
		if len(d.Refs) > maxAppRefs || slices.ContainsFunc(d.Refs, func(id string) bool { return !appID(id) }) {
			return nil, bad("refs: at most %d ids of 1 to %d bytes", maxAppRefs, maxAppID)
		}
		owner, ownerID := appOwner(app.Name), appOwner(app.Name)
		if cellNames && ids[d.Author] != "" {
			owner, ownerID = d.Author, ids[d.Author]
		}
		if d.Check {
			if app.Spec.ContextCheck == nil && app.Spec.Connector == nil {
				return nil, bad("check: the app's manifest names no contextCheck")
			}
			d.Readers = []string{store.ReadersAll}
		}
		// An app knows no limits of ours: what is longer is cut, so one long
		// page does not keep the others out.
		d.Title = strings.Join(strings.FieldsFunc(d.Title, unicode.IsControl), " ")
		if r := []rune(d.Title); len(r) > maxEntryTitle {
			d.Title = string(r[:maxEntryTitle-3]) + "..."
		}
		d.Body = cutTo(d.Body, maxEntryBody, "\n\nThe rest is in "+cmp.Or(app.Spec.Title, app.Name)+".")
		if len(d.Version) > maxAppID {
			return nil, bad("version: at most %d bytes", maxAppID)
		}
		e, err := entry(contextRequest{Title: d.Title, Body: d.Body, Ref: d.URL, App: app.Name, Readers: d.Readers}, &Caller{Username: owner, ID: ownerID})
		if err != nil {
			return nil, bad("%v", err)
		}
		readers := []string{}
		if d.Check {
			readers = append(readers, store.ReadersCheck)
		}
		for _, rd := range e.Readers {
			switch name, isUser := strings.CutPrefix(rd, person); {
			case rd == store.ReadersAll && len(app.Spec.Access.Groups) > 0 && !d.Check:
				for _, g := range app.Spec.Access.Groups {
					readers = append(readers, store.Group(g))
				}
			case rd == store.ReadersAll:
				readers = append(readers, rd)
			case isUser && cellNames && ids[name] != "":
				readers = append(readers, person+ids[name])
			case strings.HasPrefix(rd, "group:") && cellNames && groups[strings.TrimPrefix(rd, "group:")]:
				readers = append(readers, rd)
			}
		}
		if app.Reads() {
			// Whoever may open the app, asked at each read (E-920).
			readers = []string{store.AppReader(app.Name)}
		}
		slices.Sort(readers)
		e.Readers, e.ExternalID, e.Kind, e.Refs = slices.Compact(readers), d.ID, d.Kind, slices.Compact(slices.Sorted(slices.Values(d.Refs)))
		if e.Refs == nil {
			e.Refs = []string{}
		}
		e.Version = d.Version
		es = append(es, e)
	}
	return es, nil
}

// cutTo is s in at most limit bytes: cut after a whole line, if there is one
// in its second half, and then ending in rest.
func cutTo(s string, limit int, rest string) string {
	if len(s) <= limit {
		return s
	}
	// The cut may split a character.
	s = strings.ToValidUTF8(s[:limit-len(rest)], "")
	if i := strings.LastIndexByte(s, '\n'); i > limit/2 {
		s = s[:i]
	}
	return s + rest
}

// connectorSilent is how long a connector may say nothing: it reports at
// each round, every few minutes.
const connectorSilent = 20 * time.Minute

// knowledgeView is how an app's content reaches Knowledge, for the app's
// page (E-479).
type knowledgeView struct {
	// Connector: the platform reads the app; else it writes itself.
	Connector bool `json:"connector"`
	// Data: it reads the app's own data (E-920), which a person turns on
	// and off with knowledge.read; Off until then.
	Data    bool `json:"data,omitempty"`
	Off     bool `json:"off"`
	Entries int  `json:"entries"`
	Total   int  `json:"total,omitempty"`
	// Since is when the first of it came, At when it was last looked at.
	Since *time.Time `json:"since,omitempty"`
	At    *time.Time `json:"at,omitempty"`
	// Problem: away, refused, failed, or silent when the connector itself
	// does not report.
	Problem      string     `json:"problem,omitempty"`
	Detail       string     `json:"detail,omitempty"`
	ProblemSince *time.Time `json:"problemSince,omitempty"`
	// Places are what the app's data is made of, without columns; LeaveOut
	// those a person keeps out.
	Places   []connector.Place `json:"places,omitempty"`
	LeaveOut []string          `json:"leaveOut,omitempty"`
}

// knowledgeOf is nil for an app that brings nothing to Knowledge, and while
// the platform database does not answer: the app's page shows the rest.
func (s *Server) knowledgeOf(ctx context.Context, a *cellv1.App) *knowledgeView {
	data := a.Readable()
	if !a.Spec.Needs.Context && !data || a.Spec.CopyOf != nil || s.ContextIndex == nil {
		return nil
	}
	w, err := s.ContextIndex.AppWriting(ctx, a.Name)
	if err != nil {
		s.log().Error("context index: how an app's writing goes", "app", a.Name, "error", err)
		return nil
	}
	c := a.Spec.Connector
	v := &knowledgeView{Connector: c != nil || data, Data: data, Off: c != nil && c.Off}
	if data {
		k := a.Spec.Knowledge
		if k != nil {
			v.LeaveOut = k.LeaveOut
		}
		if v.Off = k == nil || !k.Read; v.Off {
			return v
		}
	}
	var heard time.Time
	if w != nil {
		v.Entries, v.Total, v.Since, v.At = w.Entries, w.Total, &w.Since, &w.At
		v.Problem, v.Detail, v.ProblemSince = w.Problem, w.Detail, w.ProblemSince
		heard = w.At
		if data && len(w.Places) > 0 {
			if err := json.Unmarshal(w.Places, &v.Places); err != nil {
				s.log().Error("context index: what an app is made of", "app", a.Name, "error", err)
			}
			for i := range v.Places {
				v.Places[i].Columns = nil
			}
		}
	} else if a.Connected() {
		// Its first report is due once its connector runs.
		var pods corev1.PodList
		if err := s.appList(ctx, &pods, "app-"+a.Name); err != nil {
			s.log().Error("context index: an app's connector", "app", a.Name, "error", err)
		}
		for _, p := range pods.Items {
			if p.Labels["app.kubernetes.io/component"] == cell.Connector {
				heard = p.CreationTimestamp.Time
			}
		}
	}
	if a.Connected() && !heard.IsZero() && s.now().Sub(heard) > connectorSilent {
		v.Problem, v.Detail, v.ProblemSince = "silent", "", &heard
	}
	return v
}

// SweepAppEntries deletes, every interval, what apps wrote that no longer
// may: removed, without needs.context, with its connector off or no longer
// read (E-920).
func (s *Server) SweepAppEntries(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if err := s.sweepAppEntries(ctx); err != nil && ctx.Err() == nil {
			s.log().Error("context index: sweeping what apps wrote", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *Server) sweepAppEntries(ctx context.Context) error {
	if s.ContextIndex == nil {
		return nil
	}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return err
	}
	// App "" is the platform's guide (E-406), no app's.
	keep := []string{""}
	for _, a := range apps.Items {
		if a.WritesContext() {
			keep = append(keep, a.Name)
		}
	}
	_, err := s.ContextIndex.DropAppEntries(ctx, keep)
	return err
}
