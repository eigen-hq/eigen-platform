package mover

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/switchover"
)

// dates copies one person's calendars and address books from the mail
// server, where Vandelay put them, into the app of theirs that keeps them,
// over CalDAV and CardDAV (RFC 4791, RFC 6352). It remembers what it
// brought: an entry somebody deleted here does not come back, and one
// changed here is not overwritten.
func (m *Mover) dates(ctx context.Context, w *switchover.Work, e *switchover.Errand, a *apps) switchover.Part {
	p := switchover.Part{State: switchover.Done}
	d := &davCopy{http: m.HTTP, part: &p, quiet: e.Quiet, brought: map[string]string{},
		from: davPlace{base: m.Mail.String(), user: "admin", password: m.MailPassword},
		to:   davPlace{base: a.here, user: e.Key, password: a.own}}
	kept := filepath.Join(m.Dir, "dates", url.PathEscape(e.Key)+".json")
	if raw, err := os.ReadFile(kept); err == nil { //nolint:gosec // the mover's own file
		_ = json.Unmarshal(raw, &d.brought)
	}
	var errs []error
	for _, k := range davKinds {
		if err := m.patiently(ctx, func() error {
			before := p
			err := d.all(ctx, k, e.Mailbox+"@"+w.Domain)
			if err != nil {
				p = before
			}
			return err
		}); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", k.name, err))
		}
	}
	err := os.MkdirAll(filepath.Dir(kept), 0o700)
	if err == nil {
		raw, _ := json.Marshal(d.brought)
		err = os.WriteFile(kept, raw, 0o600)
	}
	if err := errors.Join(append(errs, err)...); err != nil {
		p.State, p.Raw = switchover.Failed, tail(err.Error())
	}
	return p
}

// patiently does something up to three times: an app that is busy just now
// answers a moment later. What it refuses, it refuses again.
func (m *Mover) patiently(ctx context.Context, do func() error) error {
	for try := 1; ; try++ {
		err := do()
		var no *davNo
		if err == nil || try == 3 || errors.As(err, &no) && no.status < 500 {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(m.every(time.Duration(try) * 20 * time.Second)):
		}
	}
}

// davKind is calendars or address books.
type davKind struct {
	name, wellKnown, space, source, kind, ext string
	// home is the place for them, of the two some apps name at once.
	home func(i davItem) string
	// count is where the part counts what arrived.
	count func(p *switchover.Part) *int64
}

var davKinds = []davKind{
	{name: "calendars", wellKnown: "/.well-known/caldav", space: "urn:ietf:params:xml:ns:caldav", source: "/dav/cal/", kind: "text/calendar", ext: ".ics",
		home:  func(i davItem) string { return i.calendars },
		count: func(p *switchover.Part) *int64 { return &p.Events }},
	{name: "contacts", wellKnown: "/.well-known/carddav", space: "urn:ietf:params:xml:ns:carddav", source: "/dav/card/", kind: "text/vcard", ext: ".vcf",
		home:  func(i davItem) string { return i.books },
		count: func(p *switchover.Part) *int64 { return &p.Contacts }},
}

type davPlace struct{ base, user, password string }

type davCopy struct {
	http     *http.Client
	from, to davPlace
	part     *switchover.Part
	// quiet is the app's own header against mails to guests, if it has one.
	quiet string
	// brought is the version of each entry as it was brought, by its path
	// at the source.
	brought map[string]string
}

// multistatus is what of a WebDAV answer the copy reads.
type multistatus struct {
	Responses []struct {
		Href string `xml:"DAV: href"`
		Prop []struct {
			Status string `xml:"DAV: status"`
			Prop   struct {
				Name      string  `xml:"DAV: displayname"`
				Tag       string  `xml:"DAV: getetag"`
				Principal davHref `xml:"DAV: current-user-principal"`
				Calendars davHref `xml:"urn:ietf:params:xml:ns:caldav calendar-home-set"`
				Books     davHref `xml:"urn:ietf:params:xml:ns:carddav addressbook-home-set"`
				Type      struct {
					Calendar *struct{} `xml:"urn:ietf:params:xml:ns:caldav calendar"`
					Book     *struct{} `xml:"urn:ietf:params:xml:ns:carddav addressbook"`
				} `xml:"DAV: resourcetype"`
			} `xml:"DAV: prop"`
		} `xml:"DAV: propstat"`
	} `xml:"DAV: response"`
}

type davHref struct {
	Href string `xml:"DAV: href"`
}

type davItem struct {
	path, name, tag  string
	collection       bool
	principal        string
	calendars, books string
}

