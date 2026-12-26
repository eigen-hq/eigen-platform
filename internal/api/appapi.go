package api

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/format"
)

// What an app says about its API is read up to this size (E-614), and with so
// many fields and entries: they decide what it takes in memory, and an app that
// was taken over could fill the API's with it (E-1075). Forgejo's has 1 MB and
// about 150,000 of them. YAML takes three times the memory to read.
const (
	maxAPIDoc       = 8 << 20
	maxAPIParts     = 300_000
	maxAPIPartsYAML = maxAPIParts / 3
)

// An app's own HTTP API, called as the person (E-535): the way in for an
// app without MCP tools, and for what its tools leave out. The agent finds
// the operation in the app's OpenAPI description (findAppApi) or its docs;
// the platform sends the call to the app inside the cell with the person's
// sign-in or key (asPerson). Only GET and HEAD are reads (RFC 9110): any
// other call by an agent is a plan step a person approves.

// appAPIClient calls apps inside the cell; it follows no redirect, which
// would leave the app.
var appAPIClient = &http.Client{Timeout: time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// maxAppAnswer is what an app's answer may hold for the caller; the rest is
// cut, as a model reads it.
const maxAppAnswer = 32 << 10

var apiMethods = []string{http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete}

// reads tells a method that changes nothing (RFC 9110, safe methods).
func reads(method string) bool { return method == http.MethodGet || method == http.MethodHead }

// callHeaders are the headers a caller may set on an app's call; the rest
// (the sign-in, the login proxy's, forwarding and method overrides) are
// the platform's or nobody's.
var callHeaders = []string{"Accept", "Accept-Language", "Content-Type", "If-Match", "If-None-Match", "If-Modified-Since",
	"Depth", "Ocs-Apirequest", "X-Requested-With"}

// apiCall is one call of an app's API.
type apiCall struct {
	Method string `json:"method"`
	// Path is the app's path with its query, such as /api/v1/tasks?page=2.
	Path string `json:"path"`
	// Headers the app's API asks for, such as OCS-APIRequest; never the
	// sign-in, which the platform sets.
	Headers map[string]string `json:"headers,omitempty"`
	// Body is JSON; a JSON string is sent as it is, with the Content-Type
	// in Headers.
	Body json.RawMessage `json:"body,omitempty"`
}

// check normalises and checks a call before it goes anywhere.
func (a *apiCall) check() error {
	a.Method = strings.ToUpper(strings.TrimSpace(a.Method))
	if !slices.Contains(apiMethods, a.Method) {
		return errorf(http.StatusBadRequest, "method %q: one of %s", a.Method, strings.Join(apiMethods, ", "))
	}
	if !strings.HasPrefix(a.Path, "/") || strings.HasPrefix(a.Path, "//") || len(a.Path) > 2048 ||
		strings.ContainsFunc(a.Path, func(r rune) bool { return !unicode.IsPrint(r) || r == ' ' || r == '#' }) {
		return errorf(http.StatusBadRequest, "path %q: the app's own path starting with one /, with its query, without spaces or #", a.Path)
	}
	if len(a.Headers) > 8 {
		return errorf(http.StatusBadRequest, "That is one header too many | Eight are the most. | Leave out what the server does not need.")
	}
	for k, v := range a.Headers {
		// Only headers that shape a call: who it is for, its method and
		// where it came from are the platform's to say.
		if !slices.Contains(callHeaders, http.CanonicalHeaderKey(k)) {
			return errorf(http.StatusBadRequest, "header %s: one of %s; the platform signs in as the person itself", k, strings.Join(callHeaders, ", "))
		}
		if len(v) > 512 || strings.ContainsFunc(v, func(r rune) bool { return !unicode.IsPrint(r) }) {
			return errorf(http.StatusBadRequest, "The value of %s does not work | It is too long, or has characters nobody can see. | Copy it again without line breaks.", k)
		}
	}
	// Some frameworks take another method from the call (method spoofing).
	if _, q, ok := strings.Cut(a.Path, "?"); ok {
		vals, err := url.ParseQuery(q)
		if err != nil {
			return errorf(http.StatusBadRequest, "path: the query does not parse: %v", err)
		}
		for k := range vals {
			if strings.HasPrefix(strings.ToLower(k), "_method") {
				return errorf(http.StatusBadRequest, "path: no _method; say the method itself")
			}
		}
	}
	if len(a.Body) > 8<<10 {
		return errorf(http.StatusBadRequest, "the body has %d bytes, at most 8192", len(a.Body))
	}
	if len(a.Body) > 0 && reads(a.Method) {
		return errorf(http.StatusBadRequest, "a %s call has no body", a.Method)
	}
	// The app may read the other of a key that comes twice than the
	// platform's checks did (E-614).
	if k := cellv1.DuplicateKey(string(a.Body)); k != "" {
		return errorf(http.StatusBadRequest, "the body has the key %s twice: send each key once", k)
	}
	return nil
}

// says is the call in words, whole, for the person who approves it.
func (a *apiCall) says(app *cellv1.App) string {
	return callSays(app, a.appCall())
}

// apiAnswer is what the app answered.
type apiAnswer struct {
	Status      int    `json:"status"`
	ContentType string `json:"contentType,omitempty"`
	// Body is the app's answer: JSON as it came, other text as a string.
	Body json.RawMessage `json:"body,omitempty"`
	// Cut tells that the answer was longer and is cut.
	Cut bool `json:"cut,omitempty"`
	// As says as whom and how the app saw the call.
	As string `json:"as" said:"platform"`
}

// appBase is where the API reaches an app's own service in the cell.
func (s *Server) appBase(app *cellv1.App) (string, error) {
	if s.Apps != "" {
		return s.Apps, nil
	}
	svc, err := cellv1.ServiceName(app.Spec.Access.Service, app.Name)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("http://%s.app-%s.svc.cluster.local:%d", svc, app.Name, app.Spec.Access.Port), nil
}

// publicHost names the app's public address on a call inside the cell, as
// its ingress would: apps that check the host they serve (trusted domains,
// allowed hosts) take it.
func publicHost(req *http.Request, app *cellv1.App) {
	if u, err := url.Parse(app.Status.URL); err == nil && u.Host != "" {
		req.Host = u.Host
		req.Header.Set("X-Forwarded-Host", u.Host)
		req.Header.Set("X-Forwarded-Proto", u.Scheme)
	}
}

// callApp sends a call to app as p and reads its answer. An app that
// refuses the person's sign-in fails the call with what to do instead; one
// that refuses a key it made itself (it came back from a backup, or was
// installed anew) makes another, and the call goes once more.
func (s *Server) callApp(ctx context.Context, app *cellv1.App, p whom, a apiCall) (*apiAnswer, error) {
	ans, how, err := s.callAppOnce(ctx, app, p, a)
	var e *Error
	if !strings.HasPrefix(how, madeKeyHow) || !errors.As(err, &e) || e.Code != "app-refused-key" {
		return ans, err
	}
	if err := s.patchAppKeys(ctx, cell.AppKeyName(app.Name, p.ID), nil); err != nil {
		return nil, err
	}
	ans, _, err = s.callAppOnce(ctx, app, p, a)
	return ans, err
}

func (s *Server) callAppOnce(ctx context.Context, app *cellv1.App, p whom, a apiCall) (ans *apiAnswer, how string, err error) {
	if err := a.check(); err != nil {
		return nil, how, err
	}
	base, err := s.appBase(app)
	if err != nil {
		return nil, how, err
	}
	if !reads(a.Method) {
		defer s.waits.forget(app.Name) // as useTool
	}
	u, err := url.Parse(base + a.Path)
	if err != nil {
		return nil, how, errorf(http.StatusBadRequest, "path %q: %v", a.Path, err)
	}
	if b, _ := url.Parse(base); b == nil || u.Host != b.Host {
		return nil, how, errorf(http.StatusBadRequest, "path %q leaves the app", a.Path)
	}
	var body io.Reader
	contentType := "application/json"
	if len(a.Body) > 0 {
		var text string
		if json.Unmarshal(a.Body, &text) == nil {
			body, contentType = strings.NewReader(text), ""
		} else {
			body = bytes.NewReader(a.Body)
		}
	}
	req, err := http.NewRequestWithContext(ctx, a.Method, u.String(), body)
	if err != nil {
		return nil, how, err
	}
	req.Header.Set("Accept", "application/json, */*;q=0.5")
	if body != nil && contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	for k, v := range a.Headers {
		req.Header.Set(k, v)
	}
	publicHost(req, app)
	how, err = s.asPerson(ctx, req, app, p, u.Path)
	if err != nil {
		return nil, how, err
	}
	if err := s.readsAs(ctx, app); err != nil {
		return nil, how, err
	}
	res, err := appAPIClient.Do(req)
	if err != nil {
		return nil, how, upstream(http.StatusBadGateway, err, "%s did not answer", titleOf(app))
	}
	defer func() { _ = res.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxAppAnswer+1))
	if err != nil {
		return nil, how, upstream(http.StatusBadGateway, err, "%s's answer broke off", titleOf(app))
	}
	if res.StatusCode == http.StatusUnauthorized && signedIn(app) {
		return nil, how, refusedSignIn(app, p.Username, res.StatusCode, how)
	}
	ans = &apiAnswer{Status: res.StatusCode, ContentType: res.Header.Get("Content-Type"), As: p.Username + ", with " + how}
	data = withoutKey(data, req.Header.Get("Authorization"))
	if len(data) > maxAppAnswer {
		data, ans.Cut = data[:maxAppAnswer], true
	}
	if len(data) > 0 {
		if json.Valid(data) {
			ans.Body = data
		} else {
			ans.Body, _ = json.Marshal(strings.ToValidUTF8(string(data), ""))
		}
	}
	return ans, how, nil
}

