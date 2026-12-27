package api

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	apidoc "github.com/eigen-hq/eigen-platform/api"
	"github.com/eigen-hq/eigen-platform/docs/guide"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// The platform's guide in the context index (E-406, E-412): entries of app
// "" (the whole cell) with the section as their external id, owned by
// guideOwner, which is no account's id, so no person changes or deletes
// them, and read by everyone, agents included. Next to the guide, the API
// contract's own descriptions, one entry per part of the API, for agents
// and assistants that need more depth than the guide gives.
const (
	guideOwner      = "platform"
	guideKind       = "guide"
	referenceKind   = "reference"
	maxGuideBody    = maxEntryBody - 500
	referencePrefix = "api-"
)

// getGuide answers the guide of this release with this cell's addresses,
// for the console's Guide page and its help on every page.
// or the one section somebody asks for: all of them are a book.
func (s *Server) getGuide(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	sections, err := guide.Sections(s.Domain)
	if err != nil {
		return err
	}
	if slug := r.URL.Query().Get("section"); slug != "" {
		i := slices.IndexFunc(sections, func(x guide.Section) bool { return x.Slug == slug })
		if i < 0 {
			return errorf(http.StatusNotFound, "The guide has no such page | No section is named %q. | Read the whole guide and choose one of its sections (getGuide)", slug)
		}
		sections = sections[i : i+1]
	}
	writeJSON(w, http.StatusOK, map[string]any{"areas": guide.Areas, "sections": sections})
	return nil
}

// WriteGuide writes the guide of this release with the cell's domain and
// the contract's reference into the context index: an entry that is new
// or changed (another release, another domain) is written, one the release
// no longer has goes, and one that stays as it was keeps its version.
func (s *Server) WriteGuide(ctx context.Context, domain string) error {
	if s.ContextIndex == nil {
		return nil
	}
	sections, err := guide.Sections(domain)
	if err != nil {
		return err
	}
	want := make([]store.ContextEntry, 0, len(sections))
	for _, sec := range sections {
		e, err := guideEntry(sec.Slug, guideKind, "Guide: "+sec.Title, sec.Summary+"\n\n"+sec.Body)
		if err != nil {
			return err
		}
		e.Refs = guide.Refs(sec, sections)
		want = append(want, e)
	}
	ref, err := s.reference()
	if err != nil {
		return err
	}
	want = append(want, ref...)

	have, err := s.ContextIndex.ContextEntries(ctx, store.ContextQuery{User: guideOwner, Owners: []string{guideOwner}, Apps: []string{""}, Limit: 1000})
	if err != nil {
		return err
	}
	old := map[string]store.ContextEntry{}
	for _, e := range have {
		if e.ExternalID != "" {
			old[e.ExternalID] = e
		}
	}
	var put []store.ContextEntry
	for _, e := range want {
		if o, ok := old[e.ExternalID]; !ok || o.Title != e.Title || o.Body != e.Body || o.Kind != e.Kind || o.Owner != e.Owner || !slices.Equal(o.Readers, e.Readers) || !slices.Equal(o.Refs, e.Refs) {
			put = append(put, e)
		}
		delete(old, e.ExternalID)
	}
	gone := slices.Sorted(maps.Keys(old))
	if len(put) == 0 && len(gone) == 0 {
		return nil
	}
	if _, err := s.ContextIndex.PutAppEntries(ctx, "", put, gone); err != nil {
		return err
	}
	s.log().Info("context index: the guide written", "entries", len(put), "gone", len(gone))
	return nil
}

// isGuide tells whether entry id is a section of the platform's guide.
func (s *Server) isGuide(ctx context.Context, id string) bool {
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil || s.ContextIndex == nil {
		return false
	}
	es, err := s.ContextIndex.ContextEntries(ctx, store.ContextQuery{User: guideOwner, Owners: []string{guideOwner}, ID: n, Limit: 1})
	return err == nil && len(es) == 1 && es[0].Kind == guideKind
}

