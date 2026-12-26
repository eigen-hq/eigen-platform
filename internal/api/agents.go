package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	apidoc "github.com/eigen-hq/eigen-platform/api"
	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// operation is one operation of api/openapi.yaml. Those marked x-agent are
// the agents' tools (E-96), the only calls an agent makes in a task (E-97);
// the id names any call in the action record.
type operation struct {
	ID          string `json:"operationId"`
	Description string `json:"description"`
	// Asked is how people ask for it where they use other words than the
	// description does, one way after the other, split by "; " (E-1201).
	Asked string `json:"x-asked"`
	Agent bool   `json:"x-agent"`
	// Assistant makes it a tool of its own for people's assistants (E-141).
	Assistant *assistantSays `json:"x-assistant"`
	// Reads says that it only looks, though it takes a body.
	Reads bool `json:"x-reads"`
	// App lets apps call it for the person signed in to them, as they call
	// the assistants' tools (E-445), without making it one of those.
	App bool `json:"x-app"`
	// Closed is why no AI calls it; every other operation is open to a
	// person's assistant and to the agents, with callOperation (E-710).
	Closed string `json:"x-closed"`
	// ForPerson says that only the person reads its answer: a secret, a file.
	ForPerson bool `json:"x-for-person"`
	// NeedsYes is why the person says yes to exactly this call: it cannot
	// be undone or costs money.
	NeedsYes string `json:"x-needs-yes"`
	// Opens says that it gives rights or reach.
	Opens bool `json:"x-opens"`
	// Fresh says where the marks above do not tell whether whoever calls it
	// signed in a short while ago (E-1142).
	Fresh *bool `json:"x-fresh"`
}

// assistantSays is what an assistant reads of an operation that is a tool of
// its own (E-1200). The operation's description is for everyone else.
type assistantSays struct {
	Title string `json:"title"`
	Says  string `json:"says"`
	// Adds says that it only adds something, Outside that it reaches outside
	// the cell.
	Adds    bool `json:"adds"`
	Outside bool `json:"outside"`
	// Without are the arguments left to callOperation: a tool is read with
	// every message, and hardly any call needs them.
	Without []string `json:"without"`
}

// directly refuses a person's assistant what the contract closes to every
// AI, and what goes through callOperation alone: a call with a credential
// or an answer only the person handles, or one that needs their yes
// (E-710).
func directly(ctx context.Context, rt route) error {
	ops, err := callables()
	if err != nil {
		return err
	}
	of, err := operationOf(rt)
	if err != nil {
		return err
	}
	op := ops[of.ID]
	switch through, _ := ctx.Value(throughKey{}).(bool); {
	case op == nil:
		return errorf(http.StatusForbidden, "an assistant does not call %s %s: the contract does not name it", rt.method, rt.path)
	case rt.path == toolsPath:
		// How its tools come to it.
	case op.Closed != "":
		return errorf(http.StatusForbidden, "an assistant does not call %s: %s", op.ID, op.Closed)
	case !through && op.Assistant == nil && (op.ForPerson || op.NeedsYes != "" || len(op.enter) > 0):
		return errorf(http.StatusForbidden, "an assistant calls %s with callOperation, which keeps what is the person's with them", op.ID)
	}
	return nil
}

// operations maps "METHOD /path" of every operation to it.
var operations = sync.OnceValues(func() (map[string]operation, error) {
	var doc struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := yaml.Unmarshal(apidoc.OpenAPI, &doc); err != nil {
		return nil, fmt.Errorf("openapi.yaml: %w", err)
	}
	ops := map[string]operation{}
	for path, item := range doc.Paths {
		for method, raw := range item {
			var op operation
			if method == "parameters" || json.Unmarshal(raw, &op) != nil {
				continue
			}
			ops[strings.ToUpper(method)+" "+path] = op
		}
	}
	return ops, nil
})

type agentKey struct{}

