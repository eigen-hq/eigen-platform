package api

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"
	"golang.org/x/sync/singleflight"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// CrowdSec is the cell's detection at its edge (E-541): its local API,
// where the API logs in as a machine to read what it caught and to lift a
// ban. Nil on a cell without it (a local one).
type CrowdSec struct {
	URL string
	// Token lets the API register itself; Password is its own, made from
	// the platform's secret, so every API pod logs in as the same machine.
	Token, Password string
	HTTP            *http.Client

	mu  sync.Mutex
	jwt string
	exp time.Time
	// days are the alerts of each finished UTC day: they no longer change,
	// and reading them again takes seconds and megabytes (E-585). Replaced
	// whole, never changed.
	days map[time.Time]int
	// counting is the count of them that runs now.
	counting singleflight.Group
}

// crowdsecMachine is the API's name at the detection.
const crowdsecMachine = "cell-api"

// login is a fresh token; the detection keeps its machines in memory, so
// after its restart the API registers again.
func (c *CrowdSec) login(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.jwt != "" && time.Now().Before(c.exp.Add(-time.Minute)) {
		return c.jwt, nil
	}
	creds := map[string]any{"machine_id": crowdsecMachine, "password": c.Password, "scenarios": []string{}}
	var out struct {
		Token  string    `json:"token"`
		Expire time.Time `json:"expire"`
	}
	status, err := c.send(ctx, http.MethodPost, "/v1/watchers/login", "", creds, &out)
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		reg := map[string]any{"machine_id": crowdsecMachine, "password": c.Password, "registration_token": c.Token}
		if _, err := c.send(ctx, http.MethodPost, "/v1/watchers", "", reg, nil); err != nil {
			return "", fmt.Errorf("registering at the detection: %w", err)
		}
		_, err = c.send(ctx, http.MethodPost, "/v1/watchers/login", "", creds, &out)
	}
	if err != nil {
		return "", err
	}
	c.jwt, c.exp = out.Token, out.Expire
	return c.jwt, nil
}

// send makes one call; a status of 300 or more is an error with the
// status returned.
func (c *CrowdSec) send(ctx context.Context, method, path, jwt string, body, out any) (int, error) {
	var in io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		in = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.URL+path, in)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	if jwt != "" {
		req.Header.Set("Authorization", "Bearer "+jwt)
	}
	res, err := cmp.Or(c.HTTP, http.DefaultClient).Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = res.Body.Close() }()
	if day, ok := out.(*dayCount); ok && res.StatusCode < 300 {
		return res.StatusCode, day.read(res.Body)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 32<<20))
	if err != nil {
		return res.StatusCode, err
	}
	if res.StatusCode >= 300 {
		return res.StatusCode, fmt.Errorf("the detection answered %d: %s", res.StatusCode, strings.TrimSpace(string(data[:min(len(data), 300)])))
	}
	if out != nil && len(data) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			return res.StatusCode, fmt.Errorf("the detection's answer: %w", err)
		}
	}
	return res.StatusCode, nil
}

// call sends with a token, and logs in again once if the token is gone.
func (c *CrowdSec) call(ctx context.Context, method, path string, out any) error {
	jwt, err := c.login(ctx)
	if err != nil {
		return err
	}
	status, err := c.send(ctx, method, path, jwt, nil, out)
	if status == http.StatusUnauthorized {
		c.mu.Lock()
		c.jwt = ""
		c.mu.Unlock()
		if jwt, err = c.login(ctx); err != nil {
			return err
		}
		_, err = c.send(ctx, method, path, jwt, nil, out)
	}
	return err
}

// csAlert is what the detection caught, as its local API tells it.
type csAlert struct {
	ID       int64  `json:"id"`
	Scenario string `json:"scenario"`
	Source   struct {
		IP    string `json:"ip"`
		Range string `json:"range"`
		Value string `json:"value"`
	} `json:"source"`
	EventsCount int       `json:"events_count"`
	CreatedAt   time.Time `json:"created_at"`
	Events      []struct {
		Meta []struct {
			Key   string `json:"key"`
			Value string `json:"value"`
		} `json:"meta"`
	} `json:"events"`
	Decisions []struct {
		ID       int64  `json:"id"`
		Type     string `json:"type"`
		Value    string `json:"value"`
		Duration string `json:"duration"`
		Origin   string `json:"origin"`
	} `json:"decisions"`
}

