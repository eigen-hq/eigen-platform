package api

import (
	"cmp"
	"net/http"
	"slices"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
)

// The cell's certificates (E-566): which names each covers, until when it
// is valid and when cert-manager renews it, so a person sees per address
// that its encryption keeps itself, and is warned when one did not renew.

var certificateList = schema.GroupVersionKind{Group: "cert-manager.io", Version: "v1", Kind: "CertificateList"}

type certificateView struct {
	Name  string   `json:"name"`
	Names []string `json:"names"`
	// NotBefore and NotAfter are when it is valid, Renews when
	// cert-manager renews it; all absent until it is first issued.
	NotBefore *time.Time `json:"notBefore,omitempty"`
	NotAfter  *time.Time `json:"notAfter,omitempty"`
	Renews    *time.Time `json:"renews,omitempty"`
	Ready     bool       `json:"ready"`
	// Late: under a fifth of its lifetime is left, as the health check
	// warns (health.CertLate).
	Late bool   `json:"late"`
	Why  string `json:"why,omitempty"`
}

// listCertificates are the certificates of the cell's own services and of
// the apps' own names, the one that ends first first.
func (s *Server) listCertificates(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ctx := r.Context()
	// The cell's own in cell-system; an app's own names, and its address
	// on a cell without the wildcard (E-422), have theirs in its
	// namespace, where the API reads them (cell-api-app).
	namespaces := []string{cell.SystemNamespace}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return err
	}
	for _, a := range apps.Items {
		namespaces = append(namespaces, "app-"+a.Name)
	}
	now := s.now()
	out := []certificateView{}
	for _, ns := range namespaces {
		list := &unstructured.UnstructuredList{}
		list.SetGroupVersionKind(certificateList)
		if err := s.Kube.List(ctx, list, client.InNamespace(ns)); err != nil {
			switch {
			case meta.IsNoMatchError(err):
				return writeCertificates(w, out) // no cert-manager: no certificates
			case apierrors.IsForbidden(err) && ns != cell.SystemNamespace:
				continue // an app being installed, before the operator binds cell-api-app there
			}
			return err
		}
		for _, c := range list.Items {
			out = append(out, certificateOf(c, now))
		}
	}
	// Not issued yet sorts last.
	end := func(v certificateView) time.Time {
		if v.NotAfter == nil {
			return time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)
		}
		return *v.NotAfter
	}
	slices.SortFunc(out, func(a, b certificateView) int { return cmp.Or(end(a).Compare(end(b)), strings.Compare(a.Name, b.Name)) })
	return writeCertificates(w, out)
}

func writeCertificates(w http.ResponseWriter, out []certificateView) error {
	writeJSON(w, http.StatusOK, map[string]any{"certificates": out})
	return nil
}

func certificateOf(c unstructured.Unstructured, now time.Time) certificateView {
	names, _, _ := unstructured.NestedStringSlice(c.Object, "spec", "dnsNames")
	v := certificateView{Name: c.GetName(), Names: append([]string{}, names...)}
	at := func(field string) *time.Time {
		s, _, _ := unstructured.NestedString(c.Object, "status", field)
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			return nil
		}
		t = t.UTC()
		return &t
	}
	v.NotBefore, v.NotAfter, v.Renews = at("notBefore"), at("notAfter"), at("renewalTime")
	conds, _, _ := unstructured.NestedSlice(c.Object, "status", "conditions")
	for _, raw := range conds {
		if cond, _ := raw.(map[string]any); cond["type"] == "Ready" {
			v.Ready = cond["status"] == "True"
		}
	}
	if v.NotBefore != nil && v.NotAfter != nil && v.NotAfter.After(*v.NotBefore) {
		v.Late = health.CertLate(*v.NotBefore, *v.NotAfter, now)
	}
	if v.Late || !v.Ready {
		v.Why = health.NotRenewed(c, nil)
	}
	return v
}