// agentOf is the Agent of the request's agent caller (nil for people).
func agentOf(ctx context.Context) *cellv1.Agent {
	a, _ := ctx.Value(agentKey{}).(*cellv1.Agent)
	return a
}

// withAgent finds the Agent behind an agent's account,
// cell-agent-<name>.<uid> (E-97). An account in the agents' group without
// one may do nothing, nor may the account of an earlier Agent of the name:
// its tokens may still be cached after the account went.
func (s *Server) withAgent(ctx context.Context, c *Caller) (context.Context, error) {
	name, uid, ok := cell.AgentOf(c.Username)
	if !ok {
		return nil, errorf(http.StatusForbidden, "%s is in group %s but no agent of the cell", c.Username, GroupAgents)
	}
	var a cellv1.Agent
	if err := s.Kube.Get(ctx, client.ObjectKey{Name: name}, &a); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, errorf(http.StatusForbidden, "%s is in group %s but there is no agent %s", c.Username, GroupAgents, name)
		}
		return nil, err
	}
	if string(a.UID) != uid {
		return nil, errorf(http.StatusForbidden, "%s is the account of an earlier agent %s", c.Username, name)
	}
	if !a.DeletionTimestamp.IsZero() {
		return nil, errorf(http.StatusForbidden, "agent %s is being deleted", name)
	}
	return context.WithValue(ctx, agentKey{}, &a), nil
}

// mayTake refuses a task the agent does not take: another kind, or an app
// that is not its own.
func mayTake(a *cellv1.Agent, kind, app string) error {
	if a.Spec.Takes(kind, app) {
		return nil
	}
	about := "the whole cell"
	if app != "" {
		about = "app " + app
	}
	return errorf(http.StatusForbidden, "agent %s takes no %s task about %s", a.Name, kind, about)
}

// mayCall refuses an operation that is not one of the agent's tools, unless
// it was given this one past them (E-462).
func mayCall(a *cellv1.Agent, method, path string, given bool) error {
	ops, err := operations()
	if err != nil {
		return err
	}
	if op := ops[method+" "+path]; !op.Agent || !given && !a.Spec.MayCall(op.ID) {
		return errorf(http.StatusForbidden, "%s %s is not a tool of agent %s", method, path, a.Name)
	}
	return nil
}

type agentView struct {
	Name         string   `json:"name"`
	Kinds        []string `json:"kinds"`
	Apps         []string `json:"apps"`
	Tools        []string `json:"tools"`
	Instructions string   `json:"instructions"`
	Paused       bool     `json:"paused,omitempty"`
	MaxTasks     int32    `json:"maxTasks,omitempty"`
	// Model is the agent's own model; empty for the cell's (E-201).
	Model string `json:"model,omitempty"`
	// AskFirst are the kinds of its change that wait for a person (E-205).
	AskFirst []string `json:"askFirst,omitempty"`
	// Card is the agent's A2A card, for one that answers over A2A (E-145).
	Card string `json:"card,omitempty"`
	// WithoutKinds and WithoutTools are what an admin took from the agent
	// (E-224).
	WithoutKinds []string `json:"withoutKinds,omitempty"`
	WithoutTools []string `json:"withoutTools,omitempty"`
	// Rights are what an admin gave it for good when it asked (E-462).
	Rights []agentRightView `json:"rights,omitempty"`
	// AllTools are the tools its Tools name, * spelled out, for the
	// console to take some away.
	AllTools []string `json:"allTools,omitempty"`
	// Version changes with every change of the agent.
	Version string `json:"version,omitempty"`
}

type agentRightView struct {
	Tool string    `json:"tool"`
	App  string    `json:"app"`
	By   string    `json:"by"`
	At   time.Time `json:"at"`
}

func viewAgentRights(a *cellv1.Agent) []agentRightView {
	var out []agentRightView
	for _, r := range a.Spec.Rights {
		out = append(out, agentRightView{Tool: r.Tool, App: r.App, By: r.By, At: r.At.Time})
	}
	return out
}

