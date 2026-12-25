package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/switchover"
)

// What the mover (internal/program/mover) gets from the platform (E-960): what to copy,
// and the way into people's apps. It holds the access at the old provider
// and the mail server's key, but no sign-in of anyone's: the platform signs
// each of its requests to an app as the person it is for.

// switching is what one pod keeps of a move under way.
type switching struct {
	mu       sync.Mutex
	provider *switchover.Client
	// looked is when what is named was looked at last (soon).
	looked map[string]time.Time
	// signed are the headers that sign somebody in to the app for files, by
	// their name, again the sign-in to go on with.
	signed map[string]signedFrom
	again  map[string]string
	one    singleflight.Group
	// wanted are the ids of people whose own sign-in the move waits for.
	wanted map[string]bool
}

type signedFrom struct {
	header http.Header
	until  time.Time
}

// signedFor is how long a sign-in to an app serves: shorter than a token.
const signedFor = 3 * time.Minute

func (w *switching) forget() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.looked, w.signed, w.again, w.wanted = nil, nil, nil, nil
}

// fromMover refuses who does not hold the key of the move under way, and
// answers that move while there is something to copy.
func (s *Server) fromMover(r *http.Request) (*switchRun, error) {
	data, err := s.switchSecret(r.Context())
	if err != nil {
		return nil, err
	}
	key, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !sameKey(string(data[switchKey]), key) {
		return nil, errorf(http.StatusUnauthorized, "This is for the cell itself | Only the part of the cell that copies a move asks here. | See where the move stands instead (getSwitchover) | raw: not the mover's key")
	}
	v, err := s.lastSwitch(r.Context())
	if err != nil || !v.moves() {
		return nil, err
	}
	return v, nil
}

// switchWork takes how far the mover is and answers what it does now.
func (s *Server) switchWork(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	v, err := s.fromMover(r)
	if err != nil {
		return err
	}
	if v == nil {
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
	var rep switchover.Report
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<20)).Decode(&rep); err != nil {
		return errorf(http.StatusBadRequest, "The report cannot be read | Nothing of it counts, and the copy goes on. | See where the move stands (getSwitchover) | raw: %v", err)
	}
	ctx := r.Context()
	if v, err = s.alterSwitch(ctx, v.ID, func(v *switchRun) error {
		now := s.now().UTC()
		v.Seen = &now
		if rep.ID == v.ID {
			v.report(rep)
		}
		return nil
	}); err != nil {
		return err
	}
	a, err := s.access(ctx)
	if err != nil {
		return err
	}
	o, err := s.ownMail(ctx)
	if err != nil {
		return err
	}
	work := switchover.Work{ID: v.ID, Access: *a, Round: v.Round, Errands: []switchover.Errand{}}
	if o != nil {
		work.Domain = o.domain
	}
	app, dav, err := s.filesApp(ctx, v.App)
	if err != nil {
		return err
	}
	if app == nil || app.Name != v.App || app.Status.Phase != cellv1.PhaseReady && app.Status.Phase != cellv1.PhaseNeedsAttention {
		dav = nil // the driver has not readied it yet, or it is being changed
	}
	work.Errands = v.errands(dav)
	writeJSON(w, http.StatusOK, work)
	return nil
}

// report takes how far each errand is.
func (v *switchRun) report(rep switchover.Report) {
	v.Stuck = rep.Trouble
	for key, p := range rep.Progress {
		if x := v.person(key); x != nil {
			// A mover that just started knows nothing of the parts it has
			// not begun again: what they reached before stands.
			keepPart(&x.Progress.Mail, p.Mail)
			keepPart(&x.Progress.Files, p.Files)
			keepPart(&x.Progress.Dates, p.Dates)
			continue
		}
		if i := slices.IndexFunc(v.Teams, func(t switchTeam) bool { return t.ID == key }); i >= 0 {
			keepPart(&v.Teams[i].Files, p.Files)
		}
	}
}

func keepPart(at **switchover.Part, now *switchover.Part) {
	if now == nil || reflect.DeepEqual(*at, now) {
		return
	}
	if was := *at; was != nil {
		now.Here, now.Bytes = max(now.Here, was.Here), max(now.Bytes, was.Bytes)
		if now.At == nil {
			now.At, now.Round = was.At, was.Round
		}
	}
	*at = now
}

