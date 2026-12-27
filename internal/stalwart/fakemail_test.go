package stalwart

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// fakeMail is a mail server that keeps mail: the objects of fakeServer, and
// for each account its folders and messages. As the real one, it takes an
// address, a name or an alias, only once.
type fakeMail struct {
	t       *testing.T
	objects map[string][]map[string]any
	folders map[string][]*fakeFolder // by account id
	blobs   map[string][]byte
	n       int
	// on runs before a call of the method; false refuses the call.
	on func(method, account string) bool
	c  *Client
}

type fakeFolder struct {
	id, name, role string
	messages       []fakeMessage
}

type fakeMessage struct {
	id, received string
	raw          []byte
	keywords     map[string]bool
}

func newFakeMail(t *testing.T) *fakeMail {
	f := &fakeMail{t: t, objects: settled(t), folders: map[string][]*fakeFolder{}, blobs: map[string][]byte{}}
	inner := fakeServer(f.objects, func() bool { return true })
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { f.serve(w, r, inner.Config.Handler) }))
	t.Cleanup(func() { srv.Close(); inner.Close() })
	f.c = &Client{URL: srv.URL, Password: "pw", Domain: "example.org", HTTP: srv.Client(), settled: true}
	return f
}

func (f *fakeMail) id(kind string) string { f.n++; return kind + strconv.Itoa(f.n) }

// deliver is mail from outside to name@example.org; false: refused.
func (f *fakeMail) deliver(name, subject string) bool {
	for _, a := range f.objects["Account"] {
		if slices.Contains(addressesOf(a), name) {
			f.put(a["id"].(string), "inbox", subject)
			return true
		}
	}
	return false
}

// put lays a message into the account's folder of that role or name.
func (f *fakeMail) put(account, folder, subject string) {
	for _, d := range f.boxes(account) {
		if d.role == folder || d.name == folder {
			raw := []byte("Subject: " + subject + "\r\n\r\nbody\r\n")
			id := f.id("m")
			f.blobs[id] = raw
			d.messages = append(d.messages, fakeMessage{id: id, raw: raw, received: "2026-12-01T08:00:00Z", keywords: map[string]bool{"$seen": true}})
			return
		}
	}
	f.t.Fatalf("no folder %s in %s", folder, account)
}

// boxes are the account's folders, an inbox from the start.
func (f *fakeMail) boxes(account string) []*fakeFolder {
	if len(f.folders[account]) == 0 {
		f.folders[account] = []*fakeFolder{{id: f.id("f"), name: "Inbox", role: "inbox"}}
	}
	return f.folders[account]
}

// account is the account that gets the mail to name, nil without one.
func (f *fakeMail) account(name string) map[string]any {
	for _, a := range f.objects["Account"] {
		if slices.Contains(addressesOf(a), name) {
			return a
		}
	}
	return nil
}

// holds are the subjects of all mail in the accounts of the type, sorted.
func (f *fakeMail) holds(typ string) []string {
	out := []string{}
	for _, a := range f.objects["Account"] {
		if a["@type"] != typ {
			continue
		}
		for _, d := range f.boxes(a["id"].(string)) {
			for _, m := range d.messages {
				s, _, _ := strings.Cut(strings.TrimPrefix(string(m.raw), "Subject: "), "\r\n")
				out = append(out, d.name+"/"+s)
			}
		}
	}
	slices.Sort(out)
	return out
}

func addressesOf(a map[string]any) []string {
	name, _ := a["name"].(string)
	out := []string{name}
	raw, _ := json.Marshal(a["aliases"])
	var as map[string]alias
	_ = json.Unmarshal(raw, &as)
	for _, x := range as {
		out = append(out, x.Name)
	}
	return out
}