// toolsOf spells out the tools named, * as every x-agent operation.
func toolsOf(names []string) []string {
	ops, err := operations()
	if err != nil {
		return nil
	}
	var out []string
	for _, op := range ops {
		if op.Agent && op.ID != "" && (slices.Contains(names, "*") || slices.Contains(names, op.ID)) {
			out = append(out, op.ID)
		}
	}
	slices.Sort(out)
	return out
}

// The cell's agents for admins (E-160): what each takes and may call,
// whether it is paused, and its A2A card.
func (s *Server) listAgents(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var l cellv1.AgentList
	if err := s.Kube.List(r.Context(), &l); err != nil {
		return err
	}
	out := make([]agentView, 0, len(l.Items))
	for i := range l.Items {
		if a := &l.Items[i]; a.DeletionTimestamp.IsZero() {
			out = append(out, s.rosterView(a))
		}
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) rosterView(a *cellv1.Agent) agentView {
	v := agentView{Name: a.Name, Kinds: a.Spec.Kinds, Apps: a.Spec.Apps, Tools: a.Spec.Tools, Instructions: a.Spec.Instructions, Paused: a.Spec.Paused, MaxTasks: a.Spec.MaxTasks, Model: a.Spec.Model, AskFirst: a.Spec.AskFirst, WithoutKinds: a.Spec.WithoutKinds, WithoutTools: a.Spec.WithoutTools, Rights: viewAgentRights(a), AllTools: toolsOf(a.Spec.Tools), Version: a.ResourceVersion}
	if s.A2A != nil && a.Spec.Takes("ask", "") {
		v.Card = s.A2A.URL + "/v0/agents/" + a.Name + "/a2a/.well-known/agent-card.json"
	}
	return v
}

// updateAgent changes what admins may change of an agent: whether it is
// paused (E-160), its model, instructions and task limit (E-201), and the
// kinds of change it asks a person for first (E-205). Kinds, apps and
// tools come with each release; an admin takes kinds and tools away
// (E-224).
func (s *Server) updateAgent(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var req struct {
		Paused       *bool    `json:"paused"`
		Model        *string  `json:"model"`
		Instructions *string  `json:"instructions"`
		MaxTasks     *int32   `json:"maxTasks"`
		AskFirst     []string `json:"askFirst"`
		WithoutKinds []string `json:"withoutKinds"`
		WithoutTools []string `json:"withoutTools"`
		// Version is the agent's version the lists were made from; a save
		// over a newer one is refused, so no switch is lost.
		Version string `json:"version"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	spec := map[string]any{}
	if req.Paused != nil {
		spec["paused"] = *req.Paused
	}
	if req.Instructions != nil {
		spec["instructions"] = *req.Instructions
	}
	if req.MaxTasks != nil {
		spec["maxTasks"] = *req.MaxTasks
	}
	if req.AskFirst != nil {
		spec["askFirst"] = req.AskFirst
	}
	if (req.WithoutKinds != nil || req.WithoutTools != nil) && req.Version == "" {
		return errorf(http.StatusBadRequest, "withoutKinds and withoutTools need the version they were made from")
	}
	if req.WithoutKinds != nil {
		spec["withoutKinds"] = req.WithoutKinds
	}
	if req.WithoutTools != nil {
		spec["withoutTools"] = req.WithoutTools
	}
	if req.Model != nil {
		spec["model"] = nil
		if *req.Model != "" {
			spec["model"] = *req.Model
		}
	}
	if len(spec) == 0 {
		return errorf(http.StatusBadRequest, "send paused, model, instructions, maxTasks, askFirst, withoutKinds or withoutTools")
	}
	var a cellv1.Agent
	if err := s.Kube.Get(r.Context(), client.ObjectKey{Name: r.PathValue("name")}, &a); apierrors.IsNotFound(err) || err == nil && !a.DeletionTimestamp.IsZero() {
		return errorf(http.StatusNotFound, "There is no agent called %s | It was removed, or it has another name. | See who is there under AI (listAgents)", r.PathValue("name"))
	} else if err != nil {
		return err
	}
	// A tool a release dropped may stay switched off, in case a later one
	// brings it back.
	all := toolsOf([]string{"*"})
	for _, t := range req.WithoutTools {
		if !slices.Contains(all, t) && !slices.Contains(a.Spec.WithoutTools, t) {
			return errorf(http.StatusBadRequest, "withoutTools: %s is no tool of the API", t)
		}
	}
	if req.Model != nil {
		v, _, err := s.models(r.Context())
		if err != nil {
			return err
		}
		if err := checkModel(*req.Model, v); err != nil {
			return err
		}
	}
	body := map[string]any{"spec": spec}
	if req.Version != "" {
		body["metadata"] = map[string]any{"resourceVersion": req.Version}
	}
	patch, err := json.Marshal(body)
	if err != nil {
		return err
	}
	if err := s.Kube.Patch(r.Context(), &a, client.RawPatch(types.MergePatchType, patch)); err != nil {
		if apierrors.IsConflict(err) {
			return errorf(http.StatusConflict, "Someone changed this agent at the same time | %s looks different by now. | Open it again, then save.", a.Name)
		}
		if apierrors.IsInvalid(err) {
			return notTaken(err)
		}
		return err
	}
	writeJSON(w, http.StatusOK, s.rosterView(&a))
	return nil
}

// modelOf is the model agent a calls: its own, or the cell's.
func modelOf(a *cellv1.Agent, cellModel string) string {
	if m := a.Spec.Model; m != "" && m != cell.ModelAlias {
		return m
	}
	return cellModel
}

func (s *Server) whoami(w http.ResponseWriter, r *http.Request, c *Caller) error {
	out := struct {
		*Caller
		Agent *agentView `json:"agent,omitempty"`
		// AgentReady is whether the agents have a model to answer with.
		AgentReady *bool `json:"agentReady,omitempty"`
		// OnDuty is the admin whose assistant does their work instead (E-893).
		OnDuty string `json:"onDuty,omitempty"`
		// Outside is there for someone from outside alone (E-939).
		Outside *outsideView `json:"outside,omitempty"`
	}{Caller: c}
	s.noteSignIn(r.Context(), c)
	// Who they are does not wait for what they read.
	if err := s.learnLanguage(r, c); err != nil {
		s.log().Warn("the language somebody reads is not kept yet", "error", err)
	}
	var err error
	if out.Outside, err = s.outside(r.Context(), c); err != nil {
		return err
	}
	if out.Outside != nil {
		writeJSON(w, http.StatusOK, out)
		return nil
	}
	if a := agentOf(r.Context()); a != nil {
		out.Agent = &agentView{Name: a.Name, Kinds: a.Spec.Kinds, Apps: a.Spec.Apps, Tools: a.Spec.Tools, Instructions: a.Spec.Instructions, MaxTasks: a.Spec.MaxTasks, Model: a.Spec.Model, WithoutTools: a.Spec.WithoutTools, Rights: viewAgentRights(a)}
		// Pages are read only while web access is on (E-359). The search
		// stays in sight: an agent that wants it asks for the yes (E-938).
		on, err := s.webOn(r.Context())
		if err != nil {
			return err
		}
		if !on {
			out.Agent.WithoutTools = append(slices.Clone(out.Agent.WithoutTools), "readWebPage")
		}
	}
	if c.Role != RoleAgent {
		v, _, err := s.models(r.Context())
		if err != nil {
			return err
		}
		ready := v.Configured || v.Pending
		out.AgentReady = &ready
		if !ready && c.Role == RoleAdmin {
			d, err := s.dutyHeld(r.Context())
			if err != nil {
				return err
			}
			if d != nil {
				out.OnDuty = d.Name
			}
		}
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}
