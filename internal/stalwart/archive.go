package stalwart

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// A person's mail, read and written over JMAP (RFC 8620 and 8621) as the
// server's admin, who acts on any account by its id (Stalwart's
// impersonate permission): an export writes each folder as an mbox, a move
// reads them back (E-507, E-508).

var mailUsing = []string{"urn:ietf:params:jmap:core", "urn:ietf:params:jmap:mail"}

// Folder is one mail folder of an account.
type Folder struct {
	ID string
	// Path is the folder's name with its parents', joined by "/".
	Path  string
	Role  string
	Total int64
}

// Message is what an mbox keeps of a message beside its text.
type Message struct {
	Received time.Time
	// Keywords are its JMAP keywords: $seen, $answered, $flagged, $draft.
	Keywords []string
}

// AccountID is the id of the mailbox name's account, by which the admin
// reaches its mail.
func (c *Client) AccountID(ctx context.Context, name string) (string, error) {
	a, err := c.account(ctx, name)
	return a.ID, err
}

// Folders lists the mail folders of an account.
func (c *Client) Folders(ctx context.Context, accountID string) ([]Folder, error) {
	var r struct {
		List []struct {
			ID       string  `json:"id"`
			Name     string  `json:"name"`
			ParentID *string `json:"parentId"`
			Role     *string `json:"role"`
			Total    int64   `json:"totalEmails"`
		} `json:"list"`
	}
	if err := c.callWith(ctx, mailUsing, "Mailbox/get", map[string]any{"accountId": accountID, "ids": nil}, &r); err != nil {
		return nil, err
	}
	byID := map[string]int{}
	for i, m := range r.List {
		byID[m.ID] = i
	}
	path := func(i int) string {
		parts := []string{}
		for seen := 0; i >= 0 && seen < 32; seen++ {
			m := r.List[i]
			parts = append([]string{m.Name}, parts...)
			if m.ParentID == nil {
				break
			}
			j, ok := byID[*m.ParentID]
			if !ok {
				break
			}
			i = j
		}
		return strings.Join(parts, "/")
	}
	out := make([]Folder, 0, len(r.List))
	for i, m := range r.List {
		f := Folder{ID: m.ID, Path: path(i), Total: m.Total}
		if m.Role != nil {
			f.Role = *m.Role
		}
		out = append(out, f)
	}
	slices.SortFunc(out, func(a, b Folder) int { return strings.Compare(a.Path, b.Path) })
	return out, nil
}

// stored is a message as the server lists it, without its text.
type stored struct {
	BlobID   string          `json:"blobId"`
	Keywords map[string]bool `json:"keywords"`
	Received time.Time       `json:"receivedAt"`
	Size     int             `json:"size"`
}

func (e stored) message() Message {
	m := Message{Received: e.Received}
	for k, on := range e.Keywords {
		if on {
			m.Keywords = append(m.Keywords, k)
		}
	}
	slices.Sort(m.Keywords)
	return m
}

// messageIDs are the ids of a folder's messages, oldest first. People use
// the folder meanwhile: a message that goes moves all after it up by one, so
// each page starts with the last one of the page before, and where that is
// another, the page before is read again.
func (c *Client) messageIDs(ctx context.Context, accountID, folderID string) ([]string, error) {
	const page = 500
	var ids []string
	seen := map[string]bool{}
	for pos := 0; ; {
		var q struct {
			IDs   []string `json:"ids"`
			Total int      `json:"total"`
		}
		if err := c.callWith(ctx, mailUsing, "Email/query", map[string]any{"accountId": accountID, "filter": map[string]any{"inMailbox": folderID},
			"sort": []any{map[string]any{"property": "receivedAt", "isAscending": true}}, "position": pos, "limit": page, "calculateTotal": true}, &q); err != nil {
			return nil, err
		}
		if pos > 0 && (len(q.IDs) == 0 || !seen[q.IDs[0]]) {
			pos = max(0, pos-page)
			continue
		}
		for _, id := range q.IDs {
			if !seen[id] {
				seen[id], ids = true, append(ids, id)
			}
		}
		if len(q.IDs) == 0 || pos+len(q.IDs) >= q.Total {
			return ids, nil
		}
		pos += max(1, len(q.IDs)-1)
	}
}

// eachStored hands fn every message of a folder, oldest first, as the
// server lists it.
func (c *Client) eachStored(ctx context.Context, accountID, folderID string, fn func(stored) error) error {
	ids, err := c.messageIDs(ctx, accountID, folderID)
	if err != nil {
		return err
	}
	for some := range slices.Chunk(ids, 200) {
		var g struct {
			List []stored `json:"list"`
		}
		if err := c.callWith(ctx, mailUsing, "Email/get", map[string]any{"accountId": accountID, "ids": some,
			"properties": []string{"blobId", "keywords", "receivedAt", "size"}}, &g); err != nil {
			return err
		}
		for _, e := range g.List {
			if err := fn(e); err != nil {
				return err
			}
		}
	}
	return nil
}

