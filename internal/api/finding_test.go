package api

import (
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
)

// What people ask for in their own words finds the operation that does it
// (E-894, E-1201): nearly always among the first four, which come with what
// they take, and otherwise among the ten that are named.
func TestFindsWhatPeopleMean(t *testing.T) {
	t.Parallel()
	ops, err := callables()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("testdata/jobs.txt")
	if err != nil {
		t.Fatal(err)
	}
	jobs, first, named, clear := 0, 0, 0, 0
	for line := range strings.Lines(string(raw)) {
		if strings.HasPrefix(line, "#") {
			continue
		}
		job, does, _ := strings.Cut(strings.TrimSpace(line), " => ")
		wants := strings.Fields(does)
		for _, id := range wants {
			if ops[id] == nil {
				t.Errorf("%q: there is no operation %s", job, id)
			}
		}
		hits, sure := found(ops, job, []string{"nextcloud", "forgejo", "odoo", "wordpress"})
		at := slices.IndexFunc(hits, func(op *callable) bool { return slices.Contains(wants, op.ID) })
		jobs++
		if sure {
			clear++
		}
		if at >= 0 {
			named++
		}
		if at >= 0 && at < maxTakes {
			first++
			continue
		}
		var got []string
		for _, op := range hits {
			got = append(got, op.ID)
		}
		t.Logf("%q should find %s first: %s", job, does, strings.Join(got, " "))
	}
	if first*100 < jobs*96 || named*100 < jobs*98 {
		t.Errorf("of %d jobs %d find what does them among the first %d and %d at all: 96 and 98 of 100 should", jobs, first, maxTakes, named)
	}

	if clear*100 < jobs*94 {
		t.Errorf("only %d of %d jobs say what takes to do them at once", clear, jobs)
	}
	// Work inside an app is no job of the platform, whatever word of it stands here.
	for _, job := range []string{"met mrs schulz at the trade fair yesterday", "we won the kitchen job at Hoffmann, mark it", "remind the bakery that they still have to pay", "write down that I worked six hours for the Lang project"} {
		if hits, sure := found(ops, job, nil); sure {
			t.Errorf("%q is taken for %s", job, hits[0].ID)
		}
	}

	// An app by its name is an app, also one nobody wrote a word about.
	for job, want := range map[string]string{"zulip is down": "getApp", "uninstall zulip": "removeApp", "let sales into zulip": "setAccess"} {
		if hits, sure := found(ops, job, []string{"zulip"}); !sure || !slices.ContainsFunc(hits[:maxTakes], func(op *callable) bool { return op.ID == want }) {
			t.Errorf("%q should find %s, not %s first", job, want, hits[0].ID)
		}
	}
	if hits, _ := found(ops, "xylophone quartz", nil); len(hits) > 0 {
		t.Errorf("found %s for nonsense", hits[0].ID)
	}
}

// A search is read with every job, so it is short: the first few with what
// they take, the rest by name, and never the names of everything besides. By
// its name an operation answers all it takes.
func TestFindOperationIsBrief(t *testing.T) {
	h := newHarness(t, cellConfigWith("example-apps.com"), installed("notes", "oidc"))
	ask := func(as, q string) (found []any, body any, size int) {
		t.Helper()
		code, body := h.do("GET", "/v0/operations?"+q, as, nil)
		if code != 200 {
			t.Fatalf("%s: %d %v", q, code, body)
		}
		return field(body, "found").([]any), body, len(mustJSON(body))
	}
	for _, job := range []string{"install a CRM", "add a database to an app", "update the wiki", "connect our domain", "open an app to the internet", "xx notes is slow"} {
		hits, body, size := ask("assistant", "for="+url.QueryEscape(job))
		if len(hits) == 0 || size > 9000 || field(body, "areas") != nil || !strings.Contains(string(mustJSON(field(body, "next"))), "without words") {
			t.Errorf("%q: %d found, %d bytes, next %v", job, len(hits), size, field(body, "next"))
		}
	}

	hits, body, _ := ask("assistant", "for="+url.QueryEscape("give the app a database"))
	i := slices.IndexFunc(hits, func(v any) bool { return field(v, "operation") == "setAppSetup" })
	if i < 0 {
		t.Fatalf("setAppSetup is not among %v", hits)
	}
	if takes, _ := field(hits[i], "takes", "body").(string); !strings.Contains(takes, "database?: {…}") || len(takes) > maxTaken || !strings.Contains(string(mustJSON(field(body, "next"))), "by its name") {
		t.Errorf("in a search setAppSetup takes %s, next %v", takes, field(body, "next"))
	}
	hits, body, _ = ask("assistant", "operation=setAppSetup")
	if takes, _ := field(hits[0], "takes", "body").(string); !strings.Contains(takes, "engine?: 'postgres' | 'mariadb'") || strings.Contains(takes, "…") || field(body, "next") != nil {
		t.Errorf("by its name setAppSetup takes %s, next %v", takes, field(body, "next"))
	}

	// What nothing here clearly does is named in brief, and said.
	hits, body, size := ask("assistant", "for="+url.QueryEscape("remind the bakery that they still have to pay"))
	if len(hits) == 0 || len(hits) > maxTakes || field(hits[0], "takes") != nil || size > 2000 || !strings.Contains(string(mustJSON(field(body, "next"))), "clearly") {
		t.Errorf("work inside an app: %d bytes, %v", size, body)
	}

	// Without words, the names of everything.
	if hits, body, _ = ask("assistant", ""); len(hits) > 0 || len(field(body, "areas").(map[string]any)) < 30 {
		t.Errorf("without words: %d found, %v", len(hits), field(body, "areas"))
	}
}
