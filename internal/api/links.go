package api

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/store"
)

// The links between the entries of the context index (E-466). The index
// holds them about every entry; here they are cut to what the caller reads.
// Everything a caller learns of them goes through linked: a link is there
// only with both of its entries, and no number, order or error tells of one
// left out.

// Bounds of what one answer holds: what an agent's tool call hands its model
// (30,000 bytes) also holds the entry's body.
const (
	maxAgentLinks = 30
	maxLinks      = 200
	maxGraph      = 2000
	// maxScan is the most entries a graph looks through.
	maxScan = 5000
)

// relation is an entry linked to the one read, and why.
type relation struct {
	ID        int64     `json:"id,string"`
	Title     string    `json:"title"`
	App       string    `json:"app,omitempty"`
	Kind      string    `json:"kind,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
	// Why is in plain words, one reason each; By is who says so, the
	// strongest first: a person, the app or a rule.
	Why []string `json:"why" said:"platform"`
	By  string   `json:"by"`
}

// linked are the links at ids that q, the caller's view, knows of, and the
// entries at their ends without their bodies. as is whom an app's check is
// asked about (E-241).
func (s *Server) linked(ctx context.Context, ix ContextIndex, q store.ContextQuery, as *asker, ids []int64) ([]store.ContextLink, map[int64]store.ContextEntry, error) {
	links, err := ix.ContextLinks(ctx, ids)
	if err != nil || len(links) == 0 {
		return nil, nil, err
	}
	ends := make([]int64, 0, 2*len(links))
	for _, l := range links {
		ends = append(ends, l.From, l.To)
	}
	slices.Sort(ends)
	ends = slices.Compact(ends)
	q.ID, q.IDs, q.NoBody, q.Text, q.App, q.Limit = 0, ends, true, "", "", len(ends)
	es, err := ix.ContextEntries(ctx, q)
	if err != nil {
		return nil, nil, err
	}
	if err := s.guideIn(ctx, es); err != nil {
		return nil, nil, err
	}
	seen := map[int64]store.ContextEntry{}
	for _, e := range s.checked(ctx, es, as) {
		seen[e.ID] = e
	}
	return known(links, seen, q.Owners), seen, nil
}

// known are the links a reader of the entries in seen knows of. An agent
// reads only what some owners wrote, and what another person connected would
// steer it as their text would (E-227): owners, if not nil, bound who. A
// number two entries go by, or a name two persons of one app have, says
// nothing: which one is meant is open. That is so for this reader; one who
// reads only one of them is not told that there is another.
func known(links []store.ContextLink, seen map[int64]store.ContextEntry, owners []string) []store.ContextLink {
	out := slices.DeleteFunc(links, func(l store.ContextLink) bool {
		_, from := seen[l.From]
		_, to := seen[l.To]
		return !from || !to || l.Kind == store.LinkConnected && owners != nil && !slices.Contains(owners, l.AuthorID)
	})
	type named struct {
		from           int64
		kind, key, app string
	}
	by := func(l store.ContextLink) (n named, ok bool) {
		switch {
		case l.Kind == store.LinkNumber:
			return named{l.From, l.Kind, l.Key, ""}, true
		case l.Kind == store.LinkPerson && !strings.Contains(l.Key, "@"):
			return named{l.From, l.Kind, l.Key, seen[l.To].App}, true
		}
		return named{}, false
	}
	times, open := map[named]int{}, map[named]bool{}
	for _, l := range out {
		if n, ok := by(l); ok {
			if times[n]++; times[n] > 1 {
				n.app = ""
				open[n] = true
			}
		}
	}
	return slices.DeleteFunc(out, func(l store.ContextLink) bool {
		n, ok := by(l)
		n.app = ""
		return ok && open[n]
	})
}

// said is who says that two entries belong together.
func said(kind string) string {
	switch kind {
	case store.LinkConnected:
		return "person"
	case store.LinkRefs:
		return "app"
	}
	return "rule"
}

// whyLinked says in plain words what links the entry id to the other end of l.
func whyLinked(l store.ContextLink, id int64) string {
	out := l.From == id
	says := func(ours, theirs string) string {
		if out {
			return "This entry " + ours
		}
		return "It " + theirs
	}
	switch l.Kind {
	case store.LinkRefs:
		return says("refers to it", "refers to this entry")
	case store.LinkAddress:
		return says("links to it", "links to this entry")
	case store.LinkNumber, store.LinkPerson:
		return says("names "+l.Key, "names "+l.Key)
	case store.LinkPage:
		return "Both link to " + l.Key
	case store.LinkSame:
		return "The same person, " + l.Key
	}
	return "Connected by " + l.Author
}

// sayers order who says so, the strongest first.
var sayers = []string{"person", "app", "rule"}

// relations are the entries links tie to the entry id: what a person
// connected first, then what its app did, the newest first.
func relations(links []store.ContextLink, seen map[int64]store.ContextEntry, id int64) []relation {
	at := map[int64]*relation{}
	for _, l := range links {
		other := l.To
		if l.To == id {
			other = l.From
		} else if l.From != id {
			continue
		}
		r := at[other]
		if r == nil {
			e := seen[other]
			r = &relation{ID: e.ID, Title: e.Title, App: e.App, Kind: e.Kind, UpdatedAt: e.UpdatedAt, By: said(l.Kind)}
			at[other] = r
		}
		if w := whyLinked(l, id); !slices.Contains(r.Why, w) {
			r.Why = append(r.Why, w)
		}
		if by := said(l.Kind); slices.Index(sayers, by) < slices.Index(sayers, r.By) {
			r.By = by
		}
	}
	out := make([]relation, 0, len(at))
	for _, r := range at {
		out = append(out, *r)
	}
	slices.SortFunc(out, func(a, b relation) int {
		return cmp.Or(slices.Index(sayers, a.By)-slices.Index(sayers, b.By), b.UpdatedAt.Compare(a.UpdatedAt), cmp.Compare(b.ID, a.ID))
	})
	return out
}

// point is an entry as the graph shows it.
type point struct {
	ID    int64  `json:"id,string"`
	Title string `json:"title"`
	App   string `json:"app,omitempty"`
	Kind  string `json:"kind,omitempty"`
	// ExternalID of a guide page is its name in the console (/guide/<name>).
	ExternalID string    `json:"externalId,omitempty"`
	Mine       bool      `json:"mine"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

type tie struct {
	From int64  `json:"from,string"`
	To   int64  `json:"to,string"`
	By   string `json:"by"`
}

// getContextGraph answers every entry the caller reads, newest first, and
// the links between them: what the console draws as a cloud.
func (s *Server) getContextGraph(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ix, err := s.contextIndex()
	if err != nil {
		return err
	}
	q, as, err := s.reader(r.Context(), c)
	if err != nil {
		return err
	}
	q.NoBody, q.Limit = true, maxScan
	es, err := ix.ContextEntries(r.Context(), q)
	if err != nil {
		return err
	}
	// The API's own description is for agents (E-412); people read the guide.
	es = slices.DeleteFunc(es, func(e store.ContextEntry) bool { return e.Kind == referenceKind })
	es = s.checked(r.Context(), es, as)
	more := len(es) > maxGraph
	es = es[:min(len(es), maxGraph)]
	if err := s.guideIn(r.Context(), es); err != nil {
		return err
	}
	seen, ids, points := map[int64]store.ContextEntry{}, []int64{}, []point{}
	for _, e := range es {
		seen[e.ID], ids = e, append(ids, e.ID)
		points = append(points, point{ID: e.ID, Title: e.Title, App: e.App, Kind: e.Kind, ExternalID: e.ExternalID, Mine: mine(e, c), UpdatedAt: e.UpdatedAt})
	}
	links, err := ix.ContextLinks(r.Context(), ids)
	if err != nil {
		return err
	}
	at, ties := map[[2]int64]int{}, []tie{}
	for _, l := range known(links, seen, q.Owners) {
		ends := [2]int64{min(l.From, l.To), max(l.From, l.To)}
		i, ok := at[ends]
		if !ok {
			at[ends], ties = len(ties), append(ties, tie{From: l.From, To: l.To, By: said(l.Kind)})
		} else if by := said(l.Kind); slices.Index(sayers, by) < slices.Index(sayers, ties[i].By) {
			ties[i].By = by
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": points, "links": ties, "more": more})
	return nil
}

// ends are the two entries of a link's path, if the caller reads both: one
// they may not read is as one that is not there.
func (s *Server) ends(r *http.Request, c *Caller, ix ContextIndex) (a, b int64, err error) {
	if a, err = entryID(r); err != nil {
		return 0, 0, err
	}
	if b, err = strconv.ParseInt(r.PathValue("to"), 10, 64); err != nil || b <= 0 {
		return 0, 0, errorf(http.StatusNotFound, "This entry is not there any more | Someone deleted it, or the link is old. | Search for it under Knowledge. | raw: %q", r.PathValue("to"))
	}
	if a == b {
		return 0, 0, errorf(http.StatusBadRequest, "an entry is not linked to itself")
	}
	q, as, err := s.reader(r.Context(), c)
	if err != nil {
		return 0, 0, err
	}
	q.IDs, q.NoBody, q.Limit = []int64{a, b}, true, 2
	es, err := ix.ContextEntries(r.Context(), q)
	if err != nil {
		return 0, 0, err
	}
	es = s.checked(r.Context(), es, as)
	for _, id := range q.IDs {
		if !slices.ContainsFunc(es, func(e store.ContextEntry) bool { return e.ID == id }) {
			return 0, 0, errorf(http.StatusNotFound, "This entry is not there, or not for you | Only those it is shared with can read it. | Ask whoever sent you the link. | raw: entry %d, %s", id, c.Username)
		}
	}
	affects(r.Context(), "context/"+strconv.FormatInt(a, 10), "context/"+strconv.FormatInt(b, 10))
	return a, b, nil
}

func (s *Server) connectContextEntries(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ix, err := s.contextIndex()
	if err != nil {
		return err
	}
	a, b, err := s.ends(r, c, ix)
	if err != nil {
		return err
	}
	if err := ix.ConnectContext(r.Context(), a, b, c.Username, c.ID); err != nil {
		return entryError(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) disconnectContextEntries(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ix, err := s.contextIndex()
	if err != nil {
		return err
	}
	a, b, err := s.ends(r, c, ix)
	if err != nil {
		return err
	}
	if err := ix.DisconnectContext(r.Context(), a, b, c.Username, c.ID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