// alerts are the detection's alerts of the last day; active: only those
// whose ban still holds.
func (c *CrowdSec) alerts(ctx context.Context, active bool) ([]csAlert, error) {
	// An alert is about 6 KB, and send reads at most 32 MiB.
	q := url.Values{"since": {"24h"}, "limit": {"5000"}}
	if active {
		q = url.Values{"has_active_decision": {"true"}, "limit": {"1000"}}
	}
	var out []csAlert
	err := c.call(ctx, http.MethodGet, "/v1/alerts?"+q.Encode(), &out)
	if !active {
		out = slices.DeleteFunc(out, func(a csAlert) bool { return listUpdate(a.Scenario) })
	}
	return out, err
}

// listUpdate says that an alert is no attacker but the community's list
// coming in, "update : +15000/-0 IPs" in the detection's words; its bans count.
func listUpdate(scenario string) bool { return strings.HasPrefix(scenario, "update :") }

// caughtDays are the alerts of each of the last n UTC days, today last;
// lately are those of the last 24 hours. It asks only for the finished days
// it has not counted yet.
func (c *CrowdSec) caughtDays(ctx context.Context, n int, now time.Time, lately []csAlert) ([]int, error) {
	past, err := cell.Together(ctx, &c.counting, "days", func(ctx context.Context) (map[time.Time]int, error) { return c.countPast(ctx, n, now) })
	if err != nil {
		return nil, err
	}
	today := now.UTC().Truncate(24 * time.Hour)
	out := make([]int, n)
	for i := range n - 1 {
		out[i] = past[today.AddDate(0, 0, i+1-n)]
	}
	out[n-1] = countOn(lately, today)
	return out, nil
}

// dayCount counts a UTC day's alerts as they arrive, one in memory at a
// time: a day of attacks is some 30 MB, and several are read at once.
type dayCount struct {
	day time.Time
	n   int
}

func (c *dayCount) read(body io.Reader) error {
	c.n = 0
	dec := json.NewDecoder(body)
	open, err := dec.Token()
	if err != nil {
		return fmt.Errorf("the detection's answer: %w", err)
	}
	if open == nil {
		return nil // null: no alerts
	}
	if open != json.Delim('[') {
		return fmt.Errorf("the detection's answer is no list of alerts: it begins with %v", open)
	}
	for dec.More() {
		var a struct {
			CreatedAt time.Time `json:"created_at"`
			Scenario  string    `json:"scenario"`
		}
		if err := dec.Decode(&a); err != nil {
			return fmt.Errorf("the detection's answer: %w", err)
		}
		if !listUpdate(a.Scenario) && a.CreatedAt.UTC().Truncate(24*time.Hour).Equal(c.day) {
			c.n++
		}
	}
	// The end of the list: an answer that broke off is no count.
	if _, err := dec.Token(); err != nil {
		return fmt.Errorf("the detection's answer: %w", err)
	}
	return nil
}

