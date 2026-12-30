package api

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"maps"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/modeltext"
)

// Learned trust for calls inside an app (E-608). An agent's call of an
// app's own API, or of one of its MCP tools, that may change waits for a
// person as a plan step (E-535). When an admin approves such a step they
// may let calls like it run by themselves: the call as approved, every part
// pinned but the places they opened, as a rule of the app like a command's
// (E-531). A later call the rule covers is a change of action call like
// any other (E-618): the operator backs the app up, the platform API sends
// the call as the task's person, the operator checks the app's health. Only
// calls whose method or tool, and the app's description of them, say they
// stay in the cell and can be brought back may become a rule (E-614).

// toolMark is what an app says of one of its MCP tools (MCP's annotations).
type toolMark struct {
	ReadOnly    bool  `json:"readOnlyHint"`
	Destructive *bool `json:"destructiveHint"`
	OpenWorld   *bool `json:"openWorldHint"`
	// Asks says that the tool asks its person by itself (metaAsks).
	Asks bool `json:"-"`
}

// learnable says why calls like c never become a rule, "" when an admin
// may let them run by themselves (E-614, along E-95): what no backup
// brings back, what reaches outside the cell, and what only the app knows.
// It reads the app (its backups), the call (its method, its values), the
// app's own marks on a tool, and op, the operation of the app's API
// description the call is one of (nil: the app describes none, or not
// this call). Money and rights inside an app are its data, which the
// backup holds; nothing in a method or a description names them, so the
// admin's yes vouches for them, as the tick says.
func learnable(app *cellv1.App, c cellv1.AppCall, m toolMark, op *apiOp) string {
	if why := plainly(app, c, m); why != "" || c.Tool != "" {
		return why
	}
	if op != nil {
		if op.callbacks {
			return "the app's description of the call names callbacks: it calls an address of the caller's, outside the cell"
		}
		_, query, _ := strings.Cut(c.Path, "?")
		q, _ := url.ParseQuery(query)
		var body map[string]json.RawMessage
		_ = json.Unmarshal([]byte(c.Body), &body)
		for _, name := range slices.Sorted(maps.Keys(op.outside)) {
			set := false
			switch op.outside[name] {
			case "path":
				set = strings.Contains(op.Path, "{"+name+"}")
			case "query":
				set = hasFold(maps.Keys(q), name)
			case "body":
				// Many apps read JSON keys without regard to case.
				set = hasFold(maps.Keys(body), name)
			}
			if set {
				return fmt.Sprintf("the app's description says %s is %s, which reaches outside the cell", name, outsideFormats[op.formats[name]])
			}
		}
	}
	if c.Method == http.MethodPost && (op == nil || !op.creates) {
		if op == nil {
			return "a POST asks the app to act, and the app describes no API that says this one only makes something (201 Created)"
		}
		return "a POST asks the app to act, and the app's description says this one makes nothing (no 201 Created), so only the app knows what it does"
	}
	return ""
}

// plainly is why calls like c never become a rule as far as no API
// description tells: the app's backups, the call itself, a tool's marks.
// The description is read only when this says nothing.
func plainly(app *cellv1.App, c cellv1.AppCall, m toolMark) string {
	if !app.Backed() {
		return fmt.Sprintf("%s keeps no backups, so nothing would restore what such a call changes", titleOf(app))
	}
	if why := c.Never(); why != "" {
		return why
	}
	if c.Tool != "" {
		switch {
		case m.Asks:
			return "the app itself wants a person's approval each time"
		case m.Destructive != nil && *m.Destructive:
			return "the app marks the tool as one that may destroy data"
		case m.OpenWorld == nil:
			return "the app does not say that the tool stays inside the cell, so it may reach outside"
		case *m.OpenWorld:
			return "the app marks the tool as one that reaches outside the cell"
		}
	}
	return ""
}

