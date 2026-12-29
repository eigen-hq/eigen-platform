package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
)

// Models the cell runs (E-230): an admin adds, changes and removes them;
// apps, agents and outside clients ask the gateway for them by name. The
// platform refuses none for lack of hardware: a copy no machine can take
// waits and says why.

type localModelView struct {
	Name string `json:"name"`
	// Model is the name clients ask the gateway for: cell- and the name.
	Model    string `json:"model"`
	File     string `json:"file"`
	Replicas int32  `json:"replicas"`
	Memory   string `json:"memory"`
	Storage  string `json:"storage"`
	Ready    int32  `json:"ready"`
	Waiting  string `json:"waiting,omitempty"`
	// Problem is why a copy stopped and does not answer, in words; Raw is what
	// it said itself (E-1560).
	Problem string `json:"problem,omitempty" said:"platform"`
	Raw     string `json:"raw,omitempty"`
	// Main: the cell's agents and apps think with it unless they name another.
	Main bool `json:"main,omitempty"`
	// Apps and Agents ask for it now.
	Apps   []string `json:"apps"`
	Agents []string `json:"agents"`
	// Room tells, while a copy waits, that no machine has the memory it
	// needs (E-281).
	Room string `json:"room,omitempty" said:"platform"`
	// Embeddings: it turns texts into vectors and answers nothing (E-482).
	// Search: the search of the knowledge uses it and keeps it.
	Embeddings bool `json:"embeddings,omitempty"`
	Search     bool `json:"search,omitempty"`
}