// countPast counts the alerts of the finished ones of the last n days, three
// at a time.
func (c *CrowdSec) countPast(ctx context.Context, n int, now time.Time) (map[time.Time]int, error) {
	const day = 24 * time.Hour
	today := now.UTC().Truncate(day)
	c.mu.Lock()
	known := c.days
	c.mu.Unlock()
	out := map[time.Time]int{}
	var mu sync.Mutex
	g, ctx := errgroup.WithContext(ctx)
	g.SetLimit(3)
	for i := 1; i < n; i++ {
		d := today.AddDate(0, 0, -i)
		if count, ok := known[d]; ok {
			mu.Lock()
			out[d] = count
			mu.Unlock()
			continue
		}
		g.Go(func() error {
			// A minute wider on both sides; dayCount takes only the day's.
			q := url.Values{"since": {fmt.Sprintf("%dm", int(now.Sub(d).Minutes())+1)}, "limit": {"5000"},
				"until": {fmt.Sprintf("%dm", max(int(now.Sub(d.Add(day)).Minutes())-1, 0))}}
			count := dayCount{day: d}
			if err := c.call(ctx, http.MethodGet, "/v1/alerts?"+q.Encode(), &count); err != nil {
				return err
			}
			mu.Lock()
			defer mu.Unlock()
			out[d] = count.n
			return nil
		})
	}
	err := g.Wait()
	// What was counted stays, also when another day did not answer.
	c.mu.Lock()
	c.days = out
	c.mu.Unlock()
	return out, err
}

// countOn is how many of the alerts are from the UTC day d.
func countOn(alerts []csAlert, d time.Time) (n int) {
	for _, a := range alerts {
		if a.CreatedAt.UTC().Truncate(24 * time.Hour).Equal(d) {
			n++
		}
	}
	return n
}

// CountPast counts what the detection caught on the days before, so nobody
// who opens the page waits for it.
func (c *CrowdSec) CountPast(ctx context.Context) error {
	_, err := c.caughtDays(ctx, caughtFor, time.Now(), nil)
	return err
}

// lift ends every ban of address; it says how many there were.
func (c *CrowdSec) lift(ctx context.Context, address string) (int, error) {
	var out struct {
		NbDeleted string `json:"nbDeleted"`
	}
	if err := c.call(ctx, http.MethodDelete, "/v1/decisions?"+url.Values{"ip": {address}}.Encode(), &out); err != nil {
		return 0, err
	}
	var n int
	_, _ = fmt.Sscan(out.NbDeleted, &n)
	return n, nil
}

// banReasons say in plain words what a scenario of the detection saw, by
// a word in its name; the first that matches.
var banReasons = []struct{ word, text string }{
	{"appsec", "sent a request that attacks a known weakness of web apps; the web firewall stopped it"},
	{"cve", "tried a known weakness of a web app"},
	{"vpatch", "tried a known weakness of a web app"},
	{"bf", "guessed passwords"},
	{"brute", "guessed passwords"},
	{"sensitive-files", "asked for secret files such as .env or backups"},
	{"backdoor", "looked for backdoors that earlier attacks leave"},
	{"admin-interface", "looked for admin pages"},
	{"wordpress", "looked for weaknesses of WordPress"},
	{"traversal", "tried to read files outside the website"},
	{"sqli", "tried to break into a database through a web form"},
	{"xss", "tried to plant scripts in pages"},
	{"bad-user-agent", "came as a known attack tool"},
	{"crawl", "crawled pages much faster than any person reads"},
	{"probing", "asked for many pages that do not exist, as a scan does"},
	{"scan", "scanned the cell for weaknesses"},
}

// banReason is a scenario in plain words.
func banReason(scenario string) string {
	if listUpdate(scenario) {
		return "attacked others before and is on the shared list of attackers"
	}
	for _, r := range banReasons {
		if strings.Contains(strings.ToLower(scenario), r.word) {
			return r.text
		}
	}
	return "acted as attackers do"
}

// banView is one address the ingress refuses.
type banView struct {
	Address string `json:"address"`
	// Reason is what it did, in plain words; Scenario the detection's name.
	Reason   string `json:"reason" said:"platform"`
	Scenario string `json:"scenario"`
	// Evidence is what it asked for: a few of its requests' paths and
	// addresses, as the ingress logged them.
	Evidence []string  `json:"evidence"`
	Requests int       `json:"requests"`
	Since    time.Time `json:"since"`
	Until    time.Time `json:"until"`
	// Shared: the address came from the community's list, not the cell's
	// own detection.
	Shared bool `json:"shared,omitempty"`
}

