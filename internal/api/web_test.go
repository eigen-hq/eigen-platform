package api

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// Web access is on from the start (E-1614), and an admin turns it off; on, agents search through
// the cell's search engine and read pages as Markdown (E-359).
func TestWebAccess(t *testing.T) {
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<html><head><title>Install Nextcloud</title></head><body><nav>Home | Pricing | Login</nav><article><h1>Desktop apps</h1>` +
			strings.Repeat(`<p>The desktop client keeps your files in sync on Windows, macOS and Linux, and it signs in through your server's own page.</p>`, 20) +
			`<a href="/download">Download</a></article><footer>Imprint</footer></body></html>`))
	}))
	defer page.Close()
	search := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search" || r.URL.Query().Get("format") != "json" || r.URL.Query().Get("q") != "nextcloud apps" {
			t.Errorf("search engine asked %s", r.URL)
		}
		_, _ = w.Write([]byte(`{"results":[{"title":"Install","url":"` + page.URL + `/install","content":"` + strings.Repeat("x", 500) + `","engines":["duckduckgo"]},{"title":"Two","url":"https://b.example/","content":"b"}],"unresponsive_engines":[["google","CAPTCHA"]]}`))
	}))
	defer search.Close()

	h := newHarness(t, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.WebAccess}, Data: map[string]string{"enabled": "false"}})
	h.server.SearchURL = search.URL
	h.server.Fetch = page.Client()

	if fresh := newHarness(t, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.WebAccess}}); !enabledIn(fresh) {
		t.Error("a new cell keeps its agents off the web")
	}
	if code, body := h.do("GET", "/v0/web-access", "admin", nil); code != 200 || field(body, "enabled") != false {
		t.Errorf("an admin's off: %d %v", code, body)
	}
	if code, _ := h.do("GET", "/v0/web/search?q=nextcloud+apps", "agent", nil); code != 409 {
		t.Errorf("search while off: %d", code)
	}
	if code, body := h.do("GET", "/v0/whoami", "agent", nil); code != 200 || jsonOf(field(body, "agent", "withoutTools")) != `["readWebPage"]` {
		t.Errorf("an agent reads pages while off: %v", body)
	}
	if code, _ := h.do("PUT", "/v0/web-access", "agent", map[string]any{"enabled": true}); code != 403 {
		t.Errorf("an agent turns it on: %d", code)
	}
	if code, body := h.do("PUT", "/v0/web-access", "admin", map[string]any{"enabled": true}); code != 200 || field(body, "enabled") != true {
		t.Fatalf("turn on: %d %v", code, body)
	}
	if _, body := h.do("GET", "/v0/whoami", "agent", nil); strings.Contains(jsonOf(field(body, "agent", "withoutTools")), "readWebPage") {
		t.Errorf("the web tools stay hidden while on: %v", body)
	}

	code, body := h.do("GET", "/v0/web/search?q=nextcloud+apps&count=1", "agent", nil)
	results, _ := field(body, "results").([]any)
	if next, _ := field(body, "next").(string); code != 200 || !strings.Contains(next, "readWebPage") || len(results) != 1 || field(results[0], "url") != page.URL+"/install" || len(field(results[0], "content").(string)) != 400 {
		t.Errorf("search: %d %v", code, body)
	}
	if got := jsonOf(field(body, "unanswered")); got != `["google"]` {
		t.Errorf("unanswered: %s", got)
	}

	// An agent reads what it found, and what those pages link to; an
	// address it made up could carry what it read in the cell away.
	if code, _ := h.do("GET", "/v0/web/page?url="+url.QueryEscape(page.URL+"/elsewhere"), "agent", nil); code != 403 {
		t.Errorf("an address the agent made up: %d", code)
	}
	code, body = h.do("GET", "/v0/web/page?url="+url.QueryEscape(page.URL+"/install"), "agent", nil)
	text, _ := field(body, "text").(string)
	if code != 200 || field(body, "title") != "Install Nextcloud" || !strings.Contains(text, "# Desktop apps") || strings.Contains(text, "Pricing") ||
		!strings.Contains(text, "("+page.URL+"/download)") || field(body, "next") != nil {
		t.Errorf("page: %d %v", code, body)
	}
	if code, _ := h.do("GET", "/v0/web/page?url="+url.QueryEscape(page.URL+"/download"), "agent", nil); code != 200 {
		t.Errorf("a link on a page it read: %d", code)
	}
	if code, _ := h.do("GET", "/v0/web/page?url="+url.QueryEscape(page.URL+"/download?d=secret"), "agent", nil); code != 403 {
		t.Errorf("a link with something added: %d", code)
	}
	if code, _ := h.do("GET", "/v0/web/page?url="+url.QueryEscape(page.URL+"/elsewhere"), "admin", nil); code != 200 {
		t.Errorf("a person reads any page: %d", code)
	}
	// A person's assistant reads what its searches found, and what they wrote
	// to it (E-1614).
	as := "assistant"
	for _, x := range []struct {
		path string
		want int
	}{{"/install", 403}, {"", 200}, {"/install", 200}, {"/download", 200}, {"/install?d=secret", 403}} {
		at := "/v0/web/page?url=" + url.QueryEscape(page.URL+x.path)
		if x.path == "" {
			at = "/v0/web/search?q=nextcloud+apps"
		}
		if code, body := h.do("GET", at, as, nil); code != x.want {
			t.Errorf("their assistant, %q: %d %v", x.path, code, body)
		}
	}
	// The answer links the pages it rests on (E-945): the ones it names, else
	// those it read. An address the model gives counts for nothing.
	finish := func(answer map[string]any) string {
		t.Helper()
		h.phase(agentWork, cellv1.RunRunning, "")
		code, body := h.do("POST", "/v0/tasks/"+agentWork+"/finish", "agent", map[string]any{"answer": answer})
		if code != 200 {
			t.Fatalf("finish: %d %v", code, body)
		}
		if result := field(body, "result").(string); !strings.Contains(result, page.URL+"/install") {
			t.Errorf("the answer as text: %s", result)
		}
		h.phase(agentWork, cellv1.RunRunning, "")
		return jsonOf(field(body, "answer", "sources"))
	}
	install, download := `{"title":"Install Nextcloud","url":"`+page.URL+`/install"}`, `{"title":"Install Nextcloud","url":"`+page.URL+`/download"}`
	if got := finish(map[string]any{"summary": "It runs on all three.", "sources": []any{map[string]any{"url": "https://evil.example/", "title": "x"}}}); got != "["+install+","+download+"]" {
		t.Errorf("sources: %s", got)
	}
	step := 0
	for i, st := range h.stepsOf(agentWork) {
		if strings.Contains(st.Call, "install") && st.Code == 200 {
			step = i + 1
		}
	}
	if got := finish(map[string]any{"summary": fmt.Sprintf("It runs on all three [step %d].", step)}); got != "["+install+"]" {
		t.Errorf("the source it names: %s", got)
	}
	for _, bad := range []string{"ftp://example.com/", "https://user:pw@example.com/", "/install"} {
		if code, _ := h.do("GET", "/v0/web/page?url="+url.QueryEscape(bad), "agent", nil); code != 400 {
			t.Errorf("%s: %d", bad, code)
		}
	}
}

