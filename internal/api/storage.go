package api

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
)

// What takes the disks' room per app, and what could go (E-564): Longhorn's
// actual size of each volume, every copy counted. A cell without Longhorn
// does not measure it.

type storageView struct {
	Measured  bool       `json:"measured"`
	Apps      []diskUse  `json:"apps"`
	Leftovers []leftover `json:"leftovers"`
	// Assistants is what people's own assistants take, all together: whose
	// takes what is theirs (E-506). Nil without one, and for an app's agent.
	Assistants *lying `json:"assistants,omitempty"`
	// Files is the room of the files apps keep in the cell's object storage
	// (E-642); nil before the operator measured it.
	Files *filesView `json:"files,omitempty"`
}

// filesView is the room for files: what they may take together, what they
// take, and what still fits.
type filesView struct {
	Limit int64 `json:"limit"`
	Auto  int64 `json:"auto"`
	Max   int64 `json:"max"`
	Used  int64 `json:"used"`
	Free  int64 `json:"free"`
	// Own: an admin set the limit; else the rule did.
	Own bool `json:"own"`
	// Plan: the host's plan is what bounds it.
	Plan bool `json:"plan"`
	// Disk is the size of the disk they lie on, Machine whose it is.
	Disk    int64     `json:"disk"`
	Machine string    `json:"machine"`
	Apps    []fileUse `json:"apps"`
}

type fileUse struct {
	App   string `json:"app"`
	Bytes int64  `json:"bytes"`
}

// fileRoom reads the room for files; own replaces the admin's limit where it
// is not nil.
func (s *Server) fileRoom(ctx context.Context, own *int64) (*filesView, error) {
	cm, err := s.systemConfig(ctx, cell.FilesConfig)
	if err != nil {
		return nil, err
	}
	m, set, err := cell.ReadFiles(cm)
	if err != nil || m == nil || m.DiskSize == 0 {
		return nil, err
	}
	if own != nil {
		set = *own
	}
	r := m.Room(set)
	v := &filesView{Limit: r.Limit, Auto: r.Auto, Max: r.Max, Used: r.Used, Free: r.Free, Own: set > 0,
		Plan: m.Plan > 0 && r.Max == m.Plan, Disk: m.DiskSize, Machine: m.Machine, Apps: []fileUse{}}
	use := map[string]int64{}
	for name, n := range m.Buckets {
		// app-<name>-<six hex digits> (bucketName there).
		if app, ok := strings.CutPrefix(name, "app-"); ok && len(app) > 7 {
			use[app[:len(app)-7]] += n
		}
	}
	for app, n := range use {
		v.Apps = append(v.Apps, fileUse{App: app, Bytes: n})
	}
	slices.SortFunc(v.Apps, func(a, b fileUse) int {
		return cmp.Or(cmp.Compare(b.Bytes, a.Bytes), strings.Compare(a.App, b.App))
	})
	return v, nil
}