// guideEntry is an entry of the platform's, checked as any entry: one the
// index cannot take fails here.
func guideEntry(id, kind, title, body string) (store.ContextEntry, error) {
	e, err := entry(contextRequest{Title: title, Body: body, Readers: []string{store.ReadersAll}}, &Caller{Username: guideOwner, ID: guideOwner})
	if err != nil {
		return e, fmt.Errorf("%s: %w", id, err)
	}
	e.ExternalID, e.Kind, e.Refs = id, kind, []string{}
	return e, nil
}

// reference is the contract's operations as entries, one per part of the
// API (the path's first part after /v0), split where one would not fit:
// each operation with who may call it and its description.
func (s *Server) reference() ([]store.ContextEntry, error) {
	var doc struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := apidoc.Contract(&doc); err != nil {
		return nil, err
	}
	roles := map[string]string{}
	for _, rt := range s.routes() {
		roles[rt.method+" "+rt.path] = rt.role
	}
	parts := map[string][]string{}
	for path, item := range doc.Paths {
		part, _, _ := strings.Cut(strings.TrimPrefix(path, "/v0/"), "/")
		if !strings.HasPrefix(path, "/v0/") {
			part = "service"
		}
		for method, raw := range item {
			var op struct {
				ID          string `json:"operationId"`
				Description string `json:"description"`
				Summary     string `json:"summary"`
				Agent       bool   `json:"x-agent"`
				Assistant   any    `json:"x-assistant"`
			}
			if method == "parameters" || json.Unmarshal(raw, &op) != nil || op.ID == "" {
				continue
			}
			key := strings.ToUpper(method) + " " + path
			who := []string{callers(roles[key], key)}
			if op.Agent {
				who = append(who, "a tool of the cell's agents")
			}
			if op.Assistant != nil {
				who = append(who, "open to people's own assistants")
			}
			text := strings.Join(strings.Fields(cmp.Or(op.Description, op.Summary)), " ")
			parts[part] = append(parts[part], fmt.Sprintf("- `%s` (%s): %s. %s", op.ID, key, strings.Join(who, "; "), text))
		}
	}
	var out []store.ContextEntry
	for _, part := range slices.Sorted(maps.Keys(parts)) {
		ops := parts[part]
		slices.Sort(ops)
		intro := "The platform API's own description of its " + part + " operations, for more depth than the how-to sections give: what each does, who may call it and what it answers. How people do it in the console is in the platform's how-to sections."
		var chunks []string
		body := intro
		for _, op := range ops {
			if len(body)+len(op)+2 > maxGuideBody {
				chunks, body = append(chunks, body), intro
			}
			body += "\n\n" + op
		}
		chunks = append(chunks, body)
		for i, c := range chunks {
			id, title := referencePrefix+part, "API reference: "+part
			if len(chunks) > 1 {
				id, title = fmt.Sprintf("%s-%d", id, i+1), fmt.Sprintf("%s (%d of %d)", title, i+1, len(chunks))
			}
			e, err := guideEntry(id, referenceKind, title, c)
			if err != nil {
				return nil, err
			}
			out = append(out, e)
		}
	}
	return out, nil
}

// callers says in words who may call an operation, by its route's least
// role and the reads and decisions some roles are granted.
func callers(role, key string) string {
	var also []string
	for _, r := range []string{RoleManager, RoleAuditor} {
		if granted[r][key] {
			also = append(also, r+"s")
		}
	}
	extra := ""
	if len(also) > 0 {
		extra = " and " + strings.Join(also, " and ")
	}
	switch role {
	case "":
		return "anyone, without signing in"
	case RoleNone:
		return "every signed-in person"
	case RoleViewer:
		return "viewers, managers, auditors and admins"
	case RoleAgent:
		return "admins and the cell's agents" + extra
	case RoleAdmin:
		return "admins" + extra
	}
	return role
}