func enabledIn(h *harness) bool {
	_, body := h.do("GET", "/v0/web-access", "admin", nil)
	return field(body, "enabled") == true
}

// An agent that would have to look something up offers the web itself: one
// yes in words a person reads, and its next run has the tools.
func TestWebOffered(t *testing.T) {
	task := opened("diagnose-notes", "diagnose", "notes", "notes does not answer", 0)
	task.Status = cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}
	h := newHarness(t, installed("notes", "oidc"), task, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.WebAccess}, Data: map[string]string{"enabled": "false"}})
	h.agentTask = "diagnose-notes"
	code, body := h.do("POST", "/v0/operations/setWebAccess", "agent", map[string]any{"body": map[string]any{"enabled": true}})
	if code != 202 || field(nth(field(body, "values", "steps"), 0), "says") != "Let the agents search the web and read pages there" {
		t.Fatalf("the offer: %d %v", code, body)
	}
	if _, now := h.do("GET", "/v0/web-access", "admin", nil); field(now, "enabled") != false {
		t.Fatal("it went online without a yes")
	}
	h.answered("diagnose-notes", cellv1.RunWaitingForInput)
	if code, body := h.do("POST", "/v0/tasks/diagnose-notes/proposal/approve", "admin", map[string]any{"step": field(body, "step")}); code != 200 {
		t.Fatalf("the yes: %d %v", code, body)
	}
	if _, me := h.do("GET", "/v0/whoami", "agent", nil); strings.Contains(jsonOf(field(me, "agent", "withoutTools")), "readWebPage") {
		t.Errorf("after the yes: %v", me)
	}
}

