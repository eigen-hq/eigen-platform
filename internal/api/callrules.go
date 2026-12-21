package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// Learned trust for calls inside an app (E-608). An agent's call of an
// app's own API, or of one of its MCP tools, that may change waits for a
// person as a plan step (E-535). When an admin approves such a step they
// may let calls like it run by themselves: the call as approved, every part
// pinned but the places they opened, as a rule of the app like a command's
// (E-531). A later call the rule covers applies itself as the task's
// person and is in the change log, a change of action call.

// toolMark is what an app says of one of its MCP tools (MCP's annotations).
type toolMark struct {
	ReadOnly    bool  `json:"readOnlyHint"`
	Destructive *bool `json:"destructiveHint"`
	OpenWorld   *bool `json:"openWorldHint"`
}

// never says why calls like c are never learned (E-608, E-95): the app's
// own marks on a tool, then the call itself (AppCall.Never).
func never(c cellv1.AppCall, m toolMark) string {
	switch {
	case m.Destructive != nil && *m.Destructive:
		return "the app marks the tool as one that may destroy data"
	case m.OpenWorld != nil && *m.OpenWorld:
		return "the app marks the tool as one that reaches outside the cell"
	}
	return c.Never()
}

// callOffer is what an admin's yes on a plan's call or tool step may make
// a rule of: the places they may open, or why calls like it are never
// learned.
type callOffer struct {
	Openable []string `json:"openable"`
	Never    string   `json:"never,omitempty"`
}

func offerFor(c cellv1.AppCall, m toolMark) *callOffer {
	if why := never(c, m); why != "" {
		return &callOffer{Openable: []string{}, Never: why}
	}
	return &callOffer{Openable: c.Openable()}
}

// appCall is a plan's call or tool step as the call a rule keeps.
func (st planStep) appCall() (string, cellv1.AppCall, bool) {
	switch {
	case st.Call != nil:
		return st.Call.App, st.Call.appCall(), true
	case st.Tool != nil:
		return st.Tool.App, toolCall(st.Tool.Tool, st.Tool.Arguments), true
	}
	return "", cellv1.AppCall{}, false
}

func (a apiCall) appCall() cellv1.AppCall {
	return cellv1.AppCall{Method: a.Method, Path: a.Path, Headers: a.Headers, Body: string(a.Body)}
}

func toolCall(tool string, args map[string]json.RawMessage) cellv1.AppCall {
	c := cellv1.AppCall{Tool: tool}
	if len(args) > 0 {
		if b, err := json.Marshal(args); err == nil {
			c.Arguments = string(b)
		}
	}
	return c
}

// toolsOf are the app's MCP tools with their marks, as p sees them, page
// by page until it has tool want.
func (s *Server) toolsOf(ctx context.Context, app *cellv1.App, p whom, want string) (map[string]toolMark, error) {
	out := map[string]toolMark{}
	params := map[string]any{}
	for range 50 {
		res, err := s.mcpCall(ctx, app, p, "tools/list", params)
		if err != nil {
			return nil, err
		}
		var page struct {
			Tools []struct {
				Name        string   `json:"name"`
				Annotations toolMark `json:"annotations"`
			} `json:"tools"`
			NextCursor string `json:"nextCursor"`
		}
		if err := json.Unmarshal(res, &page); err != nil {
			return nil, upstream(http.StatusBadGateway, err, "App %s listed no tools", app.Name)
		}
		for _, t := range page.Tools {
			out[t.Name] = t.Annotations
		}
		if _, ok := out[want]; ok || page.NextCursor == "" {
			break
		}
		params = map[string]any{"cursor": page.NextCursor}
	}
	return out, nil
}

// errCallHeld is newChange's answer to a call a rule covers that a person
// decides all the same: the task's other changes, or who it is for.
var errCallHeld = errors.New("a person decides this call")