// bans are the active bans in alerts, the newest first, one per address.
func bans(alerts []csAlert) []banView {
	out := []banView{}
	seen := map[string]bool{}
	slices.SortFunc(alerts, func(a, b csAlert) int { return b.CreatedAt.Compare(a.CreatedAt) })
	for _, a := range alerts {
		for _, d := range a.Decisions {
			if d.Type != "ban" || seen[d.Value] {
				continue
			}
			left, err := time.ParseDuration(d.Duration)
			if err != nil || left <= 0 {
				continue
			}
			seen[d.Value] = true
			b := banView{Address: d.Value, Reason: banReason(a.Scenario), Scenario: a.Scenario, Evidence: evidence(a), Requests: a.EventsCount,
				Since: a.CreatedAt.UTC(), Until: time.Now().Add(left).UTC().Truncate(time.Second), Shared: d.Origin == "CAPI" || d.Origin == "lists"}
			out = append(out, b)
		}
	}
	return out
}

// evidence are up to five distinct requests of a, host and path.
func evidence(a csAlert) []string {
	out := []string{}
	for _, e := range a.Events {
		var host, path, status string
		for _, m := range e.Meta {
			switch m.Key {
			case "target_fqdn":
				host = m.Value
			case "http_path":
				path = m.Value
			case "http_status":
				status = m.Value
			}
		}
		if path == "" {
			continue
		}
		line := host + path
		if status != "" {
			line += " (" + status + ")"
		}
		if !slices.Contains(out, line) {
			out = append(out, line)
		}
		if len(out) == 5 {
			break
		}
	}
	return out
}

type bansView struct {
	// On is whether the ingress refuses what the detection caught.
	On   bool      `json:"on"`
	Bans []banView `json:"bans"`
}

// listBans are the addresses the ingress refuses now, with what each did.
func (s *Server) listBans(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	if s.CrowdSec == nil {
		return noDetection()
	}
	p, _, err := s.protection(r.Context())
	if err != nil {
		return err
	}
	alerts, err := s.CrowdSec.alerts(r.Context(), true)
	if err != nil {
		return detectionDown(err)
	}
	writeJSON(w, http.StatusOK, bansView{On: p.Bans, Bans: bans(alerts)})
	return nil
}

// liftBan lets an address in again at once; the detection bans it anew
// only for what it does from now on.
func (s *Server) liftBan(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	if s.CrowdSec == nil {
		return noDetection()
	}
	addr, err := netip.ParseAddr(r.PathValue("address"))
	if err != nil {
		return &Error{Status: http.StatusBadRequest, Code: "ban-address", Msg: "That is no address",
			Detail: fmt.Sprintf("%q is no IPv4 or IPv6 address.", r.PathValue("address")), Next: []Step{{Text: "Pick the address from the list of bans.", Operation: "listBans"}}}
	}
	n, err := s.CrowdSec.lift(r.Context(), addr.String())
	if err != nil {
		return detectionDown(err)
	}
	if n == 0 {
		return &Error{Status: http.StatusNotFound, Code: "ban-none", Msg: addr.String() + " is not banned",
			Detail: "The ingress lets it in already; a ban ends by itself after 4 hours.", Next: []Step{{Text: "See who is banned now.", Operation: "listBans"}}}
	}
	actionDetail(r.Context(), "lifted the ban of "+addr.String())
	writeJSON(w, http.StatusOK, map[string]any{"address": addr.String(), "lifted": true,
		"says": addr.String() + " reaches the cell again within 15 seconds. If it attacks again, the detection bans it again."})
	return nil
}

func noDetection() error {
	return &Error{Status: http.StatusConflict, Code: "detection-none", Msg: "This cell has no detection at its edge",
		Detail: "A cell on one computer for trying it out runs without it: it is not reachable from the internet."}
}

func detectionDown(err error) error {
	return &Error{Status: http.StatusServiceUnavailable, Code: "detection-down", Msg: "The detection does not answer",
		Detail: "The cell's detection at its edge (CrowdSec) did not answer. Bans that hold go on holding in the ingress.",
		Next:   []Step{{Text: "Try again in a minute; it may be starting."}}, Raw: err.Error()}
}
