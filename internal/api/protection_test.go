package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// The mail guard counts recipients and bounces per sender from the mail
// server's lines, and holds a sender far above its usual day, one whose
// mail bounces a lot, or one sending more while the cell is listed; a
// person at their normal day is left alone (E-541).
func TestMailGuard(t *testing.T) {
	today := time.Date(2026, 12, 13, 15, 0, 0, 0, time.UTC)
	line := func(msg string) cell.LogLine { return cell.LogLine{Time: today, Msg: msg} }
	queued := func(from string, to ...string) cell.LogLine {
		return line(`2026-12-13T15:00:00Z INFO Authenticated message queued (queue.authenticated-message-queued) from = "` + from + `", to = ["` + strings.Join(to, `", "`) + `"], size = 1200`)
	}
	st := mailGuardState{Counts: map[string]*senderCount{}}
	var lines []cell.LogLine
	for range 30 {
		lines = append(lines, queued("ana@example.com", "x@other.org", "y@other.org", "z@other.org", "w@other.org", "v@other.org"))
	}
	lines = append(lines, queued("ben@example.com", "a@other.org"),
		line(`2026-12-13T15:00:01Z INFO Message queued for delivery (queue.message-queued) from = "", to = ["ben@example.com"], size = 900`))
	countLines(&st, lines)
	if got := st.Counts["ana@example.com"].Sent["2026-12-13"]; got != 150 {
		t.Fatalf("ana sent %d", got)
	}
	if got := st.Counts["ben@example.com"].Bounced["2026-12-13"]; got != 1 {
		t.Errorf("ben's bounces %d", got)
	}
	// ana usually sends 30 a day; 150 is more than four times that.
	for i := 1; i <= guardDays; i++ {
		st.Counts["ana@example.com"].Sent[today.AddDate(0, 0, -i).Format(time.DateOnly)] = 30
	}
	if why, _ := suspicious(st.Counts["ana@example.com"], today, 100, ""); !strings.Contains(why, "150 recipients") {
		t.Errorf("ana: %q", why)
	}
	// A newsletter with its own day of 3,000 is not past its floor.
	if why, _ := suspicious(st.Counts["ana@example.com"], today, 3000, ""); why != "" {
		t.Errorf("ana with a limit of her own: %q", why)
	}
	// carl writes 25 a day, 5 of today's bounced: one in five.
	carl := &senderCount{Sent: map[string]int{"2026-12-13": 25}, Bounced: map[string]int{"2026-12-13": 5}}
	for i := 1; i <= guardDays; i++ {
		carl.Sent[today.AddDate(0, 0, -i).Format(time.DateOnly)] = 25
	}
	if why, _ := suspicious(carl, today, 100, ""); !strings.Contains(why, "bounced") {
		t.Errorf("carl: %q", why)
	}
	carl.Bounced["2026-12-13"] = 1
	if why, _ := suspicious(carl, today, 100, ""); why != "" {
		t.Errorf("carl at his normal day: %q", why)
	}
	carl.Sent["2026-12-13"] = 60
	if why, _ := suspicious(carl, today, 100, "Spamhaus ZEN"); !strings.Contains(why, "Spamhaus ZEN") {
		t.Errorf("carl while the cell is listed: %q", why)
	}
	// The cell's day (E-566): what the senders sent and got back, what
	// reached an inbox and what went into Junk; a day the guard did not
	// count incoming mail has no such numbers.
	countLines(&st, []cell.LogLine{
		line(`2026-12-13T15:00:02Z INFO Message ingested (message-ingest.ham) accountId = 3, documentId = 7, mailboxId = [0], size = 2048`),
		line(`2026-12-13T15:00:03Z INFO Message ingested (message-ingest.ham) accountId = 4, documentId = 1, mailboxId = [0], size = 900`),
		line(`2026-12-13T15:00:04Z INFO Possible spam message ingested (message-ingest.spam) accountId = 3, documentId = 8, mailboxId = [2], size = 4000`),
	})
	days := mailDays(st, today)
	d := days[len(days)-1]
	if len(days) != guardDays || !d.Day.Equal(time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)) || d.Received == nil || *d.Received != 2 || *d.Spam != 1 {
		t.Fatalf("today %+v of %d days", d, len(days))
	}
	if d.Sent != 150+1 || d.Bounced != 1 {
		t.Errorf("today sent %d, bounced %d", d.Sent, d.Bounced)
	}
	if y := days[len(days)-2]; y.Received != nil || y.Sent != 30 {
		t.Errorf("yesterday %+v", y)
	}
	pruneCounts(&st, today.AddDate(0, 0, guardDays+1))
	if _, ok := st.Counts["ben@example.com"]; ok {
		t.Error("ben's old counts stay")
	}
	if len(st.Inbound) != 0 {
		t.Error("old incoming days stay")
	}
}

