package api

import (
	"errors"
	"net/http"
	"slices"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// company is the company's name, which apps show (#603), "" while unset,
// and its language (E-1130), left out while nobody said one.
type company struct {
	Name     string `json:"name"`
	Language string `json:"language,omitempty"`
}

func (s *Server) getCompany(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	name, err := cell.ReadCompany(r.Context(), s.Kube)
	if err != nil {
		return err
	}
	language, err := cell.ReadCompanyLanguage(r.Context(), s.Kube)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, company{Name: name, Language: language})
	return nil
}

// setCompany names the company and says its language; the sign-in pages show
// them at once, every app that does at its next render. Without a language
// it stays.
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
	if err := s.patchConfig(r.Context(), cell.Company, set); err != nil {
		return err
	}
	if err := s.EnsureCompany(r.Context()); err != nil {
		return identityError(err)
	}
	return s.getCompany(w, r, c)
}