// errands are what the mover copies; dav is the app for files, nil for none.
// After the switch people work with their files and calendars here: only
// what did not come over yet still does, and late mail.
func (v *switchRun) errands(dav *davApp) []switchover.Errand {
	out := []switchover.Errand{}
	due := func(p *switchover.Part) bool {
		return v.Stage != switchTrail || p == nil || p.State != switchover.Done
	}
	for i := range v.People {
		p := &v.People[i]
		if !p.Take || !p.Ready {
			continue
		}
		e := switchover.Errand{Key: strings.ToLower(p.Address)}
		if v.mails(p) {
			e.Mailbox = p.Username
		}
		if dav != nil && p.Kind == switchover.Person && !p.Barred {
			if v.files(p) && !v.filesWait() && due(p.Progress.Files) {
				e.Files, e.Folder, e.Vendor, e.Reader, e.Drive = dav.files(p.Username), v.folder(), dav.Vendor, p.Address, p.Drive
			}
			e.Dates, e.Quiet = dav.Dates && e.Mailbox != "" && due(p.Progress.Dates), dav.Quiet
		}
		if e.Mailbox != "" || e.Files != "" {
			out = append(out, e)
		}
	}
	if dav == nil || v.filesWait() {
		return out
	}
	for i := range v.Teams {
		t := &v.Teams[i]
		if !t.Take || t.Keeper == "" || !due(t.Files) {
			continue
		}
		e := switchover.Errand{Key: t.ID, Files: dav.files(t.Keeper), Folder: v.teamFolder(i), Vendor: dav.Vendor, Drive: t.ID, Team: true}
		if len(t.Members) > 0 {
			e.Reader = t.Members[0] // whom Google shows a shared drive to
		}
		out = append(out, e)
	}
	return out
}

// teamFolder is the folder a team's files come into: its name, with a number
// where another team has the same.
func (v *switchRun) teamFolder(i int) string {
	clean := func(n string) string {
		n = strings.Trim(strings.Map(func(r rune) rune {
			if r < ' ' || strings.ContainsRune(`/\:*?"<>|`, r) {
				return '-'
			}
			return r
		}, n), " .")
		if n == "" || n == v.folder() {
			n = "Team " + n
		}
		return strings.TrimSpace(n)
	}
	name, same := clean(v.Teams[i].Name), 1
	for _, t := range v.Teams[:i] {
		if strings.EqualFold(clean(t.Name), name) {
			same++
		}
	}
	if same > 1 {
		name += " (" + string(rune('0'+min(same, 9))) + ")"
	}
	return name
}

// davApp is how an app takes files over WebDAV: annotation
// cell.internal/dav, documented in docs/app-manifest.md.
type davApp struct {
	// Files is the path of a person's own folder, with {username}.
	Files string `json:"files"`
	// Vendor is the app's own kind of WebDAV, as rclone names it: it keeps
	// files' times and takes large ones in pieces. "" for plain WebDAV.
	Vendor string `json:"vendor"`
	// Volume is the volume the files lie on, "" where they lie elsewhere.
	Volume string `json:"volume"`
	// Quiet is the header ("Name: value") that keeps the app from mailing
	// the guests of an event it is handed.
	Quiet string `json:"quiet"`
	// Share is the call that lets another person work in a folder, with
	// {path} and {username}; nil where the app has none.
	Share *struct {
		Path    string            `json:"path"`
		Headers map[string]string `json:"headers"`
		Body    string            `json:"body"`
	} `json:"share"`
	// Dates: the app keeps calendars and contacts too, by its capabilities.
	Dates bool `json:"-"`
}

func (d *davApp) files(username string) string {
	return strings.ReplaceAll(d.Files, "{username}", url.PathEscape(username))
}

// filesApp is the app of the company's that keeps people's files, nil for
// none: keep, the one the move works with, for as long as it is there, since an
// update or a restart is no reason to go on without it; else the first ready one
// that says how it takes them, in the catalog or on itself.
func (s *Server) filesApp(ctx context.Context, keep string) (*cellv1.App, *davApp, error) {
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return nil, nil, err
	}
	entries, err := s.catalog()
	if err != nil {
		return nil, nil, err
	}
	slices.SortFunc(apps.Items, func(a, b cellv1.App) int { return a.CreationTimestamp.Compare(b.CreationTimestamp.Time) })
	var first *cellv1.App
	var how *davApp
	for i := range apps.Items {
		a := &apps.Items[i]
		if !mapped(a) || a.Name != keep && (first != nil || a.Status.Phase != cellv1.PhaseReady) {
			continue
		}
		if d := davOf(a, entries); d != nil {
			if a.Name == keep {
				return a, d, nil
			}
			first, how = a, d
		}
	}
	return first, how, nil
}