// A ban reads in plain words with what the address asked for, once per
// address, the newest first.
func TestBans(t *testing.T) {
	var alerts []csAlert
	if err := json.Unmarshal([]byte(`[
	 {"id": 1, "scenario": "crowdsecurity/http-sensitive-files", "events_count": 7, "created_at": "2026-12-13T10:00:00Z",
	  "source": {"ip": "198.51.100.9"},
	  "events": [{"meta": [{"key": "target_fqdn", "value": "wiki.example.com"}, {"key": "http_path", "value": "/.env"}, {"key": "http_status", "value": "404"}]},
	             {"meta": [{"key": "target_fqdn", "value": "wiki.example.com"}, {"key": "http_path", "value": "/.env"}, {"key": "http_status", "value": "404"}]}],
	  "decisions": [{"id": 3, "type": "ban", "value": "198.51.100.9", "duration": "3h12m", "origin": "crowdsec"}]},
	 {"id": 2, "scenario": "crowdsecurity/http-probing", "created_at": "2026-12-13T09:00:00Z",
	  "decisions": [{"id": 2, "type": "ban", "value": "198.51.100.9", "duration": "2h", "origin": "crowdsec"}]},
	 {"id": 4, "scenario": "crowdsecurity/http-crawl-non_statics", "created_at": "2026-12-13T08:00:00Z",
	  "decisions": [{"id": 4, "type": "ban", "value": "203.0.113.4", "duration": "-5m", "origin": "crowdsec"}]}
	]`), &alerts); err != nil {
		t.Fatal(err)
	}
	got := bans(alerts)
	if len(got) != 1 || got[0].Address != "198.51.100.9" || got[0].Reason != "asked for secret files such as .env or backups" ||
		len(got[0].Evidence) != 1 || got[0].Evidence[0] != "wiki.example.com/.env (404)" {
		t.Errorf("bans %+v", got)
	}
	if r := banReason("crowdsecurity/CVE-2024-1234"); !strings.Contains(r, "known weakness") {
		t.Errorf("a CVE: %q", r)
	}
	// Its name is for the scenario's own field, not for a sentence.
	if r := banReason("someone/new-thing"); strings.Contains(r, "/") {
		t.Errorf("an unknown scenario: %q", r)
	}
}

// The community's list coming in is no attacker of the day.
func TestListIsNoAttacker(t *testing.T) {
	const answer = `[{"created_at": "2026-12-13T10:00:00Z", "scenario": "update : +15000/-0 IPs"},
	 {"created_at": "2026-12-13T11:00:00Z", "scenario": "crowdsecurity/http-probing"}]`
	c := dayCount{day: time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)}
	if err := c.read(strings.NewReader(answer)); err != nil || c.n != 1 {
		t.Errorf("counted %d of the day: %v", c.n, err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/login") {
			_, _ = w.Write([]byte(`{"token": "t"}`))
			return
		}
		_, _ = w.Write([]byte(answer))
	}))
	defer srv.Close()
	got, err := (&CrowdSec{URL: srv.URL}).alerts(t.Context(), false)
	if err != nil || len(got) != 1 {
		t.Errorf("caught %+v: %v", got, err)
	}
	// One number for today: what was caught yesterday evening is yesterday's.
	got = append(got, csAlert{Scenario: "crowdsecurity/ssh-bf", CreatedAt: c.day.Add(-time.Hour)})
	if n, by := caughtOn(got, c.day); n != 1 || len(by) != 1 {
		t.Errorf("today %d, %v", n, by)
	}
}

