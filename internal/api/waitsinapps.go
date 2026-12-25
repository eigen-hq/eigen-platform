package api

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// What waits for a person inside their apps (E-1131, E-1210): each app names
// the tool that lists it (mcp.waiting), and the platform asks all of a
// person's apps at once, as the person.

const (
	// waitsKept is how long an app's answer counts as today's: the pages and
	// programs that look at the same moment ask it once.
	waitsKept = 20 * time.Second
	// waitsFor is how long anyone waits for the slowest app. It has until
	// waitsAtMost to answer whoever asks next, and what it said before stands
	// in for at most waitsOld.
	waitsFor, waitsAtMost, waitsOld = 2 * time.Second, 20 * time.Second, 10 * time.Minute
	// maxWaits caps what one app lists, the most important first.
	maxWaits = 50
	// usualPriority is that of a task that names none (E-1131).
	usualPriority = 5
)

// quietApp is an app that did not say what waits in it.
type quietApp struct {
	App   string `json:"app"`
	Title string `json:"title"`
}

// waitsKey is whose answer of which app it is, and whether they were away
// (whom.Asks).
type waitsKey struct {
	person, app string
	away        bool
}

// appWaits is one time an app was asked what waits for a person.
type appWaits struct {
	at time.Time
	// done is closed once it answered or gave up; items and err are read
	// only from then on.
	done  chan struct{}
	items []inboxItem
	err   error
	// last is its answer before, while this is none.
	last *appWaits
}

func (w *appWaits) ended() bool {
	select {
	case <-w.done:
		return true
	default:
		return false
	}
}

// waitsCache keeps what each app said waits for each person.
type waitsCache struct {
	mu sync.Mutex
	m  map[waitsKey]*appWaits
}

// of is the answer for k, or the one under way: ask runs once for all who
// want to know at the same moment, and goes on when they leave.
func (c *waitsCache) of(k waitsKey, now time.Time, ask func() ([]inboxItem, error)) *appWaits {
	c.mu.Lock()
	defer c.mu.Unlock()
	was := c.m[k]
	next := &appWaits{at: now, done: make(chan struct{})}
	if was != nil {
		switch {
		case !was.ended(), was.err == nil && now.Sub(was.at) < waitsKept, was.err != nil && now.Sub(was.at) < offersRest:
			return was
		case was.err == nil:
			next.last = was
		default:
			next.last = was.last
		}
	}
	if c.m == nil {
		c.m = map[waitsKey]*appWaits{}
	}
	for k, w := range c.m {
		if w.ended() && now.Sub(w.at) > waitsOld {
			delete(c.m, k)
		}
	}
	c.m[k] = next
	go func() {
		defer close(next.done)
		if next.items, next.err = ask(); next.err == nil {
			next.last = nil
		}
	}()
	return next
}

// forget drops what app said, to anybody: something was done in it.
func (c *waitsCache) forget(app string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k := range c.m {
		if k.app == app {
			delete(c.m, k)
		}
	}
}