// davOf reads the annotation, from app or from its catalog entry.
func davOf(app *cellv1.App, entries []cellv1.App) *davApp {
	from := app
	if app.Annotations[cellv1.AnnotationDAV] == "" {
		i := slices.IndexFunc(entries, func(e cellv1.App) bool {
			return e.Annotations[cellv1.AnnotationDAV] != "" && sameSource(&e.Spec, &app.Spec)
		})
		if i < 0 {
			return nil
		}
		from = &entries[i]
	}
	var d davApp
	if json.Unmarshal([]byte(from.Annotations[cellv1.AnnotationDAV]), &d) != nil || !strings.HasPrefix(d.Files, "/") {
		return nil
	}
	jobs := catalogJobs(from)
	d.Dates = slices.Contains(jobs, "calendar") || slices.Contains(jobs, "contacts")
	return &d
}

// moverMethods are what the mover may do in an app: read, make folders and
// calendars, and put things in. MOVE and DELETE end and clear the parts of a
// large file it brings in pieces.
var moverMethods = []string{"OPTIONS", http.MethodHead, http.MethodGet, "PROPFIND", "PROPPATCH", http.MethodPut, http.MethodPatch, "MKCOL", "MKCALENDAR", "MOVE", http.MethodDelete}

// toApps carries the mover's requests: large files take their time.
var toApps = &http.Transport{Proxy: nil, MaxIdleConnsPerHost: 16, IdleConnTimeout: time.Minute, ResponseHeaderTimeout: 15 * time.Minute}

// switchApp hands one request of the mover to the app for files, signed in
// as the person its errand is for.
func (s *Server) switchApp(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	v, err := s.fromMover(r)
	if err != nil {
		return err
	}
	if v == nil || v.App == "" {
		return errorf(http.StatusConflict, "Nothing is copied into an app now | The move is past that, or no app takes files. | See where the move stands (getSwitchover)")
	}
	method, target := r.Header.Get(switchover.MethodHeader), r.Header.Get(switchover.PathHeader)
	if !slices.Contains(moverMethods, method) || !strings.HasPrefix(target, "/") || strings.HasPrefix(target, "//") {
		return errorf(http.StatusBadRequest, "This is no part of copying | A move puts files and appointments into an app and does nothing else there. | See where the move stands (getSwitchover) | raw: %s %q", method, target)
	}
	ctx := r.Context()
	app, err := s.appNow(ctx, v.App)
	if err != nil {
		return err
	}
	if app == nil {
		return errorf(http.StatusConflict, "The app for the files is gone | Somebody removed it; the files are still at the old place. | See where the move stands (getSwitchover)")
	}
	base, err := s.appBase(app)
	if err != nil {
		return err
	}
	to, err := url.Parse(base + target)
	if err != nil {
		return errorf(http.StatusBadRequest, "This is no place in the app | The copy named a path that does not read. | See where the move stands (getSwitchover) | raw: path %q: %v", target, err)
	}
	p, err := v.whose(r.Header.Get(switchover.ErrandHeader))
	if err != nil {
		return err
	}
	if err := s.pathOpen(ctx, app, whom{ID: p.UID, Username: p.Username}, to.Path); err != nil {
		return err
	}
	sign, err := s.signInto(ctx, app, p)
	var no *Error
	if errors.As(err, &no) && no.Code == codeNoSignIn {
		// Short, for the mover's report: the page says what to do about it.
		return &Error{Status: no.Status, Code: no.Code, Msg: "Only their own sign-in opens their account in " + titleOf(app)}
	}
	if err != nil {
		return err
	}
	proxy := &httputil.ReverseProxy{Transport: toApps, Rewrite: func(x *httputil.ProxyRequest) {
		x.Out.Method, x.Out.URL, x.Out.Host = method, to, ""
		h := x.Out.Header
		for _, k := range []string{switchover.MethodHeader, switchover.PathHeader, switchover.ErrandHeader, "Authorization", "Cookie"} {
			h.Del(k)
		}
		publicHost(x.Out, app)
		// Where a MOVE goes to, under the address the app knows itself by.
		if d, err := url.Parse(h.Get("Destination")); err == nil && d.Path != "" {
			if at, err := url.Parse(app.Status.URL); err == nil {
				d.Scheme, d.Host = at.Scheme, at.Host
			}
			h.Set("Destination", d.String())
		}
		for k, vs := range sign {
			h[k] = vs
		}
	}, ModifyResponse: func(res *http.Response) error {
		if res.StatusCode == http.StatusUnauthorized {
			s.switching.unsign(p.Username)
		}
		return nil
	}, ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
		s.log().Warn("the app for files does not answer the move", "app", app.Name, "error", err)
		w.WriteHeader(http.StatusBadGateway)
	}}
	proxy.ServeHTTP(w, r)
	return nil
}

