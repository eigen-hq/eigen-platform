package api

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// What takes the disks' room per app, and what could go (E-564): Longhorn's
// actual size of each volume, every copy counted. A cell without Longhorn
// does not measure it.

type storageView struct {
	Measured  bool       `json:"measured"`
	Apps      []diskUse  `json:"apps"`
	Leftovers []leftover `json:"leftovers"`
}

type diskUse struct {
	App      string `json:"app"`
	Files    int64  `json:"files"`
	Database int64  `json:"database"`
}

// leftover is the data an app removed without it left in the cell for a
// reinstall.
type leftover struct {
	App  string `json:"app"`
	Size int64  `json:"size"`
	// Backup is when its newest backup was done; nil without one.
	Backup *time.Time `json:"backup,omitempty"`
}

// volume is a Longhorn volume of an app's claim.
type volume struct {
	Namespace, Claim string
	// Bytes it takes on the disks, every copy counted.
	Bytes int64
}

// volumes are the Longhorn volumes of claims; ok is false on a cell
// without Longhorn.
func (s *Server) volumes(ctx context.Context) ([]volume, bool) {
	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(schema.GroupVersionKind{Group: "longhorn.io", Version: "v1beta2", Kind: "VolumeList"})
	if err := s.Kube.List(ctx, list, client.InNamespace("longhorn-system")); err != nil {
		return nil, false
	}
	var out []volume
	for _, v := range list.Items {
		ns, _, _ := unstructured.NestedString(v.Object, "status", "kubernetesStatus", "namespace")
		claim, _, _ := unstructured.NestedString(v.Object, "status", "kubernetesStatus", "pvcName")
		size, _, _ := unstructured.NestedFieldNoCopy(v.Object, "status", "actualSize")
		copies, _, _ := unstructured.NestedInt64(v.Object, "spec", "numberOfReplicas")
		if ns != "" && claim != "" {
			out = append(out, volume{Namespace: ns, Claim: claim, Bytes: number(size) * max(1, copies)})
		}
	}
	return out, true
}

// storage answers what each app takes and what could be cleaned up.
func (s *Server) storage(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ctx := r.Context()
	v := storageView{Apps: []diskUse{}, Leftovers: []leftover{}}
	vols, ok := s.volumes(ctx)
	if !ok {
		writeJSON(w, http.StatusOK, v)
		return nil
	}
	v.Measured = true
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return err
	}
	// A database's claims are the ones its pods mount, by the labels the
	// operator gives them (dataClaims there).
	pods, err := s.cellPods(ctx)
	if err != nil {
		return err
	}
	db := map[string]bool{}
	for _, p := range pods {
		_, pg := p.Labels["cnpg.io/cluster"]
		_, my := p.Labels[cellv1.GroupVersion.Group+"/database"]
		for _, vol := range p.Spec.Volumes {
			if c := vol.PersistentVolumeClaim; c != nil && (pg || my) {
				db[p.Namespace+"/"+c.ClaimName] = true
			}
		}
	}
	use := map[string]*diskUse{}
	for _, vol := range vols {
		name, ok := strings.CutPrefix(vol.Namespace, "app-")
		if !ok {
			continue
		}
		if use[name] == nil {
			use[name] = &diskUse{App: name}
		}
		if db[vol.Namespace+"/"+vol.Claim] {
			use[name].Database += vol.Bytes
		} else {
			use[name].Files += vol.Bytes
		}
	}
	installed := map[string]*cellv1.App{}
	for i := range apps.Items {
		installed[apps.Items[i].Name] = &apps.Items[i]
	}
	newest, err := s.newestBackups(ctx)
	if err != nil {
		return err
	}
	for name, u := range use {
		switch a := installed[name]; {
		case a == nil:
			v.Leftovers = append(v.Leftovers, leftover{App: name, Size: u.Files + u.Database, Backup: newest[name]})
		case !a.Spec.IsAssistant(): // a person's assistant is theirs (E-506)
			v.Apps = append(v.Apps, *u)
		}
	}
	slices.SortFunc(v.Apps, func(a, b diskUse) int { return cmp.Compare(b.Files+b.Database, a.Files+a.Database) })
	slices.SortFunc(v.Leftovers, func(a, b leftover) int { return cmp.Compare(b.Size, a.Size) })
	writeJSON(w, http.StatusOK, v)
	return nil
}

// newestBackups is when the newest completed backup of each app was done.
func (s *Server) newestBackups(ctx context.Context) (map[string]*time.Time, error) {
	var list cellv1.BackupList
	if err := s.Kube.List(ctx, &list); err != nil {
		return nil, err
	}
	out := map[string]*time.Time{}
	for _, b := range list.Items {
		if c := b.Status.CompletedAt; b.Status.Phase == cellv1.RunCompleted && c != nil && (out[b.Spec.App] == nil || c.After(*out[b.Spec.App])) {
			t := c.UTC()
			out[b.Spec.App] = &t
		}
	}
	return out, nil
}

// removeLeftover proposes deleting the data a removed app left in the cell
// (E-564): a removal of an app that is gone, with its data. It waits for an
// admin; its backups stay.
func (s *Server) removeLeftover(w http.ResponseWriter, r *http.Request, c *Caller) error {
	name := r.PathValue("name")
	err := s.Kube.Get(r.Context(), client.ObjectKey{Name: name}, &cellv1.App{})
	switch {
	case err == nil:
		return errorf(http.StatusConflict, "app %s is installed: its data is in use, remove the app with its data instead", name)
	case !apierrors.IsNotFound(err):
		return err
	}
	vols, _ := s.volumes(r.Context())
	if !slices.ContainsFunc(vols, func(v volume) bool { return v.Namespace == "app-"+name }) {
		return errorf(http.StatusNotFound, "no app named %s left data in the cell", name)
	}
	reason := r.URL.Query().Get("reason")
	if reason == "" {
		reason = "delete the data " + name + " left when it was removed"
	}
	return s.record(r.Context(), c, w, cellv1.ChangeRequestSpec{App: name, Action: "remove", Reason: reason, Risk: "high", DeleteData: true})
}