// byRule sends an agent's call that may change app when a rule of the app
// covers it (E-608), as the task's person, and records it as a change of
// action call: send makes the call and says how it went. Without a rule,
// or when a person decides this one, it answers propose, the plan step to
// propose. The change names the rule as a person reads it.
func (s *Server) byRule(ctx context.Context, c *Caller, app *cellv1.App, call cellv1.AppCall, m toolMark, propose *Error,
	send func(p whom) (cellv1.CallOutcome, error)) (*cellv1.ChangeRequest, string, error) {
	rule, ok := app.Spec.CallRule(call)
	if !ok {
		return nil, "", propose
	}
	like := rule.Like()
	held := func(why string) error {
		out := *propose
		out.Detail = fmt.Sprintf("A rule of %s lets calls like %s run by themselves, but %s: a person approves this one.", titleOf(app), like, why)
		return &out
	}
	if why := never(call, m); why != "" {
		return nil, "", held(why)
	}
	// A call that changes runs once, also after a restart (E-184).
	if ran := taskOf(ctx).Ran; ran != "" {
		return nil, "", errorf(http.StatusConflict, "%s", ran)
	}
	spec := cellv1.ChangeRequestSpec{App: app.Name, Action: "call", Call: &call, Risk: "low",
		Reason: callSays(app, call) + " (an admin let calls like `" + like + "` run by themselves)"}
	cr, err := s.newChange(ctx, c, spec)
	if errors.Is(err, errCallHeld) {
		return nil, "", held("this task has a change that failed, was declined or has not ended, an agent above this one asks first, or the task is not for an active admin")
	}
	if err != nil {
		return nil, "", err
	}
	p, err := s.personOf(ctx, c)
	var o cellv1.CallOutcome
	if err == nil {
		o, err = send(p)
	}
	if err != nil {
		o = cellv1.CallOutcome{Failure: failureText(err)}
	}
	// Written also when the agent's call ended meanwhile: the change log
	// says how it went, or the operator ends it as one that may have run.
	if werr := s.callOutcome(context.WithoutCancel(ctx), cr.Name, o); werr != nil {
		s.log().Error("the call's outcome is not on its change; the operator ends it as one that may have run", "change", cr.Name, "err", werr)
	}
	actionDetail(ctx, fmt.Sprintf("by the rule %q of %s, as change %s", like, app.Name, cr.Name))
	return cr, like, err
}

// callSays is a call in words, whole, for a person.
func callSays(app *cellv1.App, c cellv1.AppCall) string {
	if c.Tool != "" {
		s := fmt.Sprintf("In %s, use the tool %s", titleOf(app), c.Tool)
		if c.Arguments != "" {
			s += " with " + c.Arguments
		}
		return s
	}
	s := fmt.Sprintf("In %s, call %s %s", titleOf(app), c.Method, c.Path)
	if c.Body != "" {
		s += " with " + c.Body
	}
	return s
}

// callOutcome writes how a call went on its change, for the operator to
// end it with.
func (s *Server) callOutcome(ctx context.Context, name string, o cellv1.CallOutcome) error {
	raw, err := json.Marshal(o)
	if err != nil {
		return err
	}
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var cr cellv1.ChangeRequest
		if err := s.Kube.Get(ctx, client.ObjectKey{Name: name}, &cr); err != nil {
			return err
		}
		if cr.Annotations == nil {
			cr.Annotations = map[string]string{}
		}
		cr.Annotations[cellv1.AnnotationCallOutcome] = string(raw)
		return s.Kube.Update(ctx, &cr)
	})
}

// stepTrust is an admin's yes to let calls like a plan's step run by
// themselves: the step, from 1, and the places that may differ.
type stepTrust struct {
	Step int      `json:"step"`
	Open []string `json:"open"`
}

type trustedStep struct {
	app  string
	rule cellv1.CommandRule
}

// trustingSteps checks the rules an admin's yes on a plan makes, before
// anything of the plan runs: only an admin gives one, in their own name,
// for a call or tool step whose offer allows it, opening only what it
// offers.
func trustingSteps(c *Caller, p *cellv1.TaskProposal, trust []stepTrust) (map[int]trustedStep, error) {
	if len(trust) == 0 {
		return nil, nil
	}
	if c.Role != RoleAdmin || c.Via != "" {
		return nil, errorf(http.StatusForbidden, "only an admin lets calls run by themselves in an app, and only themself")
	}
	noRule := func(step int, detail string) error {
		return &Error{Status: http.StatusBadRequest, Code: "no-rule", Msg: fmt.Sprintf("Step %d offers no such rule", step), Detail: detail,
			Next: []Step{{Text: "Open only places of the step's offer, or approve the plan without the rule."}}}
	}
	var pl plan
	if p.Operation != "runPlan" || json.Unmarshal([]byte(p.Values), &pl) != nil {
		return nil, noRule(0, "Only a plan's steps that call an app or use its tool offer a rule.")
	}
	out := map[int]trustedStep{}
	for _, t := range trust {
		if t.Step < 1 || t.Step > len(pl.Steps) {
			return nil, noRule(t.Step, fmt.Sprintf("The plan has steps 1 to %d.", len(pl.Steps)))
		}
		st := pl.Steps[t.Step-1]
		app, call, ok := st.appCall()
		switch {
		case !ok || st.Offer == nil:
			return nil, noRule(t.Step, "Only a step that calls an app or uses its tool offers a rule.")
		case st.Offer.Never != "":
			return nil, noRule(t.Step, "Calls like it are never learned: "+st.Offer.Never+".")
		}
		// The offer was made when the plan was proposed; the call is read
		// again now.
		if why := call.Never(); why != "" {
			return nil, noRule(t.Step, "Calls like it are never learned: "+why+".")
		}
		rule, ok := call.Rule(t.Open)
		if !ok {
			return nil, noRule(t.Step, fmt.Sprintf("Only places it lists in offer.openable (%v) may take other values.", st.Offer.Openable))
		}
		out[t.Step] = trustedStep{app: app, rule: rule}
	}
	return out, nil
}

