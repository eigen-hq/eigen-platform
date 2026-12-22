package oci

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// maxTagPages is the most pages of a repository's tags read, each of up to
// a thousand.
const maxTagPages = 100

// Tags lists the tags of repository repo, as the registry API gives them
// (GET tags/list, OCI distribution specification).
func (r *Resolver) Tags(ctx context.Context, repo string) ([]string, error) {
	c, err := r.open(repo)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	var out []string
	path := "tags/list?n=1000"
	for range maxTagPages {
		res, err := c.get(ctx, path, "")
		if err != nil {
			return nil, err
		}
		var page struct {
			Tags []string `json:"tags"`
		}
		if err := json.Unmarshal(res.body, &page); err != nil {
			return nil, fmt.Errorf("%w: %s/%s: tag list: %v", ErrPermanent, c.ref.host, c.ref.repo, err)
		}
		out = append(out, page.Tags...)
		next := nextPage(res.link)
		if next == "" || next == path {
			return out, nil
		}
		path = next
	}
	return nil, fmt.Errorf("%w: %s/%s has more than %d pages of tags", ErrPermanent, c.ref.host, c.ref.repo, maxTagPages)
}

// nextPage is the page a Link header names as the next one, "" for none.
// Only its query counts: the pages stay in the repository asked for.
func nextPage(link string) string {
	target, params, ok := strings.Cut(link, ">")
	if !ok || !strings.Contains(strings.ReplaceAll(params, `"`, ""), "rel=next") {
		return ""
	}
	u, err := url.Parse(strings.TrimPrefix(strings.TrimSpace(target), "<"))
	if err != nil || u.RawQuery == "" {
		return ""
	}
	return "tags/list?" + u.RawQuery
}