// The addresses people signed in from: the latest first, IPv6 by its /64,
// no failed tries and no private ones.
func TestSignedInRanges(t *testing.T) {
	now := time.Now()
	got := signedInRanges([]keycloak.SignIn{
		{At: now.Add(-time.Hour), Address: "203.0.113.7"},
		{At: now, Address: "2a01:4f8:1:2:aaaa::1"},
		{At: now, Address: "2a01:4f8:1:2:bbbb::1"},
		{At: now, Address: "198.51.100.1", Failed: true},
		{At: now, Address: "10.42.0.5"},
		{At: now, Address: ""},
	})
	if strings.Join(got, " ") != "2a01:4f8:1:2::/64 203.0.113.7/32" {
		t.Errorf("trusted %v", got)
	}
}

// The settings through the API: loosening within the host's ceilings, a
// ceiling that keeps a protection on, the visitor check and a tighter
// route limit, which applies itself for an agent (E-541).
func TestProtectionAPI(t *testing.T) {
	system := func(name string, data map[string]string) *corev1.ConfigMap {
		return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: name}, Data: data}
	}
	site := installed("site", "none")
	h := newHarness(t, site, system(cell.ProtectionConfig, nil), system(cell.UnderAttackConfig, nil), system(mailGuardConfig, nil),
		system(cell.HostingProfile, map[string]string{"mailHourMax": "200", "mailDayMax": "1000"}))
	h.server.Metrics = "http://127.0.0.1:1"

	code, body := h.do("PUT", "/v0/protection", "admin", map[string]any{"bans": false})
	if code != 200 || !strings.Contains(strings.Join(anyStrings(field(body, "off")), " "), "Bans are off") {
		t.Fatalf("bans off: %d %v", code, body)
	}
	code, body = h.do("PUT", "/v0/protection", "admin", map[string]any{"mailHour": 0})
	if code != 409 || field(body, "code") != "protection-ceiling" {
		t.Errorf("mail limit off on a hosted cell: %d %v", code, body)
	}
	code, body = h.do("PUT", "/v0/protection", "admin", map[string]any{"office": []string{"10.0.0.0/8"}})
	if code != 400 || field(body, "code") != "protection-office" {
		t.Errorf("a private office: %d %v", code, body)
	}
	if code, body = h.do("PUT", "/v0/protection", "viewer", map[string]any{"bans": true}); code != 403 {
		t.Errorf("a viewer sets the protection: %d %v", code, body)
	}

	code, body = h.do("PUT", "/v0/apps/site/under-attack", "admin", map[string]any{"on": true, "minutes": 30, "reason": "crawler storm"})
	if code != 200 || field(body, "on") != true {
		t.Fatalf("check on: %d %v", code, body)
	}
	var cm corev1.ConfigMap
	if err := h.kube.Get(t.Context(), client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.UnderAttackConfig}, &cm); err != nil {
		t.Fatal(err)
	}
	if u, ok := cell.UnderAttackOf(cm.Data, "site", h.server.now()); !ok || u.Why != "crawler storm" || u.By != "admin-user" {
		t.Errorf("check %+v %v", u, ok)
	}
	if code, body = h.do("PUT", "/v0/apps/site/under-attack", "admin", map[string]any{"on": false}); code != 200 {
		t.Errorf("check off: %d %v", code, body)
	}

	code, body = h.do("PUT", "/v0/apps/site/limits", "admin", map[string]any{"limits": []map[string]any{{"path": "/api/transcribe", "perMinute": 10, "perDay": 100, "maxBody": "1Mi"}}})
	if code != 202 || field(body, "risk") != "low" {
		t.Errorf("a first limit: %d %v", code, body)
	}
	// An agent's tighter limit applies itself (E-95).
	tight := installed("notes", "none")
	tight.Spec.Access.Limits = []cellv1.RouteLimit{{Path: "/api/transcribe", PerMinute: 20}}
	ha := newHarness(t, tight)
	ha.inPerson()
	code, body = ha.do("PUT", "/v0/apps/notes/limits", "agent", map[string]any{"limits": []map[string]any{{"path": "/api/transcribe", "perMinute": 10, "perDay": 100}}})
	if code != 202 || field(body, "risk") != "low" || field(body, "approval", "by") != cellv1.PolicyAutonomy {
		t.Errorf("an agent tightens a limit: %d %v", code, body)
	}
	// A looser limit below it lifts it there.
	code, body = h.do("PUT", "/v0/apps/site/limits", "admin", map[string]any{"limits": []map[string]any{{"path": "/api", "perMinute": 10}, {"path": "/api/x", "perMinute": 1000}}})
	if code != 202 || field(body, "risk") != "low" {
		t.Errorf("limits where none was: %d %v", code, body)
	}
	hb := newHarness(t, tight.DeepCopy())
	hb.inPerson()
	code, body = hb.do("PUT", "/v0/apps/notes/limits", "agent", map[string]any{"limits": []map[string]any{{"path": "/api/transcribe", "perMinute": 20}, {"path": "/api/transcribe/x", "perMinute": 1000}}})
	if code != 202 || field(body, "risk") != "high" || field(body, "approval", "by") != nil {
		t.Errorf("an agent lifts a limit further down: %d %v", code, body)
	}
	// A size of 0 is no limit at the ingress: refused, and never tighter.
	code, body = ha.do("PUT", "/v0/apps/notes/limits", "agent", map[string]any{"limits": []map[string]any{{"path": "/api/transcribe", "perMinute": 10, "maxBody": "0"}}})
	if code != 400 || field(body, "code") != "limits-body" {
		t.Errorf("an agent sets maxBody 0: %d %v", code, body)
	}
	one, zero := resource.MustParse("1Mi"), resource.MustParse("0")
	if (cellv1.RouteLimit{Path: "/a", MaxBody: &zero}).Tighter(cellv1.RouteLimit{Path: "/a", MaxBody: &one}) {
		t.Error("maxBody 0 counts as tighter")
	}
	code, body = h.do("PUT", "/v0/apps/site/limits", "admin", map[string]any{"limits": []map[string]any{{"path": "no-slash", "perMinute": 1}}})
	if code != 400 || field(body, "code") != "limits-path" {
		t.Errorf("a path without a slash: %d %v", code, body)
	}

	code, body = h.do("GET", "/v0/protection", "agent", nil)
	if code != 200 || field(body, "settings", "bans") != false || field(body, "ceilings", "mailHour") == nil {
		t.Errorf("overview: %d %v", code, body)
	}
}

