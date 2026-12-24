// Package connector brings the content of an app that knows nothing of the
// cell's knowledge into its context index (E-479). What every app needs is
// here: which documents changed, small steps, an app that is away, the
// report for its page and the answer to who may read what. An app's own part
// is an App: what it has, what one document says, and what a person may see.
// The index itself says what it has, so nothing is kept between runs.
package connector

import (
	"bytes"
	"cmp"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// App is how one app is read. It must ask the app itself who may read what,
// never work it out: a rule rebuilt here would leak when the app changes.
type App interface {
	// List names everything the app holds now.
	List(ctx context.Context) ([]Item, error)
	// Read fills in what List left out of d. It answers ErrGone for one
	// deleted since.
	Read(ctx context.Context, d *Document) error
	// MayRead picks from ids, with the app's own permissions as they are
	// now, what the person p may read. It also runs with no ids, to see
	// that the app answers.
	MayRead(ctx context.Context, p Person, ids []string) ([]string, error)
}

// Item is a document as a listing of the app shows it.
type Item struct {
	Document
	// Partial: Read has to fill in the rest.
	Partial bool
}

// Document is what putAppDocuments takes (api/openapi.yaml).
type Document struct {
	// ID is the app's id of it, at most 200 bytes, 190 with More.
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Title string `json:"title"`
	Body  string `json:"body,omitempty"`
	URL   string `json:"url,omitempty"`
	// Refs are the ids of other documents of the app it refers to.
	Refs []string `json:"refs,omitempty"`
	// Version changes whenever anything above does.
	Version string `json:"version"`
	// Check has the API ask MayRead at each read.
	Check bool `json:"check"`
	// More is the rest of a text too long for one entry: an entry each.
	More []string `json:"-"`
}

// Part n of the document id, from 2 on, is an entry of its own in the index,
// with the document's version (More).
func partID(id string, n int) string { return fmt.Sprintf("%s ¶%d", id, n) }

var partMark = regexp.MustCompile(` ¶\d+$`)

// Person is who wants to read: ID is the sub of their tokens, Groups are
// their groups in the cell, for one who never signed in to the app.
type Person struct {
	ID     string   `json:"id"`
	User   string   `json:"user"`
	Groups []string `json:"groups"`
}

var (
	// ErrAway is an app that does not answer now.
	ErrAway = errors.New("the app does not answer")
	// ErrRefused is an app that does not let the connector in.
	ErrRefused = errors.New("the app refuses the connector")
	// ErrGone is a document that is not there.
	ErrGone = errors.New("not there")
)

// Client calls a JSON API. It waits out a limit on requests and says with
// ErrAway, ErrRefused and ErrGone what kind of trouble it met.
type Client struct {
	// Base is the address before each path, Auth the Authorization header.
	Base, Auth string
}

// No redirects: a call carries a key, and only Base gets it.
var httpClient = &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// maxAnswer bounds an answer of the app: a long page is a few MiB.
const maxAnswer = 32 << 20

// statusError is an answer other than 200.
type statusError struct {
	code int
	text string
}

func (e *statusError) Error() string { return e.text }

func (e *statusError) Is(target error) bool {
	switch e.code {
	case http.StatusUnauthorized, http.StatusForbidden:
		return target == ErrRefused
	case http.StatusNotFound:
		return target == ErrGone
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return target == ErrAway
	}
	return false
}

// Do sends in as JSON, if it is not nil, and reads the answer into out.
func (c Client) Do(ctx context.Context, method, path string, in, out any) error {
	var body []byte
	if in != nil {
		var err error
		if body, err = json.Marshal(in); err != nil {
			return err
		}
	}
	for try := 0; ; try++ {
		req, err := http.NewRequestWithContext(ctx, method, c.Base+path, bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", c.Auth)
		req.Header.Set("Accept", "application/json")
		if in != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		res, err := httpClient.Do(req)
		if err != nil {
			return fmt.Errorf("%w: %w", ErrAway, err)
		}
		raw, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer))
		_ = res.Body.Close()
		if err != nil {
			return fmt.Errorf("%w: %w", ErrAway, err)
		}
		if res.StatusCode == http.StatusTooManyRequests && try < 5 {
			// The app says how long, else a minute, as limits mostly count.
			wait, err := strconv.Atoi(res.Header.Get("Retry-After"))
			if err != nil || wait < 1 || wait > 300 {
				wait = 60
			}
			if err := pause(ctx, time.Duration(wait)*time.Second); err != nil {
				return err
			}
			continue
		}
		if res.StatusCode != http.StatusOK {
			return &statusError{res.StatusCode, fmt.Sprintf("%s %s: %s: %.300s", method, c.Base+path, res.Status, raw)}
		}
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("%s %s: %w", method, c.Base+path, err)
		}
		return nil
	}
}

