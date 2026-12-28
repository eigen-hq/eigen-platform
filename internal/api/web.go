package api

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"codeberg.org/readeck/go-readability/v2"
	htmltomarkdown "github.com/JohannesKaufmann/html-to-markdown/v2"
	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// Web access for agents (E-359): a search through the cell's own search
// engine (SearXNG, which asks public search engines without an account)
// and the readable text of a page, read by the API itself. On until an
// admin turns it off (E-1614).

const (
	// pageChunk is the most of a page's text one call returns; an agent
	// reads on from the offset the answer gives.
	pageChunk = 12000
	// pageMax is the most of a page the API downloads.
	pageMax = 4 << 20
)

// An agent reads only the addresses its task's searches answered, the
// pages it read linked to and the ones in the person's request (E-359): an
// address the model made up, which could carry what it read in the cell to
// someone else's server, is refused. They are kept by task in the platform
// database (E-620), so every API pod knows them, and go with the task.

var linkPattern = regexp.MustCompile(`https?://[^\s<>"'()\[\]{}|\\^` + "`" + `]+`)

// readsFor names whose addresses a call reads: the agent's task, or for a
// person's assistant the person and the day (E-1614), as it has no task that
// ends. "" for a person who opens a page.
func readsFor(ctx context.Context, c *Caller, day time.Time) string {
	if ref := taskOf(ctx); ref.Name != "" {
		return ref.UID
	}
	if c.Via == ViaAssistant || c.Via == ViaA2A {
		return store.SeenByAssistant(c.ID, day)
	}
	return ""
}

// addressesIn are the web addresses in what somebody wrote.
func addressesIn(text string) []string {
	urls := linkPattern.FindAllString(text, -1)
	for i, u := range urls {
		urls[i] = strings.TrimRight(u, ".,;:!?")
	}
	return urls
}

// saw adds urls to what the caller's task or assistant may read.
func (s *Server) saw(ctx context.Context, c *Caller, urls ...string) error {
	task := readsFor(ctx, c, s.now())
	if task == "" || len(urls) == 0 {
		return nil
	}
	var keep []string
	for _, u := range urls {
		// A longer address is never read (readWebPage), and would not fit the index.
		if u = strings.TrimRight(u, ".,;:!?"); len(u) <= 2000 {
			keep = append(keep, u)
		}
	}
	if len(keep) == 0 {
		return nil
	}
	if err := s.shared().Saw(ctx, task, keep); err != nil {
		return dbDown(err)
	}
	return nil
}

// mayRead says whether the agent's task came across raw: in its searches,
// the pages it read or the request of the person the task (or the task
// that asked for it) works for. A person's assistant reads what it came
// across yesterday or today, and what they wrote to it in a conversation.
// People read any public page.
func (s *Server) mayRead(ctx context.Context, c *Caller, raw string) (bool, error) {
	ref := taskOf(ctx)
	if ref.Name == "" {
		for _, day := range []time.Time{s.now(), s.now().AddDate(0, 0, -1)} {
			key := readsFor(ctx, c, day)
			if key == "" {
				return true, nil
			}
			if hit, err := s.shared().Seen(ctx, key, []string{raw, strings.TrimSuffix(raw, "/"), raw + "/"}); err != nil {
				return false, dbDown(err)
			} else if hit {
				return true, nil
			}
		}
		return false, nil
	}
	if hit, err := s.shared().Seen(ctx, ref.UID, []string{raw, strings.TrimSuffix(raw, "/"), raw + "/"}); err != nil || hit {
		if err != nil {
			err = dbDown(err)
		}
		return hit, err
	}
	// A child task's input is the asking agent's words: the person's
	// request is the first task's.
	for name := ref.Name; name != ""; {
		var t cellv1.Task
		if err := s.Kube.Get(ctx, client.ObjectKey{Name: name}, &t); err != nil {
			return false, client.IgnoreNotFound(err)
		}
		if t.Spec.Parent == "" {
			asked := map[string]bool{}
			for _, u := range addressesIn(t.Spec.Input) {
				asked[u] = true
			}
			return has(asked, raw), nil
		}
		name = t.Spec.Parent
	}
	return false, nil
}

