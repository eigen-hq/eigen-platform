package api

import (
	"net/http"
	"strconv"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// getUpdateSettings answers the cell's update window (E-380) and its time
// zone (E-416).
func (s *Server) getUpdateSettings(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	win, err := cell.ReadUpdateWindow(r.Context(), s.Kube)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, win)
	return nil
}

// setUpdateSettings moves the window, sets the cell's time zone (E-416) and
// says whether updates from a followed source apply themselves (E-385); the
// next pass of the operator, within 5 minutes, goes by it.
func (s *Server) setUpdateSettings(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	// What the call leaves out stays as it is.
	win, err := cell.ReadUpdateWindow(r.Context(), s.Kube)
	if err != nil {
		return err
	}
	if err := readJSON(r, &win); err != nil {
		return err
	}
	if why := win.Valid(); why != "" {
		return errorf(http.StatusBadRequest, "%s", why)
	}
	if err := s.patchConfig(r.Context(), cell.Updates, map[string]string{"start": strconv.Itoa(win.Start), "hours": strconv.Itoa(win.Hours), "timeZone": win.TimeZone, "sourceUpdates": win.SourceUpdates}); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, win)
	return nil
}