// waitsInApps is what waits for p in the apps they may open, or in only one
// of them, and the apps that did not say. It takes a person, not a request,
// so what writes to people asks the same way: for one who is not here, and no
// agent of whom asks, it asks what waits and nothing else (E-1214), and what
// it hears then has no buttons, since those are tools of their own. An app that hangs keeps nobody
// from the others.
func (s *Server) waitsInApps(ctx context.Context, p whom, only string) ([]inboxItem, []quietApp, error) {
	p.Asks = p.Token == "" && workingIn(ctx) == ""
	var list cellv1.AppList
	if err := s.Kube.List(ctx, &list); err != nil {
		return nil, nil, err
	}
	list.Items = slices.DeleteFunc(list.Items, func(a cellv1.App) bool {
		return !offersTools(&a) || a.Spec.MCP.Waiting == "" || a.Spec.CopyOf != nil || only != "" && a.Name != only
	})
	if len(list.Items) == 0 {
		return []inboxItem{}, []quietApp{}, nil
	}
	loc, err := cell.Zone(ctx, s.Kube)
	if err != nil {
		return nil, nil, err
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	items, quiet := []inboxItem{}, []quietApp{}
	for i := range list.Items {
		a := &list.Items[i]
		wg.Go(func() {
			got, err := s.waitsIn(ctx, a, p, loc)
			mu.Lock()
			defer mu.Unlock()
			var e *Error
			switch {
			case err == nil:
				items = append(items, got...)
			case errors.As(err, &e) && e.Status < http.StatusInternalServerError && e.Code != codeNoSignIn:
				// Not an app for this person, or for no one through the platform.
			default:
				quiet = append(quiet, quietApp{App: a.Name, Title: titleOf(a)})
			}
		})
	}
	wg.Wait()
	slices.SortFunc(quiet, func(a, b quietApp) int { return strings.Compare(a.App, b.App) })
	return items, quiet, ctx.Err()
}

// errSlow is an app that did not answer yet.
var errSlow = errors.New("it did not answer in time")

// waitsIn is what waits for p in app.
func (s *Server) waitsIn(ctx context.Context, app *cellv1.App, p whom, loc *time.Location) ([]inboxItem, error) {
	// Asked each time: whoever loses the app hears nothing more from it.
	if ok, err := s.mayUse(ctx, p.Username, app); err != nil {
		return nil, err
	} else if !ok {
		return nil, mayNotOpen(app, p)
	}
	now := s.now()
	w := s.waits.of(waitsKey{person: p.ID, app: app.Name, away: p.Asks}, now, func() ([]inboxItem, error) {
		// No action of its own, and for whoever asks next when this one left.
		all, done := context.WithTimeout(context.WithValue(context.WithoutCancel(ctx), actionKey{}, struct{}{}), waitsAtMost)
		defer done()
		items, err := s.askWaits(all, app, p, loc)
		if err != nil {
			s.log().Warn("an app does not say what waits in it", "app", app.Name, "user", p.Username, "err", err)
		}
		return items, err
	})
	t := time.NewTimer(max(0, waitsFor-now.Sub(w.at)))
	defer t.Stop()
	select {
	case <-w.done:
	case <-t.C:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	err := errSlow
	if w.ended() {
		if err = w.err; err == nil {
			return w.items, s.readsAs(ctx, app)
		}
	}
	var e *Error
	if refused := errors.As(err, &e) && e.Status < http.StatusInternalServerError; !refused && w.last != nil && now.Sub(w.last.at) < waitsOld {
		return w.last.items, s.readsAs(ctx, app)
	}
	return nil, err
}

// askWaits asks app what waits for p.
func (s *Server) askWaits(ctx context.Context, app *cellv1.App, p whom, loc *time.Location) ([]inboxItem, error) {
	var o *appTools
	var t *appTool
	var err error
	if p.Asks {
		// Not kept: it is less than the app offers them.
		if o, err = s.askOffer(ctx, app, p); err == nil {
			if t = o.named(app.Spec.MCP.Waiting); t == nil {
				err = noTool(app, app.Spec.MCP.Waiting, o)
			}
		}
	} else if t, err = s.toolOf(ctx, app, p, app.Spec.MCP.Waiting); err == nil {
		o, err = s.offerOf(ctx, app, p)
	}
	if err != nil {
		return nil, err
	}
	if !t.reads() {
		return nil, errorf(http.StatusConflict, "%s cannot tell what waits in it | The part that lists it is not marked as one that only looks. | Tell its maker.", titleOf(app))
	}
	res, err := s.useTool(ctx, app, p, t, map[string]json.RawMessage{}, nil)
	if err != nil {
		return nil, err
	}
	items, err := waitsOf(app, o, res, loc, s.now())
	if err != nil {
		return nil, upstream(http.StatusBadGateway, err, "App %s did not answer as it should", app.Name)
	}
	return items, nil
}

// jsTask is a Task of JSCalendar (RFC 8984) as far as it says what waits.
type jsTask struct {
	UID         string `json:"uid"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Progress    string `json:"progress"`
	Priority    int    `json:"priority"`
	Due         string `json:"due"`
	TimeZone    string `json:"timeZone"`
	Updated     string `json:"updated"`
	Created     string `json:"created"`
	Links       map[string]struct {
		Href string `json:"href"`
	} `json:"links"`
	Actions []struct {
		Title     string                     `json:"title"`
		Tool      string                     `json:"tool"`
		Arguments map[string]json.RawMessage `json:"arguments"`
	} `json:"cell.internal:actions"`
}

// waitsOf reads what app's tool answered: tools are those it offers the
// person, loc is where the company is.
func waitsOf(app *cellv1.App, tools *appTools, res json.RawMessage, loc *time.Location, now time.Time) ([]inboxItem, error) {
	var out struct {
		IsError    bool            `json:"isError"`
		Structured json.RawMessage `json:"structuredContent"`
		Content    []struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(res, &out); err != nil {
		return nil, err
	}
	if out.IsError {
		return nil, fmt.Errorf("its tool failed: %s", cut(string(res), 300))
	}
	if len(out.Structured) == 0 && len(out.Content) > 0 {
		out.Structured = json.RawMessage(out.Content[0].Text)
	}
	var said struct {
		Tasks *[]json.RawMessage `json:"tasks"`
	}
	if err := json.Unmarshal(out.Structured, &said); err != nil {
		return nil, err
	}
	if said.Tasks == nil {
		return nil, errors.New("it names no tasks")
	}
	items := []inboxItem{}
	for _, raw := range *said.Tasks {
		var t jsTask
		// One nobody can read hides none of the others.
		if json.Unmarshal(raw, &t) != nil || t.UID == "" || strings.TrimSpace(t.Title) == "" || t.Progress == "completed" || t.Progress == "cancelled" || t.Progress == "failed" {
			continue
		}
		if items = append(items, t.item(app, tools, loc, now)); len(items) == maxWaits {
			break
		}
	}
	return items, nil
}

// item is t as it waits for a person.
func (t *jsTask) item(app *cellv1.App, tools *appTools, loc *time.Location, now time.Time) inboxItem {
	sum := sha256.Sum256([]byte(t.UID))
	it := inboxItem{ID: "app:" + app.Name + ":" + hex.EncodeToString(sum[:8]), Kind: "app", App: app.Name, AppTitle: titleOf(app), UID: cut(t.UID, 255),
		Title: begin(strings.Join(strings.Fields(t.Title), " "), 300), Why: begin(t.Description, 1500), By: inboxBy{Kind: "app", Name: titleOf(app)},
		Priority: t.Priority, URL: app.Status.URL, At: now.UTC(), Actions: t.answers(app, tools)}
	if t.Priority < 1 || t.Priority > 9 {
		it.Priority = usualPriority
	}
	if at, err := time.Parse(time.RFC3339, cmp.Or(t.Updated, t.Created)); err == nil {
		it.At = at.UTC()
	}
	if zone, err := time.LoadLocation(t.TimeZone); err == nil && t.TimeZone != "" {
		loc = zone
	}
	if due, err := time.ParseInLocation("2006-01-02T15:04:05", t.Due, loc); err == nil {
		due = due.UTC()
		it.Due = &due
	}
	// Only a page of its own: a person who presses it trusts the app they know.
	if at, err := url.Parse(t.Links["open"].Href); err == nil && at.Host != "" && at.User == nil {
		if own, err := url.Parse(app.Status.URL); err == nil && at.Scheme == own.Scheme && at.Host == own.Host {
			it.URL = at.String()
		}
	}
	return it
}

// answers are the buttons of t, each a call the app takes as it stands, the
// first what it recommends. One that does not fit leaves none: without it the
// next would read like the recommendation.
func (t *jsTask) answers(app *cellv1.App, tools *appTools) []inboxAction {
	out := []inboxAction{}
	if len(t.Actions) > 3 {
		return out
	}
	for _, a := range t.Actions {
		i := slices.IndexFunc(tools.tools, func(x appTool) bool { return x.name == a.Tool })
		label := begin(strings.Join(strings.Fields(a.Title), " "), 60)
		if a.Arguments == nil {
			a.Arguments = map[string]json.RawMessage{}
		}
		if i < 0 || label == "" || oneKeyEach(a.Arguments) != nil {
			return []inboxAction{}
		}
		args, err := tools.tools[i].fits(app, a.Arguments)
		if err != nil {
			return []inboxAction{}
		}
		// The label is the app's own, in whatever language it speaks to them.
		out = append(out, inboxAction{Answer: "do", Label: label, inboxRef: ref(callTool, "name", app.Name, "tool", a.Tool), Body: map[string]any{"arguments": args}})
	}
	return out
}