// searchClient calls the cell's search engine.
var searchClient = cell.InsideHTTP(20 * time.Second)

// searchStartsFor is how long after the web was switched on an engine that
// takes no connection is one that still starts: the first time, the machine
// fetches it.
const searchStartsFor = 10 * time.Minute

// codeWebStarts: the same search works in a moment.
const codeWebStarts = "web-starts"

// askEngine sends a search to the cell's engine. One that takes no connection
// yet is waited for (E-943): whoever just said yes to the web wants the
// answer, not the news that it takes a minute.
func (s *Server) askEngine(ctx context.Context, addr string) (*http.Response, error) {
	wait := s.SearchWait
	if wait == 0 {
		wait = 30 * time.Second
	}
	for until := time.Now().Add(wait); ; {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, addr, nil)
		if err != nil {
			return nil, err
		}
		resp, err := searchClient.Do(req)
		var down *net.OpError
		if err == nil || !errors.As(err, &down) || down.Op != "dial" || time.Now().After(until) {
			return resp, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait / 20):
		}
	}
}

// noEngine says that the engine takes no connection: that it still starts,
// or that it is down.
func (s *Server) noEngine(ctx context.Context, err error) error {
	var cm corev1.ConfigMap
	if gone := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.WebAccess}, &cm); gone != nil {
		return gone
	}
	if since, bad := time.Parse(time.RFC3339, cm.Data["since"]); bad == nil && s.now().Sub(since) < searchStartsFor {
		return &Error{Status: http.StatusServiceUnavailable, Code: codeWebStarts, Msg: "The search on the web is still starting",
			Detail: "It was switched on a moment ago, and its first start can take a few minutes.",
			Next:   []Step{{Text: "Search again right away: the search waits until it runs.", Operation: "webSearch"}}, Raw: err.Error(), Retry: 5 * time.Second}
	}
	return upstream(http.StatusServiceUnavailable, err, "The search on the web does not answer")
}

// has says whether urls holds raw, with or without a closing slash.
func has(urls map[string]bool, raw string) bool {
	return urls[raw] || urls[strings.TrimSuffix(raw, "/")] || urls[raw+"/"]
}

var errWebOff = errorf(http.StatusConflict, "The agents may not go online here | It is off until an admin switches it on: what they search for then leaves the cell. | Offer to switch it on, and say what you would look up (setWebAccess)")

func (s *Server) webOn(ctx context.Context) (bool, error) {
	var cm corev1.ConfigMap
	err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.WebAccess}, &cm)
	if apierrors.IsNotFound(err) {
		return false, nil
	}
	return cell.WebOn(cm.Data), err
}

type webAccess struct {
	Enabled bool `json:"enabled"`
}

func (s *Server) getWebAccess(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	on, err := s.webOn(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, webAccess{Enabled: on})
	return nil
}

func (s *Server) setWebAccess(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if req.Enabled == nil {
		return errorf(http.StatusBadRequest, "enabled is required")
	}
	if err := s.patchConfig(r.Context(), cell.WebAccess, map[string]string{"enabled": strconv.FormatBool(*req.Enabled), "since": s.now().UTC().Format(time.RFC3339)}); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, webAccess{Enabled: *req.Enabled})
	return nil
}

type webResult struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Content string `json:"content"`
}

