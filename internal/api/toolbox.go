package api

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/modeltext"
)

// What the apps offer an AI that works for a person (E-1204). An app of a
// company's daily work brings fifty to a hundred tools, five of them more than
// any assistant can take along with every message. So an assistant gets them
// as its own while they are few, and by their names once they are many: a
// model tells by the name which of three hundred tools does a job, better than
// a search by words does (E-1204). findOperation then says what one takes.

const (
	// maxOwn and maxOwnBytes are how many tools of apps an assistant gets as
	// its own, and how much its model reads for them with every message:
	// about one app.
	maxOwn      = 60
	maxOwnBytes = 40 << 10
	// maxNames caps the names it gets instead, of five hundred tools or so.
	maxNames = 8 << 10
	// offersKept is how long what an app offers a person counts as known; a
	// new version of the app asks anew.
	offersKept = 10 * time.Minute
	// offersAtMost is how old it may be while the app does not answer.
	offersAtMost = 6 * time.Hour
	// offersWait is how long everyone waits for one app, and offersRest how
	// long it is left alone once it did not answer.
	offersWait, offersRest = 10 * time.Second, 30 * time.Second
	// maxHow caps what an app says about working with it: all of it where its
	// tools are the assistant's own, else its beginning.
	maxHow, maxHowFound = 6000, 300
)

// appOffer is what an app offers one person.
type appOffer struct {
	app *cellv1.App
	*appTools
}

// appTools are an app's tools, the same for everyone it answers the same.
type appTools struct {
	// how is what the app says about working with it.
	how   string
	tools []appTool
	// size is what a model reads for all of them.
	size int
	sum  [32]byte
}

// appTool is one of them, as the app describes it.
type appTool struct {
	name, title, says string
	mark              toolMark
	raw               map[string]json.RawMessage
	// modern says that the app speaks MCP 2026-07-28, so it can ask back.
	modern bool
}

// reads tells whether the app says that it only looks.
func (t *appTool) reads() bool { return t.mark.ReadOnly }

// takes is what it takes, as a type.
func (t *appTool) takes() string {
	schema := t.schema()
	if schema == nil {
		return "{}"
	}
	text, _ := modeltext.Shape(schema, 0)
	return text
}

// schema is what it takes, as the app describes it; nil when nobody can read it.
func (t *appTool) schema() map[string]any {
	var schema map[string]any
	_ = json.Unmarshal(t.raw["inputSchema"], &schema)
	return schema
}

// offerCache keeps what each app offered each person.
type offerCache struct {
	mu sync.Mutex
	m  map[[2]string]keptOffer
}

type keptOffer struct {
	*appTools
	at time.Time
	of string
	// failed is why the app did not answer at until, less offersRest.
	failed error
	until  time.Time
}

// toolsVersion is what an app's tools may change with.
func toolsVersion(app *cellv1.App) string {
	return fmt.Sprintf("%s %d %s", app.UID, app.Generation, app.Status.Version)
}

func (c *offerCache) get(k [2]string) keptOffer {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.m[k]
}

// forget drops what was kept for k when the app was asked before t, and tells
// whether it did.
func (c *offerCache) forget(k [2]string, t time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	kept, ok := c.m[k]
	if !ok || kept.at.After(t) {
		return false
	}
	delete(c.m, k)
	return true
}

// put keeps o for k and gives the one kept: colleagues mostly get the same.
func (c *offerCache) put(k [2]string, o keptOffer) *appTools {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[[2]string]keptOffer{}
	}
	for of, other := range c.m {
		if o.at.Sub(other.at) > offersAtMost && o.at.After(other.until) {
			delete(c.m, of)
		} else if of[1] == k[1] && o.appTools != nil && other.appTools != nil && other.sum == o.sum {
			o.appTools = other.appTools
		}
	}
	c.m[k] = o
	return o.appTools
}

