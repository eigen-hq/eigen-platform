package api

import (
	"net/http"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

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
		return errorf(http.StatusBadRequest, "%s", why)
	}
	ctx := r.Context()
	var cm corev1.ConfigMap
	err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.Company}, &cm)
	switch {
	case apierrors.IsNotFound(err):
		cm = corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Company}, Data: map[string]string{"name": name}}
		err = s.Kube.Create(ctx, &cm)
	case err == nil:
		if cm.Data == nil {
			cm.Data = map[string]string{}
		}
		cm.Data["name"] = name
		err = s.Kube.Update(ctx, &cm)
	}
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, company{Name: name})
	return nil
}