func pause(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

// Connector keeps the index as the app is.
type Connector struct {
	App App
	// Documents is where the app's documents go (context.url of its
	// manifest), with the app's context key Key.
	Documents, Key string
	// Pace is the pause between two documents read, so the app serves its
	// people first.
	Pace time.Duration
	Log  *slog.Logger
	// failed is what went wrong in the last round with some documents: said
	// until a round ends without, so the page can tell since when.
	failed report
}

const (
	// every is the pause between two rounds, again after one that failed.
	every = 5 * time.Minute
	again = time.Minute
	// A call to the API takes 100 documents and 1 MiB.
	perCall, callBytes = 25, 700 << 10
	// maxFailed documents that cannot be read end a round: the app is ill.
	maxFailed = 20
	// maxBody is past what the index keeps of a text, which cuts it.
	maxBody = 30000
)

// report is how it goes, for the app's page.
type report struct {
	Total   int    `json:"total"`
	Problem string `json:"problem,omitempty"`
	Detail  string `json:"detail,omitempty"`
	// Places are what an app is made of, for one read without an adapter.
	Places []Place `json:"places,omitempty"`
}

type call struct {
	Documents []json.RawMessage `json:"documents,omitempty"`
	Deleted   []string          `json:"deleted,omitempty"`
	Report    report            `json:"report"`
}

func (c *Connector) index() Client { return Client{Base: c.Documents, Auth: "Bearer " + c.Key} }

func (c *Connector) send(ctx context.Context, what call) error {
	var out struct{ Written, Deleted int }
	return c.index().Do(ctx, http.MethodPost, "", what, &out)
}

// Run brings what changed, round after round, until ctx ends. A round that
// fails ends nothing: it says why on the app's page and the next goes on
// where it stopped.
func (c *Connector) Run(ctx context.Context) {
	for ctx.Err() == nil {
		wait := every
		total, err := c.round(ctx)
		if err == nil {
			c.failed = report{}
		} else if ctx.Err() == nil {
			wait = again
			c.Log.Error("bringing the app's content", "error", err)
			problem := "failed"
			switch {
			case errors.Is(err, errIndex):
				// Nobody to tell.
				problem = ""
			case errors.Is(err, ErrAway):
				problem = "away"
			case errors.Is(err, ErrRefused):
				problem = "refused"
			}
			if problem != "" {
				now := report{Total: total, Problem: problem, Detail: err.Error()}
				if c.failed = (report{}); problem == "failed" {
					c.failed = now
				}
				if err := c.send(ctx, call{Report: now}); err != nil {
					c.Log.Error("reporting it", "error", err)
				}
			}
		}
		_ = pause(ctx, wait)
	}
}

// errIndex is trouble with the index, not with the app.
var errIndex = errors.New("the context index")

func (c *Connector) round(ctx context.Context) (total int, err error) {
	// While the app cannot say who reads what, people see none of it, and
	// what it lists may be less than it has.
	if _, err := c.App.MayRead(ctx, Person{ID: "cell-connector"}, nil); err != nil {
		return 0, err
	}
	items, err := c.App.List(ctx)
	if err != nil {
		return 0, err
	}
	total = len(items)
	var have struct {
		Versions map[string]string `json:"versions"`
	}
	if err := c.index().Do(ctx, http.MethodGet, "", nil, &have); err != nil {
		return total, fmt.Errorf("%w: %w", errIndex, err)
	}
	parts := map[string][]string{}
	for id := range have.Versions {
		if of := partMark.ReplaceAllString(id, ""); of != id {
			parts[of] = append(parts[of], id)
		}
	}
	var changed []Item
	for _, it := range items {
		if v, ok := have.Versions[it.ID]; !ok || v != it.Version {
			// Its parts of before go below: it may have fewer now.
			changed = append(changed, it)
		} else {
			for _, id := range parts[it.ID] {
				delete(have.Versions, id)
			}
		}
		delete(have.Versions, it.ID)
	}
	survey, _ := c.App.(Surveyor)
	// What the app lists no more goes first: it was deleted.
	gone := make([]string, 0, len(have.Versions))
	for id := range have.Versions {
		if survey == nil || !survey.Unsure(partMark.ReplaceAllString(id, "")) {
			gone = append(gone, id)
		}
	}
	still := report{Total: total, Problem: c.failed.Problem, Detail: c.failed.Detail}
	if survey != nil {
		// Once a round, and before the texts: the app's page shows what is
		// read while it is.
		with := still
		with.Places = survey.Places()
		if err := c.send(ctx, call{Report: with}); err != nil {
			return total, fmt.Errorf("%w: %w", errIndex, err)
		}
	}
	for ids := range slices.Chunk(gone, 1000) {
		if err := c.send(ctx, call{Deleted: ids, Report: still}); err != nil {
			return total, fmt.Errorf("%w: %w", errIndex, err)
		}
	}
	next, size := call{Report: still}, 0
	var failed error
	unread := 0
	flush := func() error {
		err := c.send(ctx, next)
		var bad *statusError
		if errors.As(err, &bad) && bad.code == http.StatusBadRequest {
			// One of them is not taken: the others are, one by one.
			for _, d := range next.Documents {
				if err = c.send(ctx, call{Documents: []json.RawMessage{d}, Report: next.Report}); errors.As(err, &bad) && bad.code == http.StatusBadRequest {
					failed, err = err, nil
				} else if err != nil {
					break
				}
			}
		}
		if err != nil {
			return fmt.Errorf("%w: %w", errIndex, err)
		}
		next, size = call{Report: still}, 0
		return nil
	}
	for _, it := range changed {
		if it.Partial {
			if err := pause(ctx, c.Pace); err != nil {
				return total, err
			}
			if err := c.App.Read(ctx, &it.Document); errors.Is(err, ErrGone) {
				continue
			} else if err != nil {
				unread++
				if errors.Is(err, ErrAway) || errors.Is(err, ErrRefused) || ctx.Err() != nil || unread > maxFailed {
					// What was read already is not read again.
					if len(next.Documents) > 0 {
						err = cmp.Or(flush(), err)
					}
					return total, err
				}
				// One that cannot be read keeps no other out.
				failed = err
				continue
			}
		}
		// The document itself last: with its version in the index, all of it
		// is there.
		docs := []Document{it.Document}
		for i, body := range slices.Backward(it.More) {
			d := it.Document
			d.ID, d.Title, d.Body, d.Refs = partID(it.ID, i+2), fmt.Sprintf("%s (part %d)", it.Title, i+2), body, []string{it.ID}
			docs = append([]Document{d}, docs...)
		}
		for _, d := range docs {
			d.Body = strings.ToValidUTF8(d.Body[:min(len(d.Body), maxBody)], "")
			raw, err := json.Marshal(d)
			if err != nil {
				return total, err
			}
			next.Documents, size = append(next.Documents, raw), size+len(raw)
			if len(next.Documents) == perCall || size > callBytes {
				if err := flush(); err != nil {
					return total, err
				}
			}
		}
	}
	if len(next.Documents) > 0 {
		if err := flush(); err != nil {
			return total, err
		}
	}
	if failed != nil {
		return total, failed
	}
	// Also with nothing new: the app's page shows that it was looked at.
	if err := c.send(ctx, call{Report: report{Total: total}}); err != nil {
		return total, fmt.Errorf("%w: %w", errIndex, err)
	}
	return total, nil
}

// ours tells whether r comes with the app's context key.
func (c *Connector) ours(w http.ResponseWriter, r *http.Request) bool {
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+c.Key)) != 1 {
		http.Error(w, "not the app's context key", http.StatusUnauthorized)
		return false
	}
	return true
}