// withoutKey is what an app answered without the key it was asked with, which
// some show in a person's own profile (Paperless): no model gets to read it.
func withoutKey(data []byte, authorization string) []byte {
	scheme, key, _ := strings.Cut(authorization, " ")
	if raw, err := base64.StdEncoding.DecodeString(key); err == nil && strings.EqualFold(scheme, "Basic") {
		key = string(raw)
	}
	if _, secret, ok := strings.Cut(key, ":"); ok {
		key = secret
	}
	if len(key) < 8 {
		return data
	}
	return bytes.ReplaceAll(data, []byte(key), []byte("(kept from you)"))
}

// callAppAPI calls the app's own API as the person (E-535).
func (s *Server) callAppAPI(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var a apiCall
	if err := readJSON(r, &a); err != nil {
		return err
	}
	if err := a.check(); err != nil {
		return err
	}
	ctx := r.Context()
	if c.Via == ViaApp {
		return errorf(http.StatusForbidden, "an app reaches another app through a grant of its tools (E-529), not through the platform API")
	}
	app, err := s.app(ctx, r.PathValue("name"))
	if err != nil {
		return err
	}
	if c.Role == RoleAgent && !reads(a.Method) {
		return s.byRule(w, ctx, c, app, a.appCall(), toolMark{}, proposeCall(app, a))
	}
	if c.Role == RoleAgent {
		if err := s.opensNothing(ctx, a); err != nil {
			return err
		}
	}
	p, err := s.personOf(ctx, c)
	if err != nil {
		return err
	}
	ans, err := s.callApp(ctx, app, p, a)
	if err != nil {
		return err
	}
	actionDetail(ctx, fmt.Sprintf("%s %s as %s: %d", a.Method, a.Path, ans.As, ans.Status))
	if ans.Status >= 400 {
		actionFailed(ctx)
	}
	writeJSON(w, http.StatusOK, ans)
	return nil
}