// callOp is the operation of app's API description that call is one of,
// read as p; nil for a tool, for an app that describes no API and for a
// call its description leaves out. Of several, the one with the fewest
// parameters in its path: /users/me before /users/{id}.
func (s *Server) callOp(ctx context.Context, app *cellv1.App, p whom, c cellv1.AppCall) (*apiOp, error) {
	if c.Tool != "" {
		return nil, nil
	}
	d, err := s.apiDoc(ctx, app, p, "")
	if e := (*Error)(nil); errors.As(err, &e) && e.Code == "no-api-description" {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var best *apiOp
	n := 0
	for i := range d.ops {
		op := &d.ops[i]
		if op.Method != c.Method {
			continue
		}
		if params, ok := cellv1.PathParams(op.Path, c.Path); ok && (best == nil || len(params) < n) {
			best, n = op, len(params)
		}
	}
	return best, nil
}

// hasFold reports whether keys holds name, case ignored.
func hasFold(keys iter.Seq[string], name string) bool {
	for k := range keys {
		if strings.EqualFold(k, name) {
			return true
		}
	}
	return false
}

// template is the path of op, "" for none.
func (op *apiOp) template() string {
	if op == nil {
		return ""
	}
	return op.Path
}

// callOffer is what an admin's yes on a plan's call or tool step may make
// a rule of (E-608, E-614), as the plan keeps it: why calls like it never
// become one, or the operation of the app's API description it is one of
// (Template), the places a plan's alike steps differ in (Open) and those
// steps (Covers); By names the step whose offer covers this one. Openable
// is not kept: the task's view adds it (E-614: a plan stays within 16 KiB).
type callOffer struct {
	Never    string   `json:"never,omitempty" said:"platform"`
	Template string   `json:"template,omitempty"`
	Open     []string `json:"open,omitempty"`
	Covers   []int    `json:"covers,omitempty"`
	By       int      `json:"by,omitempty"`
	Openable []string `json:"openable,omitempty"`
}

// offer is what a plan's call or tool step of an agent offers an admin
// (E-614): nothing where a rule covers it already, the admin passed the
// same call over in the last 30 days, or the app's description could not
// be read; why it is never learned; or that it may be.
func (s *Server) offer(ctx context.Context, c *Caller, app *cellv1.App, call cellv1.AppCall, m toolMark) *callOffer {
	if _, ok := app.Spec.CallRule(call); ok {
		return nil
	}
	if _, ok := declinedOf(agentOf(ctx), s.now())[callKey(app.Name, call)]; ok {
		return nil
	}
	if why := plainly(app, call, m); why != "" {
		return &callOffer{Never: why}
	}
	p, err := s.personOf(ctx, c)
	if err != nil {
		return nil
	}
	op, err := s.callOp(ctx, app, p, call)
	if err != nil {
		return nil
	}
	if why := learnable(app, call, m, op); why != "" {
		return &callOffer{Never: why}
	}
	return &callOffer{Template: op.template()}
}

// groupOffers makes one offer of a plan's alike steps (E-614): the calls
// of one app of the same shape that differ only in places the first may
// open. The first offers a rule with those places open that covers the
// others; the others point to it.
func groupOffers(steps []planStep) {
	for i := range steps {
		first := &steps[i]
		if first.Offer == nil || first.Offer.Never != "" || first.Offer.By != 0 {
			continue
		}
		app, call, _ := first.appCall()
		can := call.Openable(first.Offer.Template)
		open := slices.Clone(first.Offer.Open)
		for j := i + 1; j < len(steps); j++ {
			st := &steps[j]
			if st.Offer == nil || st.Offer.Never != "" || st.Offer.By != 0 {
				continue
			}
			other, next, _ := st.appCall()
			differ, ok := call.Differs(next)
			if other != app || !ok {
				continue
			}
			wider := slices.Compact(slices.Sorted(slices.Values(append(slices.Clone(open), differ...))))
			rule, ok := call.Rule(wider, first.Offer.Template)
			if !ok || !rule.MatchesCall(next) {
				continue
			}
			open = wider
			first.Offer.Covers = append(first.Offer.Covers, j+1)
			st.Offer = &callOffer{By: i + 1}
		}
		if len(open) > 0 && len(can) > 0 {
			first.Offer.Open = open
		}
	}
}

// planShown is a plan as the person who decides reads it, with the places an
// admin may open in each offer (callOffer.Openable); nil for values that are
// no plan.
func planShown(values string) *plan {
	var pl plan
	if json.Unmarshal([]byte(values), &pl) != nil {
		return nil
	}
	for i := range pl.Steps {
		st := &pl.Steps[i]
		if o := st.Offer; o != nil && o.Never == "" && o.By == 0 {
			if _, call, ok := st.appCall(); ok {
				o.Openable = call.Openable(o.Template)
			}
		}
	}
	return &pl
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

// markOf is what app says of tool, as p sees it; none for a call of its
// API.
func (s *Server) markOf(ctx context.Context, app *cellv1.App, p whom, c cellv1.AppCall) (toolMark, error) {
	if c.Tool == "" {
		return toolMark{}, nil
	}
	t, err := s.toolOf(ctx, app, p, c.Tool)
	if err != nil {
		return toolMark{}, err
	}
	return t.mark, nil
}

// errCallHeld is newChange's answer to a call a rule covers that a person
// decides all the same: the task's other changes, or who it is for.
var errCallHeld = errors.New("a person decides this call")

// ruleAnswer is the answer to an agent's call a rule of the app covers
// (E-618): the change that sends it once the app is backed up.
type ruleAnswer struct {
	Change string `json:"change"`
	Rule   string `json:"rule" said:"platform"`
	Phase  string `json:"phase"`
	Says   string `json:"says" said:"platform"`
}

// byRule records an agent's call that may change app as a change when a
// rule of the app covers it (E-608) and it may become one (E-614): the
// operator backs the app up, the platform API then sends the call as the
// task's person (sendCalls), and the agent hears how it went when the
// change ends (E-618). Without a rule, or when a person decides this one,
// it answers propose, the plan step to propose.
func (s *Server) byRule(w http.ResponseWriter, ctx context.Context, c *Caller, app *cellv1.App, call cellv1.AppCall, m toolMark, propose *Error) error {
	rule, ok := app.Spec.CallRule(call)
	if !ok {
		return propose
	}
	like := rule.Like()
	held := func(why string) error {
		out := *propose
		out.Detail = fmt.Sprintf("A rule of %s lets calls like %s run by themselves, but %s: a person approves this one.", titleOf(app), like, why)
		return &out
	}
	if why := plainly(app, call, m); why != "" {
		return held(why)
	}
	p, err := s.personOf(ctx, c)
	if err != nil {
		return err
	}
	op, err := s.callOp(ctx, app, p, call)
	if err != nil {
		return held("the platform could not read " + titleOf(app) + "'s description of its API to check it (" + failureText(err) + ")")
	}
	if why := learnable(app, call, m, op); why != "" {
		return held(why)
	}
	// A call that changes runs once, also after a restart (E-184).
	if ran := taskOf(ctx).Ran; ran != "" {
		return errorf(http.StatusConflict, "%s", ran)
	}
	if ask, err := s.asksFirst(ctx, agentOf(ctx), taskOf(ctx).Ancestors, "call"); err != nil {
		return err
	} else if ask {
		return held("an admin set that " + agentOf(ctx).Name + ", or an agent above it, asks first before calls in apps (Agents, Ask first)")
	}
	spec := cellv1.ChangeRequestSpec{App: app.Name, Action: "call", Call: &call, Risk: "low",
		Reason: callSays(app, call) + " (an admin let calls like `" + like + "` run by themselves)"}
	cr, err := s.newChange(ctx, c, spec)
	if errors.Is(err, errCallHeld) {
		return held("this task has a change that failed, was declined or has not ended, or the task is not for an active admin, or came through an assistant")
	}
	if err != nil {
		return err
	}
	actionDetail(ctx, fmt.Sprintf("by the rule %q of %s, as change %s", like, app.Name, cr.Name))
	writeJSON(w, http.StatusAccepted, ruleAnswer{Change: cr.Name, Rule: like, Phase: string(cellv1.RunPending),
		Says: fmt.Sprintf("A rule of %s covers this call: change %s backs %s up first, then sends it as %s and checks the app. "+
			"You hear how it went when the change ends; what %s answers beyond its status is not kept, so read what you need from it afterwards.",
			titleOf(app), cr.Name, titleOf(app), p.Username, titleOf(app))})
	return nil
}

// sendCalls sends the calls rules let run by themselves once the operator
// backed their app up and let them go (E-618). It runs in the API pod that
// holds the Lease, so a call goes from one place.
func (s *Server) sendCalls(ctx context.Context) error {
	var list cellv1.ChangeRequestList
	if err := s.Kube.List(ctx, &list, client.UnsafeDisableDeepCopy); err != nil {
		return err
	}
	for i := range list.Items {
		cr := &list.Items[i]
		if cr.Spec.Action != "call" || cr.Spec.Call == nil || cr.Status.AppliedAt == nil || cr.Status.PreviousSpec != nil || cr.Status.Phase.Ended() ||
			cr.Annotations[cellv1.AnnotationCallSent] != "" || cr.Annotations[cellv1.AnnotationCallOutcome] != "" {
			continue
		}
		cr = cr.DeepCopy() // the list may be the memory's own
		// Taken before it goes: it goes once, also across a restart, and
		// not after the operator ended it meanwhile (a conflict).
		metav1.SetMetaDataAnnotation(&cr.ObjectMeta, cellv1.AnnotationCallSent, s.now().UTC().Format(time.RFC3339))
		if err := s.Kube.Update(ctx, cr); apierrors.IsConflict(err) || apierrors.IsNotFound(err) {
			continue
		} else if err != nil {
			return err
		}
		o := s.sendRuled(ctx, cr)
		if err := s.callOutcome(context.WithoutCancel(ctx), cr.Name, o); err != nil {
			s.log().Error("the call's outcome is not on its change; the operator ends it as one that may have run", "change", cr.Name, "err", err)
		}
	}
	return nil
}

// sendRuled sends a call a rule let run by itself as its task's person and
// says how it went: not sent when it never left the platform.
func (s *Server) sendRuled(ctx context.Context, cr *cellv1.ChangeRequest) cellv1.CallOutcome {
	notSent := func(err error) cellv1.CallOutcome {
		return cellv1.CallOutcome{NotSent: true, Failure: failureText(err)}
	}
	app, err := s.app(ctx, cr.Spec.App)
	if err != nil {
		return notSent(err)
	}
	call := *cr.Spec.Call
	if _, ok := app.Spec.CallRule(call); !ok {
		return notSent(errors.New("the app no longer lets calls like it run by themselves: propose it again"))
	}
	t, err := s.task(ctx, cr.Spec.Task)
	if err != nil {
		return notSent(err)
	}
	p, err := s.personFor(ctx, t.Name, t.Person())
	if err != nil {
		return notSent(err)
	}
	// What the app answers is the person's: the task reads it (E-236).
	ctx = context.WithValue(ctx, proposalTaskKey{}, t.Name)
	failed := func(err error) cellv1.CallOutcome {
		// Refused before it reached the app, or the app refused the
		// sign-in: nothing ran.
		if e := (*Error)(nil); errors.As(err, &e) && e.Status < 500 {
			return notSent(err)
		}
		return cellv1.CallOutcome{Failure: failureText(err)}
	}
	if call.Tool != "" {
		args := map[string]json.RawMessage{}
		if call.Arguments != "" {
			if err := json.Unmarshal([]byte(call.Arguments), &args); err != nil {
				return notSent(err)
			}
		}
		res, err := s.mcpCall(ctx, app, p, "tools/call", map[string]any{"name": call.Tool, "arguments": args}, nil)
		if err != nil {
			return failed(err)
		}
		if toolFailed(res) {
			return cellv1.CallOutcome{Status: http.StatusOK, Failure: fmt.Sprintf("%s's tool %s said it failed", titleOf(app), call.Tool)}
		}
		return cellv1.CallOutcome{Status: http.StatusOK}
	}
	ans, err := s.callApp(ctx, app, p, apiCall{Method: call.Method, Path: call.Path, Headers: call.Headers, Body: json.RawMessage(call.Body)})
	if err != nil {
		return failed(err)
	}
	o := cellv1.CallOutcome{Status: ans.Status}
	if ans.Status >= 400 {
		o.Failure = fmt.Sprintf("%s answered %d", titleOf(app), ans.Status)
	}
	return o
}

// sentInWords is a body or arguments as a person reads them, a long one cut.
func sentInWords(raw string) string {
	sent := raw
	in := json.NewDecoder(strings.NewReader(raw))
	in.UseNumber()
	if v := any(nil); in.Decode(&v) == nil {
		sent = spelled(v)
	}
	if r := []rune(sent); len(r) > maxSaysBody {
		sent = string(r[:maxSaysBody]) + "..."
	}
	return sent
}

// callSays is a call in words for a person: a long body or long
// arguments cut, as the step shows them whole (E-614: a plan stays within
// 16 KiB).
func callSays(app *cellv1.App, c cellv1.AppCall) string {
	title, sent := titleOf(app), sentInWords(c.Body)
	if c.Tool != "" {
		sent = sentInWords(c.Arguments)
	}
	switch {
	case c.Tool != "" && sent != "":
		return fmt.Sprintf("In %s, %s: %s", title, readableName(c.Tool), sent)
	case c.Tool != "":
		return fmt.Sprintf("In %s, %s", title, readableName(c.Tool))
	}
	// The method and the path stay with the step (E-1289).
	effect := cellv1.EffectChange
	if reads(c.Method) {
		effect = cellv1.EffectRead
	} else if c.Method == http.MethodDelete {
		effect = cellv1.EffectDelete
	}
	if sent != "" {
		return doesAs(effect, title, sent)
	}
	return doesIn(effect, title)
}

// says is the step in words: what the agent says it does, or what a call like
// it does. That it deletes is never left to the agent's words.
func (c *planCall) says(app *cellv1.App) string {
	switch {
	case c.Plain == "":
		return callSays(app, c.appCall())
	case c.deletes():
		return doesAs(cellv1.EffectDelete, titleOf(app), c.Plain)
	}
	return titleOf(app) + ": " + c.Plain
}

// Words by which an app's own API names a delete that is not a DELETE.
var (
	deletePart  = regexp.MustCompile(`(?i)(^|[/_.-])(delete|remove|destroy|purge|erase|wipe)([/_.?-]|$)`)
	deleteValue = regexp.MustCompile(`(?i)["=>](delete|remove|destroy|purge|erase|wipe)(["&<]|$)`)
)

// deletes is whether the call deletes, by its method, its path or what it sends.
func (c *planCall) deletes() bool {
	return !reads(c.Method) && (c.Method == http.MethodDelete || deletePart.MatchString(c.Path) || deleteValue.Match(c.Body))
}

// to is whom outside the cell a call goes to that the agent put in words: the
// one who decides sees it beside them.
func (c *planCall) to() []callValue {
	out, err := c.appCall().Reaches()
	if err != nil {
		return nil
	}
	if reads(c.Method) {
		// An address in a read is what it looks for; a link may carry data out.
		out = slices.DeleteFunc(out, func(s string) bool { return !strings.Contains(s, "://") })
	}
	return goesTo(out)
}

// goesTo names whom outside a step sends to: never left to the agent's words.
func goesTo(out []string) []callValue {
	if len(out) == 0 {
		return nil
	}
	slices.Sort(out)
	return []callValue{{"Goes to", strings.Join(slices.Compact(out), ", ")}}
}

// callWords checks what the agent says the call does: a person reads it in
// place of the call, so it may not be one.
func (c *planCall) callWords() (string, error) {
	says := strings.TrimRight(strings.Join(strings.Fields(c.Plain), " "), ".")
	low, at := strings.ToLower(says), strings.ToLower(strings.Trim(strings.SplitN(c.Path, "?", 2)[0], "/"))
	switch {
	case len([]rune(says)) > 120:
		return "", errorf(http.StatusBadRequest, "What it says it does is too long to read at a glance | A card has room for 120 characters | Say it shorter, such as \"Let Jonas in again\" (runPlan)")
	case strings.ContainsAny(says, "`|{}") || methodPath.MatchString(says) || strings.Contains(at, "/") && strings.Contains(low, at) ||
		strings.ContainsFunc(says, func(r rune) bool { return !unicode.IsPrint(r) }):
		return "", errorf(http.StatusBadRequest, "What it says it does reads like the call itself | The person who decides reads these words in place of the call | Write in says what it does for them, such as \"Let Jonas in again\" (runPlan)")
	}
	return says, nil
}

var methodPath = regexp.MustCompile(`(?i)\b(get|put|post|patch|delete|head) +(https?:|\S*/)`)

// toolSays is a call of an app's tool in words for the person who says yes to
// it: what the app itself asks, else a line with what it is about, and below
// an empty one all that goes in and what the app says the tool does (E-1216).
func toolSays(app *cellv1.App, t *appTool, c cellv1.AppCall, asks string) string {
	title := titleOf(app)
	if asks != "" {
		return title + ": " + asks
	}
	name := t.title
	if name == "" {
		name = readableName(t.name)
		name = strings.ToUpper(name[:1]) + name[1:] // a tool's name is plain ASCII
	}
	line := fmt.Sprintf("In %s: %s", title, name)
	if about := calledIn(c.Arguments); about != "" {
		line = fmt.Sprintf("In %s: %s, %s", title, name, strconv.Quote(about))
	}
	quote := modeltext.Start(firstSentence(t.what()), 300)
	if sent := sentInWords(c.Arguments); sent != "" {
		return line + "\n\n" + "It gets: " + sent + ". What that does, in the app's words: " + quote
	}
	return line + "\n\n" + "What that does, in the app's words: " + quote
}

// calledIn is what the thing in a call's arguments is called, where one of
// them says so; "" where only numbers do.
func calledIn(arguments string) string {
	var args map[string]any
	if json.Unmarshal([]byte(arguments), &args) != nil {
		return ""
	}
	short := func(v any) string {
		s, _ := v.(string)
		if s = strings.Join(strings.Fields(s), " "); len([]rune(s)) > 80 {
			return ""
		}
		return s
	}
	for _, k := range []string{"title", "name", "subject", "summary", "customer", "company", "person", "to"} {
		in, _ := args[k].(map[string]any)
		if s := cmp.Or(short(args[k]), short(in["title"]), short(in["name"])); s != "" {
			return s
		}
	}
	return ""
}

// maxSaysBody is how much of a call's body or arguments its words show.
const maxSaysBody = 300

// readableName is the name of a tool or a field as a person reads it: sendDocument
// is send document.
func readableName(id string) string {
	return strings.ToLower(strings.Join(strings.FieldsFunc(apart(id), func(r rune) bool { return r == '_' || r == '-' || r == ' ' }), " "))
}

// spelled is a JSON value as a person reads it: customer (name "Bakery
// Sommer"), id 12.
func spelled(v any) string {
	list := func(parts []string) string {
		return strings.Join(slices.DeleteFunc(parts, func(p string) bool { return p == "" }), ", ")
	}
	var parts []string
	switch v := v.(type) {
	case nil:
		return "empty"
	case string:
		return strconv.Quote(v)
	case map[string]any:
		for _, k := range slices.Sorted(maps.Keys(v)) {
			says := spelled(v[k])
			switch v[k].(type) {
			case map[string]any, []any:
				says = "(" + says + ")"
			}
			parts = append(parts, readableName(k)+" "+says)
		}
		return list(parts)
	case []any:
		for _, x := range v {
			parts = append(parts, spelled(x))
		}
		return list(parts)
	}
	return fmt.Sprint(v)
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
// offers. The call is judged again as at the offer (E-614), as the admin
// sees the app now.
func (s *Server) trustingSteps(ctx context.Context, c *Caller, p *cellv1.TaskProposal, trust []stepTrust) (map[int]trustedStep, error) {
	if len(trust) == 0 {
		return nil, nil
	}
	if c.Role != RoleAdmin || c.Via == ViaApp {
		return nil, errorf(http.StatusForbidden, "This needs an admin in person | It lets agents act in an app without asking. | Ask an admin.")
	}
	noRule := func(step int, detail string) error {
		return &Error{Status: http.StatusBadRequest, Code: "no-rule", Msg: fmt.Sprintf("Step %d offers no such rule", step), Detail: detail,
			Next: []Step{{Text: "Open only places of the step's offer, or approve the plan without the rule."}}}
	}
	var pl plan
	if p.Operation != "runPlan" || json.Unmarshal([]byte(p.Values), &pl) != nil {
		return nil, noRule(0, "Only a plan's steps that call an app or use its tool offer a rule.")
	}
	me, err := s.personOf(ctx, c)
	if err != nil {
		return nil, err
	}
	out := map[int]trustedStep{}
	for _, t := range trust {
		if t.Step < 1 || t.Step > len(pl.Steps) {
			return nil, noRule(t.Step, fmt.Sprintf("The plan has steps 1 to %d.", len(pl.Steps)))
		}
		st := pl.Steps[t.Step-1]
		name, call, ok := st.appCall()
		switch {
		case !ok || st.Offer == nil:
			return nil, noRule(t.Step, "Only a step that calls an app or uses its tool offers a rule.")
		case st.Offer.Never != "":
			return nil, noRule(t.Step, "Calls like it are never learned: "+st.Offer.Never+".")
		case st.Offer.By != 0:
			return nil, noRule(t.Step, fmt.Sprintf("The rule step %d offers covers it.", st.Offer.By))
		}
		app, err := s.app(ctx, name)
		if err != nil {
			return nil, err
		}
		m, err := s.markOf(ctx, app, me, call)
		if err != nil {
			return nil, err
		}
		op, err := s.callOp(ctx, app, me, call)
		if err != nil {
			return nil, err
		}
		if why := learnable(app, call, m, op); why != "" {
			return nil, noRule(t.Step, "Calls like it are never learned: "+why+".")
		}
		rule, ok := call.Rule(t.Open, op.template())
		if !ok {
			return nil, noRule(t.Step, fmt.Sprintf("Only places of the step's offer (%v) may take other values.", call.Openable(op.template())))
		}
		out[t.Step] = trustedStep{app: name, rule: rule}
	}
	return out, nil
}

// learn adds the rules of the steps that went through (E-608), one change
// per app the admin approves at once, and says for the agent what runs by
// itself from now on. A rule that does not go in is said, not an error:
// the plan ran. An offer the admin passed over is not made again for the
// same call for 30 days (E-614).
func (s *Server) learn(ctx context.Context, c *Caller, t *cellv1.Task, values string, answer []byte, trusted map[int]trustedStep) string {
	task := t.Name
	var res planResult
	if err := json.Unmarshal(answer, &res); err != nil {
		if len(trusted) == 0 {
			return ""
		}
		return "\nThe rules did not go in: the plan's answer does not read"
	}
	var pl plan
	if err := json.Unmarshal([]byte(values), &pl); err == nil && c.Role == RoleAdmin && c.Via != ViaApp {
		passed := map[string][]cellv1.AppCall{}
		for i, st := range pl.Steps {
			if o := st.Offer; o != nil && o.Never == "" && o.By == 0 && trusted[i+1].rule.Call == nil && i < len(res.Steps) && res.Steps[i].Outcome == stepDone {
				app, call, _ := st.appCall()
				passed[app] = append(passed[app], call)
			}
		}
		if agent, _, ok := cell.AgentOf(t.Status.Assignee); ok && len(passed) > 0 {
			if err := s.declineCalls(ctx, agent, passed); err != nil {
				s.log().Error("the offers passed over are not kept: they come again", "agent", agent, "err", err)
			}
		}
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
	if len(trusted) == 0 {
		return ""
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
		if err := s.addRules(ctx, c, app, byApp[app], "approved in task "+task); err != nil {
			fmt.Fprintf(&out, " The rule for calls like %s did not go in: %s.", cell.AndList(likes), failureText(err))
			continue
		}
		fmt.Fprintf(&out, " From now on calls like %s run by themselves in %s, each after a backup of the app: send them as they are, with callAppApi or callAppTool.", cell.AndList(likes), app)
	}
	if out.Len() == 0 {
		return "\nNo rule went in: the steps it was for did not go through"
	}
	return "\n" + strings.TrimSuffix(strings.TrimSpace(out.String()), ".")
}

// annotationDeclined on an agent keeps the calls of its plans whose rule
// an admin passed over (E-614): a key of each call, with its app, and
// when, as JSON, for 30 days. Its plans offer no rule for them meanwhile.
const annotationDeclined = "cell.internal/declined-calls"

// declineFor is how long an offer passed over is not made again.
const declineFor = 30 * 24 * time.Hour

// callKey names one call in one app exactly, for the offers passed over.
func callKey(app string, c cellv1.AppCall) string {
	b, _ := json.Marshal(c)
	sum := sha256.Sum256(append([]byte(app+"\n"), b...))
	return hex.EncodeToString(sum[:8])
}

func declinedOf(a *cellv1.Agent, now time.Time) map[string]time.Time {
	out := map[string]time.Time{}
	if a == nil {
		return out
	}
	_ = json.Unmarshal([]byte(a.Annotations[annotationDeclined]), &out)
	maps.DeleteFunc(out, func(_ string, at time.Time) bool { return now.Sub(at) > declineFor })
	return out
}

// declineCalls keeps that an admin passed over the offers of these calls
// of the agent's plan, by app.
// ponytail: at most 64 calls an agent, the oldest go first.
func (s *Server) declineCalls(ctx context.Context, agent string, calls map[string][]cellv1.AppCall) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var a cellv1.Agent
		if err := s.Kube.Get(ctx, client.ObjectKey{Name: agent}, &a); err != nil {
			return client.IgnoreNotFound(err)
		}
		now := s.now()
		keep := declinedOf(&a, now)
		for app, cs := range calls {
			for _, c := range cs {
				keep[callKey(app, c)] = now.UTC().Truncate(time.Second)
			}
		}
		for len(keep) > 64 {
			oldest := ""
			for k, at := range keep {
				if oldest == "" || at.Before(keep[oldest]) {
					oldest = k
				}
			}
			delete(keep, oldest)
		}
		raw, err := json.Marshal(keep)
		if err != nil {
			return err
		}
		patch, err := json.Marshal(map[string]any{"metadata": map[string]any{"resourceVersion": a.ResourceVersion, "annotations": map[string]string{annotationDeclined: string(raw)}}})
		if err != nil {
			return err
		}
		return s.Kube.Patch(ctx, &a, client.RawPatch(types.MergePatchType, patch))
	})
}

// addRules adds rules to app as a change the admin approves at once: it
// changes the app's spec, so it runs as every change does (E-531, E-608).
func (s *Server) addRules(ctx context.Context, c *Caller, name string, rules []cellv1.CommandRule, with string) error {
	app, err := s.app(ctx, name)
	if err != nil {
		return err
	}
	add := slices.DeleteFunc(slices.Clone(rules), func(r cellv1.CommandRule) bool {
		return slices.ContainsFunc(app.Spec.CommandRules, func(have cellv1.CommandRule) bool { return reflect.DeepEqual(have, r) })
	})
	if len(add) == 0 {
		return nil
	}
	if n := len(app.Spec.CommandRules) + len(add); n > 32 {
		return errorf(http.StatusConflict, "That is one rule too many | %s would have %d, and 32 is the most. | Revoke one it no longer needs, on its page.", titleOf(app), n)
	}
	patch, err := json.Marshal(map[string]any{"commandRules": append(slices.Clone(app.Spec.CommandRules), add...)})
	if err != nil {
		return err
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
		Reason: fmt.Sprintf("Let %s like %s run by themselves in %s (%s)", kind, cell.AndList(likes), app.Name, with)})
	if err != nil {
		return err
	}
	return s.approveAs(ctx, c, next.Name)
}
