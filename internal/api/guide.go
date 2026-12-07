package api

import (
	"context"
	"maps"
	"slices"

	"github.com/eigen-hq/eigen-platform/docs/guide"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// The platform's guide in the context index (E-406): entries of app ""
// (the whole cell) with the section as their external id, owned by
// guideOwner, which is no account's id, so no person changes or deletes
// them, and read by everyone, agents included.
const (
	guideOwner = "platform"
	guideKind  = "guide"
)

// WriteGuide writes the guide of this release with the cell's domain into
// the context index: a section that is new or changed (another release,
// another domain) is written, one the release no longer has goes, and one
// that stays as it was keeps its version.
func (s *Server) WriteGuide(ctx context.Context, domain string) error {
	if s.ContextIndex == nil {
		return nil
	}
	sections, err := guide.Sections(domain)
	if err != nil {
		return err
	}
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
	for _, sec := range sections {
		// Checked as any entry: a section the index cannot take fails here.
		e, err := entry(contextRequest{Title: sec.Title, Body: sec.Body, Readers: []string{store.ReadersAll}}, &Caller{Username: guideOwner, ID: guideOwner})
		if err != nil {
			return err
		}
		e.ExternalID, e.Kind, e.Refs = sec.Slug, guideKind, []string{}
		if o, ok := old[sec.Slug]; !ok || o.Title != e.Title || o.Body != e.Body || o.Kind != e.Kind || o.Owner != e.Owner || !slices.Equal(o.Readers, e.Readers) {
			put = append(put, e)
		}
		delete(old, sec.Slug)
	}
	gone := slices.Sorted(maps.Keys(old))
	if len(put) == 0 && len(gone) == 0 {
		return nil
	}
	if _, err := s.ContextIndex.PutAppEntries(ctx, "", put, gone); err != nil {
		return err
	}
	s.log().Info("context index: the guide written", "sections", len(put), "gone", len(gone))
	return nil
}