// proposeCall is the answer to an agent's call that may change an app: a
// person approves it as a plan step.
func proposeCall(app *cellv1.App, a apiCall) *Error {
	step, _ := json.Marshal(map[string]any{"call": map[string]any{"app": app.Name, "method": a.Method, "path": a.Path, "headers": a.Headers, "body": a.Body}})
	return &Error{Status: http.StatusForbidden, Code: "propose-step",
		Msg:    fmt.Sprintf("A %s call may change %s, so a person approves it", a.Method, app.Name),
		Detail: "Only GET and HEAD read without changing anything; the platform cannot tell what this call does.",
		Next:   []Step{{Text: "Propose it as a step of a plan, with the other changes of the job: " + string(step), Operation: "runPlan"}}}
}

// apiDocs keeps the API descriptions apps serve for a while, so a search
// does not fetch a large one each time.
// ponytail: in memory, ten minutes, all apps; per app and smaller if it grows.
// docKey names a kept description: person is empty for one the app serves
// to anyone.
type docKey struct{ app, doc, person string }

type apiDocs struct {
	mu sync.Mutex
	m  map[docKey]cachedDoc
}

type cachedDoc struct {
	doc   string
	ops   []apiOp
	title string
	at    time.Time
}

// docPaths are where apps commonly serve their OpenAPI or Swagger
// description, tried in order when the caller names none.
var docPaths = []string{"/openapi.json", "/swagger.json", "/swagger.v1.json", "/api/v1/docs.json", "/openapi.yaml",
	"/api/openapi.json", "/api/v1/openapi.json", "/api/swagger.json", "/v3/api-docs", "/api-docs", "/docs/openapi.json"}

