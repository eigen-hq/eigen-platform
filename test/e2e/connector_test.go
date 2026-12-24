//go:build e2e

package e2e

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// wiki is BookStack at base as one person uses it in the browser b.
type wiki struct {
	base string
	b    *http.Client
}

var wikiToken = regexp.MustCompile(`<meta name="token" content="([^"]+)"`)

// token is what BookStack wants to see in each form.
func (w wiki) token(t *testing.T) string {
	t.Helper()
	resp, err := w.b.Get(w.base + "/books")
	if err != nil {
		t.Fatal(err)
	}
	m := wikiToken.FindStringSubmatch(readBody(t, resp))
	if m == nil {
		t.Fatalf("BookStack's page has no form token (HTTP %d at %s)", resp.StatusCode, resp.Request.URL)
	}
	return m[1]
}

// signIn is the address at the identity where BookStack sends the browser to
// sign in: its sign-in page submits a form by script.
func (w wiki) signIn(t *testing.T) string {
	t.Helper()
	b := *w.b
	b.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := b.PostForm(w.base+"/oidc/login", url.Values{"_token": {w.token(t)}})
	if err != nil {
		t.Fatal(err)
	}
	if page := readBody(t, resp); resp.StatusCode != http.StatusFound {
		t.Fatalf("BookStack starts no sign-in: HTTP %d %.300s", resp.StatusCode, page)
	}
	return resp.Header.Get("Location")
}

// send fills in a form of BookStack and returns the path it leads to.
func (w wiki) send(t *testing.T, method, path string, form url.Values) string {
	t.Helper()
	if form == nil {
		form = url.Values{}
	}
	form.Set("_token", w.token(t))
	form.Set("_method", method)
	resp, err := w.b.PostForm(w.base+path, form)
	if err != nil {
		t.Fatal(err)
	}
	if page := readBody(t, resp); resp.StatusCode != http.StatusOK {
		t.Fatalf("%s %s: HTTP %d %.300s", method, path, resp.StatusCode, page)
	}
	return resp.Request.URL.Path
}

// page writes a page in the book at path book and returns its path.
func (w wiki) page(t *testing.T, book, name, html string) string {
	t.Helper()
	resp, err := w.b.Get(w.base + book + "/create-page")
	if err != nil {
		t.Fatal(err)
	}
	readBody(t, resp)
	return w.send(t, http.MethodPost, resp.Request.URL.Path, url.Values{"name": {name}, "html": {html}})
}

// TestWikiInKnowledge: what is written in BookStack is found in Knowledge by
// who may read it there, also by someone who never opened the wiki; a closed
// page is hidden at once, and a deleted one goes (E-479).
func TestWikiInKnowledge(t *testing.T) {
	tc := newTestCell(t)
	admin := tc.adminAPI(t)
	if code, _ := admin.call(t, http.MethodGet, "/v0/apps/bookstack", nil); code == http.StatusNotFound {
		admin.waitChange(t, admin.propose(t, admin, http.MethodPost, "/v0/apps", refApp(t, "bookstack", map[string]any{})), 15*time.Minute, "Succeeded")
	}
	app := admin.do(t, http.MethodGet, "/v0/apps/bookstack", nil, http.StatusOK)
	if field(app, "knowledge", "connector") != true || field(app, "knowledge", "off") == true {
		t.Fatalf("this BookStack brings nothing to Knowledge: %v; one installed before E-479 has to be removed with its data and installed again", field(app, "knowledge"))
	}
	// BookStack keeps the account of an earlier run's writer and turns a
	// new account of the same name and mail away, so each run has its own.
	writer := person(t, admin, fmt.Sprintf("writer-%d", time.Now().UnixNano()%1e4), "cell-admins")
	reader := person(t, admin, "reader")
	w := wiki{base: strings.TrimSuffix(field(app, "url").(string), "/"), b: tc.browser(t)}
	readBody(t, tc.login(t, w.b, w.signIn(t), writer.username, writer.password))

	word := fmt.Sprintf("e2e%d", time.Now().UnixNano()%1e9)
	book := w.send(t, http.MethodPost, "/books", url.Values{"name": {"Handbook " + word}})
	deleted := false
	t.Cleanup(func() {
		if !deleted {
			w.send(t, http.MethodDelete, book, nil)
		}
	})
	travel := w.page(t, book, "Travel policy "+word, "<p>Trains before planes.</p>")
	salary := w.page(t, book, "Salary bands "+word, "<p>Only for some.</p>")
	closed := url.Values{"permissions[0][view]": {"false"}}
	w.send(t, http.MethodPut, salary+"/permissions", closed)

	found := func(p *apiClient) []string {
		t.Helper()
		var out []string
		for _, e := range p.do(t, http.MethodGet, "/v0/context?q="+word, nil, http.StatusOK).([]any) {
			out = append(out, fmt.Sprint(field(e, "ref")))
		}
		slices.Sort(out)
		return out
	}
	want := func(p *apiClient, within time.Duration, paths ...string) {
		t.Helper()
		urls := []string{}
		for _, path := range paths {
			urls = append(urls, w.base+path)
		}
		slices.Sort(urls)
		waitFor(t, within, func() error {
			if got := found(p); !slices.Equal(got, urls) {
				return fmt.Errorf("%s finds %v, want %v; %v", p.username, got, urls,
					field(admin.do(t, http.MethodGet, "/v0/apps/bookstack", nil, http.StatusOK), "knowledge"))
			}
			return nil
		})
	}
	// The connector looks every five minutes.
	want(writer, 8*time.Minute, book, travel, salary)
	want(reader, 0, book, travel)
	t.Logf("%s reads the open page in Knowledge, not the closed one", reader.username)
	// Who may read is asked at each search.
	w.send(t, http.MethodPut, salary+"/permissions", nil)
	want(reader, 10*time.Second, book, travel, salary)
	w.send(t, http.MethodPut, salary+"/permissions", closed)
	want(reader, 10*time.Second, book, travel)
	w.send(t, http.MethodDelete, travel, nil)
	want(reader, 10*time.Second, book)
	w.send(t, http.MethodDelete, book, nil)
	deleted = true
	want(writer, 10*time.Second)
}