// askForWeb answers a search while web access is off (E-896, E-938). An agent
// in someone's conversation that wants to look something up has its reason to
// ask for it, so the question for their yes is put to them right here: a model
// that only knows that it could offer it forgets to. Once per conversation;
// whoever let it pass is not asked again.
func (s *Server) askForWeb(r *http.Request, c *Caller) error {
	ctx, ref := r.Context(), taskOf(r.Context())
	if c.Role != RoleAgent || !ref.theirHands() {
		return errWebOff
	}
	t, err := s.task(ctx, ref.Name)
	if err != nil {
		return err
	}
	if t.Status.Proposed() == nil && t.Annotations[cellv1.AnnotationAskedWeb] != "" {
		return errorf(http.StatusConflict, "You still may not go online | You asked them for it in this conversation, and they went on without a yes. | Answer from what you have here, and do not ask for it again.")
	}
	op, err := callableOf("setWebAccess")
	if err != nil {
		return err
	}
	err = s.callForAgent(httptest.NewRecorder(), r, c, op, planOperation{Operation: op.ID, Body: map[string]json.RawMessage{"enabled": json.RawMessage("true")}}, nil)
	var refused *Error
	switch {
	case errors.As(err, &refused) && refused.Status == http.StatusForbidden:
		return errorf(http.StatusConflict, "The agents may not go online here | Only an admin switches that on, and you answer someone who is none. | Answer from what you have, and say in half a sentence that you could not look it up on the web.")
	case errors.As(err, &refused) && refused.Status == http.StatusConflict:
		return errorf(http.StatusConflict, "The agents may not go online here | Another question of yours waits for their approval, and one at a time is asked. | Answer, say what you would look up on the web, and search again once they decided.")
	case err != nil:
		return err
	}
	if err := s.annotateTask(ctx, ref.Name, func(t *cellv1.Task) { metav1.SetMetaDataAnnotation(&t.ObjectMeta, cellv1.AnnotationAskedWeb, "true") }); err != nil {
		return err
	}
	return &Error{Status: http.StatusConflict, Code: "web-needs-yes", Msg: "You may not go online here yet, so the platform asks them for it under your answer",
		Detail: "Their yes switches it on, and you go on from here with the search.",
		Next:   []Step{{Text: "Ask nothing else of them now. Say what you know so far, and in one sentence what you would look up on the web and that their yes is enough for it."}}}
}

