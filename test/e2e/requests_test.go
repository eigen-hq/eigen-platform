//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// workspace is a person in the small workspace tool of test/apps/requests:
// what they do there runs on the platform with their own rights.
type workspace struct {
	t    *testing.T
	url  string
	b    *http.Client
	name string
}

func (w workspace) do(method, path string, in any, want int) any {
	w.t.Helper()
	body, _ := json.Marshal(in)
	req, _ := http.NewRequest(method, w.url+path, bytes.NewReader(body))
	req.Header.Set("Origin", w.url)
	resp, err := w.b.Do(req)
	if err != nil {
		w.t.Fatal(err)
	}
	var out any
	if data := readBody(w.t, resp); resp.StatusCode != want || json.Unmarshal([]byte(data), &out) != nil {
		w.t.Fatalf("%s %s as %s: HTTP %d, want %d: %.300s", method, path, w.name, resp.StatusCode, want, data)
	}
	return out
}

// reaches waits until request id is in state, and fails when it ends
// otherwise.
func (w workspace) reaches(id, state string, timeout time.Duration) any {
	w.t.Helper()
	var q any
	waitFor(w.t, timeout, func() error {
		q = w.do(http.MethodGet, "/requests/"+id, nil, http.StatusOK)
		return check(field(q, "state") == state, "request %s of %s is %v, want %s: %v", id, w.name, field(q, "state"), state, field(q, "says"))
	})
	w.t.Logf("%s reads: %s", w.name, field(q, "says"))
	return q
}

// hears waits until the tool was told, by a signed event, that request id
// changed more than n times, and answers how often.
func (w workspace) hears(id string, n int) int {
	w.t.Helper()
	told := 0
	waitFor(w.t, 2*time.Minute, func() error {
		changed, _ := field(w.do(http.MethodGet, "/news", nil, http.StatusOK), "changed").([]any)
		told = 0
		for _, c := range changed {
			if c == id {
				told++
			}
		}
		return check(told > n, "%s heard %d times of %s, want more than %d: %v", w.name, told, id, n, changed)
	})
	return told
}