// setFileRoom sets how much the files may take together; 0 gives it back
// to the rule. The operator applies it within a minute. A limit below what
// they take deletes nothing: apps save nothing new until it fits again.
func (s *Server) setFileRoom(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var in struct {
		Limit *int64 `json:"limit"`
	}
	if err := readJSON(r, &in); err != nil {
		return err
	}
	if in.Limit == nil {
		return errorf(http.StatusBadRequest, "limit: the bytes the files may take, or 0 for the automatic size")
	}
	v, err := s.fileRoom(r.Context(), in.Limit)
	if err != nil {
		return err
	}
	if v == nil {
		return errorf(http.StatusConflict, "A limit is not possible here | This cell does not measure how much room files take. | Ask whoever set up this cell: the storage its installer brings can do it.")
	}
	if n := *in.Limit; n != 0 && (n < cell.FilesLimitMin || n > v.Max) {
		return errorf(http.StatusBadRequest, "This size does not fit here | Between %s and %s is possible. The rest stays free so the cell keeps running. | Pick a size in between, or let the cell decide. | raw: 0 is the automatic size",
			health.Bytes(cell.FilesLimitMin), health.Bytes(v.Max))
	}
	var value any
	if *in.Limit > 0 {
		value = strconv.FormatInt(*in.Limit, 10)
	}
	if err := s.patchConfig(r.Context(), cell.FilesConfig, map[string]any{cell.FilesLimitKey: value}); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

type diskUse struct {
	App      string `json:"app"`
	Files    int64  `json:"files"`
	Database int64  `json:"database"`
	lying
}

// lying is where data lies (E-1825): the bytes on each machine that holds
// some, every copy counted where it lies. Empty where Longhorn does not say.
type lying struct {
	On []diskOn `json:"on,omitempty"`
}

type diskOn struct {
	Machine string `json:"machine"`
	Bytes   int64  `json:"bytes"`
}

func (p *lying) put(machine string, bytes int64) {
	if machine == "" || bytes == 0 {
		return
	}
	i, ok := slices.BinarySearchFunc(p.On, machine, func(o diskOn, m string) int { return strings.Compare(o.Machine, m) })
	if !ok {
		p.On = slices.Insert(p.On, i, diskOn{Machine: machine})
	}
	p.On[i].Bytes += bytes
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
	// One is what a copy takes, On the machines that hold one.
	One int64
	On  []string
}

// volumes are the Longhorn volumes of claims; ok is false on a cell
// without Longhorn. A refused read is an error: a missing right must not
// look like a cell that measures nothing.
func (s *Server) volumes(ctx context.Context) ([]volume, bool, error) {
	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(schema.GroupVersionKind{Group: "longhorn.io", Version: "v1beta2", Kind: "VolumeList"})
	if err := s.Kube.List(ctx, list, client.InNamespace("longhorn-system")); apierrors.IsForbidden(err) {
		return nil, false, err
	} else if err != nil {
		return nil, false, nil
	}
	lies := s.copiesOn(ctx)
	var out []volume
	for _, v := range list.Items {
		ns, _, _ := unstructured.NestedString(v.Object, "status", "kubernetesStatus", "namespace")
		claim, _, _ := unstructured.NestedString(v.Object, "status", "kubernetesStatus", "pvcName")
		size, _, _ := unstructured.NestedFieldNoCopy(v.Object, "status", "actualSize")
		copies, _, _ := unstructured.NestedInt64(v.Object, "spec", "numberOfReplicas")
		if ns != "" && claim != "" {
			out = append(out, volume{Namespace: ns, Claim: claim, Bytes: number(size) * max(1, copies), One: number(size), On: lies[v.GetName()]})
		}
	}
	return out, true, nil
}

// copiesOn are the machines that hold a copy of each volume, by what their
// disks say they carry; a copy is named after its volume (pvc-…-r-1a2b3c4d).
func (s *Server) copiesOn(ctx context.Context) map[string][]string {
	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(schema.GroupVersionKind{Group: "longhorn.io", Version: "v1beta2", Kind: "NodeList"})
	out := map[string][]string{}
	if err := s.Kube.List(ctx, list, client.InNamespace("longhorn-system")); err != nil {
		return out // then nobody says where it lies, only how much it is
	}
	for _, n := range list.Items {
		disks, _, _ := unstructured.NestedMap(n.Object, "status", "diskStatus")
		for _, raw := range disks {
			d, _ := raw.(map[string]any)
			copies, _ := d["scheduledReplica"].(map[string]any)
			for name := range copies {
				if i := strings.LastIndex(name, "-r-"); i > 0 {
					out[name[:i]] = append(out[name[:i]], n.GetName())
				}
			}
		}
	}
	return out
}

// storage answers what each app takes and what could be cleaned up; an
// agent on a task about an app reads that app's.
func (s *Server) storage(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	only := ""
	if err := agentApp(ctx, &only); err != nil {
		return err
	}
	v := storageView{Apps: []diskUse{}, Leftovers: []leftover{}}
	vols, ok, err := s.volumes(ctx)
	if err != nil {
		return err
	}
	if !ok {
		writeJSON(w, http.StatusOK, v)
		return nil
	}
	v.Measured = true
	if v.Files, err = s.fileRoom(ctx, nil); err != nil {
		return err
	}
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
		if !ok || only != "" && name != only {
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
		for _, m := range vol.On {
			use[name].put(m, vol.One)
		}
	}
	// What an app keeps in its bucket is its files too, a removed one's
	// what it left.
	if v.Files != nil {
		for _, b := range v.Files.Apps {
			if only != "" && b.App != only || b.Bytes == 0 {
				continue
			}
			if use[b.App] == nil {
				use[b.App] = &diskUse{App: b.App}
			}
			use[b.App].Files += b.Bytes
			use[b.App].put(v.Files.Machine, b.Bytes)
		}
		if only != "" {
			v.Files.Apps = slices.DeleteFunc(v.Files.Apps, func(b fileUse) bool { return b.App != only })
		}
	}
	installed := map[string]*cellv1.App{}
	for i := range apps.Items {
		installed[apps.Items[i].Name] = &apps.Items[i]
	}
	if v.Files != nil {
		// A person's assistant is theirs (E-506).
		v.Files.Apps = slices.DeleteFunc(v.Files.Apps, func(b fileUse) bool {
			a := installed[b.App]
			return a != nil && a.Spec.IsAssistant()
		})
	}
	newest, err := s.newestBackups(ctx)
	if err != nil {
		return err
	}
	for name, u := range use {
		switch a := installed[name]; {
		case a == nil:
			if left, err := s.leftBehind(ctx, name); err != nil {
				return err
			} else if left {
				v.Leftovers = append(v.Leftovers, leftover{App: name, Size: u.Files + u.Database, Backup: newest[name]})
			}
		case !a.Spec.IsAssistant(): // a person's assistant is theirs (E-506)
			v.Apps = append(v.Apps, *u)
		case only == "":
			if v.Assistants == nil {
				v.Assistants = &lying{}
			}
			for _, o := range u.On {
				v.Assistants.put(o.Machine, o.Bytes)
			}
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

// leftBehind is whether app's namespace holds data kept for a reinstall:
// marked so, not on its way out (a removal with its data running) and not
// a restore test's copy, which goes by itself. It is what the operator
// deletes (deleteData).
func (s *Server) leftBehind(ctx context.Context, app string) (bool, error) {
	var ns corev1.Namespace
	if err := s.Kube.Get(ctx, client.ObjectKey{Name: "app-" + app}, &ns); err != nil {
		return false, client.IgnoreNotFound(err)
	}
	return ns.Labels[cellv1.LabelRetained] == "true" && ns.Labels[cellv1.LabelRestoreTest] == "" && ns.DeletionTimestamp.IsZero(), nil
}

// removeLeftover proposes deleting the data a removed app left in the cell
// (E-564): a removal of an app that is gone, with its data. It waits for an
// admin; its backups stay.
func (s *Server) removeLeftover(w http.ResponseWriter, r *http.Request, c *Caller) error {
	name := r.PathValue("name")
	err := s.Kube.Get(r.Context(), client.ObjectKey{Name: name}, &cellv1.App{})
	switch {
	case err == nil:
		return errorf(http.StatusConflict, "This data is still in use | %s runs with it. | Remove the app together with its data if you need neither.", name)
	case !apierrors.IsNotFound(err):
		return err
	}
	left, err := s.leftBehind(r.Context(), name)
	if err != nil {
		return err
	}
	if !left {
		return errorf(http.StatusNotFound, "There is no such data any more | Nothing of %s is left here. | Its backups may still hold it (listBackups)", name)
	}
	// Whoever approves reads what stays: no backup is taken first.
	newest, err := s.newestBackups(r.Context())
	if err != nil {
		return err
	}
	kept := "no backup holds it, so it is gone for good"
	if at := newest[name]; at != nil {
		kept = "its newest backup, of " + at.Format(cell.Stamp) + ", stays"
	}
	reason := cmp.Or(r.URL.Query().Get("reason"), "delete the data "+name+" left when it was removed") + "; " + kept
	return s.record(r.Context(), c, w, cellv1.ChangeRequestSpec{App: name, Action: "remove", Reason: reason, Risk: "high", DeleteData: true})
}