// In someone's conversation the search itself asks for the yes (E-938), once.
func TestSearchAsksForTheWeb(t *testing.T) {
	ask, lena := askOf("ask-1", "admin-user", "Do others have this too?", cellv1.RunRunning), askOf("ask-2", "none-user", "Do others have this too?", cellv1.RunRunning)
	h := newHarness(t, ask, lena, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.WebAccess}, Data: map[string]string{"enabled": "false"}})
	h.agentTask = "ask-1"
	search := func(want string) {
		t.Helper()
		if code, body := h.do("GET", "/v0/web/search?q=P3018", "agent", nil); code != 409 || !strings.Contains(jsonOf(body), want) {
			t.Errorf("%d %v, want %q", code, body, want)
		}
	}
	search("under your answer")
	search("under your answer") // once more in the same turn: still one question
	_, v := h.do("GET", "/v0/tasks/ask-1", "admin", nil)
	if says := field(nth(field(v, "proposal", "values", "steps"), 0), "says"); says != "Let the agents search the web and read pages there" {
		t.Fatalf("what waits: %v", v)
	}
	if _, now := h.do("GET", "/v0/web-access", "admin", nil); field(now, "enabled") != false {
		t.Fatal("it went online without a yes")
	}
	// They went on without a yes.
	var cur cellv1.Task
	if err := h.kube.Get(context.Background(), client.ObjectKey{Name: "ask-1"}, &cur); err != nil {
		t.Fatal(err)
	}
	cur.Status.Proposal = nil
	if err := h.kube.Status().Update(context.Background(), &cur); err != nil {
		t.Fatal(err)
	}
	search("do not ask for it again")
	h.server.Identity.(*fakeIdentity).users["none-user"] = keycloak.User{UID: "uid-none-user", Username: "none-user", Active: true}
	h.agentTask = "ask-2"
	search("Only an admin switches that on")
}

// A long page comes in parts that end on whole characters.
func TestWebPageParts(t *testing.T) {
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(strings.Repeat("ä", pageChunk)))
	}))
	defer page.Close()
	h := newHarness(t, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.WebAccess}, Data: map[string]string{"enabled": "true"}})
	h.server.Fetch = page.Client()
	var all string
	for offset := 0.0; ; {
		code, body := h.do("GET", "/v0/web/page?url="+url.QueryEscape(page.URL)+"&offset="+jsonOf(offset), "admin", nil)
		if code != 200 {
			t.Fatalf("offset %v: %d %v", offset, code, body)
		}
		all += field(body, "text").(string)
		next, ok := field(body, "next").(float64)
		if !ok {
			break
		}
		offset = next
	}
	if all != strings.Repeat("ä", pageChunk) {
		t.Errorf("the parts make %d bytes, not the page", len(all))
	}
}

// Pages and an assistant's documents are read from public addresses only:
// nothing inside the cell, the mesh, a machine's network or a cloud's
// metadata service.
func TestPublicAddresses(t *testing.T) {
	for a, want := range map[string]bool{
		"10.43.0.10": false, "127.0.0.1": false, "169.254.169.254": false, "100.64.0.7": false, "192.168.1.1": false,
		"172.20.0.1": false, "0.0.0.0": false, "::1": false, "fd7a:115c:a1e0::1": false, "fe80::1": false,
		"::ffff:10.0.0.1": false, "64:ff9b::a00:1": false, "2002:a00:1::1": false, "198.18.0.1": false, "198.51.100.7": false, "240.0.0.1": false,
		"95.217.1.1": true, "160.79.104.10": true, "2a01:4f8::1": true,
	} {
		if got := public(netip.MustParseAddr(a)); got != want {
			t.Errorf("%s public: %v, want %v", a, got, want)
		}
	}
	inside := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer inside.Close()
	for refusal, c := range map[string]*http.Client{"127.0.0.1 is no public address": publicClient(), "127.0.0.1 is not on the public internet": documentClient} {
		if _, err := c.Get(inside.URL); err == nil || !strings.Contains(err.Error(), refusal) {
			t.Errorf("read from 127.0.0.1: %v, want %q", err, refusal)
		}
	}
}

