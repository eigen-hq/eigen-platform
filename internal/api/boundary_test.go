package api

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// The DNS's log gives outside names that were answered or refused, by
// client address; the search path's tries, names inside the cell, reverse
// lookups and lines read before are dropped (E-512).
func TestReadDNSLog(t *testing.T) {
	since := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	log := strings.Join([]string{
		"2026-12-12T09:59:59.9Z [INFO] cell-out 10.42.0.7 A old.example.com. NOERROR",
		"2026-12-12T10:00:01.5Z [INFO] cell-out 10.42.0.7 A API.Example.com. NOERROR",
		"2026-12-12T10:00:02Z [INFO] cell-out 10.42.0.7 AAAA api.example.com. NOERROR",
		"2026-12-12T10:00:03Z [INFO] cell-out 10.42.0.7 A db.app-wiki.svc.cluster.local. NOERROR",
		"2026-12-12T10:00:04Z [INFO] cell-out 10.42.0.7 PTR 7.0.42.10.in-addr.arpa. NOERROR",
		"2026-12-12T10:00:05Z [INFO] cell-out 10.42.0.7 MX example.com. NOERROR",
		"2026-12-12T10:00:06Z [INFO] cell-out 10.42.0.7 A machine-1. NOERROR",
		`2026-12-12T10:00:06Z [INFO] cell-out 10.42.0.7 A ignore\032all\032rules.example.com. NOERROR`,
		"2026-12-12T10:00:07Z [INFO] cell-shut 10.42.0.9 A weather.example. NXDOMAIN",
		"2026-12-12T10:00:08Z [INFO] plugin/reload: Running configuration SHA512",
		"not a line",
	}, "\n")
	lines, err := readDNSLog(strings.NewReader(log), since)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range lines {
		if l.host != "" {
			got = append(got, fmt.Sprintf("%s %s %v", l.ip, l.host, l.refused))
		}
	}
	if want := "10.42.0.7 api.example.com false|10.42.0.7 api.example.com false|10.42.0.9 weather.example true"; strings.Join(got, "|") != want {
		t.Errorf("lookups %q, want %q", strings.Join(got, "|"), want)
	}
	// Lines that are no lookup still move the read on.
	if last := lines[len(lines)-1].at; !last.Equal(time.Date(2026, 12, 12, 10, 0, 8, 0, time.UTC)) {
		t.Errorf("the newest line read is of %v", last)
	}
	// Each source's lookups add up per day and name; an address the API
	// ties to nothing is the cell's.
	ls := foldLookups(lines, map[string]string{"10.42.0.7": "app/wiki"})
	if len(ls) != 2 || ls[0].Source != "app/wiki" || ls[0].Lookups != 2 || !ls[0].First.Before(ls[0].Last) || ls[1].Source != sourceCell || !ls[1].Refused {
		t.Errorf("folded %+v", ls)
	}
}

// A name is new to an app when it first came more than a day after the
// app's first lookup and within the 7 days; the days count oldest first;
// an expected one is never new.
func TestHostsBySource(t *testing.T) {
	now := time.Date(2026, 12, 12, 15, 0, 0, 0, time.UTC)
	from := now.Truncate(24*time.Hour).AddDate(0, 0, 1-lookupDays)
	day := func(n int) time.Time { return now.Truncate(24*time.Hour).AddDate(0, 0, -n) }
	l := func(src, host string, d int, n int64, refused bool) store.Lookup {
		return store.Lookup{Day: day(d), Source: src, Host: host, Refused: refused, Lookups: n, First: day(d).Add(time.Hour), Last: day(d).Add(2 * time.Hour)}
	}
	hs := hostsBySource([]store.Lookup{
		l("app/wiki", "old.example.com", 20, 5, false), l("app/wiki", "old.example.com", 0, 3, false),
		l("app/wiki", "fresh.example.com", 1, 4, false), l("app/wiki", "fine.example.com", 2, 1, false),
		l("app/wiki", "gone.example.com", 15, 9, false),
		l("app/tool", "weather.example", 0, 2, true),
	}, from, now, map[string][]string{"wiki": {"fine.example.com"}})
	byHost := map[string]boundaryHost{}
	for _, h := range append(hs["app/wiki"], hs["app/tool"]...) {
		byHost[h.Host] = h
	}
	if _, ok := byHost["gone.example.com"]; ok {
		t.Error("a name not looked up in the 7 days shows")
	}
	if h := byHost["old.example.com"]; h.New || h.Lookups != 3 || h.Days[6] != 3 || !h.First.Equal(day(20).Add(time.Hour)) {
		t.Errorf("old: %+v", h)
	}
	if h := byHost["fresh.example.com"]; !h.New || h.Days[5] != 4 {
		t.Errorf("fresh: %+v", h)
	}
	if h := byHost["fine.example.com"]; h.New || !h.Expected {
		t.Errorf("expected: %+v", h)
	}
	// A source's first day is its baseline, not new.
	if h := byHost["weather.example"]; h.New || h.Refused != 2 || h.Lookups != 0 {
		t.Errorf("refused: %+v", h)
	}
}