func (s *Server) webSearch(w http.ResponseWriter, r *http.Request, c *Caller) error {
	on, err := s.webOn(r.Context())
	if err != nil {
		return err
	}
	if !on {
		return s.askForWeb(r, c)
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" || len(q) > 400 {
		return errorf(http.StatusBadRequest, "q: the search words, at most 400 characters")
	}
	n := 8
	if v := r.URL.Query().Get("count"); v != "" {
		if n, err = strconv.Atoi(v); err != nil || n < 1 || n > 20 {
			return errorf(http.StatusBadRequest, "count: 1 to 20")
		}
	}
	base := s.SearchURL
	if base == "" {
		base = "http://" + cell.Search + "." + cell.SystemNamespace + ".svc"
	}
	resp, err := s.askEngine(r.Context(), base+"/search?"+url.Values{"q": {q}, "format": {"json"}}.Encode())
	if err != nil {
		return s.noEngine(r.Context(), err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return errorf(http.StatusBadGateway, "The search on the web did not work just now | The cell's search engine sent an error. | Try again in a minute. | raw: HTTP %d", resp.StatusCode)
	}
	var got struct {
		Results []webResult `json:"results"`
		// Each an engine's name and why it gave nothing.
		Unresponsive [][]string `json:"unresponsive_engines"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&got); err != nil {
		return upstream(http.StatusBadGateway, err, "The cell's search engine did not answer as it should")
	}
	out := struct {
		Results []webResult `json:"results"`
		// Engines that gave nothing this time (blocked, too slow).
		Unanswered []string `json:"unanswered,omitempty"`
		Next       string   `json:"next,omitempty"`
	}{Results: []webResult{}}
	for _, res := range got.Results {
		if len(out.Results) == n {
			break
		}
		res.Content = cut(res.Content, 400)
		out.Results = append(out.Results, res)
		if err := s.saw(r.Context(), c, res.URL); err != nil {
			return err
		}
	}
	if len(out.Results) > 0 {
		out.Next = "Read the page you answer from with readWebPage: these lines are short and may be old, and only a page you read is linked under your answer."
	}
	for _, e := range got.Unresponsive {
		if len(e) > 0 {
			out.Unanswered = append(out.Unanswered, e[0])
		}
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

type webPage struct {
	// URL is where the page was read, after redirects.
	URL   string `json:"url"`
	Title string `json:"title,omitempty"`
	// Text is the page's readable text as Markdown, from Offset on.
	Text   string `json:"text"`
	Offset int    `json:"offset"`
	Length int    `json:"length"`
	// Next is the offset of the rest; absent at the end.
	Next int `json:"next,omitempty"`
}

func (s *Server) readWebPage(w http.ResponseWriter, r *http.Request, c *Caller) error {
	on, err := s.webOn(r.Context())
	if err != nil {
		return err
	}
	if !on {
		return errWebOff
	}
	raw := r.URL.Query().Get("url")
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || len(raw) > 2000 {
		return errorf(http.StatusBadRequest, "This is no address of a page | It starts with https://. | Copy it from the browser.")
	}
	ok, err := s.mayRead(r.Context(), c, raw)
	if err != nil {
		return err
	}
	if !ok {
		return errorf(http.StatusForbidden, "%s came up nowhere yet | An address nobody gave you could carry away what you read here, so you read what a search found, what those pages link to and what the person wrote to you. | Search for it first, or ask them for the address (webSearch)", raw)
	}
	offset := 0
	if v := r.URL.Query().Get("offset"); v != "" {
		if offset, err = strconv.Atoi(v); err != nil || offset < 0 {
			return errorf(http.StatusBadRequest, "offset: a number from 0, as the last answer's next")
		}
	}
	fetch := s.Fetch
	if fetch == nil {
		fetch = pageClient
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; cell-agent)")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,text/plain,text/markdown,application/json;q=0.9,*/*;q=0.1")
	resp, err := fetch.Do(req)
	if err != nil {
		return upstream(http.StatusBadGateway, err, "%s did not answer", u.Host)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 400 {
		return errorf(http.StatusBadGateway, "%s answered %d", resp.Request.URL, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, pageMax))
	if err != nil {
		return upstream(http.StatusBadGateway, err, "%s did not answer", u.Host)
	}
	page := webPage{URL: resp.Request.URL.String(), Offset: offset}
	kind, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	var text string
	switch {
	case kind == "" || kind == "text/html" || kind == "application/xhtml+xml":
		page.Title, text, err = readable(body, resp.Request.URL)
		if err != nil {
			return upstream(http.StatusBadGateway, err, "%s did not answer", page.URL)
		}
	case strings.HasPrefix(kind, "text/") || kind == "application/json" || kind == "application/xml":
		text = string(body)
	default:
		return errorf(http.StatusUnsupportedMediaType, "%s is a %s file: only pages and text are read", page.URL, kind)
	}
	text = strings.ToValidUTF8(text, "")
	if err := s.saw(r.Context(), c, append(linkPattern.FindAllString(text, -1), page.URL)...); err != nil {
		return err
	}
	page.Length = len(text)
	if offset > len(text) {
		return errorf(http.StatusBadRequest, "offset: the text has %d characters", len(text))
	}
	end := min(offset+pageChunk, len(text))
	for end < len(text) && !utf8.RuneStart(text[end]) {
		end--
	}
	page.Text = text[offset:end]
	if end < len(text) {
		page.Next = end
	}
	writeJSON(w, http.StatusOK, page)
	return nil
}

// maxSources is how many pages an answer links to.
const maxSources = 3

// stepCited is a step an answer's text names.
var stepCited = regexp.MustCompile(`\[step (\d+)\]`)

// sourcesOf are the web pages answer a of t rests on (E-945), so its person
// can read on there: those among the steps it names, else the last ones the
// run read. The platform knows which pages were read, so no address comes
// from the model.
func (s *Server) sourcesOf(ctx context.Context, t *cellv1.Task, a *cellv1.TaskAnswer) ([]cellv1.TaskSource, error) {
	all, err := s.steps(ctx, t, true)
	if err != nil {
		return nil, err
	}
	named := map[int]bool{}
	text := a.Summary
	for _, f := range a.Findings {
		text += " " + f.Claim
		for _, n := range f.Steps {
			named[int(n)] = true
		}
	}
	for _, m := range stepCited.FindAllStringSubmatch(text, -1) {
		n, _ := strconv.Atoi(m[1])
		named[n] = true
	}
	var read, cited []cellv1.TaskSource
	for i, st := range all {
		if st.Run != t.Status.Run() || st.Code != http.StatusOK || !strings.HasPrefix(st.Call, "GET /v0/web/page?") {
			continue
		}
		page, ok := pageRead(st.Excerpt)
		if !ok {
			continue
		}
		again := func(x cellv1.TaskSource) bool { return x.URL == page.URL }
		read = append(slices.DeleteFunc(read, again), page)
		if named[i+1] {
			cited = append(slices.DeleteFunc(cited, again), page)
		}
	}
	if len(cited) > 0 {
		read = cited
	}
	return read[max(len(read)-maxSources, 0):], nil
}

// pageRead is the page a step of readWebPage read, from the start of its
// answer: the rest of it may be cut.
func pageRead(excerpt string) (cellv1.TaskSource, bool) {
	var page cellv1.TaskSource
	d := json.NewDecoder(strings.NewReader(excerpt))
	if _, err := d.Token(); err != nil {
		return page, false
	}
	for range 2 {
		key, err := d.Token()
		if err != nil {
			break
		}
		into := map[json.Token]*string{"url": &page.URL, "title": &page.Title}[key]
		if into == nil || d.Decode(into) != nil {
			break
		}
	}
	u, err := url.Parse(page.URL)
	if err != nil || u.Host == "" || len(page.URL) > 2000 {
		return page, false
	}
	page.Title = cmp.Or(cut(strings.Join(strings.Fields(page.Title), " "), 200), strings.TrimPrefix(u.Hostname(), "www."))
	return page, true
}

// readOn is sources as text, for a mail and an answer without the console.
func readOn(sources []cellv1.TaskSource) string {
	var b strings.Builder
	for _, x := range sources {
		fmt.Fprintf(&b, "\n\n%s\n%s", x.Title, x.URL)
	}
	return b.String()
}

// readable is a page's title and its main content as Markdown, without
// navigation, ads and footers; all of it when no main content stands out.
func readable(body []byte, at *url.URL) (string, string, error) {
	domain := at.Scheme + "://" + at.Host
	article, err := readability.FromReader(bytes.NewReader(body), at)
	if err != nil || article.Node == nil {
		md, err := htmltomarkdown.ConvertString(string(body), converter.WithDomain(domain))
		return "", md, err
	}
	md, err := htmltomarkdown.ConvertNode(article.Node, converter.WithDomain(domain))
	return article.Title(), string(md), err
}

// pageClient is the one every page read shares, so its connections are
// reused and close once idle.
var pageClient = publicClient()

// publicClient reaches public addresses only, on ports 80 and 443: the
// check runs on the address each connection dials, after DNS and on every
// redirect, so no name leads an agent into the cell, the mesh, a machine's
// network or a cloud's metadata service. No proxy, no cookies.
func publicClient() *http.Client {
	d := &net.Dialer{Timeout: 10 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(address)
		if err != nil {
			return err
		}
		if !public(ap.Addr()) {
			return fmt.Errorf("%s is no public address", ap.Addr())
		}
		if p := ap.Port(); p != 80 && p != 443 {
			return fmt.Errorf("port %d: pages are read on ports 80 and 443 only", p)
		}
		return nil
	}}
	return &http.Client{
		Transport: &http.Transport{Proxy: nil, DialContext: d.DialContext, TLSHandshakeTimeout: 10 * time.Second,
			ResponseHeaderTimeout: 15 * time.Second, MaxResponseHeaderBytes: 64 << 10, IdleConnTimeout: 90 * time.Second},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("more than 5 redirects")
			}
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return fmt.Errorf("a redirect to %s", req.URL.Scheme)
			}
			return nil
		},
	}
}

// notPublic are ranges that IsGlobalUnicast and IsPrivate let through: the
// shared address space (the mesh's addresses), benchmarks, IETF and
// documentation ranges, and NAT64, which can lead to any of them.
var notPublic = []netip.Prefix{
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("2002::/16"), // 6to4, which carries an IPv4 address
}

func public(a netip.Addr) bool {
	a = a.Unmap()
	if !a.IsGlobalUnicast() || a.IsPrivate() {
		return false
	}
	for _, p := range notPublic {
		if p.Contains(a) {
			return false
		}
	}
	return true
}