// switchWho is somebody the platform signs in as for the move.
type switchWho struct {
	Username, UID string
	// Address is set for an account the move made: its first password is
	// kept under it. Anyone else's kept sign-in serves.
	Address string
}

// whose is whom an errand works for: the person, or who keeps a team's
// files.
func (v *switchRun) whose(key string) (*switchWho, error) {
	if p := v.person(key); p != nil && p.Take && p.Ready && p.Kind == switchover.Person {
		return v.who(p.Username), nil
	}
	if i := slices.IndexFunc(v.Teams, func(t switchTeam) bool { return t.ID == key && t.Take && t.Keeper != "" }); i >= 0 {
		return v.who(v.Teams[i].Keeper), nil
	}
	return nil, errorf(http.StatusNotFound, "Nobody like this moves now | They were left out, or the move is over. | See who comes along (getSwitchover)")
}

func (v *switchRun) who(username string) *switchWho {
	i := slices.IndexFunc(v.People, func(p switchPerson) bool { return p.Kind == switchover.Person && p.Username == username && p.UID != "" })
	if i < 0 {
		return &switchWho{Username: v.By, UID: v.ByID}
	}
	w := &switchWho{Username: username, UID: v.People[i].UID}
	if v.People[i].Made {
		w.Address = strings.ToLower(v.People[i].Address)
	}
	return w
}

// signInto are the headers that sign p in to app, kept for a while.
func (s *Server) signInto(ctx context.Context, app *cellv1.App, p *switchWho) (http.Header, error) {
	h, err, _ := s.switching.one.Do(p.Username, func() (any, error) {
		s.switching.mu.Lock()
		have, ok := s.switching.signed[p.Username]
		s.switching.mu.Unlock()
		if ok && s.now().Before(have.until) {
			return have.header, nil
		}
		// Others wait for this one: it ends when it ends.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		w, err := s.switchWhom(ctx, p)
		if err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://app/", nil)
		if err != nil {
			return nil, err
		}
		if _, err := s.asPerson(ctx, req, app, w, "/"); err != nil {
			return nil, err
		}
		s.switching.mu.Lock()
		defer s.switching.mu.Unlock()
		if s.switching.signed == nil {
			s.switching.signed = map[string]signedFrom{}
		}
		s.switching.signed[p.Username] = signedFrom{req.Header, s.now().Add(signedFor)}
		return req.Header, nil
	})
	if err != nil {
		return nil, err
	}
	return h.(http.Header), nil
}

// want notes whose own sign-in the move waits for: whose files or calendars
// are not over yet, and who had an account here before it or has a password
// of their own by now.
func (w *switching) want(v *switchRun) {
	wanted := map[string]bool{}
	if v.moves() {
		for i := range v.People {
			p := &v.People[i]
			lacks := func(x *switchover.Part) bool { return x == nil || x.State == switchover.Failed }
			if p.Take && p.Ready && (!p.Made || v.Stage == switchTrail) && v.files(p) && (lacks(p.Progress.Files) || lacks(p.Progress.Dates)) {
				wanted[p.UID] = true
			}
		}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.wanted = wanted
}

// keepForMove keeps the sign-in of somebody the move waits for, whatever
// they came here for.
func (s *Server) keepForMove(ctx context.Context, c *Caller) {
	s.switching.mu.Lock()
	wanted := s.switching.wanted[c.ID]
	s.switching.mu.Unlock()
	if wanted && s.soon("sign-in "+c.ID, switchAgain) {
		s.keepSignIn(ctx, c)
	}
}

func (w *switching) unsign(username string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.signed, username)
}

// switchWhom is p with a token of theirs, for an account the move made.
func (s *Server) switchWhom(ctx context.Context, p *switchWho) (whom, error) {
	w := whom{ID: p.UID, Username: p.Username}
	if p.Address == "" || s.Exchange == nil {
		return w, nil
	}
	password, err := s.firstPassword(ctx, p.Address)
	if err != nil {
		return w, err
	}
	secret, err := s.Identity.SwitchSecret(ctx)
	if err != nil {
		return w, identityError(err)
	}
	s.switching.mu.Lock()
	again := s.switching.again[p.Username]
	s.switching.mu.Unlock()
	access, next, err := s.Exchange.Switch(ctx, secret, p.Username, password, again)
	if errors.Is(err, errNotThem) {
		return w, nil // they chose their own by now
	}
	if err != nil {
		return w, upstream(http.StatusBadGateway, err, "the platform cannot sign in as %s", p.Username)
	}
	s.switching.mu.Lock()
	defer s.switching.mu.Unlock()
	if s.switching.again == nil {
		s.switching.again = map[string]string{}
	}
	s.switching.again[p.Username] = next
	w.Token = access
	return w, nil
}