func (d *davCopy) do(ctx context.Context, at davPlace, method, target string, header map[string]string, body []byte) (*http.Response, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, at.base+target, bytes.NewReader(body))
	if err != nil {
		return nil, nil, err
	}
	req.SetBasicAuth(at.user, at.password)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := d.http.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	return resp, raw, err
}

// list reads the properties of target and, with depth 1, of what is in it.
// A server that moved it is followed on its own address only.
func (d *davCopy) list(ctx context.Context, at davPlace, target, depth string) ([]davItem, error) {
	const ask = `<?xml version="1.0" encoding="utf-8"?><d:propfind xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav" xmlns:a="urn:ietf:params:xml:ns:carddav">` +
		`<d:prop><d:displayname/><d:resourcetype/><d:getetag/><d:current-user-principal/><c:calendar-home-set/><a:addressbook-home-set/></d:prop></d:propfind>`
	for range 4 {
		resp, raw, err := d.do(ctx, at, "PROPFIND", target, map[string]string{"Depth": depth, "Content-Type": "application/xml; charset=utf-8"}, []byte(ask))
		if err != nil {
			return nil, err
		}
		if to := resp.Header.Get("Location"); resp.StatusCode/100 == 3 && to != "" {
			u, err := url.Parse(to)
			if err != nil {
				return nil, err
			}
			target = u.EscapedPath()
			continue
		}
		if resp.StatusCode != http.StatusMultiStatus {
			return nil, &davNo{method: "PROPFIND", target: target, status: resp.StatusCode, said: tail(string(raw))}
		}
		var ms multistatus
		if err := xml.Unmarshal(raw, &ms); err != nil {
			return nil, fmt.Errorf("the answer for %s: %w", target, err)
		}
		var out []davItem
		for _, r := range ms.Responses {
			u, err := url.Parse(r.Href)
			if err != nil {
				return nil, err
			}
			i := davItem{path: u.EscapedPath()}
			for _, p := range r.Prop {
				if !strings.Contains(p.Status, " 200") {
					continue
				}
				i.name, i.tag, i.principal = p.Prop.Name, p.Prop.Tag, p.Prop.Principal.Href
				i.calendars, i.books = p.Prop.Calendars.Href, p.Prop.Books.Href
				i.collection = p.Prop.Type.Calendar != nil || p.Prop.Type.Book != nil
			}
			out = append(out, i)
		}
		return out, nil
	}
	return nil, fmt.Errorf("%s leads in circles", target)
}

type davNo struct {
	method, target string
	status         int
	said           string
}

func (e *davNo) Error() string {
	return fmt.Sprintf("%s %s: HTTP %d: %s", e.method, e.target, e.status, e.said)
}

// place is where the person's calendars or address books are in their app
// (RFC 6764).
func (d *davCopy) place(ctx context.Context, k davKind) (string, error) {
	at, err := d.list(ctx, d.to, k.wellKnown, "0")
	if err != nil {
		return "", err
	}
	if len(at) == 0 || at[0].principal == "" {
		return "", errors.New("the app names no account of the person")
	}
	at, err = d.list(ctx, d.to, at[0].principal, "0")
	if err != nil {
		return "", err
	}
	if len(at) == 0 || k.home(at[0]) == "" {
		return "", errors.New("the app names no place for them")
	}
	return k.home(at[0]), nil
}

func (d *davCopy) all(ctx context.Context, k davKind, address string) error {
	root := k.source + url.PathEscape(address) + "/"
	there, err := d.list(ctx, d.from, root, "1")
	if err != nil {
		return err
	}
	var home string
	for _, c := range there {
		if !c.collection {
			continue
		}
		// The server may name the account by an older address in its
		// answers, so the path is put together here.
		id := path.Base(strings.TrimSuffix(c.path, "/"))
		items, err := d.list(ctx, d.from, root+id+"/", "1")
		if err != nil {
			return err
		}
		var entries []davItem
		for _, i := range items {
			if !i.collection && i.tag != "" && !strings.HasSuffix(i.path, "/") {
				entries = append(entries, i)
			}
		}
		if len(entries) == 0 {
			continue // an empty one says nothing to anyone
		}
		if home == "" {
			if home, err = d.place(ctx, k); err != nil {
				return err
			}
		}
		to := strings.TrimSuffix(home, "/") + "/moved-" + id + "/"
		if err := d.ensure(ctx, k, to, c.name); err != nil {
			return err
		}
		for _, i := range entries {
			if err := d.one(ctx, k, root+id+"/"+path.Base(i.path), to, i.tag); err != nil {
				return err
			}
		}
	}
	return nil
}