type apiParam struct {
	Name     string `json:"name"`
	In       string `json:"in"`
	Type     string `json:"type,omitempty"`
	Required bool   `json:"required,omitempty"`
}

// apiOp is one operation of an app's API, short.
type apiOp struct {
	Method  string     `json:"method"`
	Path    string     `json:"path"`
	Summary string     `json:"summary,omitempty"`
	Params  []apiParam `json:"params,omitempty"`
	// More names the parameters past the first ones: some lists take a
	// hundred filters, which say what they are by their names.
	More []string `json:"moreParams,omitempty"`
	// Body names the fields of a JSON body and their types; * marks a
	// required one.
	Body map[string]string `json:"body,omitempty"`
	tags []string
	text string
	// What the description says of the operation's effect, for whether
	// calls of it may become a rule (E-614): it answers 201 Created, it
	// names callbacks, and its parameters and top-level body fields that
	// hold a mail address or a link, by name, with where they go (path,
	// query or body).
	creates, callbacks bool
	outside, formats   map[string]string
}

type tagCount struct {
	Tag   string `json:"tag"`
	Count int    `json:"count"`
}

type apiFound struct {
	Doc        string     `json:"doc"`
	Title      string     `json:"title,omitempty"`
	Operations int        `json:"operations"`
	Tags       []tagCount `json:"tags,omitempty"`
	Found      []apiOp    `json:"found"`
}

// findAppAPI searches the API description an app serves for the
// operations a job needs (E-535): the platform reads the description, the
// model gets the few operations that match.
func (s *Server) findAppAPI(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	if c.Via == ViaApp {
		return errorf(http.StatusForbidden, "an app reaches another app through a grant of its tools (E-529), not through the platform API")
	}
	app, err := s.app(ctx, r.PathValue("name"))
	if err != nil {
		return err
	}
	doc := r.URL.Query().Get("doc")
	if doc != "" && (!strings.HasPrefix(doc, "/") || strings.HasPrefix(doc, "//")) {
		return errorf(http.StatusBadRequest, "doc %q: the app's own path of its API description, such as /swagger.json", doc)
	}
	p, err := s.personOf(ctx, c)
	if err != nil {
		return err
	}
	if ok, err := s.mayUse(ctx, p.Username, app); err != nil || !ok {
		if err == nil {
			err = stillComing(app)
		}
		if err == nil {
			err = errorf(http.StatusForbidden, "You cannot open this app | %s has no access to %s. | Ask an admin for it.", p.Username, app.Name)
		}
		return err
	}
	d, err := s.apiDoc(ctx, app, p, doc)
	if err != nil {
		return err
	}
	out := apiFound{Doc: d.doc, Title: d.title, Operations: len(d.ops), Found: []apiOp{}}
	words := strings.Fields(strings.ToLower(r.URL.Query().Get("find")))
	if telling := slices.DeleteFunc(slices.Clone(words), func(w string) bool { return len(w) < 3 }); len(telling) > 0 {
		words = telling // "a", "of", "to" are in everything
	}
	if len(words) == 0 {
		counts := map[string]int{}
		for _, op := range d.ops {
			for _, t := range op.tags {
				counts[t]++
			}
		}
		for t, n := range counts {
			out.Tags = append(out.Tags, tagCount{t, n})
		}
		slices.SortFunc(out.Tags, func(a, b tagCount) int { return cmp.Or(b.Count-a.Count, strings.Compare(a.Tag, b.Tag)) })
		out.Tags = out.Tags[:min(len(out.Tags), 40)]
		writeJSON(w, http.StatusOK, out)
		return nil
	}
	type scored struct {
		op    apiOp
		score int
	}
	var hits []scored
	for _, op := range d.ops {
		if n := op.fits(words); n > 0 {
			hits = append(hits, scored{op, n})
		}
	}
	slices.SortStableFunc(hits, func(a, b scored) int {
		return cmp.Or(b.score-a.score, len(a.op.Summary)-len(b.op.Summary), len(a.op.Path)-len(b.op.Path))
	})
	for _, h := range hits[:min(len(hits), 15)] {
		out.Found = append(out.Found, h.op.short())
	}
	actionDetail(ctx, fmt.Sprintf("searched %s of %s for %q: %d of %d", d.doc, app.Name, strings.Join(words, " "), len(out.Found), len(d.ops)))
	writeJSON(w, http.StatusOK, out)
	return nil
}