// EachMessage hands fn every message of a folder, oldest first, with its
// text as the server keeps it (RFC 5322).
func (c *Client) EachMessage(ctx context.Context, accountID, folderID string, fn func(m Message, raw []byte) error) error {
	download, _, err := c.blobPaths(ctx)
	if err != nil {
		return err
	}
	return c.eachStored(ctx, accountID, folderID, func(e stored) error {
		raw, err := c.blob(ctx, download, accountID, e.BlobID)
		if err != nil {
			return err
		}
		return fn(e.message(), raw)
	})
}

// MessageKey tells a message a folder holds from another without reading
// it: when it was received, to the second, and how long it is. Two of one
// key are counted, not merged.
type MessageKey struct {
	Received int64
	Size     int
}

// KeyOf is the key m has once Import put it into a folder.
func KeyOf(m Message, raw []byte) MessageKey {
	return MessageKey{Received: m.Received.Unix(), Size: len(raw)}
}

// Held counts the messages of a folder by key, so an import that runs
// again adds only what is missing (E-631).
func (c *Client) Held(ctx context.Context, accountID, folderID string) (map[MessageKey]int, error) {
	out := map[MessageKey]int{}
	err := c.eachStored(ctx, accountID, folderID, func(e stored) error {
		out[MessageKey{Received: e.Received.Unix(), Size: e.Size}]++
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// EnsureFolder is the id of the folder at path, made with its parents
// where missing. A folder of a role (the inbox, sent mail) is the
// account's own of that role, whatever its name.
func (c *Client) EnsureFolder(ctx context.Context, accountID, path, role string) (string, error) {
	have, err := c.Folders(ctx, accountID)
	if err != nil {
		return "", err
	}
	if role != "" {
		if i := slices.IndexFunc(have, func(f Folder) bool { return f.Role == role }); i >= 0 {
			return have[i].ID, nil
		}
	}
	parent := ""
	parts := strings.Split(path, "/")
	for n := range parts {
		p := strings.Join(parts[:n+1], "/")
		if i := slices.IndexFunc(have, func(f Folder) bool { return f.Path == p }); i >= 0 {
			parent = have[i].ID
			continue
		}
		obj := map[string]any{"name": parts[n]}
		if parent != "" {
			obj["parentId"] = parent
		}
		var r struct {
			Created    map[string]struct{ ID string } `json:"created"`
			NotCreated map[string]setError            `json:"notCreated"`
		}
		if err := c.callWith(ctx, mailUsing, "Mailbox/set", map[string]any{"accountId": accountID, "create": map[string]any{"f": obj}}, &r); err != nil {
			return "", err
		}
		if e, ok := r.NotCreated["f"]; ok {
			return "", fmt.Errorf("mail server: folder %s: %w", p, e.err())
		}
		parent = r.Created["f"].ID
		have = append(have, Folder{ID: parent, Path: p})
	}
	return parent, nil
}

// Import puts a message into a folder of the account, with its keywords
// and the time it was received.
func (c *Client) Import(ctx context.Context, accountID, folderID string, m Message, raw []byte) error {
	_, upload, err := c.blobPaths(ctx)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+strings.ReplaceAll(upload, "{accountId}", url.PathEscape(accountID)), bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.SetBasicAuth("admin", c.Password)
	req.Header.Set("Content-Type", "message/rfc822")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("mail server: upload: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	var up struct {
		BlobID string `json:"blobId"`
	}
	if b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20)); resp.StatusCode >= 300 || json.Unmarshal(b, &up) != nil || up.BlobID == "" {
		return fmt.Errorf("mail server: upload: %s: %s", resp.Status, strings.TrimSpace(string(b[:min(len(b), 300)])))
	}
	keywords := map[string]bool{}
	for _, k := range m.Keywords {
		keywords[k] = true
	}
	email := map[string]any{"blobId": up.BlobID, "mailboxIds": map[string]bool{folderID: true}, "keywords": keywords}
	if !m.Received.IsZero() {
		email["receivedAt"] = m.Received.UTC().Format(time.RFC3339)
	}
	var r struct {
		NotCreated map[string]setError `json:"notCreated"`
	}
	if err := c.callWith(ctx, mailUsing, "Email/import", map[string]any{"accountId": accountID, "emails": map[string]any{"m": email}}, &r); err != nil {
		return err
	}
	if e, ok := r.NotCreated["m"]; ok {
		return fmt.Errorf("mail server: import: %w", e.err())
	}
	return nil
}

// blobPaths are the paths of the session's download and upload addresses
// on the server's own address: the session names its public one.
func (c *Client) blobPaths(ctx context.Context) (download, upload string, err error) {
	c.mu.Lock()
	download, upload = c.download, c.upload
	c.mu.Unlock()
	if download != "" && upload != "" {
		return download, upload, nil
	}
	download, upload, err = c.session(ctx)
	if err == nil {
		c.mu.Lock()
		c.download, c.upload = download, upload
		c.mu.Unlock()
	}
	return download, upload, err
}

// session asks the server for its blob paths: a move-in imports each
// message on its own, so blobPaths asks once, not for each.
func (c *Client) session(ctx context.Context) (download, upload string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/jmap/session", nil)
	if err != nil {
		return "", "", err
	}
	req.SetBasicAuth("admin", c.Password)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("mail server: session: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	var s struct {
		Download string `json:"downloadUrl"`
		Upload   string `json:"uploadUrl"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&s); err != nil || resp.StatusCode >= 300 {
		return "", "", fmt.Errorf("mail server: session: %s %v", resp.Status, err)
	}
	pathOf := func(u string) string {
		// The templates keep {braces}, which url.Parse would escape.
		if i := strings.Index(u, "://"); i >= 0 {
			u = u[i+3:]
			if j := strings.Index(u, "/"); j >= 0 {
				return u[j:]
			}
		}
		return u
	}
	return pathOf(s.Download), pathOf(s.Upload), nil
}

func (c *Client) blob(ctx context.Context, download, accountID, blobID string) ([]byte, error) {
	p := strings.NewReplacer("{accountId}", url.PathEscape(accountID), "{blobId}", url.PathEscape(blobID),
		"{name}", "message.eml", "{type}", url.QueryEscape("message/rfc822")).Replace(download)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+p, nil)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth("admin", c.Password)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("mail server: download: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("mail server: download: %s", resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 256<<20))
}

// mbox (RFC 4155) in the mboxrd variant: each message after a "From "
// line, a line of its text that starts with ">"s and "From " gets one more
// ">", lines end in LF. Read, answered, flagged and draft go in the Status
// and X-Status lines mail programs read, at the top of its header.

// WriteMbox writes one message of an mbox.
func WriteMbox(w io.Writer, m Message, raw []byte) error {
	bw := bufio.NewWriter(w)
	status, x := "O", ""
	for _, k := range m.Keywords {
		switch k {
		case "$seen":
			status = "RO"
		case "$answered":
			x += "A"
		case "$flagged":
			x += "F"
		case "$draft":
			x += "T"
		}
	}
	head := fmt.Sprintf("From MAILER-DAEMON %s\nStatus: %s\n", m.Received.UTC().Format("Mon Jan _2 15:04:05 2006"), status)
	if x != "" {
		head += "X-Status: " + x + "\n"
	}
	if _, err := bw.WriteString(head); err != nil {
		return err
	}
	text := bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))
	if len(text) > 0 && text[len(text)-1] != '\n' {
		text = append(text, '\n')
	}
	for len(text) > 0 {
		i := bytes.IndexByte(text, '\n')
		line := text[:i+1]
		text = text[i+1:]
		if bytes.HasPrefix(bytes.TrimLeft(line, ">"), []byte("From ")) {
			_ = bw.WriteByte('>')
		}
		_, _ = bw.Write(line)
	}
	_ = bw.WriteByte('\n')
	return bw.Flush()
}

// ReadMbox hands fn every message of an mbox, its text with CRLF line
// ends as a mail server takes it.
func ReadMbox(r io.Reader, fn func(m Message, raw []byte) error) error {
	br := bufio.NewReaderSize(r, 64<<10)
	var cur *Message
	var text bytes.Buffer
	header := false
	flush := func() error {
		if cur == nil {
			return nil
		}
		b := text.Bytes()
		// The blank line before the next "From " is the mbox's.
		b = bytes.TrimSuffix(b, []byte("\r\n"))
		return fn(*cur, b)
	}
	for {
		line, err := br.ReadBytes('\n')
		if len(line) > 0 {
			body := bytes.TrimRight(line, "\r\n")
			switch {
			case bytes.HasPrefix(body, []byte("From ")):
				if err := flush(); err != nil {
					return err
				}
				cur, header = &Message{Received: fromLineTime(string(body))}, true
				text.Reset()
				continue
			case cur == nil:
				continue
			case header && bytes.HasPrefix(body, []byte("Status: ")):
				if bytes.Contains(body[8:], []byte("R")) {
					cur.Keywords = append(cur.Keywords, "$seen")
				}
				continue
			case header && bytes.HasPrefix(body, []byte("X-Status: ")):
				for _, f := range string(body[10:]) {
					switch f {
					case 'A':
						cur.Keywords = append(cur.Keywords, "$answered")
					case 'F':
						cur.Keywords = append(cur.Keywords, "$flagged")
					case 'T':
						cur.Keywords = append(cur.Keywords, "$draft")
					}
				}
				continue
			}
			header = false
			if bytes.HasPrefix(bytes.TrimLeft(body, ">"), []byte("From ")) && body[0] == '>' {
				body = body[1:]
			}
			text.Write(body)
			text.WriteString("\r\n")
		}
		if err == io.EOF {
			return flush()
		}
		if err != nil {
			return err
		}
	}
}

// fromLineTime reads the time of an mbox's "From " line, zero if none.
func fromLineTime(line string) time.Time {
	f := strings.Fields(line)
	if len(f) < 3 {
		return time.Time{}
	}
	t, err := time.Parse("Mon Jan _2 15:04:05 2006", strings.Join(f[2:], " "))
	if err != nil {
		t, _ = time.Parse("Mon Jan 2 15:04:05 2006", strings.Join(f[2:], " "))
	}
	return t
}
