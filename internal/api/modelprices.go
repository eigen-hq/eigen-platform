package api

import (
	"net/http"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/modelprices"
)

// getModelPrices is the price list of this release (E-177) for the
// providers set, by their names: the console
// offers it for a model whose price the admin has not set.
func (s *Server) getModelPrices(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	l, err := modelprices.Get()
	if err != nil {
		return err
	}
	v, _, err := s.models(r.Context())
	if err != nil {
		return err
	}
	prices := map[string]map[string]modelprices.Price{}
	for _, p := range v.Providers {
		if of := l.At(p.Host()); of != nil && p.Provider != cell.ProviderCell {
			prices[p.Name] = of
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"source": l.Source, "commit": l.Commit, "prices": prices, "rates": modelprices.Rates()})
	return nil
}
