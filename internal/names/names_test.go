package names

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeDNS map[string][]string

// slowDNS holds the answer of the first read of a record until release is
// closed: the reader goes on with what it read.
type slowDNS struct {
	fakeDNS
	hold    string
	release chan struct{}
	once    sync.Once
}

func (d *slowDNS) Get(ctx context.Context, name, typ string) ([]string, error) {
	v, err := d.fakeDNS.Get(ctx, name, typ)
	if name+" "+typ == d.hold {
		d.once.Do(func() { <-d.release })
	}
	return v, err
}

func (f fakeDNS) Get(_ context.Context, name, typ string) ([]string, error) {
	return f[name+" "+typ], nil
}
func (f fakeDNS) Set(_ context.Context, _, name, typ string, v []string, _ int) error {
	f[name+" "+typ] = slices.Clone(v)
	return nil
}
func (f fakeDNS) Delete(_ context.Context, name, typ string) error {
	delete(f, name+" "+typ)
	return nil
}
func (f fakeDNS) All(_ context.Context, typ string) (map[string][]string, error) {
	out := map[string][]string{}
	for k, v := range f {
		if n, t, _ := strings.Cut(k, " "); t == typ {
			out[n] = v
		}
	}
	return out, nil
}

func call(t *testing.T, h http.Handler, method, path string, header map[string]string, body any) (int, map[string]string) {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(method, path, bytes.NewReader(b))
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	out := map[string]string{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestCells(t *testing.T) {
	dns := fakeDNS{}
	s := &Server{Zone: "cells.test", Keys: []string{"reg-key"}, Secret: []byte("s"), DNS: dns}
	h := s.Handler()
	reg := func(key, name, addr string) (int, map[string]string) {
		return call(t, h, "POST", "/v0/cells", map[string]string{"Authorization": "Bearer " + key}, map[string]string{"name": name, "address": addr})
	}
	if code, _ := reg("wrong", "acme", "10.0.0.5"); code != 401 {
		t.Errorf("without key: %d", code)
	}
	for _, bad := range [][2]string{{"Acme", "10.0.0.5"}, {"a.b", "10.0.0.5"}, {"acme", "127.0.0.1"}, {"acme", "::1"}, {"acme", "x"}} {
		if code, _ := reg("reg-key", bad[0], bad[1]); code != 400 {
			t.Errorf("register %v: %d", bad, code)
		}
	}
	code, a := reg("reg-key", "acme", "10.0.0.5")
	if code != 201 || !labelRe.MatchString(a["label"]) || !strings.HasPrefix(a["label"], "acme-") || a["domain"] != a["label"]+".cells.test" || a["token"] != s.Token(a["label"]) {
		t.Fatalf("register: %d %v", code, a)
	}
	if !slices.Equal(dns[a["label"]+" A"], []string{"10.0.0.5"}) || !slices.Equal(dns["*."+a["label"]+" A"], []string{"10.0.0.5"}) {
		t.Errorf("records %v", dns)
	}
	_, b := reg("reg-key", "acme", "10.0.0.6")

	// A cell moves and answers challenges with its own token only.
	auth := func(label, token string) map[string]string {
		return map[string]string{"Authorization": "Bearer " + token}
	}
	if code, _ := call(t, h, "PUT", "/v0/cells/"+a["label"], auth(a["label"], b["token"]), map[string]string{"address": "10.0.0.7"}); code != 401 {
		t.Errorf("move with another cell's token: %d", code)
	}
	if code, _ := call(t, h, "PUT", "/v0/cells/"+a["label"], auth(a["label"], a["token"]), map[string]string{"address": "10.0.0.7"}); code != 200 || dns["*."+a["label"]+" A"][0] != "10.0.0.7" {
		t.Errorf("move: %d %v", code, dns)
	}
	acme := func(label, token, sub, txt string) int {
		code, _ := call(t, h, "POST", "/update", map[string]string{"X-Api-User": label, "X-Api-Key": token}, map[string]string{"subdomain": sub, "txt": txt})
		return code
	}
	digest := func(c string) string { return strings.Repeat(c, 43) }
	if code := acme(a["label"], b["token"], "forgejo", digest("a")); code != 401 {
		t.Errorf("challenge with another cell's token: %d", code)
	}
	for _, sub := range []string{"../x", "a/b", "A", "a..b", "a.b", "-a"} {
		if code := acme(a["label"], a["token"], sub, digest("a")); code != 400 {
			t.Errorf("challenge for %q: %d", sub, code)
		}
	}
	if code := acme(a["label"], a["token"], "forgejo", "short"); code != 400 {
		t.Errorf("challenge with a bad digest: %d", code)
	}
	for _, c := range []string{"a", "b", "c"} {
		if code := acme(a["label"], a["token"], "forgejo", digest(c)); code != 200 {
			t.Errorf("challenge %s: %d", c, code)
		}
	}
	if got := dns["_acme-challenge.forgejo."+a["label"]+" TXT"]; !slices.Equal(got, []string{`"` + digest("c") + `"`}) {
		t.Errorf("the newest challenge replaces the one before: %v", got)
	}
	if code := acme(a["label"], a["token"], "forgejo", digest("c")); code != 200 {
		t.Errorf("repeated challenge: %d", code)
	}
	if got := dns["_acme-challenge.forgejo."+a["label"]+" TXT"]; !slices.Equal(got, []string{`"` + digest("c") + `"`}) {
		t.Errorf("a repeated challenge keeps one value: %v", got)
	}
	// The challenge makes forgejo.<label> a node the wildcard no longer
	// answers (RFC 4592): it has its own address, also after a move.
	if got := dns["forgejo."+a["label"]+" A"]; !slices.Equal(got, []string{"10.0.0.7"}) {
		t.Errorf("challenged host keeps its address: %v", got)
	}
	if code, _ := call(t, h, "PUT", "/v0/cells/"+a["label"], auth(a["label"], a["token"]), map[string]string{"address": "10.0.0.8"}); code != 200 {
		t.Fatalf("second move: %d", code)
	}
	for _, n := range []string{a["label"], "*." + a["label"], "forgejo." + a["label"]} {
		if got := dns[n+" A"]; !slices.Equal(got, []string{"10.0.0.8"}) {
			t.Errorf("%s after the move: %v", n, got)
		}
	}
	if got := dns[b["label"]+" A"]; !slices.Equal(got, []string{"10.0.0.6"}) {
		t.Errorf("the other cell stays: %v", got)
	}
	if code := acme(a["label"], a["token"], "", digest("d")); code != 200 || dns["_acme-challenge."+a["label"]+" TXT"] == nil {
		t.Errorf("challenge for the cell domain: %d", code)
	}

	// IPv6 (E-435): AAAA records beside the A records while the cell
	// has an address, gone once it has none.
	for _, bad := range []string{"10.0.0.9", "::1", "fe80::1", "::ffff:10.0.0.9", "ff02::1", "x"} {
		if code, _ := call(t, h, "PUT", "/v0/cells/"+a["label"], auth(a["label"], a["token"]), map[string]string{"address": "10.0.0.8", "address6": bad}); code != 400 {
			t.Errorf("move to IPv6 %q: %d", bad, code)
		}
	}
	if code, _ := call(t, h, "PUT", "/v0/cells/"+a["label"], auth(a["label"], a["token"]), map[string]string{"address": "10.0.0.8", "address6": "2001:db8::8"}); code != 200 {
		t.Fatalf("move with IPv6: %d", code)
	}
	for _, n := range []string{a["label"], "*." + a["label"], "forgejo." + a["label"]} {
		if got := dns[n+" AAAA"]; !slices.Equal(got, []string{"2001:db8::8"}) {
			t.Errorf("%s AAAA: %v", n, got)
		}
	}
	if code := acme(a["label"], a["token"], "wiki", digest("e")); code != 200 || !slices.Equal(dns["wiki."+a["label"]+" AAAA"], []string{"2001:db8::8"}) {
		t.Errorf("a challenged host gets the AAAA record too: %d %v", code, dns["wiki."+a["label"]+" AAAA"])
	}
	if code, _ := call(t, h, "PUT", "/v0/cells/"+a["label"], auth(a["label"], a["token"]), map[string]string{"address": "10.0.0.8"}); code != 200 {
		t.Fatalf("move without IPv6: %d", code)
	}
	for _, n := range []string{a["label"], "*." + a["label"], "forgejo." + a["label"], "wiki." + a["label"]} {
		if got, ok := dns[n+" AAAA"]; ok {
			t.Errorf("%s keeps AAAA %v", n, got)
		}
	}
}

// A cell the zone lost gets its names again when it tells its address, with
// its own token only (E-449).
func TestLostCell(t *testing.T) {
	dns := fakeDNS{}
	s := &Server{Zone: "cells.test", Secret: []byte("s"), DNS: dns, Now: func() time.Time { return time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC) }}
	move := func(token string) int {
		code, _ := call(t, s.Handler(), "PUT", "/v0/cells/lost-abc123", map[string]string{"Authorization": "Bearer " + token}, map[string]string{"address": "10.0.0.5"})
		return code
	}
	if code := move(s.Token("other-abc123")); code != 401 || len(dns) != 0 {
		t.Errorf("another cell's token: %d %v", code, dns)
	}
	want := fakeDNS{"lost-abc123 A": {"10.0.0.5"}, "*.lost-abc123 A": {"10.0.0.5"}, "_cell.lost-abc123 TXT": {`"2026-12-11T12:00:00Z"`}}
	if code := move(s.Token("lost-abc123")); code != 200 || !maps.EqualFunc(dns, want, slices.Equal) {
		t.Errorf("a lost cell: %d %v", code, dns)
	}
}

// Cells silent for 30 days lose their names and get them again when they are
// back; a blocked one loses them at once and for good. The markers stay, so
// no copy of the zone brings the names back. While nobody gets through, no
// cell counts as gone (E-453).
func TestSweep(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	dns := fakeDNS{"ns1 A": {"192.0.2.1"}, " NS": {"ns1.cells.test."}}
	s := &Server{Zone: "cells.test", Secret: []byte("s"), DNS: dns, Now: func() time.Time { return now }}
	tell := func(label string, want int) {
		t.Helper()
		if code, body := call(t, s.Handler(), "PUT", "/v0/cells/"+label, map[string]string{"Authorization": "Bearer " + s.Token(label)},
			map[string]string{"address": "10.0.0.5", "address6": "2001:db8::5"}); code != want {
			t.Fatalf("%s: %d %v", label, code, body)
		}
	}
	holds := func(why string, want ...string) {
		t.Helper()
		if err := s.Sweep(ctx); err != nil {
			t.Fatal(err)
		}
		var got []string
		for k := range dns {
			if n, typ, _ := strings.Cut(k, " "); typ == "A" && !strings.HasPrefix(n, "*.") || typ == "AAAA" && dns[n+" A"] == nil || strings.HasPrefix(n, "_acme") {
				got = append(got, n)
			}
		}
		if slices.Sort(got); !slices.Equal(got, append(want, "ns1")) {
			t.Errorf("%s: %v, want %v and ns1", why, got, want)
		}
	}
	for _, l := range []string{"away-aaaaaa", "bad-bbbbbb", "here-cccccc"} {
		tell(l, 200)
	}
	if code, _ := call(t, s.Handler(), "POST", "/update", map[string]string{"X-Api-User": "away-aaaaaa", "X-Api-Key": s.Token("away-aaaaaa")},
		map[string]string{"txt": strings.Repeat("a", 43)}); code != 200 {
		t.Fatal(code)
	}
	now = now.Add(31 * 24 * time.Hour)
	holds("nobody got through", "_acme-challenge.away-aaaaaa", "away-aaaaaa", "bad-bbbbbb", "here-cccccc")
	tell("here-cccccc", 200)
	tell("bad-bbbbbb", 200)
	holds("one is gone", "bad-bbbbbb", "here-cccccc")
	if dns["_cell.away-aaaaaa TXT"] == nil {
		t.Error("the gone cell's marker went too")
	}
	tell("away-aaaaaa", 200)
	holds("it is back", "away-aaaaaa", "bad-bbbbbb", "here-cccccc")

	s.Blocked = []string{"bad-bbbbbb"}
	holds("one is blocked", "away-aaaaaa", "here-cccccc")
	tell("bad-bbbbbb", 403)
	if code, _ := call(t, s.Handler(), "POST", "/update", map[string]string{"X-Api-User": "bad-bbbbbb", "X-Api-Key": s.Token("bad-bbbbbb")},
		map[string]string{"txt": strings.Repeat("a", 43)}); code != 403 {
		t.Errorf("a challenge of a blocked cell: %d", code)
	}
	if dns["_cell.bad-bbbbbb TXT"] == nil {
		t.Error("the blocked cell's marker went too")
	}

	// Without a marker its time starts now.
	delete(dns, "_cell.away-aaaaaa TXT")
	holds("no marker", "away-aaaaaa", "here-cccccc")
	if got := dns["_cell.away-aaaaaa TXT"]; len(got) != 1 || got[0] != `"`+now.Format(time.RFC3339)+`"` {
		t.Errorf("new marker: %v", got)
	}
}

// A cell behind a router asks which address the internet sees it at; only
// the ingress says so.
func TestSeenAddress(t *testing.T) {
	h := (&Server{}).Handler()
	if code, got := call(t, h, "GET", "/v0/address", map[string]string{"X-Real-Ip": "::ffff:192.0.2.7"}, nil); code != 200 || got["address"] != "192.0.2.7" {
		t.Errorf("%d %v", code, got)
	}
	if code, _ := call(t, h, "GET", "/v0/address", nil, nil); code != 502 {
		t.Errorf("without the ingress: %d", code)
	}
}

// A move while a challenge reads the cell's address must win: the host ends
// on the new address.
func TestMoveDuringChallenge(t *testing.T) {
	dns := &slowDNS{fakeDNS: fakeDNS{}, release: make(chan struct{})}
	s := &Server{Zone: "cells.test", Keys: []string{"k"}, Secret: []byte("s"), DNS: dns}
	h := s.Handler()
	_, a := call(t, h, "POST", "/v0/cells", map[string]string{"Authorization": "Bearer k"}, map[string]string{"name": "acme", "address": "10.0.0.5"})
	label := a["label"]
	dns.hold = label + " A"
	challenged := make(chan int)
	go func() {
		code, _ := call(t, h, "POST", "/update", map[string]string{"X-Api-User": label, "X-Api-Key": a["token"]},
			map[string]string{"subdomain": "forgejo", "txt": strings.Repeat("a", 43)})
		challenged <- code
	}()
	moved := make(chan int)
	go func() {
		time.Sleep(20 * time.Millisecond) // the challenge holds its read
		code, _ := call(t, h, "PUT", "/v0/cells/"+label, map[string]string{"Authorization": "Bearer " + a["token"]}, map[string]string{"address": "10.0.0.9"})
		moved <- code
	}()
	time.Sleep(60 * time.Millisecond) // the move ran, or waits for the challenge
	close(dns.release)
	if c, m := <-challenged, <-moved; c != 200 || m != 200 {
		t.Fatalf("challenge %d, move %d", c, m)
	}
	if got := dns.fakeDNS["forgejo."+label+" A"]; !slices.Equal(got, []string{"10.0.0.9"}) {
		t.Errorf("host after the race: %v", got)
	}
}

// A cell that moved leaves its name to the new server, however often the old
// one tells its address; without a time it takes the name back (E-632).
func TestHandover(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	dns := fakeDNS{}
	s := &Server{Zone: "cells.test", Keys: []string{"k"}, Secret: []byte("s"), DNS: dns, Now: func() time.Time { return now }}
	h := s.Handler()
	_, a := call(t, h, "POST", "/v0/cells", map[string]string{"Authorization": "Bearer k"}, map[string]string{"name": "acme", "address": "192.0.2.5"})
	label := a["label"]
	tell := func(addr, last string, want int) string {
		t.Helper()
		body := map[string]string{"address": addr}
		if last != "" {
			body["last"] = last
		}
		now = now.Add(time.Hour)
		code, r := call(t, h, "PUT", "/v0/cells/"+label, map[string]string{"Authorization": "Bearer " + a["token"]}, body)
		if code != want {
			t.Fatalf("%s, last %q: %d %v, want %d", addr, last, code, r, want)
		}
		return r["at"]
	}
	points := func(addr string) {
		t.Helper()
		for _, name := range []string{label, "*." + label} {
			if got := dns[name+" A"]; !slices.Equal(got, []string{addr}) {
				t.Errorf("%s: %v, want %s", name, got, addr)
			}
		}
	}

	old := tell("192.0.2.5", a["at"], 200)
	old = tell("192.0.2.6", old, 200) // the same server on a new address
	moved := tell("198.51.100.9", "", 200)
	for range 2 {
		if since := tell("192.0.2.6", old, 409); since != moved {
			t.Errorf("held since %s, want %s", since, moved)
		}
		points("198.51.100.9")
	}
	moved = tell("198.51.100.9", moved, 200)
	moved = tell("198.51.100.10", moved, 200) // the new server's address changes too
	points("198.51.100.10")

	back := tell("192.0.2.6", "", 200) // they stay after all
	points("192.0.2.6")
	if since := tell("198.51.100.10", moved, 409); since != back {
		t.Errorf("held since %s, want %s", since, back)
	}
	tell("192.0.2.6", "yesterday", 400)

	clear(dns) // the zone was lost: whoever tells first has the name again
	tell("192.0.2.6", old, 200)
	points("192.0.2.6")
}

// A cell that stalls its request body must not hold up the other cells.
func TestStalledBody(t *testing.T) {
	s := &Server{Zone: "cells.test", Keys: []string{"k"}, Secret: []byte("s"), DNS: fakeDNS{}}
	h := s.Handler()
	pr, pw := io.Pipe()
	req := httptest.NewRequest("POST", "/update", pr)
	req.Header.Set("X-Api-User", "a-aaaaaa")
	req.Header.Set("X-Api-Key", s.Token("a-aaaaaa"))
	stalled := make(chan struct{})
	go func() {
		h.ServeHTTP(httptest.NewRecorder(), req)
		close(stalled)
	}()
	if _, err := pw.Write([]byte("{")); err != nil { // returns once the handler reads the body
		t.Fatal(err)
	}
	other := make(chan int)
	go func() {
		code, _ := call(t, h, "POST", "/update", map[string]string{"X-Api-User": "b-bbbbbb", "X-Api-Key": s.Token("b-bbbbbb")},
			map[string]string{"txt": strings.Repeat("a", 43)})
		other <- code
	}()
	select {
	case code := <-other:
		if code != 200 {
			t.Errorf("the other cell's challenge: %d", code)
		}
	case <-time.After(2 * time.Second):
		t.Error("the other cell's challenge waits for the stalled body")
		pw.CloseWithError(io.ErrUnexpectedEOF)
		<-other
	}
	pw.CloseWithError(io.ErrUnexpectedEOF)
	<-stalled
}

func TestNameservers(t *testing.T) {
	if _, err := ParseNameservers("ns1=2001:db8::1"); err == nil {
		t.Error("an IPv6 address as the IPv4 one was taken")
	}
	if _, err := ParseNameservers("ns1=192.0.2.1,192.0.2.2"); err == nil {
		t.Error("an IPv4 address as the IPv6 one was taken")
	}
	if _, err := ParseNameservers(" "); err == nil {
		t.Error("no nameserver was taken")
	}
	for _, bad := range []string{"ns3", "192.0.2.9", "ns1.example.net.", "-a.example.net"} {
		if _, err := ParseNameservers(bad); err == nil {
			t.Errorf("%q was taken as an outside nameserver", bad)
		}
	}
	ns, err := ParseNameservers("ns1=192.0.2.1,2001:db8::1 ns2=198.51.100.2 ns5.copies.example")
	if err != nil {
		t.Fatal(err)
	}
	d := fakeDNS{"ns2 AAAA": {"2001:db8::9"}}
	s := &Server{Zone: "cells.test", DNS: d}
	if err := s.Nameservers(context.Background(), ns); err != nil {
		t.Fatal(err)
	}
	want := fakeDNS{" NS": {"ns1.cells.test.", "ns2.cells.test.", "ns5.copies.example."}, "ns1 A": {"192.0.2.1"}, "ns1 AAAA": {"2001:db8::1"}, "ns2 A": {"198.51.100.2"}}
	if !maps.EqualFunc(d, want, slices.Equal) {
		t.Errorf("records: %v, want %v", d, want)
	}
}