// offersFor are the tools of every app p may work in, in the order of the
// apps' names, and the titles of those that do not answer now.
func (s *Server) offersFor(ctx context.Context, p whom) (offers []appOffer, quiet []string, err error) {
	var list cellv1.AppList
	if err := s.Kube.List(ctx, &list); err != nil {
		return nil, nil, err
	}
	var apps []*cellv1.App
	for i := range list.Items {
		// A copy is the admins' test of an app, not one to work in.
		if a := &list.Items[i]; offersTools(a) && a.Spec.CopyOf == nil {
			apps = append(apps, a)
		}
	}
	slices.SortFunc(apps, func(a, b *cellv1.App) int { return strings.Compare(a.Name, b.Name) })
	outside, err := s.outsideApps(ctx, p)
	if err != nil {
		return nil, nil, err
	}
	for _, t := range outside {
		// An app of the cell goes first where both are called the same.
		if !slices.ContainsFunc(list.Items, func(a cellv1.App) bool { return a.Name == t.Name }) {
			apps = append(apps, t)
		}
	}
	got, failed := make([]*appTools, len(apps)), make([]error, len(apps))
	var wg sync.WaitGroup
	for i, a := range apps {
		wg.Go(func() { got[i], failed[i] = s.offerOf(ctx, a, p) })
	}
	wg.Wait()
	for i, a := range apps {
		var e *Error
		switch {
		case got[i] != nil && len(got[i].tools) == 0:
		case got[i] != nil:
			offers = append(offers, appOffer{a, got[i]})
		case errors.As(failed[i], &e) && e.Code == codeNoSignIn:
			// It works for no one through the platform.
		case s.missed(ctx, p, a, failed[i]):
			s.log().Warn("an app does not say what it offers", "app", a.Name, "user", p.Username, "err", failed[i])
			quiet = append(quiet, titleOf(a))
		}
	}
	return offers, quiet, nil
}

// offerOf is what app offers p, asked anew after offersKept.
func (s *Server) offerOf(ctx context.Context, app *cellv1.App, p whom) (*appTools, error) {
	// Asked each time: whoever loses the app loses its tools at once.
	// A tool of their own is theirs.
	if !isOutside(app) {
		if ok, err := s.mayUse(ctx, p.Username, app); err != nil {
			return nil, err
		} else if !ok {
			return nil, mayNotOpen(app, p)
		}
	}
	k, now := [2]string{p.ID, app.Name}, s.now()
	kept := s.toolOffers.get(k)
	if kept.appTools != nil && kept.of == toolsVersion(app) && now.Sub(kept.at) < offersKept {
		return kept.appTools, nil
	}
	err := kept.failed
	if !now.Before(kept.until) {
		one, done := context.WithTimeout(context.WithValue(ctx, actionKey{}, struct{}{}), offersWait) // it is no action of its own
		defer done()
		var o *appTools
		if o, err = s.askOffer(one, app, p); err == nil {
			return s.toolOffers.put(k, keptOffer{appTools: o, at: now, of: toolsVersion(app)}), nil
		}
		if turnedAway(err) {
			s.toolOffers.forget(k, now)
		}
		var e *Error
		if ctx.Err() != nil || errors.As(err, &e) && e.Status < http.StatusInternalServerError {
			return nil, err // it is not the app that is down
		}
		if e == nil || e.Code != notReady { // a new one is there any moment
			kept.failed, kept.until = err, now.Add(offersRest)
			s.toolOffers.put(k, kept)
		}
	}
	if kept.appTools != nil && now.Sub(kept.at) < offersAtMost {
		return kept.appTools, nil // it starts again, say: a call tells what is wrong
	}
	return nil, err
}

// toolOf is the tool of app that is called so, with or without the app before
// it, as p sees it.
func (s *Server) toolOf(ctx context.Context, app *cellv1.App, p whom, name string) (*appTool, error) {
	for {
		o, err := s.offerOf(ctx, app, p)
		if err != nil {
			return nil, err
		}
		for _, n := range []string{name, strings.TrimPrefix(name, ownName(app.Name, ""))} {
			if t := o.named(n); t != nil {
				return t, nil
			}
		}
		// It may be new since the app was asked.
		if !s.toolOffers.forget([2]string{p.ID, app.Name}, s.now().Add(-offersRest)) {
			return nil, noTool(app, name, o)
		}
	}
}

// named is the tool called name, nil when there is none.
func (o *appTools) named(name string) *appTool {
	for i := range o.tools {
		if o.tools[i].name == name {
			return &o.tools[i]
		}
	}
	return nil
}