// People ask for software in a tool the platform knows nothing of (E-494):
// they find what does the job, ask, answer a question, hear of each step by
// event, and open the app after one yes of an admin. Who is not let in asks
// for access to the same app, and a no says why (E-495, E-496).
func TestRequests(t *testing.T) {
	tc := newTestCell(t)
	ctx := context.Background()
	admin := tc.adminAPI(t)
	const tool = "t-requests"

	// An app of the catalog this cell never had, under any name: the test
	// removes it again with its data. What a person finds says which entries
	// run already.
	asker := admin.account(t, tool+"-ana", e2ePassword)
	admin.account(t, tool+"-ben", e2ePassword)
	wanted, other := "", ""
	for _, name := range []string{"kaneo", "vaultwarden", "listmonk", "documenso"} {
		items, _ := field(asker.do(t, http.MethodGet, "/v0/me/software?for="+name, nil, http.StatusOK), "items").([]any)
		if !slices.ContainsFunc(items, func(x any) bool { return field(x, "name") == name && field(x, "state") == "available" }) {
			continue
		}
		if err := tc.kube.Get(ctx, client.ObjectKey{Name: "app-" + name}, &corev1.Namespace{}); !apierrors.IsNotFound(err) {
			continue
		}
		if wanted == "" {
			wanted = name
		} else {
			other = name
			break
		}
	}
	if other == "" {
		t.Skip("the cell runs, or ran, all but one of the small apps the test asks for")
	}
	entry := admin.do(t, http.MethodGet, "/v0/catalog/"+wanted, nil, http.StatusOK)
	title := field(entry, "title").(string)

	forget := func() {
		var list cellv1.RequestList
		if err := tc.kube.List(ctx, &list); err != nil {
			t.Error(err)
		}
		for i := range list.Items {
			if strings.HasPrefix(list.Items[i].Spec.Person.Name, tool+"-") {
				if err := tc.kube.Delete(ctx, &list.Items[i]); client.IgnoreNotFound(err) != nil {
					t.Error(err)
				}
			}
		}
	}
	forget()
	admin.removed(t, tool)
	t.Cleanup(func() {
		admin.removed(t, wanted)
		admin.removed(t, tool)
		admin.call(t, http.MethodDelete, "/v0/groups/"+wanted+"-users", nil)
		forget()
	})

	code, err := os.ReadFile(filepath.Join(repoRoot(), "test", "apps", "requests", "app.py"))
	if err != nil {
		t.Fatal(err)
	}
	spec := loadManifest(t, "requests").Spec
	spec.Source.Image.Files = []cellv1.File{{Path: "/app/app.py", Content: string(code)}}
	install := admin.propose(t, admin, http.MethodPost, "/v0/apps", map[string]any{"name": tool, "manifest": spec})
	admin.waitChange(t, install, 10*time.Minute, "Succeeded")

	in := func(name string) workspace {
		w := workspace{t: t, url: "https://" + tc.cfg.Host(tool), b: tc.browser(t), name: name}
		if resp := tc.login(t, w.b, w.url, tool+"-"+name, e2ePassword); resp.StatusCode != http.StatusOK {
			t.Fatalf("%s signs in to the tool: HTTP %d %.300s", name, resp.StatusCode, readBody(t, resp))
		}
		return w
	}
	ana, ben := in("ana"), in("ben")
	find := func(w workspace, name string) map[string]any {
		t.Helper()
		items, _ := field(w.do(http.MethodGet, "/software?for="+name, nil, http.StatusOK), "items").([]any)
		i := slices.IndexFunc(items, func(x any) bool { return field(x, "name") == name })
		if i < 0 {
			t.Fatalf("%s does not find %s: %v", w.name, name, items)
		}
		return items[i].(map[string]any)
	}
	decide := func(id string, body map[string]any) any {
		t.Helper()
		return admin.do(t, http.MethodPost, "/v0/requests/"+id+"/decision", body, http.StatusOK)
	}
	yes := func(id string) {
		t.Helper()
		r := admin.do(t, http.MethodGet, "/v0/requests/"+id, nil, http.StatusOK)
		t.Logf("the admin reads: %v, room %v, concerns %v", field(r, "plan", "title"), field(r, "plan", "room", "says"), field(r, "plan", "concerns"))
		decide(id, map[string]any{"outcome": "yes", "revision": field(r, "revision")})
	}

	// Ana finds it, and asks for herself.
	hit := find(ana, wanted)
	if field(hit, "state") != "available" {
		t.Fatalf("%s before anyone asked: %v", wanted, hit)
	}
	ask := field(hit, "ask").(map[string]any)
	ask["what"] = "Try it for the trade fair"
	q := ana.do(http.MethodPost, "/requests", ask, http.StatusCreated)
	id := field(q, "id").(string)
	waiting, _ := admin.do(t, http.MethodGet, "/v0/requests?waits=true", nil, http.StatusOK).([]any)
	if !slices.ContainsFunc(waiting, func(r any) bool { return field(r, "id") == id && field(r, "plan", "app") == wanted }) {
		t.Errorf("the admin does not see request %s: %v", id, waiting)
	}

	// The admin asks back; she hears of it and answers.
	told := ana.hears(id, 0)
	decide(id, map[string]any{"outcome": "ask", "text": "Until when do you need it?"})
	told = ana.hears(id, told)
	if q = ana.reaches(id, "question", time.Minute); !strings.Contains(fmt.Sprint(field(q, "says")), "Until when") {
		t.Errorf("the question: %v", field(q, "says"))
	}
	ana.do(http.MethodPost, "/requests/"+id+"/messages", map[string]any{"text": "Until the end of February."}, http.StatusOK)

	// One yes, and the app runs for her.
	yes(id)
	q = ana.reaches(id, "ready", 15*time.Minute)
	ana.hears(id, told)
	url, _ := field(q, "app", "url").(string)
	resp, err := ana.b.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	if body := readBody(t, resp); resp.StatusCode != http.StatusOK || resp.Request.URL.Host == tc.cfg.Host("auth") {
		t.Errorf("%s opens %s: HTTP %d at %s: %.200s", ana.name, url, resp.StatusCode, resp.Request.URL, body)
	}

	// It is closed to Ben, who asks to get in instead of for a second one.
	hit = find(ben, wanted)
	if field(hit, "state") != "closed" || field(hit, "url") != nil || field(hit, "ask", "kind") != "access" {
		t.Fatalf("%s for who is not let in: %v", title, hit)
	}
	ben.do(http.MethodGet, "/requests/"+id, nil, http.StatusNotFound)
	id = field(ben.do(http.MethodPost, "/requests", field(hit, "ask"), http.StatusCreated), "id").(string)
	yes(id)
	ben.reaches(id, "ready", 10*time.Minute)
	if hit = find(ben, wanted); field(hit, "state") != "open" {
		t.Errorf("%s after he was let in: %v", title, hit)
	}

	// A no says why.
	id = field(ben.do(http.MethodPost, "/requests", field(find(ben, other), "ask"), http.StatusCreated), "id").(string)
	decide(id, map[string]any{"outcome": "no", "text": "One such app is enough."})
	if q = ben.reaches(id, "declined", time.Minute); !strings.Contains(fmt.Sprint(field(q, "says")), "One such app is enough.") {
		t.Errorf("the reason: %v", field(q, "says"))
	}
}