func (f *fakeMail) serve(w http.ResponseWriter, r *http.Request, inner http.Handler) {
	body, _ := io.ReadAll(r.Body)
	switch {
	case r.URL.Path == "/jmap/session":
		_, _ = io.WriteString(w, `{"downloadUrl":"https://x/jmap/download/{accountId}/{blobId}/{name}","uploadUrl":"https://x/jmap/upload/{accountId}/"}`)
		return
	case strings.HasPrefix(r.URL.Path, "/jmap/download/"):
		_, _ = w.Write(f.blobs[strings.Split(r.URL.Path, "/")[4]])
		return
	case strings.HasPrefix(r.URL.Path, "/jmap/upload/"):
		id := f.id("m")
		f.blobs[id] = body
		_, _ = fmt.Fprintf(w, `{"blobId":%q}`, id)
		return
	}
	var req struct{ MethodCalls [][3]json.RawMessage }
	_ = json.Unmarshal(body, &req)
	var method string
	var args struct {
		AccountID      string
		IDs            []string
		Position       int
		Limit          int
		Filter         struct{ InMailbox string }
		Create, Update map[string]map[string]any
		Destroy        []string
		Emails         map[string]struct {
			BlobID     string
			MailboxIDs map[string]bool
			Keywords   map[string]bool
			ReceivedAt string
		}
	}
	_ = json.Unmarshal(req.MethodCalls[0][0], &method)
	if err := json.Unmarshal(req.MethodCalls[0][1], &args); err != nil {
		f.t.Error(err)
	}
	about := args.AccountID
	for id := range args.Update {
		about = id
	}
	for _, id := range args.Destroy {
		about = id
	}
	answer := func(a any) {
		out, _ := json.Marshal(map[string]any{"methodResponses": []any{[]any{method, a, "0"}}})
		_, _ = w.Write(out)
	}
	if f.on != nil && !f.on(method, about) {
		method = "error"
		answer(map[string]any{"type": "serverFail"})
		return
	}
	switch method {
	case "Mailbox/get":
		list := []any{}
		for _, d := range f.boxes(args.AccountID) {
			list = append(list, map[string]any{"id": d.id, "name": d.name, "role": d.role, "totalEmails": len(d.messages)})
		}
		answer(map[string]any{"list": list})
	case "Mailbox/set":
		d := &fakeFolder{id: f.id("f"), name: args.Create["f"]["name"].(string)}
		f.folders[args.AccountID] = append(f.boxes(args.AccountID), d)
		answer(map[string]any{"created": map[string]any{"f": map[string]any{"id": d.id}}})
	case "Email/query":
		ids := []string{}
		for _, d := range f.boxes(args.AccountID) {
			if d.id == args.Filter.InMailbox {
				for _, m := range d.messages {
					ids = append(ids, m.id)
				}
			}
		}
		from := min(args.Position, len(ids))
		answer(map[string]any{"ids": ids[from:min(from+args.Limit, len(ids))], "total": len(ids)})
	case "Email/get":
		list := []any{}
		for _, d := range f.boxes(args.AccountID) {
			for _, m := range d.messages {
				if slices.Contains(args.IDs, m.id) {
					list = append(list, map[string]any{"id": m.id, "blobId": m.id, "size": len(m.raw), "receivedAt": m.received, "keywords": m.keywords})
				}
			}
		}
		answer(map[string]any{"list": list})
	case "Email/import":
		e := args.Emails["m"]
		for _, d := range f.boxes(args.AccountID) {
			if e.MailboxIDs[d.id] {
				d.messages = append(d.messages, fakeMessage{id: f.id("m"), raw: f.blobs[e.BlobID], received: e.ReceivedAt, keywords: e.Keywords})
			}
		}
		answer(map[string]any{"created": map[string]any{"m": map[string]any{"id": "e"}}})
	case "x:Account/set":
		for id, change := range args.Update {
			if f.taken(id, change) {
				answer(map[string]any{"notUpdated": map[string]any{id: map[string]any{"type": "primaryKeyViolation"}}})
				return
			}
		}
		for k, o := range args.Create {
			if f.taken("", o) {
				answer(map[string]any{"notCreated": map[string]any{k: map[string]any{"type": "primaryKeyViolation"}}})
				return
			}
		}
		fallthrough
	default:
		for _, a := range f.objects["Account"] {
			a["emailAddress"] = a["name"].(string) + "@example.org"
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		inner.ServeHTTP(w, r)
	}
}

func (f *fakeMail) taken(id string, change map[string]any) bool {
	return slices.ContainsFunc(f.objects["Account"], func(a map[string]any) bool {
		return a["id"] != id && slices.ContainsFunc(addressesOf(change), func(n string) bool { return n != "" && slices.Contains(addressesOf(a), n) })
	})
}