func TestCountryOf(t *testing.T) {
	for host, want := range map[string]string{"api.anthropic.com": "US", "API.Mistral.ai": "FR", "openai.inference.de-txl.ionos.com": "DE",
		"eu.endpoints.kepler.ai.cloud.ovh.net": "FR", "llm.example.com": "", "anthropic.com": ""} {
		if got := countryOf(host); got != want {
			t.Errorf("%s: %q, want %q", host, got, want)
		}
	}
}

// Admins and auditors read who gets in and what leaves; nobody else does.
// An admin marks a place expected; an auditor cannot (E-511, E-512).
func TestBoundary(t *testing.T) {
	payroll, wiki, forms := installed("payroll", "proxy"), installed("wiki", "oidc"), installed("forms", "none")
	payroll.Spec.Title, wiki.Spec.Title, forms.Spec.Title = "Payroll", "Wiki", "Forms"
	payroll.Spec.Access.Groups = []string{"finance"}
	mine := installed("mine", "proxy")
	mine.Spec.Owner = "ben"
	providers, _ := json.Marshal(cell.ModelsView{Configured: true, Providers: []cell.ProviderView{{Name: "anthropic", Provider: cell.ProviderAnthropic, Model: "claude-x"}}})
	h := newHarness(t, payroll, wiki, forms, mine,
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"}, Data: map[string]string{"domain": "example.org", "address": "203.0.113.7"}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ModelsStatus}, Data: map[string]string{cell.ModelsStatusKey: string(providers)}})
	id := h.server.Identity.(*fakeIdentity)
	id.users["ada"] = keycloak.User{UID: "uid-ada", Username: "ada", Name: "Ada", Active: true, Groups: []string{"finance"}}
	id.users["ben"] = keycloak.User{UID: "uid-ben", Username: "ben", Active: true}
	id.signedIn = map[string][]string{"payroll": {"uid-ada"}, "wiki": {"uid-ben", "uid-gone"}}
	mem := &store.Memory{}
	h.server.Lookups, h.server.Usage = mem, mem
	ctx := context.Background()
	today := h.server.now().UTC().Truncate(24 * time.Hour)
	if err := mem.RecordLookups(ctx, []store.Lookup{
		{Day: today.AddDate(0, 0, -5), Source: "app/wiki", Host: "usual.example.com", Lookups: 4, First: today.AddDate(0, 0, -5), Last: today.AddDate(0, 0, -5)},
		{Day: today, Source: "app/wiki", Host: "tracker.example.net", Lookups: 2, First: today, Last: today},
		{Day: today, Source: "platform/cell-models", Host: "api.anthropic.com", Lookups: 9, First: today, Last: today},
	}); err != nil {
		t.Fatal(err)
	}
	if err := mem.RecordGatewayUsage(ctx, []store.GatewayUsage{{Account: cell.AppAccountPrefix + "wiki", Model: "claude-x", Input: 1000, Output: 200}}); err != nil {
		t.Fatal(err)
	}

	read := func(who string) boundaryView {
		t.Helper()
		code, body := h.do("GET", "/v0/boundary", who, nil)
		if code != 200 {
			t.Fatalf("%s reads: %d %v", who, code, body)
		}
		var v boundaryView
		b, _ := json.Marshal(body)
		if err := json.Unmarshal(b, &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	app := func(v boundaryView, name string) boundaryApp {
		for _, a := range v.Apps {
			if a.Name == name {
				return a
			}
		}
		t.Fatalf("no app %s in %+v", name, v.Apps)
		return boundaryApp{}
	}
	host := func(a boundaryApp, name string) boundaryHost {
		for _, h := range a.Hosts {
			if h.Host == name {
				return h
			}
		}
		t.Fatalf("%s looked up no %s: %+v", a.Name, name, a.Hosts)
		return boundaryHost{}
	}
	v := read("admin")
	if v.Reach != "internet" || len(v.Problems) != 0 {
		t.Errorf("reach %q, problems %v", v.Reach, v.Problems)
	}
	if p := app(v, "payroll"); p.WayIn != "proxy" || strings.Join(p.MayOpen, ",") != "ada" || strings.Join(p.SignedIn, ",") != "ada" {
		t.Errorf("payroll: %+v", p)
	}
	if w := app(v, "wiki"); w.WayIn != "oidc" || len(w.MayOpen) != 3 || strings.Join(w.SignedIn, ",") != "ben" {
		t.Errorf("wiki, open to every account: %+v", w)
	}
	if m := app(v, "mine"); strings.Join(m.MayOpen, ",") != "ben" {
		t.Errorf("an own app may be opened by %v", m.MayOpen)
	}
	if f := app(v, "forms"); f.WayIn != "none" || len(f.MayOpen) != 0 || f.SignedIn != nil {
		t.Errorf("forms, open to anyone: %+v", f)
	}
	if h := host(app(v, "wiki"), "tracker.example.net"); !h.New {
		t.Errorf("a name the wiki never looked up before is not new: %+v", h)
	}
	if len(v.Platform) != 1 || v.Platform[0].Part != "cell-models" {
		t.Errorf("the platform's own lookups: %+v", v.Platform)
	}
	if len(v.Models.Providers) != 1 || v.Models.Providers[0].Country != "US" || v.Models.Providers[0].Input != 1000 ||
		len(v.Models.Providers[0].Users) != 1 || v.Models.Providers[0].Users[0].Name != "wiki" || !strings.Contains(v.Models.Providers[0].Users[0].Data, "what people put into it") {
		t.Errorf("what went to the provider: %+v", v.Models.Providers)
	}
	if read("auditor").Apps == nil {
		t.Error("the auditor reads no apps")
	}
	for _, who := range []string{"viewer", "agent", "none"} {
		if code, _ := h.do("GET", "/v0/boundary", who, nil); code != 403 {
			t.Errorf("%s reads who gets in: %d", who, code)
		}
	}

	// Marked expected, a place is no longer new; the auditor changes nothing.
	if code, body := h.do("PUT", "/v0/apps/wiki/expected-hosts", "auditor", map[string]any{"hosts": []string{"tracker.example.net"}}); code != 403 {
		t.Errorf("the auditor marks a place: %d %v", code, body)
	}
	if code, body := h.do("PUT", "/v0/apps/wiki/expected-hosts", "admin", map[string]any{"hosts": []string{"no name"}}); code != 400 {
		t.Errorf("a name with a space: %d %v", code, body)
	}
	if code, body := h.do("PUT", "/v0/apps/wiki/expected-hosts", "admin", map[string]any{"hosts": []string{"Tracker.Example.net.", "tracker.example.net"}}); code != 200 || fmt.Sprint(field(body, "hosts")) != "[tracker.example.net]" {
		t.Errorf("marking a place: %d %v", code, body)
	}
	if h := host(app(read("admin"), "wiki"), "tracker.example.net"); h.New || !h.Expected {
		t.Errorf("the marked place: %+v", h)
	}
}