// maxParams is how many parameters of an operation are answered in full.
const maxParams = 15

// short is op with its first parameters in full, those it needs before the
// others, and the rest by name.
func (op apiOp) short() apiOp {
	if len(op.Params) <= maxParams {
		return op
	}
	all := slices.Clone(op.Params)
	slices.SortStableFunc(all, func(a, b apiParam) int {
		switch {
		case a.Required == b.Required:
			return 0
		case a.Required:
			return -1
		}
		return 1
	})
	op.Params = all[:maxParams]
	for _, p := range all[maxParams:] {
		op.More = append(op.More, p.Name)
	}
	return op
}

// fits is how well op does what the words of a job say, 0 for not at all: a
// word anywhere in it counts, one in its summary more, so that "create task"
// finds Create task before Create task comment.
func (op apiOp) fits(words []string) int {
	named := strings.FieldsFunc(strings.ToLower(op.Summary), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	one := func(w string) string { return strings.TrimSuffix(w, "s") }
	n := 0
	for _, w := range words {
		if !strings.Contains(op.text, one(w)) {
			continue
		}
		n += 2
		if slices.ContainsFunc(named, func(s string) bool { return one(s) == one(w) }) {
			n++
		}
	}
	return n
}

// apiDoc reads the API description app serves at doc, or at the first of
// the common places that has one.
func (s *Server) apiDoc(ctx context.Context, app *cellv1.App, p whom, doc string) (cachedDoc, error) {
	// One the app serves to anyone is kept for everyone; one it served to
	// the person alone, for them.
	key, own := docKey{app.Name, doc, ""}, docKey{app.Name, doc, p.ID}
	s.apiDocs.mu.Lock()
	d, ok := s.apiDocs.m[own]
	if !ok {
		d, ok = s.apiDocs.m[key]
	}
	s.apiDocs.mu.Unlock()
	if ok && s.now().Sub(d.at) < 10*time.Minute {
		if d.doc == "" {
			return d, noAPIDescription(app, doc)
		}
		return d, nil
	}
	tried := []string{doc}
	if doc == "" {
		tried = docPaths
		if own := app.Spec.Access.APIDocs; own != "" {
			tried = []string{own}
		}
	}
	for _, path := range tried {
		ans, err := s.readDoc(ctx, app, p, path)
		if err != nil {
			return cachedDoc{}, err
		}
		if ans == nil {
			continue
		}
		d = cachedDoc{doc: path, ops: ans.ops, title: ans.title, at: s.now()}
		s.apiDocs.mu.Lock()
		if s.apiDocs.m == nil || len(s.apiDocs.m) > 100 {
			s.apiDocs.m = map[docKey]cachedDoc{}
		}
		if ans.signed {
			s.apiDocs.m[own] = d
		} else {
			s.apiDocs.m[key] = d
		}
		s.apiDocs.mu.Unlock()
		return d, nil
	}
	if doc == "" {
		// None at the usual places: asked again in ten minutes, not with
		// each call a rule covers (E-614).
		s.apiDocs.mu.Lock()
		if s.apiDocs.m == nil {
			s.apiDocs.m = map[docKey]cachedDoc{}
		}
		// Kept for the person: another may be shown what they were not.
		s.apiDocs.m[own] = cachedDoc{at: s.now()}
		s.apiDocs.mu.Unlock()
	}
	return cachedDoc{}, noAPIDescription(app, doc)
}

// noAPIDescription is the failure of an app that serves no API
// description at doc, or at any of the usual places for "".
func noAPIDescription(app *cellv1.App, doc string) error {
	where := "at " + doc
	if doc == "" {
		where = "at any of the usual places (" + strings.Join(docPaths, ", ") + ")"
	}
	return &Error{Status: http.StatusNotFound, Code: "no-api-description",
		Msg:    fmt.Sprintf("%s describes no API %s", titleOf(app), where),
		Detail: "The platform reads OpenAPI and Swagger descriptions the app serves itself.",
		Next: []Step{{Text: "Find in the app's docs where it describes its API, and search there with doc.", Operation: "searchEverything"},
			{Text: "Or call the operations its docs name directly.", Operation: "callAppApi"},
			{Text: "Or do the job with its CLI.", Operation: "readAppHelp"}}}
}

type parsedDoc struct {
	title string
	ops   []apiOp
	// signed: read with the person's sign-in, so kept for them alone.
	signed bool
}

// readDoc fetches and reads one description; nil when the app has none
// there. Descriptions are mostly public; one that asks for a sign-in is
// read as the person.
func (s *Server) readDoc(ctx context.Context, app *cellv1.App, p whom, path string) (*parsedDoc, error) {
	base, err := s.appBase(app)
	if err != nil {
		return nil, err
	}
	// Unsigned too: the app's rules may keep the description from them.
	if err := s.pathOpen(ctx, app, p, path); err != nil {
		return nil, err
	}
	get := func(signed bool) (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/json, application/yaml;q=0.9, */*;q=0.5")
		publicHost(req, app)
		if signed {
			if _, err := s.asPerson(ctx, req, app, p, path); err != nil {
				return nil, err
			}
		}
		return appAPIClient.Do(req)
	}
	res, err := get(false)
	signed := false
	if err == nil && (res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden) {
		_ = res.Body.Close()
		signed = true
		res, err = get(true)
	}
	if err != nil {
		var e *Error
		if errors.As(err, &e) {
			return nil, e
		}
		return nil, upstream(http.StatusBadGateway, err, "%s did not answer", titleOf(app))
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode >= 500 {
		// A broken app is no app without a description: the outside
		// checks of a rule must not lapse for it (E-614).
		return nil, upstream(http.StatusBadGateway, fmt.Errorf("%s answered %d", path, res.StatusCode), "%s failed to serve its API description", titleOf(app))
	}
	if res.StatusCode != http.StatusOK {
		return nil, nil
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxAPIDoc+1))
	if err != nil {
		return nil, upstream(http.StatusBadGateway, err, "%s did not finish saying what it can do", titleOf(app))
	}
	d := parseAPIDoc(data)
	if d != nil {
		d.signed = signed
	}
	return d, nil
}

// outsideFormats are the formats of a JSON Schema string (and OpenAPI's)
// whose value reaches outside the cell: a mail address or a link.
var outsideFormats = map[string]string{"email": "a mail address", "idn-email": "a mail address", "uri": "a link", "url": "a link",
	"iri": "a link", "uri-reference": "a link", "iri-reference": "a link", "hostname": "a host name", "idn-hostname": "a host name"}

func (o *apiOp) setOutside(name, in, format string) {
	if o.outside == nil {
		o.outside, o.formats = map[string]string{}, map[string]string{}
	}
	o.outside[name], o.formats[name] = in, format
}

// addOutside marks the top-level fields of a body schema that hold,
// at any depth, a value whose format reaches outside the cell.
func (o *apiOp) addOutside(schema map[string]any, in string, w *outsideWalk) {
	parts := []map[string]any{schema}
	for _, k := range []string{"allOf", "oneOf", "anyOf"} {
		l, _ := schema[k].([]any)
		for _, v := range l {
			parts = append(parts, w.ref(v))
		}
	}
	for _, part := range parts {
		props, _ := part["properties"].(map[string]any)
		for name, v := range props {
			if f := w.reach(v); f != "" {
				o.setOutside(name, in, f)
			}
		}
	}
}

// outsideWalk finds the schemas of one API description that reach a
// value outside the cell, following their $refs as a graph: each schema
// is read once, and one that refers back to itself ends no search early.
type outsideWalk struct {
	ref   func(any) map[string]any
	nodes map[string]outsideNode // by $ref: what the schema holds itself
	none  map[string]bool        // by $ref: reaches nothing outside
}

type outsideNode struct {
	format string   // an outside format it holds, not through a $ref
	refs   []string // the $refs it names
}

// scan reads schema v into n without following its $refs.
func (w *outsideWalk) scan(v any, n *outsideNode) {
	m, _ := v.(map[string]any)
	if m == nil || n.format != "" {
		return
	}
	if r, _ := m["$ref"].(string); r != "" {
		n.refs = append(n.refs, r)
		return
	}
	if f, _ := m["format"].(string); outsideFormats[f] != "" {
		n.format = f
		return
	}
	w.scan(m["items"], n)
	w.scan(m["additionalProperties"], n)
	props, _ := m["properties"].(map[string]any)
	for _, k := range slices.Sorted(maps.Keys(props)) {
		w.scan(props[k], n)
	}
	for _, k := range []string{"allOf", "oneOf", "anyOf"} {
		l, _ := m[k].([]any)
		for _, sub := range l {
			w.scan(sub, n)
		}
	}
}

// reach is an outside format schema v holds or reaches, "" for none.
func (w *outsideWalk) reach(v any) string {
	var start outsideNode
	w.scan(v, &start)
	if start.format != "" {
		return start.format
	}
	seen := map[string]bool{}
	for queue := start.refs; len(queue) > 0; queue = queue[1:] {
		r := queue[0]
		if seen[r] || w.none[r] {
			continue
		}
		seen[r] = true
		n, ok := w.nodes[r]
		if !ok {
			w.scan(w.ref(map[string]any{"$ref": r}), &n)
			w.nodes[r] = n
		}
		if n.format != "" {
			return n.format
		}
		queue = append(queue, n.refs...)
	}
	// Nothing outside: neither for any schema on the way.
	for r := range seen {
		w.none[r] = true
	}
	return ""
}

// parseAPIDoc reads an OpenAPI 3 or Swagger 2 description, in JSON or
// YAML; nil for anything else (an app's web page, for one).
func parseAPIDoc(data []byte) *parsedDoc {
	read, most := json.Unmarshal, maxAPIParts
	if !bytes.HasPrefix(bytes.TrimSpace(data), []byte("{")) {
		read, most = func(data []byte, v any) error { return yaml.Unmarshal(data, v) }, maxAPIPartsYAML
	}
	if len(data) > maxAPIDoc || format.Parts(data) > most {
		return nil
	}
	var raw map[string]any
	if err := read(data, &raw); err != nil {
		return nil
	}
	if raw["openapi"] == nil && raw["swagger"] == nil {
		return nil
	}
	paths, _ := raw["paths"].(map[string]any)
	if paths == nil {
		return nil
	}
	info, _ := raw["info"].(map[string]any)
	title, _ := info["title"].(string)
	d := &apiDoc{raw: raw}
	d.walk = &outsideWalk{ref: d.ref, nodes: map[string]outsideNode{}, none: map[string]bool{}}
	base := d.base()
	var ops []apiOp
	for path, v := range paths {
		item, _ := v.(map[string]any)
		shared, _ := item["parameters"].([]any)
		for _, m := range []string{"get", "head", "post", "put", "patch", "delete"} {
			if op, _ := item[m].(map[string]any); op != nil {
				ops = append(ops, d.operation(m, base+path, op, shared))
			}
		}
	}
	slices.SortFunc(ops, func(a, b apiOp) int {
		return cmp.Or(strings.Compare(a.Path, b.Path), strings.Compare(a.Method, b.Method))
	})
	return &parsedDoc{title: title, ops: ops}
}

// apiDoc is a description while it is read.
type apiDoc struct {
	raw  map[string]any
	walk *outsideWalk
}

// base is the path all of its operations start with.
func (d *apiDoc) base() string {
	base, _ := d.raw["basePath"].(string)
	if servers, _ := d.raw["servers"].([]any); len(servers) > 0 {
		if s0, _ := servers[0].(map[string]any); s0 != nil {
			if u, _ := s0["url"].(string); u != "" {
				if pu, err := url.Parse(u); err == nil {
					base = pu.Path
				}
			}
		}
	}
	return strings.TrimSuffix(base, "/")
}

// ref is v, or what its $ref names in the description.
func (d *apiDoc) ref(v any) map[string]any {
	m, _ := v.(map[string]any)
	r, _ := m["$ref"].(string)
	if r == "" {
		return m
	}
	var at any = d.raw
	for _, part := range strings.Split(strings.TrimPrefix(r, "#/"), "/") {
		mm, _ := at.(map[string]any)
		at = mm[strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")]
	}
	out, _ := at.(map[string]any)
	return out
}

// schemaType is a schema's type as a person reads it: a named one by its name.
func schemaType(schema map[string]any) string {
	if r, _ := schema["$ref"].(string); r != "" {
		return r[strings.LastIndex(r, "/")+1:]
	}
	t, _ := schema["type"].(string)
	if t == "array" {
		items, _ := schema["items"].(map[string]any)
		if r, _ := items["$ref"].(string); r != "" {
			return "array of " + r[strings.LastIndex(r, "/")+1:]
		}
		it, _ := items["type"].(string)
		return "array of " + it
	}
	return t
}

// fields are a body's fields with their types, the required ones marked, at
// most 30.
func (d *apiDoc) fields(schema map[string]any) map[string]string {
	schema = d.ref(schema)
	props, _ := schema["properties"].(map[string]any)
	if len(props) == 0 {
		return nil
	}
	req := map[string]bool{}
	if list, _ := schema["required"].([]any); list != nil {
		for _, x := range list {
			if s, ok := x.(string); ok {
				req[s] = true
			}
		}
	}
	out := map[string]string{}
	for name, v := range props {
		if len(out) == 30 {
			break
		}
		ps, _ := v.(map[string]any)
		t := schemaType(ps)
		if req[name] {
			t += " *"
		}
		out[name] = t
	}
	return out
}

// operation reads one operation; shared are the parameters of its path.
func (d *apiDoc) operation(method, path string, op map[string]any, shared []any) apiOp {
	o := apiOp{Method: strings.ToUpper(method), Path: path}
	o.Summary, _ = op["summary"].(string)
	desc, _ := op["description"].(string)
	if o.Summary == "" {
		o.Summary = desc
	}
	if len(o.Summary) > 200 {
		o.Summary = o.Summary[:200]
	}
	id, _ := op["operationId"].(string)
	if tags, _ := op["tags"].([]any); tags != nil {
		for _, t := range tags {
			if s, ok := t.(string); ok {
				o.tags = append(o.tags, s)
			}
		}
	}
	responses, _ := op["responses"].(map[string]any)
	_, o.creates = responses["201"]
	callbacks, _ := op["callbacks"].(map[string]any)
	o.callbacks = len(callbacks) > 0
	params, _ := op["parameters"].([]any)
	for _, p := range append(slices.Clone(shared), params...) {
		d.parameter(&o, d.ref(p))
	}
	if rb := d.ref(op["requestBody"]); rb != nil {
		content, _ := rb["content"].(map[string]any)
		if js, _ := content["application/json"].(map[string]any); js != nil {
			if sc, _ := js["schema"].(map[string]any); sc != nil {
				o.Body = d.fields(sc)
				o.addOutside(d.ref(sc), "body", d.walk)
			}
		}
	}
	o.text = strings.ToLower(strings.Join([]string{o.Method, o.Path, o.Summary, desc[:min(len(desc), 300)], id, strings.Join(o.tags, " ")}, " "))
	return o
}

// parameter adds one to the operation: Swagger 2 gives the body as one too.
func (d *apiDoc) parameter(o *apiOp, pm map[string]any) {
	name, _ := pm["name"].(string)
	in, _ := pm["in"].(string)
	if in == "body" {
		sc, _ := pm["schema"].(map[string]any)
		o.Body = d.fields(sc)
		o.addOutside(d.ref(sc), "body", d.walk)
		return
	}
	t, _ := pm["type"].(string)
	f, _ := pm["format"].(string)
	if sc, _ := pm["schema"].(map[string]any); sc != nil {
		t = schemaType(sc)
		f, _ = d.ref(sc)["format"].(string)
	}
	if outsideFormats[f] != "" && name != "" {
		o.setOutside(name, in, f)
	}
	req, _ := pm["required"].(bool)
	if name != "" {
		o.Params = append(o.Params, apiParam{Name: name, In: in, Type: t, Required: req})
	}
}