// askOffer asks app what it offers p.
func (s *Server) askOffer(ctx context.Context, app *cellv1.App, p whom) (*appTools, error) {
	o := &appTools{}
	modern := s.discover(ctx, app, p, o)
	list := func(params map[string]any) (json.RawMessage, error) {
		if modern {
			return s.mcpCall(ctx, app, p, "tools/list", modernParams(params, nil), modernHeader("tools/list", ""))
		}
		return s.mcpCall(ctx, app, p, "tools/list", params, nil)
	}
	sum := sha256.New()
	params := map[string]any{}
	for range 50 {
		res, err := list(params)
		if err != nil {
			return nil, err
		}
		var page struct {
			Tools      []json.RawMessage `json:"tools"`
			NextCursor string            `json:"nextCursor"`
		}
		if err := json.Unmarshal(res, &page); err != nil {
			return nil, upstream(http.StatusBadGateway, err, "App %s listed no tools", app.Name)
		}
		for _, raw := range page.Tools {
			o.add(raw, modern)
			sum.Write(raw)
		}
		if page.NextCursor == "" {
			break
		}
		params = map[string]any{"cursor": page.NextCursor}
	}
	if !modern && s.discover(ctx, app, p, o) {
		// It only stumbled, as an app does that starts: taken for an older one it
		// would do for minutes what it asks a person about.
		return s.askOffer(ctx, app, p)
	}
	if !modern {
		// What it says about itself is good to have, and no reason to fail.
		if res, err := s.mcpCall(ctx, app, p, "initialize", map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": mcpClient}, nil); err == nil {
			o.hello(res)
		}
	}
	_, _ = fmt.Fprint(sum, modern, o.how)
	sum.Sum(o.sum[:0])
	return o, nil
}

// discover asks app which versions of MCP it speaks and tells whether the one
// with questions is among them (E-1205). An older app knows no such request.
func (s *Server) discover(ctx context.Context, app *cellv1.App, p whom, o *appTools) bool {
	res, err := s.mcpCall(ctx, app, p, "server/discover", modernParams(map[string]any{}, nil), modernHeader("server/discover", ""))
	if err != nil {
		return false
	}
	return slices.Contains(o.hello(res), mcpVersions[0])
}

// hello reads what an app says about itself, and gives the versions it names.
func (o *appTools) hello(res json.RawMessage) []string {
	var hello struct {
		Instructions string   `json:"instructions"`
		Versions     []string `json:"supportedVersions"`
	}
	if json.Unmarshal(res, &hello) == nil {
		o.how = strings.TrimSpace(hello.Instructions)
	}
	return hello.Versions
}

// add reads one tool of its app's list.
func (o *appTools) add(raw json.RawMessage, modern bool) {
	var t struct {
		Meta        map[string]json.RawMessage `json:"_meta"`
		Name        string                     `json:"name"`
		Title       string                     `json:"title"`
		Description string                     `json:"description"`
		Annotations toolMark                   `json:"annotations"`
	}
	one := appTool{modern: modern}
	if json.Unmarshal(raw, &t) != nil || json.Unmarshal(raw, &one.raw) != nil || t.Name == "" ||
		slices.ContainsFunc(o.tools, func(x appTool) bool { return x.name == t.Name }) {
		return
	}
	one.name, one.title, one.says, one.mark = t.Name, t.Title, t.Description, t.Annotations
	one.mark.Asks = modern && string(t.Meta[metaAsks]) == "true"
	o.tools = append(o.tools, one)
	o.size += len(raw)
}

// ownName is what an app's tool is called among an assistant's own: the
// platform's have no underscore, and no app has one in its name.
func ownName(app, tool string) string { return app + "_" + tool }

// ownable are the names every assistant takes.
var ownable = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

// asOwn tells whether an assistant gets the tools of offers as its own.
func asOwn(offers []appOffer) bool {
	n, size := 0, 0
	for _, o := range offers {
		n, size = n+len(o.tools), size+o.size
		if slices.ContainsFunc(o.tools, func(t appTool) bool { return !ownable.MatchString(ownName(o.app.Name, t.name)) }) {
			return false
		}
	}
	return n <= maxOwn && size <= maxOwnBytes
}

// appCan is what one app can do, by the names of its tools: those that only
// look something up, and those that do something.
type appCan struct {
	App   string `json:"name"`
	Title string `json:"title"`
	For   string `json:"for,omitempty"`
	Reads string `json:"reads,omitempty"`
	Does  string `json:"does,omitempty"`
}

// namesOf are the names of the tools of offers, app by app: what a model
// picks from. More than it can take along are only counted.
func namesOf(offers []appOffer) []appCan { return toolNames(offers, false) }

// callsOf are namesOf with what each tool that looks something up takes, for
// whoever calls one right from its name: a guess costs an answer more. Where
// that is too long they are the names alone.
func callsOf(offers []appOffer) []appCan { return toolNames(offers, true) }

