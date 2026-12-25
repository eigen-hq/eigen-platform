package api

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/modeltext"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// One search over all a person has here (E-1215): what stands in their apps
// at this moment, which each app finds with a tool of its own (mcp.search),
// and what the company wrote down. Someone who asks "what is new with
// Weber?" knows no app that has it, and neither does the AI they ask.

const (
	// searchFor is how long whoever searches waits for the slowest app, and
	// searchAtMost how long an app gets: one that just started is quicker
	// the next time.
	searchFor, searchAtMost = 3 * time.Second, 20 * time.Second
	// perApp is how many hits of one app a search answers unless it says.
	perApp = 5
	// writtenDown is how many entries of the knowledge it answers.
	writtenDown = 10
	// maxHitData is about how many bytes of what an app says of a hit an AI
	// gets, maxHitValue how many of one value in it.
	maxHitData, maxHitValue = 700, 200
	// maxAlone is how many words of a search are asked for one by one.
	maxAlone = 4
)

// usualSearch is the tool that finds things by words in the servers other
// assistants use too: the name they agree on, taken where an app names none.
const usualSearch = "search"

// searchView is what a search found.
type searchView struct {
	Apps      []appFound           `json:"apps"`
	Known     []store.ContextEntry `json:"known"`
	Unreached []quietApp           `json:"unreached"`
	Next      []Step               `json:"next,omitempty"`
}

// appFound is what one app has.
type appFound struct {
	App   string   `json:"app"`
	Title string   `json:"title"`
	URL   string   `json:"url,omitempty"`
	Found []appHit `json:"found"`
	// Tools are the names of the app's tools that look something up, for an
	// agent of the cell, who knows them no other way.
	Tools string `json:"tools,omitempty"`
}

// appHit is one thing an app has.
type appHit struct {
	Title string `json:"title,omitempty"`
	Text  string `json:"text,omitempty"`
	URL   string `json:"url,omitempty"`
	// Tool found it, and Data is what the app says of it, for an AI: with its
	// id the app's other tools say more.
	Tool string          `json:"tool,omitempty"`
	Data json.RawMessage `json:"data,omitempty"`

	// words are how many of the words it was found by, asked one by one.
	words int
}