// learn adds the rules of the steps that went through (E-608), one change
// per app the admin approves at once, and says for the agent what runs by
// itself from now on. A rule that does not go in is said, not an error:
// the plan ran.
func (s *Server) learn(ctx context.Context, c *Caller, task string, answer []byte, trusted map[int]trustedStep) string {
	var res planResult
	if err := json.Unmarshal(answer, &res); err != nil {
		return "\nThe rules did not go in: the plan's answer does not read"
	}
	byApp := map[string][]cellv1.CommandRule{}
	var apps []string
	for _, step := range slices.Sorted(maps.Keys(trusted)) {
		t := trusted[step]
		if step > len(res.Steps) || res.Steps[step-1].Outcome != stepDone {
			continue
		}
		if _, ok := byApp[t.app]; !ok {
			apps = append(apps, t.app)
		}
		byApp[t.app] = append(byApp[t.app], t.rule)
	}
	slices.Sort(apps)
	// The rule is the admin's change of the app, not the task's: the agent
	// hears of it in this reply and is not woken again when it applied.
	ctx = context.WithValue(ctx, proposalTaskKey{}, "")
	var out strings.Builder
	for _, app := range apps {
		likes := make([]string, len(byApp[app]))
		for i, r := range byApp[app] {
			likes[i] = "`" + r.Like() + "`"
		}
		if _, err := s.addRules(ctx, c, app, byApp[app], "approved in task "+task); err != nil {
			fmt.Fprintf(&out, " The rule for calls like %s did not go in: %s.", strings.Join(likes, " and "), failureText(err))
			continue
		}
		fmt.Fprintf(&out, " From now on calls like %s run by themselves in %s: send them as they are, with callAppApi or callAppTool.", strings.Join(likes, " and "), app)
	}
	if out.Len() == 0 {
		return "\nNo rule went in: the steps it was for did not go through"
	}
	return "\n" + strings.TrimSuffix(strings.TrimSpace(out.String()), ".")
}

// addRules adds rules to app as a change the admin approves at once: it
// changes the app's spec, so it runs as every change does (E-531, E-608).
func (s *Server) addRules(ctx context.Context, c *Caller, name string, rules []cellv1.CommandRule, with string) (string, error) {
	app, err := s.app(ctx, name)
	if err != nil {
		return "", err
	}
	add := slices.DeleteFunc(slices.Clone(rules), func(r cellv1.CommandRule) bool {
		return slices.ContainsFunc(app.Spec.CommandRules, func(have cellv1.CommandRule) bool { return reflect.DeepEqual(have, r) })
	})
	if len(add) == 0 {
		return "", nil
	}
	if n := len(app.Spec.CommandRules) + len(add); n > 32 {
		return "", errorf(http.StatusConflict, "%s would have %d rules, at most 32: take back one it no longer needs on its page", titleOf(app), n)
	}
	patch, err := json.Marshal(map[string]any{"commandRules": append(slices.Clone(app.Spec.CommandRules), add...)})
	if err != nil {
		return "", err
	}
	likes := make([]string, len(add))
	kind := "commands"
	for i, r := range add {
		likes[i] = "`" + r.Like() + "`"
		if r.Call != nil {
			kind = "calls"
		}
	}
	next, err := s.newChange(ctx, c, cellv1.ChangeRequestSpec{App: app.Name, Action: "update", Risk: "medium", Patch: &apiextensionsv1.JSON{Raw: patch},
		Reason: fmt.Sprintf("Let %s like %s run by themselves in %s (%s)", kind, strings.Join(likes, " and "), app.Name, with)})
	if err != nil {
		return "", err
	}
	return next.Name, s.approveAs(ctx, c, next.Name)
}