func toolNames(offers []appOffer, takes bool) []appCan {
	out, size := make([]appCan, len(offers)), 0
	for i, o := range offers {
		names := map[bool][]string{}
		for j := range o.tools {
			t := &o.tools[j]
			name := t.name
			if takes && t.reads() {
				name += t.fields()
			}
			names[t.reads()] = append(names[t.reads()], name)
		}
		out[i] = appCan{App: o.app.Name, Title: titleOf(o.app), For: strings.Join(strings.Fields(o.app.Spec.UsedFor), " "),
			Reads: strings.Join(names[true], ", "), Does: strings.Join(names[false], ", ")}
		size += len(out[i].Reads) + len(out[i].Does)
	}
	if size > maxNames && takes {
		return toolNames(offers, false)
	}
	if size > maxNames {
		for i, o := range offers {
			out[i].Reads, out[i].Does = "", fmt.Sprintf("%d tools, which listAppTools names", len(o.tools))
		}
	}
	return out
}

// fits is args as the tool takes them, with what a model only wrote in
// another form put right, or a refusal that says what does not fit and what it
// takes: the app would refuse them in words of its own, and one that takes a
// wrong name for none does something else than was asked.
func (t *appTool) fits(app *cellv1.App, args map[string]json.RawMessage) (map[string]json.RawMessage, error) {
	schema := t.schema()
	if schema == nil {
		return args, nil // the app knows
	}
	raw, err := json.Marshal(argsOf(args))
	if err != nil {
		return nil, err
	}
	given := modeltext.Args(schema, raw)
	wrong := modeltext.Misfits(schema, given)
	if len(wrong) == 0 {
		mended := map[string]json.RawMessage{}
		return mended, json.Unmarshal(given, &mended)
	}
	takes, cut := modeltext.Shape(schema, maxTakesAgain)
	next := []Step{{Text: "Call it again with arguments as it takes them: " + takes, Operation: callTool}}
	if cut {
		next = append(next, Step{Text: `Where … stands, something is left out: ask with operation "` + app.Name + " " + t.name + `" for all of it.`, Operation: "findOperation"})
	}
	return nil, &Error{Status: http.StatusBadRequest, Code: "arguments", Msg: fmt.Sprintf("%s of %s takes other arguments", t.name, titleOf(app)),
		Detail: "Nothing was done: " + strings.Join(wrong, ", ") + ".", Next: next}
}

// maxTakesAgain is about how many bytes of what a tool or an operation takes
// the answer to a wrong call says: whoever calls it read it before.
const maxTakesAgain = 2000

// view is the tool among an assistant's own.
func (t *appTool) view(app string) map[string]any {
	out := map[string]any{}
	for k, v := range t.raw {
		out[k] = v
	}
	out["name"] = ownName(app, t.name)
	return out
}

// fields are the names of what the tool takes, as "(from, to)", those it
// needs first; "" where there are none or many.
func (t *appTool) fields() string {
	schema := t.schema()
	props, _ := schema["properties"].(map[string]any)
	if len(props) == 0 || len(props) > maxFields {
		return ""
	}
	needs, _ := schema["required"].([]any)
	names := slices.SortedFunc(maps.Keys(props), func(a, b string) int {
		if x, y := slices.Contains(needs, any(a)), slices.Contains(needs, any(b)); x != y {
			return map[bool]int{true: -1, false: 1}[x]
		}
		return strings.Compare(a, b)
	})
	return "(" + strings.Join(names, ", ") + ")"
}

// maxFields is how many fields a tool names beside its own name.
const maxFields = 4

// toolFound is an app's tool as findOperation and listAppTools answer it.
type toolFound struct {
	App   string `json:"name"`
	Tool  string `json:"tool"`
	Says  string `json:"says"`
	Takes string `json:"takes,omitempty"`
	Reads bool   `json:"reads,omitempty"`
}

// what is what the tool does, in the app's words.
func (t *appTool) what() string {
	return strings.Join(strings.Fields(cmp.Or(t.says, t.title, strings.ReplaceAll(apart(t.name), "_", " "))), " ")
}

// short is the tool in a line.
func (t *appTool) short(app string) toolFound {
	return toolFound{App: app, Tool: t.name, Says: modeltext.Start(firstSentence(t.what()), 200), Reads: t.reads()}
}

// inApp is the tool of app that name says with the app before it, or "".
func inApp(name, app string) string {
	for _, between := range []string{" ", "_"} {
		if tool, ok := strings.CutPrefix(name, app+between); ok {
			return strings.TrimSpace(tool)
		}
	}
	return ""
}

// toolsNamed are the tools called name, in full: one, where it says the app too.
func toolsNamed(offers []appOffer, name string) (out []toolFound) {
	for _, o := range offers {
		of := inApp(name, o.app.Name)
		for i := range o.tools {
			if t := &o.tools[i]; name == t.name || of == t.name {
				f := t.short(o.app.Name)
				f.Says, f.Takes = t.what(), t.takes()
				out = append(out, f)
			}
		}
	}
	return out
}
