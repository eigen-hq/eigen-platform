package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Where a copied repository comes from (E-497). Git itself does not say, so
// this asks the host, the one place that uses hosts' own APIs: GitHub's,
// Forgejo's and Gitea's, and GitLab's. Any other host, and any failure, says
// nothing, and a person names the project.

// projectOf is the repository the one at raw is a copy of, "" when its host
// does not say.
func (s *Server) projectOf(ctx context.Context, raw string) string {
	if s.ForkOf == nil {
		return ""
	}
	c, err := s.gitCredOf(ctx, raw)
	if err != nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	// What a host answers is a link like any other.
	u, err := gitURL(s.ForkOf(ctx, raw, c.Token), "project")
	if err != nil || u.Scheme != "https" || strings.EqualFold(strings.TrimSuffix(u.String(), ".git"), strings.TrimSuffix(raw, ".git")) {
		return ""
	}
	return u.String()
}

// ForkOf asks the host of the repository at raw which one it is a copy of,
// with the cell's token for it, if any.
func ForkOf(ctx context.Context, raw, token string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	path := strings.TrimSuffix(strings.Trim(u.Path, "/"), ".git")
	var said struct {
		Parent struct {
			CloneURL string `json:"clone_url"`
		} `json:"parent"`
		ForkedFrom struct {
			URL string `json:"http_url_to_repo"`
		} `json:"forked_from_project"`
	}
	host := u.Host // with its port: the token is for this address alone
	asks := []string{"https://" + host + "/api/v1/repos/" + path, "https://" + host + "/api/v4/projects/" + url.PathEscape(path)}
	if host == "github.com" {
		asks = []string{"https://api.github.com/repos/" + path}
	}
	for _, a := range asks {
		if getJSON(ctx, a, token, &said) {
			if said.Parent.CloneURL != "" {
				return said.Parent.CloneURL
			}
			return said.ForkedFrom.URL
		}
	}
	return ""
}

// getJSON reads a small JSON answer at a public address; false for any
// other answer.
func getJSON(ctx context.Context, at, token string, into any) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, at, nil)
	if err != nil {
		return false
	}
	req.Header.Set("User-Agent", "cell")
	req.Header.Set("Accept", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := gitClient.Do(req)
	if err != nil {
		return false
	}
	defer func() { _ = res.Body.Close() }()
	return res.StatusCode == http.StatusOK && json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(into) == nil
}