// ensure makes the calendar or address book at to unless it is there.
func (d *davCopy) ensure(ctx context.Context, k davKind, to, name string) error {
	if d.brought[to] != "" {
		return nil // somebody who removed it here wants it gone
	}
	what, method, root := "<d:resourcetype><d:collection/><x:addressbook/></d:resourcetype>", "MKCOL", "d:mkcol"
	if k.name == "calendars" {
		what, method, root = "", "MKCALENDAR", "x:mkcalendar"
	}
	var title bytes.Buffer
	_ = xml.EscapeText(&title, []byte(name))
	body := fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?><%[1]s xmlns:d="DAV:" xmlns:x="%[2]s"><d:set><d:prop>%[3]s<d:displayname>%[4]s</d:displayname></d:prop></d:set></%[1]s>`, root, k.space, what, title.String())
	resp, raw, err := d.do(ctx, d.to, method, to, map[string]string{"Content-Type": "application/xml; charset=utf-8"}, []byte(body))
	if err != nil {
		return err
	}
	// 405: it is there already.
	if resp.StatusCode/100 != 2 && resp.StatusCode != http.StatusMethodNotAllowed {
		return &davNo{method: method, target: to, status: resp.StatusCode, said: tail(string(raw))}
	}
	d.brought[to] = "made"
	return nil
}

// one brings an entry, new or changed at the source since.
func (d *davCopy) one(ctx context.Context, k davKind, from, to, tag string) error {
	target := to + strings.TrimSuffix(path.Base(from), k.ext) + k.ext
	was, known := d.brought[target]
	old, mine, _ := strings.Cut(was, " ")
	n := k.count(d.part)
	if known && (old == tag || mine == "") {
		// Without its version here nobody can tell whether a person changed
		// it, so it is theirs.
		d.brought[target] = tag + " " + mine
		*n++
		return nil
	}
	resp, raw, err := d.do(ctx, d.from, http.MethodGet, from, nil, nil)
	if err != nil {
		return err
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil // gone since the list was read
	}
	if resp.StatusCode != http.StatusOK {
		return &davNo{method: "GET", target: from, status: resp.StatusCode, said: tail(string(raw))}
	}
	h := map[string]string{"Content-Type": k.kind + "; charset=utf-8"}
	if name, v, ok := strings.Cut(d.quiet, ":"); ok {
		h[strings.TrimSpace(name)] = strings.TrimSpace(v)
	} else if k.name == "calendars" {
		raw = quietly(raw)
	}
	if known {
		h["If-Match"] = mine
	} else {
		h["If-None-Match"] = "*"
	}
	resp, said, err := d.do(ctx, d.to, http.MethodPut, target, h, raw)
	if err != nil {
		return err
	}
	switch {
	case resp.StatusCode/100 == 2:
		mine = resp.Header.Get("Etag")
		if mine == "" { // it kept it in another form, and says so when asked
			if at, err := d.list(ctx, d.to, target, "0"); err == nil && len(at) == 1 {
				mine = at[0].tag
			}
		}
		d.brought[target] = tag + " " + mine
		*n++
	case resp.StatusCode == http.StatusPreconditionFailed, known && resp.StatusCode == http.StatusNotFound:
		// It is theirs by now: changed, removed or put there by them.
		d.brought[target] = tag + " " + mine
		*n++
	case resp.StatusCode == http.StatusUnauthorized, resp.StatusCode == http.StatusForbidden, resp.StatusCode >= 500:
		return &davNo{method: "PUT", target: target, status: resp.StatusCode, said: tail(string(said))}
	default:
		// The app takes this one entry in no form; the rest goes on.
		d.part.LeftOver++
		if len(d.part.Left) < maxLeft {
			d.part.Left = append(d.part.Left, summary(raw))
		}
	}
	return nil
}

// summary is what people call an entry.
func summary(raw []byte) string {
	for line := range strings.Lines(string(raw)) {
		for _, k := range []string{"SUMMARY", "FN"} {
			if v, ok := strings.CutPrefix(line, k); ok {
				if _, v, ok = strings.Cut(v, ":"); ok {
					return strings.TrimSpace(v)
				}
			}
		}
	}
	return "an entry without a name"
}

// attendee is a guest's line of an event, folded lines aside: the name and
// what is said of them before the first colon outside quotes.
var attendee = regexp.MustCompile(`(?m)^(ATTENDEE)((?:;|:))`)

// quietly marks an event's guests so that no calendar server writes to them
// about it (RFC 6638, 7.1): they were asked long ago, from elsewhere.
func quietly(ics []byte) []byte {
	return attendee.ReplaceAll(ics, []byte("$1;SCHEDULE-AGENT=NONE$2"))
}