// searchEverything searches the caller's apps and what the company knows.
func (s *Server) searchEverything(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	q, about, limit, err := searchOf(r, 200, perApp)
	if err != nil {
		return err
	}
	if q == "" {
		return errorf(http.StatusBadRequest, "There is nothing to search for | The search came without a word. | Say a name or a few words of it. | raw: q is empty")
	}
	out := searchView{Apps: []appFound{}, Unreached: []quietApp{}}
	model := c.Role == RoleAgent || c.Via == ViaAssistant
	if err := sideBySide(ctx,
		func(ctx context.Context) (err error) {
			out.Known, err = s.knows(ctx, c, q, about, writtenDown)
			return
		},
		func(ctx context.Context) error {
			in, err := s.searchesIn(ctx, c, q)
			if err != nil || in == nil {
				return err
			}
			p, err := s.personOf(ctx, c)
			if err != nil {
				return err
			}
			out.Apps, out.Unreached, err = s.findInApps(ctx, p, q, func(app string) bool { return (about == "" || app == about) && in(app) }, limit)
			return err
		},
	); err != nil {
		return err
	}
	for i := range out.Apps {
		a := &out.Apps[i]
		s.usedTool(ctx, c, a.App)
		if c.Role != RoleAgent {
			a.Tools = ""
		}
		for j := range a.Found {
			if !model {
				a.Found[j].Tool, a.Found[j].Data = "", nil
			}
		}
		// A text alone says nothing on a screen.
		a.Found = slices.DeleteFunc(a.Found, func(h appHit) bool { return !model && h.Title == "" })
	}
	out.Apps = slices.DeleteFunc(out.Apps, func(a appFound) bool { return len(a.Found) == 0 })
	switch {
	case !model:
	case len(out.Apps) > 0:
		out.Next = []Step{{Text: "This is the beginning of each. Read on in the app with its own tools, by the id in data, before you say how things stand.", Operation: callTool}}
	default:
		out.Next = []Step{{Text: "No app holds these words. If they are a name, search again with it alone or written another way before you say that there is nothing.", Operation: "searchEverything"},
			{Text: "If they ask for a kind of thing, such as which invoices are open or who is on leave, no search has it: one of the app's own tools lists it.", Operation: callTool}}
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// searchesIn tells in which apps a search of c looks, nil for none: an agent
// works in them only for a person, in a task about one app only in that; an
// app looks where it may use the tools for them (access.appTools); and the
// platform's own words are in none.
func (s *Server) searchesIn(ctx context.Context, c *Caller, q string) (func(app string) bool, error) {
	first, _, _ := strings.Cut(strings.ToLower(q), " ")
	if c.Support != "" || first == "guide" || first == "reference" {
		return nil, nil
	}
	if c.Role == RoleAgent {
		task := taskOf(ctx)
		if task.Requester.Kind != "Human" {
			return nil, nil
		}
		only := task.only()
		return func(app string) bool { return only == "" || app == only }, nil
	}
	if c.Via != ViaApp {
		return func(string) bool { return true }, nil
	}
	as, err := s.app(ctx, c.App)
	if err != nil {
		return nil, err
	}
	readers, err := s.principals(ctx, c.ID, c.Groups)
	if err != nil {
		return nil, err
	}
	return func(app string) bool {
		return slices.ContainsFunc(as.Spec.Access.AppTools, func(t cellv1.AppTools) bool {
			return t.App == app && (len(t.Groups) == 0 || slices.ContainsFunc(t.Groups, func(g string) bool { return slices.Contains(readers, store.Group(g)) }))
		})
	}, nil
}

// untold marks calls of an app's tools whose answers their caller sorts
// before an agent hears of them: only then is its task private (readsAs).
type untold struct{}

// findInApps is what the apps p may open find for q, of those that in names,
// in the order of their titles, and those that did not say.
func (s *Server) findInApps(ctx context.Context, p whom, q string, in func(app string) bool, limit int) ([]appFound, []quietApp, error) {
	var list cellv1.AppList
	if err := s.Kube.List(ctx, &list); err != nil {
		return nil, nil, err
	}
	type said struct {
		app *cellv1.App
		*appFound
		err error
	}
	asked := map[string]*cellv1.App{}
	answers := make(chan said, len(list.Items))
	// No action of its own; it ends by itself when this one left.
	all := context.WithValue(context.WithValue(context.WithoutCancel(ctx), actionKey{}, struct{}{}), untold{}, true)
	for i := range list.Items {
		a := &list.Items[i]
		if !offersTools(a) || a.Spec.CopyOf != nil || !in(a.Name) {
			continue
		}
		asked[a.Name] = a
		go func() {
			ctx, done := context.WithTimeout(all, searchAtMost)
			defer done()
			f, err := s.findIn(ctx, a, p, q, limit)
			answers <- said{a, f, err}
		}()
	}
	found, quiet := []appFound{}, []quietApp{}
	late := time.NewTimer(searchFor)
	defer late.Stop()
	for waits := true; waits && len(asked) > 0; {
		select {
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		case <-late.C:
			waits = false
		case a := <-answers:
			var e *Error
			switch {
			case a.err == nil:
				delete(asked, a.app.Name)
				if a.appFound == nil {
					break
				}
				if err := s.readsAs(ctx, a.app); err != nil {
					return nil, nil, err
				}
				found = append(found, *a.appFound)
			case errors.As(a.err, &e) && e.Status < http.StatusInternalServerError && e.Code != codeNoSignIn:
				delete(asked, a.app.Name) // not an app for this person, or for no one through the platform
			default:
				s.log().Warn("an app was not searched", "app", a.app.Name, "user", p.Username, "err", a.err)
				delete(asked, a.app.Name)
				quiet = append(quiet, quietApp{App: a.app.Name, Title: titleOf(a.app)})
			}
		}
	}
	for _, a := range asked {
		quiet = append(quiet, quietApp{App: a.Name, Title: titleOf(a)})
	}
	slices.SortFunc(found, func(a, b appFound) int { return strings.Compare(a.Title, b.Title) })
	slices.SortFunc(quiet, func(a, b quietApp) int { return strings.Compare(a.Title, b.Title) })
	return found, quiet, nil
}

// findIn is what app finds for q as p, nil for nothing or an app that cannot
// search.
func (s *Server) findIn(ctx context.Context, app *cellv1.App, p whom, q string, limit int) (*appFound, error) {
	o, err := s.offerOf(ctx, app, p)
	if err != nil {
		return nil, err
	}
	names := app.Spec.MCP.Search
	if len(names) == 0 {
		names = []string{usualSearch}
	}
	out := &appFound{App: app.Name, Title: titleOf(app), URL: app.Status.URL}
	var failed error
	for _, name := range names {
		t := o.named(name)
		if t == nil || !t.reads() {
			continue // one this person has not, or none that only looks
		}
		by, max := t.wordsIn()
		if by == "" {
			continue
		}
		hits, err := s.findWith(ctx, app, p, t, by, max, q, limit)
		if err != nil {
			failed = err
			continue
		}
		out.Found = append(out.Found, hits...)
	}
	if len(out.Found) == 0 {
		return nil, failed
	}
	var looks []string
	for i := range o.tools {
		if t := &o.tools[i]; t.reads() && !slices.Contains(names, t.name) {
			looks = append(looks, t.name)
		}
	}
	slices.Sort(looks)
	out.Tools = modeltext.Start(strings.Join(looks, ", "), 1000)
	return out, nil
}

// findWith is what one tool of app finds for q: as it stands, and when
// nothing holds all of it by its words, those with the most of them first.
// People ask in sentences, and an app looks for what it is given.
func (s *Server) findWith(ctx context.Context, app *cellv1.App, p whom, t *appTool, by, max, q string, limit int) ([]appHit, error) {
	ask := func(q string) ([]appHit, error) {
		args := map[string]json.RawMessage{}
		args[by], _ = json.Marshal(q)
		if max != "" {
			args[max], _ = json.Marshal(limit)
		}
		res, err := s.useTool(ctx, app, p, t, args, nil)
		if err != nil {
			return nil, err
		}
		return hitsOf(app, t.name, res)
	}
	hits, err := ask(q)
	if err != nil {
		return nil, err
	}
	if len(hits) == 0 {
		for _, word := range telling(q) {
			more, err := ask(word)
			if err != nil {
				return nil, err
			}
			for _, h := range more {
				same := func(x appHit) bool { return x.Title == h.Title && x.URL == h.URL && bytes.Equal(x.Data, h.Data) }
				if i := slices.IndexFunc(hits, same); i >= 0 {
					hits[i].words++
				} else {
					hits = append(hits, h)
				}
			}
		}
		slices.SortStableFunc(hits, func(a, b appHit) int { return cmp.Compare(b.words, a.words) })
	}
	return hits[:min(len(hits), limit)], nil
}

// wordsIn are the arguments a tool that finds things takes its words and the
// number of hits in; "" for words when it takes none, or wants something else
// too.
func (t *appTool) wordsIn() (words, limit string) {
	schema := t.schema()
	props, _ := schema["properties"].(map[string]any)
	required, _ := schema["required"].([]any)
	of := func(name, kind string) bool {
		p, _ := props[name].(map[string]any)
		return p != nil && slices.Contains(modeltext.Kinds(p), kind)
	}
	for _, name := range modeltext.Words {
		if of(name, "string") {
			words = name
			break
		}
	}
	if slices.ContainsFunc(required, func(r any) bool { return r != any(words) }) {
		return "", ""
	}
	if of("limit", "integer") || of("limit", "number") {
		limit = "limit"
	}
	return words, limit
}

// littleWords are what a question is made of besides what it is about.
var littleWords = strings.Fields(`
	about and any anything are can does for from has have how is latest me my new news now our show tell that the their them there this us was we what
	what's whats when where which who why will with you your
	aktuell aktuelle alle alles als auch auf aus bei beim bin bitte das dem den der des die dir doch ein eine einem einen einer es etwas gab gerade gibt
	haben hat heute hier ich im in ist ja kann mal man mein meine mich mir mit nach neu neue neues neuigkeiten noch nun ob oder sag schon sein seine sich
	sind so stand steht über um und uns unser unsere vom von vor war warum was weiß wer wie wir wird wo zu zum zur`)

// telling are the words of a question that say what it is about, at most
// maxAlone: numbers first, then names, then the longest.
func telling(q string) []string {
	type word struct {
		text          string
		number, named bool
	}
	var words []word
	for _, w := range strings.Fields(q) {
		w = strings.TrimFunc(w, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
		if utf8.RuneCountInString(w) < 3 || slices.Contains(littleWords, strings.ToLower(w)) || slices.ContainsFunc(words, func(x word) bool { return x.text == w }) {
			continue
		}
		first, _ := utf8.DecodeRuneInString(w)
		words = append(words, word{w, strings.ContainsFunc(w, unicode.IsNumber), unicode.IsUpper(first)})
	}
	first := func(a, b bool) int {
		switch {
		case a == b:
			return 0
		case a:
			return -1
		}
		return 1
	}
	slices.SortStableFunc(words, func(a, b word) int {
		return cmp.Or(first(a.number, b.number), first(a.named, b.named), cmp.Compare(utf8.RuneCountInString(b.text), utf8.RuneCountInString(a.text)))
	})
	var out []string
	for _, w := range words[:min(len(words), maxAlone)] {
		if w.text != q { // that was asked
			out = append(out, w.text)
		}
	}
	return out
}

// hitsOf reads what app's tool found: the objects of the lists in its answer,
// whatever it calls them, or the text of one that answers in words.
func hitsOf(app *cellv1.App, tool string, res json.RawMessage) ([]appHit, error) {
	var out struct {
		IsError    bool            `json:"isError"`
		Structured json.RawMessage `json:"structuredContent"`
		Content    []struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(res, &out); err != nil {
		return nil, upstream(http.StatusBadGateway, err, "App %s did not answer as it should", app.Name)
	}
	if out.IsError {
		return nil, fmt.Errorf("its tool %s failed: %s", tool, cut(string(res), 300))
	}
	raw := out.Structured
	if len(raw) == 0 && len(out.Content) > 0 {
		raw = json.RawMessage(strings.TrimSpace(out.Content[0].Text))
		if len(raw) > 0 && !json.Valid(raw) {
			return []appHit{{Text: begin(string(raw), 1500), Tool: tool}}, nil
		}
	}
	var hits []appHit
	for _, one := range thingsIn(raw) {
		if h, ok := hitOf(app, tool, one); ok {
			hits = append(hits, h)
		}
	}
	return hits, nil
}

// pair is a field of an object, in the order it was written.
type pair struct {
	name string
	raw  json.RawMessage
}

// fieldsOf are the fields of an object; nil for anything else.
func fieldsOf(raw json.RawMessage) []pair {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil
	}
	var out []pair
	for dec.More() {
		var f pair
		k, err := dec.Token()
		if err != nil || dec.Decode(&f.raw) != nil {
			return nil
		}
		f.name, _ = k.(string)
		out = append(out, f)
	}
	return out
}

// thingsIn are the things in the lists of an answer.
func thingsIn(raw json.RawMessage) (out []json.RawMessage) {
	lists := []json.RawMessage{raw}
	for _, f := range fieldsOf(raw) {
		lists = append(lists, f.raw)
	}
	for _, l := range lists {
		var one []json.RawMessage
		if json.Unmarshal(l, &one) == nil {
			out = append(out, one...)
		}
	}
	return out
}

var (
	hitTitles = []string{"title", "name", "subject", "label", "summary"}
	hitTexts  = []string{"text", "snippet", "description", "excerpt", "says"}
	hitLinks  = []string{"url", "link", "href"}
)

// hitOf is one thing an app found, by the names such fields mostly have.
func hitOf(app *cellv1.App, tool string, raw json.RawMessage) (appHit, bool) {
	fields := fieldsOf(raw)
	take := func(names []string) string {
		for _, n := range names {
			for i, f := range fields {
				var v string
				if f.name == n && json.Unmarshal(f.raw, &v) == nil && strings.TrimSpace(v) != "" {
					fields = slices.Delete(fields, i, i+1)
					return strings.Join(strings.Fields(v), " ")
				}
			}
		}
		return ""
	}
	h := appHit{Title: begin(take(hitTitles), 200), Text: begin(take(hitTexts), 400), URL: ownPage(app, take(hitLinks)), Tool: tool}
	data := bytes.NewBufferString("{")
	for _, f := range fields {
		v := f.raw
		var text string
		if json.Unmarshal(v, &text) == nil {
			v, _ = json.Marshal(begin(text, maxHitValue))
		}
		if empty := string(v); empty == `""` || empty == "null" || empty == "[]" || empty == "{}" || len(v) > 2*maxHitValue || data.Len()+len(v) > maxHitData {
			continue
		}
		if data.Len() > 1 {
			data.WriteByte(',')
		}
		name, _ := json.Marshal(f.name)
		data.Write(append(append(name, ':'), v...))
	}
	if data.WriteByte('}'); data.Len() > 2 {
		h.Data = json.RawMessage(data.String())
	}
	return h, h.Title != "" || h.Text != "" || h.Data != nil
}

// ownPage is the page of app that link names, in full or from the app's
// address on; "" for none and for any place else: a person who presses it
// trusts the app they know.
func ownPage(app *cellv1.App, link string) string {
	own, err := url.Parse(app.Status.URL)
	if err != nil || link == "" || own.Host == "" {
		return ""
	}
	at, err := own.Parse(link)
	if err != nil || at.User != nil || at.Scheme != own.Scheme || at.Host != own.Host {
		return ""
	}
	return at.String()
}