// shareTeams lets everyone of a team work in its files, once they are here.
func (s *Server) shareTeams(ctx context.Context, v *switchRun) error {
	if v.App == "" || !slices.ContainsFunc(v.Teams, func(t switchTeam) bool { return t.toShare() }) || !s.soon("teams", switchAgain) {
		return nil
	}
	app, dav, err := s.filesApp(ctx, v.App)
	if err != nil || app == nil || app.Name != v.App {
		return err
	}
	for i := range v.Teams {
		t := v.Teams[i]
		if !t.toShare() {
			continue
		}
		left, given := []string{}, slices.Clone(t.Given)
		for _, m := range t.Members {
			p := v.person(m)
			if p == nil || !p.Take || p.Kind != switchover.Person || p.Username == t.Keeper || slices.Contains(given, p.Username) {
				continue
			}
			if dav.Share == nil || !p.Ready || p.Barred {
				left = append(left, p.Name)
				continue
			}
			if err := s.shareOne(ctx, app, dav, v.who(t.Keeper), v.who(p.Username), "/"+v.teamFolder(i)); err != nil {
				s.log().Warn("a team's files are not shared", "team", t.Name, "with", p.Username, "error", err)
				left = append(left, p.Name)
				continue
			}
			given = append(given, p.Username)
		}
		if _, err := s.alterSwitch(ctx, v.ID, func(v *switchRun) error {
			if i := slices.IndexFunc(v.Teams, func(x switchTeam) bool { return x.ID == t.ID }); i >= 0 {
				v.Teams[i].Given, v.Teams[i].Unshared, v.Teams[i].Shared = given, left, len(left) == 0
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}

func (t switchTeam) toShare() bool {
	return t.Take && !t.Shared && t.Keeper != "" && t.Files != nil && t.Files.State == switchover.Done
}

// shareOne lets one more person work in a folder of who keeps it.
func (s *Server) shareOne(ctx context.Context, app *cellv1.App, dav *davApp, keeper, with *switchWho, folder string) error {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	// The app has to know them first: it makes their account when they
	// first come.
	if err := s.inApp(ctx, app, with, "PROPFIND", dav.files(with.Username), map[string]string{"Depth": "0"}, ""); err != nil {
		return err
	}
	fill := func(escape func(string) string) func(string) string {
		r := strings.NewReplacer("{path}", escape(folder), "{username}", escape(with.Username))
		return r.Replace
	}
	text := fill(url.QueryEscape)
	if strings.Contains(dav.Share.Headers["Content-Type"], "json") {
		text = fill(func(v string) string { raw, _ := json.Marshal(v); return string(raw[1 : len(raw)-1]) })
	}
	return s.inApp(ctx, app, keeper, http.MethodPost, fill(url.QueryEscape)(dav.Share.Path), dav.Share.Headers, text(dav.Share.Body))
}

// inApp makes one call in app as p.
func (s *Server) inApp(ctx context.Context, app *cellv1.App, p *switchWho, method, path string, headers map[string]string, body string) error {
	base, err := s.appBase(app)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, bytes.NewReader([]byte(body)))
	if err != nil {
		return err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	publicHost(req, app)
	sign, err := s.signInto(ctx, app, p)
	var no *Error
	if errors.As(err, &no) && no.Code == codeNoSignIn {
		// Short, for the mover's report: the page says what to do about it.
		return &Error{Status: no.Status, Code: no.Code, Msg: "Only their own sign-in opens their account in " + titleOf(app)}
	}
	if err != nil {
		return err
	}
	for k, vs := range sign {
		req.Header[k] = vs
	}
	res, err := appAPIClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	said, _ := io.ReadAll(io.LimitReader(res.Body, 1000))
	if res.StatusCode/100 != 2 {
		return errorf(http.StatusBadGateway, "The app did not share the folder | The files are there, and one person has them. | The platform tries again by itself. | raw: %s %s: HTTP %d: %s", method, path, res.StatusCode, said)
	}
	return nil
}