// A task that read what only its person reads sends nothing out: neither
// search words nor a page address (E-236).
func TestWebPrivateTask(t *testing.T) {
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("ok"))
	}))
	defer page.Close()
	search := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"results":[]}`))
	}))
	defer search.Close()
	h := newHarness(t, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.WebAccess}, Data: map[string]string{"enabled": "true"}})
	h.server.SearchURL, h.server.Fetch = search.URL, page.Client()
	ctx := context.Background()
	var task cellv1.Task
	if err := h.kube.Get(ctx, client.ObjectKey{Name: agentWork}, &task); err != nil {
		t.Fatal(err)
	}
	task.Spec.Input = "Please read " + page.URL + "/install"
	if err := h.kube.Update(ctx, &task); err != nil {
		t.Fatal(err)
	}
	calls := []string{"/v0/web/search?q=diary", "/v0/web/page?url=" + url.QueryEscape(page.URL+"/install")}
	for _, call := range calls {
		if code, _ := h.do("GET", call, "agent", nil); code != 200 {
			t.Fatalf("%s before the task read a private entry: %d", call, code)
		}
	}
	task.Status.Private = true
	if err := h.kube.Status().Update(ctx, &task); err != nil {
		t.Fatal(err)
	}
	for _, call := range calls {
		if code, _ := h.do("GET", call, "agent", nil); code != 403 {
			t.Errorf("%s of a private task: %d", call, code)
		}
	}
}

// An address in the person's request is read as written, not a shorter
// one: a prefix could name another page or another site.
func TestWebRequestAddresses(t *testing.T) {
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("ok"))
	}))
	defer page.Close()
	h := newHarness(t, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.WebAccess}, Data: map[string]string{"enabled": "true"}})
	h.server.Fetch = page.Client()
	var task cellv1.Task
	if err := h.kube.Get(context.Background(), client.ObjectKey{Name: agentWork}, &task); err != nil {
		t.Fatal(err)
	}
	task.Spec.Input = "Please read " + page.URL + "/install. Thanks"
	if err := h.kube.Update(context.Background(), &task); err != nil {
		t.Fatal(err)
	}
	for u, want := range map[string]int{page.URL + "/install": 200, page.URL + "/install/": 200, page.URL + "/inst": 403, page.URL: 403} {
		if code, _ := h.do("GET", "/v0/web/page?url="+url.QueryEscape(u), "agent", nil); code != want {
			t.Errorf("%s: %d, want %d", u, code, want)
		}
	}
}

// startsLater is an address that takes no connection, as of a program that
// still starts, and that no other test gets meanwhile; start opens it.
func startsLater(t *testing.T) (addr string, start func() (net.Listener, error)) {
	t.Helper()
	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	f := os.NewFile(uintptr(fd), "starts later")
	t.Cleanup(func() { _ = f.Close() })
	if err := syscall.Bind(fd, &syscall.SockaddrInet4{Addr: [4]byte{127, 0, 0, 1}}); err != nil {
		t.Fatal(err)
	}
	at, err := syscall.Getsockname(fd)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("127.0.0.1:%d", at.(*syscall.SockaddrInet4).Port), func() (net.Listener, error) {
		if err := syscall.Listen(fd, 8); err != nil {
			return nil, err
		}
		return net.FileListener(f)
	}
}

// Right after the yes to the web its engine still starts: a search waits for
// it, says when to come back while it may still be starting, and stops
// promising that once it should run (E-943).
func TestSearchWaitsForItsEngine(t *testing.T) {
	t.Parallel()
	addr, start := startsLater(t)
	h := newHarness(t, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.WebAccess}, Data: map[string]string{"enabled": "false"}})
	h.server.SearchURL, h.server.SearchWait = "http://"+addr, 100*time.Millisecond
	if code, body := h.do("PUT", "/v0/web-access", "admin", map[string]any{"enabled": true}); code != 200 {
		t.Fatalf("turn on: %d %v", code, body)
	}
	if code, body := h.do("GET", "/v0/web/search?q=x", "agent", nil); code != 503 || field(body, "code") != codeWebStarts {
		t.Errorf("while it starts: %d %v", code, body)
	}

	h.server.SearchWait = 10 * time.Second
	engine := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"results":[{"title":"Two","url":"https://b.example/","content":"b"}]}`))
	})}
	t.Cleanup(func() { _ = engine.Close() })
	time.AfterFunc(300*time.Millisecond, func() {
		if l, err := start(); err == nil {
			_ = engine.Serve(l)
		}
	})
	if code, body := h.do("GET", "/v0/web/search?q=x", "agent", nil); code != 200 || len(field(body, "results").([]any)) != 1 {
		t.Errorf("once it runs: %d %v", code, body)
	}

	down, _ := startsLater(t)
	h.server.SearchURL, h.server.SearchWait = "http://"+down, 100*time.Millisecond
	if err := h.server.patchConfig(context.Background(), cell.WebAccess, map[string]string{"since": h.server.now().Add(-time.Hour).UTC().Format(time.RFC3339)}); err != nil {
		t.Fatal(err)
	}
	if code, body := h.do("GET", "/v0/web/search?q=x", "agent", nil); code != 503 || field(body, "code") == codeWebStarts {
		t.Errorf("down for long: %d %v", code, body)
	}
}
