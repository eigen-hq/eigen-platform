package api

import (
	"encoding/json"
	"net/http"
	"strconv"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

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
	patch, err := json.Marshal(map[string]any{"data": map[string]string{"start": strconv.Itoa(win.Start), "hours": strconv.Itoa(win.Hours), "timeZone": win.TimeZone, "sourceUpdates": win.SourceUpdates}})
	if err != nil {
		return err
	}
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Updates}}
	if err := s.Kube.Patch(r.Context(), cm, client.RawPatch(types.MergePatchType, patch)); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, win)
	return nil
}
