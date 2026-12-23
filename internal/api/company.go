package api

import (
	"errors"
	"net/http"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// company is the company's name, which apps show (#603); "" while unset.
type company struct {
	Name string `json:"name"`
}

func (s *Server) getCompany(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	name, err := cell.ReadCompany(r.Context(), s.Kube)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, company{Name: name})
	return nil
}

// setCompany names the company; every app that shows it gets the new name
// at its next render.
func (s *Server) setCompany(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var req company
	if err := readJSON(r, &req); err != nil {
		return err
	}
	name, why := cell.CompanyName(req.Name)
	if why != "" {
		return unfit(errors.New(why))
	}
	if err := s.patchConfig(r.Context(), cell.Company, map[string]string{"name": name}); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, company{Name: name})
	return nil
}