// ServeLook answers what the app holds right now (E-920), for the API, which
// checked who asks.
func (c *Connector) ServeLook(w http.ResponseWriter, r *http.Request) {
	app, ok := c.App.(Looker)
	if !c.ours(w, r) {
		return
	}
	var l Look
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&l); err != nil || !ok {
		http.Error(w, "no look", http.StatusBadRequest)
		return
	}
	out, err := app.Look(r.Context(), l)
	var bad BadLook
	switch {
	case errors.As(err, &bad):
		http.Error(w, bad.Error(), http.StatusUnprocessableEntity)
	case err != nil:
		c.Log.Error("looking into the app", "error", err)
		http.Error(w, err.Error(), http.StatusBadGateway)
	default:
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	}
}

// ServeHTTP answers the API's context check (E-241) with the app's word.
func (c *Connector) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !c.ours(w, r) {
		return
	}
	var req struct {
		Person
		IDs []string `json:"ids"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	may := []string{}
	// Nobody reads nothing: an app may know an account without an id.
	if req.ID != "" && len(req.IDs) > 0 {
		ids, err := c.App.MayRead(r.Context(), req.Person, req.IDs)
		if err != nil {
			c.Log.Error("asking the app who may read", "error", err)
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		may = append(may, ids...)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string][]string{"ids": may})
}