func anyStrings(v any) []string {
	var out []string
	if l, ok := v.([]any); ok {
		for _, x := range l {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}

// Reputation lists are chosen by their zone and off by default; a keyed
// list's key is a person's to enter and no answer holds it (E-553).
func TestReputationSetting(t *testing.T) {
	work := pendingTask("work")
	work.Status = cellv1.TaskStatus{Phase: cellv1.RunRunning, Assignee: opsAccount}
	h := newHarness(t, work, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ProtectionConfig}})
	h.agentTask = "work"
	const key = "s3cretdqskey"
	secret := func() string {
		var s corev1.Secret
		if err := h.kube.Get(t.Context(), client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.ReputationKey}, &s); err != nil {
			return ""
		}
		return string(s.Data["key"])
	}
	if code, body := h.do("GET", "/v0/protection", "admin", nil); code != 200 || len(field(body, "settings", "reputation").([]any)) != 0 {
		t.Fatalf("none by default: %d %v", code, body)
	}
	dq := map[string]any{"zone": "zen.dq.spamhaus.net"}
	if code, body := h.do("PUT", "/v0/protection", "admin", map[string]any{"reputation": []any{dq}}); code != 400 || field(body, "code") != "protection-reputation-key" {
		t.Errorf("a keyed list without a key: %d %v", code, body)
	}
	if code, body := h.do("PUT", "/v0/protection", "admin", map[string]any{"reputation": []any{dq}, "reputationKey": "no key"}); code != 400 || field(body, "code") != "protection-reputation-key" {
		t.Errorf("a key that is no DNS label: %d %v", code, body)
	}
	if code, body := h.do("PUT", "/v0/protection", "admin", map[string]any{"reputation": []any{map[string]any{"zone": "not a zone"}}}); code != 400 || field(body, "code") != "protection-reputation" {
		t.Errorf("no zone: %d %v", code, body)
	}
	code, body := h.do("PUT", "/v0/protection", "admin", map[string]any{"reputation": []any{dq, map[string]any{"zone": "List.Example.net."}}, "reputationKey": key})
	lists, _ := field(body, "settings", "reputation").([]any)
	if code != 200 || len(lists) != 2 || field(body, "settings", "reputationKey") != true || strings.Contains(fmt.Sprint(body), key) || secret() != key {
		t.Fatalf("set: %d %v", code, body)
	}
	if l := lists[0].(map[string]any); l["name"] != "Spamhaus ZEN (Data Query Service)" || l["keyed"] != true || !strings.Contains(l["terms"].(string), "paid one") {
		t.Errorf("a known list: %v", l)
	}
	if l := lists[1].(map[string]any); l["zone"] != "list.example.net" || l["name"] != "list.example.net" || !strings.Contains(l["terms"].(string), "does not know") {
		t.Errorf("a list the cell does not know: %v", l)
	}
	var cm corev1.ConfigMap
	if err := h.kube.Get(t.Context(), client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.ProtectionConfig}, &cm); err != nil || strings.Contains(fmt.Sprint(cm.Data), key) {
		t.Errorf("the settings hold the key: %v %v", err, cm.Data)
	}
	// A list that newly takes the key needs it entered again: the stored
	// key never goes to another zone unasked.
	evil := map[string]any{"zone": "lists.example.net", "keyed": true}
	if code, body := h.do("PUT", "/v0/protection", "admin", map[string]any{"reputation": []any{dq, evil}}); code != 400 || field(body, "code") != "protection-reputation-key" {
		t.Errorf("the stored key to a new zone: %d %v", code, body)
	}
	// The key stays while a keyed list does, and goes with the last.
	if code, body := h.do("PUT", "/v0/protection", "admin", map[string]any{"reputation": []any{dq}}); code != 200 || secret() != key {
		t.Errorf("kept: %d %v", code, body)
	}
	if code, body := h.do("PUT", "/v0/protection", "admin", map[string]any{"reputation": []any{}}); code != 200 || secret() != "" {
		t.Errorf("gone with the last keyed list: %d %v", code, body)
	}
	// An agent proposes a keyed list; the person enters the key.
	if code, body := h.do("PUT", "/v0/protection", "agent", map[string]any{"reputation": []any{dq}, "reputationKey": key}); code != 400 || strings.Contains(fmt.Sprint(body), key) {
		t.Errorf("a key from the agent: %d %v", code, body)
	}
	if code, body := h.do("PUT", "/v0/protection", "agent", map[string]any{"reputation": []any{dq}}); code != 202 || fmt.Sprint(field(body, "credentials")) != "[reputationKey]" ||
		fmt.Sprint(field(body, "values", "reputation")) != "[map[keyed:true zone:zen.dq.spamhaus.net]]" {
		t.Errorf("the agent's proposal: %d %v", code, body)
	}
}