func (s *Server) listLocalModels(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ctx := r.Context()
	var models cellv1.ModelList
	var apps cellv1.AppList
	var agents cellv1.AgentList
	for _, l := range []client.ObjectList{&models, &apps, &agents} {
		if err := s.Kube.List(ctx, l); err != nil {
			return err
		}
	}
	machines, err := s.modelRoom(ctx)
	if err != nil {
		return err
	}
	providers, _, err := s.models(ctx)
	if err != nil {
		return err
	}
	out := []localModelView{}
	for i := range models.Items {
		v := viewLocalModel(&models.Items[i])
		v.Main = thinksWith(providers, v.Model)
		if v.Waiting != "" {
			v.Room = roomFor(machines, models.Items[i].Spec.Resources.Requests.Memory().Value())
		}
		for _, a := range apps.Items {
			if slices.ContainsFunc(a.Spec.Needs.Models, func(m cellv1.AppModel) bool { return m.Target() == v.Model }) {
				v.Apps = append(v.Apps, a.Name)
			}
		}
		for _, a := range agents.Items {
			if a.Spec.Model == v.Model {
				v.Agents = append(v.Agents, a.Name)
			}
		}
		out = append(out, v)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func viewLocalModel(m *cellv1.Model) localModelView {
	v := localModelView{Name: m.Name, Model: cell.LocalModelPrefix + m.Name, File: m.Spec.File, Replicas: 1,
		Memory: m.Spec.Resources.Requests.Memory().String(), Ready: m.Status.Ready, Waiting: m.Status.Waiting, Apps: []string{}, Agents: []string{},
		Embeddings: m.Spec.Embeddings, Search: m.Name == cell.SearchModel}
	if m.Spec.Replicas != nil {
		v.Replicas = *m.Spec.Replicas
	}
	if m.Status.Ready < v.Replicas {
		v.Raw = m.Status.Problem
		v.Problem = whyStopped(v.Raw, gib(m.Spec.Resources.Requests.Memory().Value()))
	}
	if m.Spec.Storage != nil {
		v.Storage = m.Spec.Storage.String()
	}
	return v
}

// thinksWith tells whether the cell's provider is its own model.
func thinksWith(v cell.ModelsView, model string) bool {
	return slices.ContainsFunc(v.Providers, func(p cell.ProviderView) bool { return p.Provider == cell.ProviderCell && p.Model == model })
}

// setLocalModel adds a model the cell runs or changes it. Its storage
// stays as it was made.
func (s *Server) setLocalModel(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		File     string `json:"file"`
		Replicas *int32 `json:"replicas"`
		Memory   string `json:"memory"`
		Storage  string `json:"storage"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	name := r.PathValue("name")
	if !cell.LocalModelName.MatchString(name) {
		return errorf(http.StatusBadRequest, "This name does not work | It takes small letters, digits and dashes, 40 at most. | Try one like small-1.")
	}
	if name == cell.SearchModel {
		return searchModelStays()
	}
	ctx := r.Context()
	var m cellv1.Model
	err := s.Kube.Get(ctx, client.ObjectKey{Name: name}, &m)
	exists := err == nil
	if err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	var was *cellv1.Model
	if exists {
		was = &m
	}
	if err := s.fillModel(ctx, name, was, &req.File, &req.Memory, &req.Storage); err != nil {
		return err
	}
	mem, err := cell.ParseSize(req.Memory)
	if err != nil {
		return errorf(http.StatusBadRequest, "This size does not work | The model needs memory to think. | Enter one like 8 GB, or leave it empty and I work it out.")
	}
	if req.Storage != "" {
		q, err := cell.ParseSize(req.Storage)
		if err != nil {
			return errorf(http.StatusBadRequest, "The size is missing | The model needs room on the disk. | Enter one like 8 GB.")
		}
		m.Spec.Storage = &q
	}
	m.Spec.File, m.Spec.Replicas = req.File, req.Replicas
	if m.Spec.Resources.Requests == nil {
		m.Spec.Resources.Requests = corev1.ResourceList{}
	}
	m.Spec.Resources.Requests[corev1.ResourceMemory] = mem
	// An agent's call is a proposal in its task (E-282): checked as the
	// model would be saved, and kept for an admin to approve.
	dry := c.Role == RoleAgent
	var update []client.UpdateOption
	var create []client.CreateOption
	if dry {
		update, create = append(update, client.DryRunAll), append(create, client.DryRunAll)
	}
	m.Name = name
	if exists {
		err = s.Kube.Update(ctx, &m, update...)
	} else {
		err = s.Kube.Create(ctx, &m, create...)
	}
	switch {
	case apierrors.IsInvalid(err):
		return notTaken(err)
	case apierrors.IsConflict(err) || apierrors.IsAlreadyExists(err):
		return errorf(http.StatusConflict, "Someone changed this at the same time | %s looks different by now. | Try again.", name)
	case err != nil:
		return err
	}
	if dry {
		raw, err := json.Marshal(cellModelProposal{Name: name, File: req.File, Replicas: req.Replicas, Memory: req.Memory, Storage: req.Storage})
		if err != nil {
			return err
		}
		return s.keepProposal(w, r, "setCellModel", raw, nil)
	}
	affects(ctx, "model/"+name)
	writeJSON(w, http.StatusOK, viewLocalModel(&m))
	return nil
}

// removeLocalModel removes a model the cell runs, even one apps or agents
// still ask for: their calls fail until they name another.
func (s *Server) removeLocalModel(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	name := r.PathValue("name")
	if name == cell.SearchModel {
		return searchModelStays()
	}
	providers, _, err := s.models(r.Context())
	if err != nil {
		return err
	}
	if thinksWith(providers, cell.LocalModelPrefix+name) {
		return errorf(http.StatusConflict, "Your cell thinks with this model | Without it the agents and apps that name no other one get no answer. | Choose another one for them first, then remove this one (setModels)")
	}
	for _, w := range providers.Ways {
		if slices.ContainsFunc(w.Models, func(x cell.WayModel) bool { return x.Model == cell.LocalModelPrefix+name }) {
			return errorf(http.StatusConflict, "This model has work of its own here | Somebody chose it for one of the jobs under AI. | Choose another one for that job, then remove this one (setModelJob)")
		}
	}
	m := &cellv1.Model{}
	m.Name = name
	err = s.Kube.Delete(r.Context(), m)
	if apierrors.IsNotFound(err) {
		return errorf(http.StatusNotFound, "There is no model called %s | It was removed, or it has another name. | See what is there (getModels)", name)
	}
	if err != nil {
		return err
	}
	affects(r.Context(), "model/"+name)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// What memory each machine has for copies of a model (E-281): the operator
// tells it every 30 seconds; nothing is refused for it.

type roomView struct {
	Machines []machineRoomView `json:"machines"`
	// Copies of the memory asked for that fit now, on all open machines.
	Copies *int64 `json:"copies,omitempty"`
}

type machineRoomView struct {
	Name string `json:"name"`
	// Memory is what the machine offers pods, Requested what its pods ask
	// for, in bytes.
	Memory    int64 `json:"memory"`
	Requested int64 `json:"requested"`
	// Free is what a new copy may take there: with model, its own copies
	// count as free, as a change replaces them.
	Free int64 `json:"free"`
	// Open: ready and taking new pods.
	Open   bool   `json:"open"`
	Copies *int64 `json:"copies,omitempty"`
}

func (s *Server) getModelRoom(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	q := r.URL.Query()
	var need int64
	if v := q.Get("memory"); v != "" {
		mem, err := cell.ParseSize(v)
		if err != nil {
			return errorf(http.StatusBadRequest, "The memory is missing | The model needs it to think. | Enter one like 8 GB.")
		}
		need = mem.Value()
	}
	machines, err := s.modelRoom(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, copiesRoom(machines, need, q.Get("model")))
	return nil
}

// modelRoom reads what the operator told; none before it told.
func (s *Server) modelRoom(ctx context.Context) ([]cell.MachineRoom, error) {
	var cm corev1.ConfigMap
	if err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.ModelsRoom}, &cm); err != nil {
		return nil, client.IgnoreNotFound(err)
	}
	var out []cell.MachineRoom
	if err := json.Unmarshal([]byte(cm.Data[cell.ModelsRoomKey]), &out); err != nil {
		return nil, fmt.Errorf("%s: %w", cell.ModelsRoom, err)
	}
	return out, nil
}

// room is each machine's memory for a copy, and with need how many copies
// of it fit there and in all.
func copiesRoom(machines []cell.MachineRoom, need int64, model string) roomView {
	v := roomView{Machines: []machineRoomView{}}
	var all int64
	for _, m := range machines {
		mv := machineRoomView{Name: m.Name, Memory: m.Memory, Requested: m.Requested, Open: m.Open,
			Free: max(m.Memory-m.Requested+m.Models[model], 0)}
		if need > 0 {
			n := int64(0)
			if m.Open {
				n = mv.Free / need
			}
			mv.Copies = &n
			all += n
		}
		v.Machines = append(v.Machines, mv)
	}
	if need > 0 {
		v.Copies = &all
	}
	return v
}

// roomFor says why a copy that needs need waits, when it is memory: no
// open machine has that much free. "" when one has, or nothing was told.
func roomFor(machines []cell.MachineRoom, need int64) string {
	best, at := mostFree(machines)
	switch {
	case len(machines) == 0 || need <= 0 || best >= need:
		return ""
	case best < 0:
		return "a copy needs " + gib(need) + "; no machine takes new copies now"
	}
	return fmt.Sprintf("a copy needs %s; the most a machine has free is %s (%s)", gib(need), health.Left(float64(max(best, 0))), at)
}

// mostFree is the most memory an open machine has free and its name; -1
// when no machine takes new pods.
func mostFree(machines []cell.MachineRoom) (int64, string) {
	best, at := int64(-1), ""
	for _, m := range machines {
		if free := m.Memory - m.Requested; m.Open && free > best {
			best, at = free, m.Name
		}
	}
	return best, at
}

// gib writes bytes in GiB, to a tenth.
func gib(n int64) string {
	return health.Size(float64(n))
}

// cellModelProposal is a model the cell runs that an agent proposes
// (E-282): setCellModel's body and the model's name.
type cellModelProposal struct {
	Name     string `json:"name"`
	File     string `json:"file"`
	Replicas *int32 `json:"replicas,omitempty"`
	Memory   string `json:"memory"`
	Storage  string `json:"storage,omitempty"`
}

// cellModelApproval makes the approved proposal setCellModel's request.
func cellModelApproval(_ *Server, r *http.Request, values []byte) (*http.Request, error) {
	var q cellModelProposal
	if err := json.Unmarshal(values, &q); err != nil {
		return nil, fmt.Errorf("proposed model: %w", err)
	}
	return askedWith(r, "name", q.Name, struct {
		File     string `json:"file"`
		Replicas *int32 `json:"replicas,omitempty"`
		Memory   string `json:"memory"`
		Storage  string `json:"storage,omitempty"`
	}{q.File, q.Replicas, q.Memory, q.Storage})
}

// cellModelDone tells the agent the model is saved and how many of its
// copies fit now (E-281).
func cellModelDone(ctx context.Context, s *Server, answer []byte) (string, error) {
	var v localModelView
	if err := json.Unmarshal(answer, &v); err != nil {
		return "", fmt.Errorf("saved model: %w", err)
	}
	text := "the model " + v.Model + " is saved; apps and agents reach it by that name once a copy answers, after its file is downloaded"
	mem, err := resource.ParseQuantity(v.Memory)
	if err != nil || v.Replicas == 0 {
		return text, nil
	}
	machines, err := s.modelRoom(ctx)
	if err != nil || len(machines) == 0 {
		return text, nil
	}
	fit := copiesRoom(machines, mem.Value(), v.Model).Copies
	if fit != nil && *fit < int64(v.Replicas) {
		text += fmt.Sprintf("; %d of its %d copies fit on the machines now, the others wait until one has %s free", min(*fit, int64(v.Replicas)), v.Replicas, gib(mem.Value()))
	}
	return text, nil
}
