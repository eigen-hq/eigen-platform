package api

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// company is the company's name, which apps show (#603), "" while unset,
// and its language (E-1130), left out while nobody said one.
type company struct {
	Name     string `json:"name"`
	Language string `json:"language,omitempty"`
	// AppsFrom is when the apps that run take on what was just set.
	AppsFrom *time.Time `json:"appsFrom,omitempty"`
}

func (s *Server) getCompany(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	name, language, err := cell.ReadCompanyProfile(r.Context(), s.Kube)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, company{Name: name, Language: language})
	return nil
}

// setCompany names the company and says its language; the sign-in pages show
// them at once, an app that runs in the next update window (E-1247). Without a
// language it stays.
func (s *Server) setCompany(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req company
	if err := readJSON(r, &req); err != nil {
		return err
	}
	name, why := cell.CompanyName(req.Name)
	if why != "" {
		return unfit(errors.New(why))
	}
	if req.Language != "" && !slices.Contains(cell.Languages, req.Language) {
		return unfit(cell.Unfit("I do not speak this language yet | I speak English and German. | Choose one of the two. | raw: language %q", req.Language))
	}
	set := map[string]string{"name": name}
	if req.Language != "" {
		set["language"] = req.Language
	}
	was, speaks, err := cell.ReadCompanyProfile(r.Context(), s.Kube)
	if err != nil {
		return err
	}
	if err := s.patchConfig(r.Context(), cell.Company, set); err != nil {
		return err
	}
	if err := s.EnsureCompany(r.Context()); err != nil {
		return identityError(err)
	}
	now := company{Name: name, Language: cmp.Or(req.Language, speaks)}
	if now.AppsFrom, err = s.appsFrom(r.Context(), now.Name != was, now.Language != speaks); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, now)
	return nil
}

// appsFrom is when the apps that run take on a company's new name or language,
// which restarts them: when the update window opens next. Nil when none of them
// names what changed, or the window is open.
func (s *Server) appsFrom(ctx context.Context, name, language bool) (*time.Time, error) {
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(apps.Items, func(a cellv1.App) bool {
		return a.Status.Phase == cellv1.PhaseReady && (name && a.Spec.Names("company") || language && a.Spec.Names("language"))
	}) {
		return nil, nil
	}
	night, err := cell.ReadUpdateWindow(ctx, s.Kube)
	now := time.Now()
	if err != nil || night.Open(now) {
		return nil, err
	}
	at := night.NextOpen(now)
	return &at, nil
}