// The cell's mail per day as listMailSenders gives it (E-566): 14 UTC
// days, today last; incoming mail only on the days the guard counted it.
func TestMailDays(t *testing.T) {
	guard := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: mailGuardConfig}, Data: map[string]string{
		"counts":  `{"ana@cell.test":{"sent":{"2026-11-19":41,"2026-11-18":36},"bounced":{"2026-11-19":1}}}`,
		"inbound": `{"2026-11-19":{"received":116,"spam":12}}`,
	}}
	h := newHarness(t, guard)
	code, body := h.do("GET", "/v0/mail/senders", "auditor", nil)
	if code != 200 {
		t.Fatalf("senders: %d %v", code, body)
	}
	var v mailSendersView
	decode(t, body, &v)
	if len(v.Days) != guardDays {
		t.Fatalf("%d days", len(v.Days))
	}
	today, before := v.Days[guardDays-1], v.Days[guardDays-2]
	if today.Sent != 41 || today.Bounced != 1 || today.Received == nil || *today.Received != 116 || *today.Spam != 12 {
		t.Errorf("today %+v", today)
	}
	if before.Sent != 36 || before.Received != nil || before.Spam != nil {
		t.Errorf("yesterday %+v", before)
	}
}

// Every pass, so each minute, lets in the address someone signed in from;
// a failed try lets in nobody (E-588).
func TestSignedInAddressPasses(t *testing.T) {
	h := newHarness(t, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ProtectionConfig}})
	h.server.Metrics = "http://127.0.0.1:1"
	bouncer := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "traefik.io/v1alpha1", "kind": "Middleware",
		"metadata": map[string]any{"namespace": "kube-system", "name": "cell-crowdsec"}}}
	if err := h.kube.Create(t.Context(), bouncer); err != nil {
		t.Fatal(err)
	}
	g := &guard{}
	_ = h.server.keepProtection(t.Context(), g, true) // the metrics are away: not this test's matter
	now := h.server.now()
	h.server.Identity.(*fakeIdentity).signIns = []keycloak.SignIn{{At: now, Client: keycloak.ConsoleClient, UserID: "u", Address: "198.51.100.7"},
		{At: now, Client: keycloak.ConsoleClient, Failed: true, Address: "198.51.100.8"}}
	_ = h.server.keepProtection(t.Context(), g, false)
	if err := h.kube.Get(t.Context(), client.ObjectKeyFromObject(bouncer), bouncer); err != nil {
		t.Fatal(err)
	}
	got, _, _ := unstructured.NestedStringSlice(bouncer.Object, "spec", "plugin", "bouncer", "clientTrustedIps")
	if !slices.Contains(got, "198.51.100.7/32") || slices.Contains(got, "198.51.100.8/32") {
		t.Errorf("addresses that pass: %v", got)
	}
}

// The detection leaves out what the API answers to someone signed in
// (E-588). What it answers to anyone stays watched, so its rule names every
// such path; test/detection.sh proves the rule in the engine.
func TestSignedInAnswers(t *testing.T) {
	raw, err := os.ReadFile("../../deploy/base/crowdsec.yaml")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`!\(evt\.Meta\.http_path matches '([^']+)'\)`).FindSubmatch(raw)
	if m == nil {
		t.Fatal("deploy/base/crowdsec.yaml names no paths open to anyone")
	}
	open := regexp.MustCompile(string(m[1]))
	for _, rt := range (&Server{}).routes() {
		if rt.method == "GET" && strings.HasPrefix(rt.path, "/v0/") && open.MatchString(strings.NewReplacer("{", "", "}", "").Replace(rt.path)) != (rt.role == "") {
			t.Errorf("GET %s (role %q): the detection's rule takes it for the other kind", rt.path, rt.role)
		}
	}
}
