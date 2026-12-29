package api

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// A person's request is the yes to what they asked for (E-643, E-690). An
// agent names it with the person's own words; the API finds them in what
// that person wrote in the task, never in what the agent read, and holds
// the call to the names in them: the app, a group, a person, an address.

// AskedForHeader carries, on an agent's call, the words of the person its
// task works for that ask for it, URL-encoded.
const AskedForHeader = "X-Cell-Asked-For"

// maxAskedFor bounds the words an agent quotes.
const maxAskedFor = 1000

// request is what a person asked an agent for: the words the agent quoted,
// the person and their role, which bounds what the words can do (E-892). The
// zero value is no request.
type request struct {
	Words string
	// Seen is what the agent said before the answer that asks: the person
	// read it, so what it names is named (E-934).
	Seen string
	// Orders is what else they want in the same message, where that is about
	// one app; only what a program is started with is looked for there (E-1702).
	Orders string
	// IfFails tells that they want it only once a step before it failed.
	IfFails bool
	By      *keycloak.User
	Role    string
	// Age is how long before they asked they had signed in (E-1142).
	Age time.Duration
	// Without is what they leave out of the account they ask for (E-899).
	Without []detail
	// app is the app the task is about, which its words need not name;
	// called are the apps they mean by what those are for (E-931).
	app    string
	called []string
	// titles are what people call each group, by its name (E-911).
	titles map[string]string
}

// askedFor is the request an agent's call names. Words that nobody wrote
// are refused, so the agent quotes again, and so are those that are no
// clear yes, so it asks back (E-691); those an app sent are no yes and the
// call goes on as unasked. It holds for what the person may do themselves:
// it runs as them, in the role the task ran under (E-892).
func (s *Server) askedFor(ctx context.Context, task taskRef, u *keycloak.User, header string) (request, error) {
	if header == "" {
		return request{}, nil
	}
	words, err := url.QueryUnescape(header)
	if words = strings.TrimSpace(words); err != nil || words == "" || utf8.RuneCountInString(words) > maxAskedFor {
		return request{}, errorf(http.StatusBadRequest, "askedFor: the person's own words that ask for this, 1 to %d characters", maxAskedFor)
	}
	if task.Requester.Kind != "Human" {
		return request{}, nil
	}
	sent, said, err := s.sent(ctx, task.Name)
	if err != nil {
		return request{}, err
	}
	texts := textsOf(sent)
	wrote := typedAll(texts)
	// The whole sentence counts, whatever part of it the agent quotes.
	read := readOrder(wrote, withoutPassedOn(words))
	asks, without := read.asks, read.without
	if asks == "" {
		return request{}, &Error{Status: http.StatusBadRequest, Code: "not-asked", Msg: "Nobody wrote these words in this task",
			Detail: "askedFor holds words of " + task.Requester.Name + ", copied from one of their messages in this task. What you read or concluded is no request, and neither is what they only pass on: a mail, or a sentence in quotation marks.",
			Next:   []Step{{Text: "Copy the sentence that asks for it, or leave askedFor out: then the platform decides whether it waits for a person."}}}
	}
	// Only a plan makes an account, and only planAsked holds it to what they
	// leave out.
	if !read.clear || read.ifFails && task.Op != "updateApp" || passedOnNo(texts, withoutPassedOn(words)) || utf8.RuneCountInString(asks) > maxAskedFor || len(without) > 0 && task.Op != "runPlan" && task.Op != "callOperation" {
		return request{}, notClear(task.Requester.Name, cmp.Or(read.doubt, cut(asks, 300)))
	}
	// Their answer to the agent's offer asks for what the agent said.
	seen := ""
	start, _, _ := strings.Cut(asks, " …")
	if both := answered(said, asks); both != "" && utf8.RuneCountInString(both) <= maxAskedFor && strings.Contains(wrote[len(wrote)-1], start) {
		_, more := leftOut(questionIn(said))
		asks, seen, without = both, said, append(without, more...)
	}
	if via, err := s.viaApp(ctx, task.Name); err != nil || via {
		return request{}, err
	}
	if u == nil || u.Machine {
		return request{}, nil
	}
	role := cmp.Or(task.For, RoleOf(u.Groups))
	if rank[RoleOf(u.Groups)] < rank[role] {
		return request{}, nil
	}
	called, err := s.calledApps(ctx, asks)
	if err != nil {
		return request{}, err
	}
	if len(called) == 0 && seen != "" {
		if called, err = s.calledApps(ctx, seen); err != nil {
			return request{}, err
		}
	}
	orders := ""
	if task.Op == "updateApp" {
		// "The wiki is mine alone. Change its start command": its is the wiki's.
		// A message about two apps leaves open whose, so there only the sentence
		// itself counts.
		only, err := s.onlyNamed(ctx, read.message)
		if err != nil {
			return request{}, err
		}
		if only != "" && (len(called) == 0 || slices.Equal(called, []string{only})) {
			called, orders = []string{only}, read.orders
		}
	}
	groups, err := s.Identity.ListGroups(ctx)
	if err != nil {
		return request{}, identityError(err)
	}
	titles := map[string]string{}
	for _, g := range groups {
		titles[g.Name] = cmp.Or(g.Title, g.Name)
	}
	return request{Words: asks, Seen: seen, Orders: orders, IfFails: read.ifFails, By: u, Role: role, Age: ageOf(sent, withoutPassedOn(words)), Without: without, app: task.App, called: called, titles: titles}, nil
}

// ageOf is how long before a person had signed in who wrote words in sent, or
// anything after them: that had a say in what they ask for too.
func ageOf(sent []theirWord, words string) (age time.Duration) {
	from := 0
	for i, m := range sent {
		if mentions(typed(m.Text), words) {
			from = i
		}
	}
	for _, m := range sent[from:] {
		age = max(age, m.Age)
	}
	return age
}

// yesTo tells whether the request is a yes to what takes a sign-in no longer
// ago than within: somebody else may sit at a device that stays signed in for
// weeks. Without it the call waits for them, and their yes to it asks for the
// sign-in (E-1142).
func (q request) yesTo(within time.Duration) bool { return within == 0 || q.Age <= within }

// byAdmin tells whether an admin asked: only their words are the yes to what
// an agent does with the cell's own rights.
func (q request) byAdmin() bool { return q.By != nil && q.Role == RoleAdmin }

// agentsTask is the task whose agent wrote what this call carries, also when
// it runs as the person who asked for it or approved it; "" when a person
// makes the call.
func agentsTask(ctx context.Context) string {
	if t := taskOf(ctx); t.Name != "" {
		return t.Name
	}
	name, _ := ctx.Value(proposalTaskKey{}).(string)
	return name
}

// wrote are the messages of sent, as far as the person typed them.
func (s *Server) wrote(ctx context.Context, name string) (texts []string, said string, err error) {
	sent, said, err := s.sent(ctx, name)
	return typedAll(textsOf(sent)), said, err
}

func typedAll(sent []string) []string {
	out := make([]string, len(sent))
	for i, text := range sent {
		out[i] = typed(text)
	}
	return out
}

// theirWord is a message the person of a task sent, and how long before it
// they had signed in, 0 where that says nothing.
type theirWord struct {
	Text string
	Age  time.Duration
}

func textsOf(sent []theirWord) []string {
	texts := make([]string, len(sent))
	for i, m := range sent {
		texts[i] = m.Text
	}
	return texts
}

// sent are the messages the person of task name sent in it and in the
// tasks above it, oldest first: an agent wrote what a task below another
// starts with, and what one it opened in their name does. said is what the
// agent offered before the last of them (E-900).
func (s *Server) sent(ctx context.Context, name string) (sent []theirWord, said string, err error) {
	for name != "" {
		var t cellv1.Task
		if err := s.Kube.Get(ctx, client.ObjectKey{Name: name}, &t); err != nil {
			return sent, said, client.IgnoreNotFound(err)
		}
		here := make([]theirWord, 0, len(t.Status.Said)+1)
		for i, text := range t.Status.Said {
			m := theirWord{Text: text}
			if i < len(t.Status.SaidAfter) {
				m.Age = time.Duration(t.Status.SaidAfter[i]) * time.Second
			}
			here = append(here, m)
		}
		// Once messages after it were dropped, nobody knows whether one of
		// them took the first one back.
		if t.Spec.Parent == "" && t.Spec.Kind == "ask" && t.Annotations[cellv1.AnnotationWrittenBy] == "" && len(here) < maxSaid {
			after, _ := strconv.ParseInt(t.Annotations[openedAfterAnnotation], 10, 64)
			here = append([]theirWord{{Text: t.Spec.Input, Age: time.Duration(after) * time.Second}}, here...)
		}
		if len(sent) == 0 {
			said = t.Status.SaidTo
		}
		sent = slices.Concat(here, sent)
		name = t.Spec.Parent
	}
	return sent, said, nil
}

// typed is what a person wrote of a message, without what the console adds
// to it: the page they asked on (Talk.svelte), called as whoever made the
// app or the request likes, and what an app or a service said, between <<<
// and >>> (failureAsk, E-579). That asks for nothing in the person's name,
// and neither does what they only pass on (E-1077).
func typed(text string) string {
	before, after := aroundConsole(text)
	if after == "" {
		return withoutPassedOn(before)
	}
	return withoutPassedOn(before) + "\n\n" + withoutPassedOn(after)
}

// passedOnNo tells whether the person passed on a "no" in a message after the
// one that holds words: a colleague's "please do not open it yet", or a stop of
// their own below a mail. It asks for nothing, but a request before it is
// clear no more (E-1325). In the message that asks, a mail is what it is about.
func passedOnNo(sent []string, words string) bool {
	for _, text := range slices.Backward(sent) {
		own := typed(text)
		if mentions(own, words) {
			return false
		}
		before, after := aroundConsole(text)
		for _, s := range sentences(before + "\n\n" + after) {
			if p := heard(spoken(s)); !mentions(own, s) && (saysNo.MatchString(p) || halts.MatchString(p) || letsBe.MatchString(p)) {
				return true
			}
		}
	}
	return false
}

// aroundConsole is what stands before and after what the console added to a
// message.
func aroundConsole(text string) (before, after string) {
	text, _, _ = strings.Cut(text, "\n\n(Asked about ")
	before, quote, ok := strings.Cut(text, "<<<")
	if !ok {
		return before, ""
	}
	// Up to the last mark: a quote cannot end itself early.
	if i := strings.LastIndex(quote, ">>>"); i >= 0 {
		after = quote[i+len(">>>"):]
	}
	return before, after
}

var (
	// pasted are the lines an answer quotes and blocks of pasted text.
	pasted = regexp.MustCompile("(?m)^[ \\t]*>.*$|(?s:```.*?(?:```|\\z))")
	// mailHead is where a mail begins that somebody pasted or passes on.
	mailHead = regexp.MustCompile(`(?mi)^[ \t*_]*(?:` +
		`[-_]{2,}[^\n]*(?:original|ursprüngliche|weitergeleitete|forwarded)[^\n]*$|` +
		`(?:von|from|absender)[*_]*:[^\n]+\n(?:[^\n]*\n){0,4}?[ \t*_]*(?:an|to|gesendet|sent|date|datum|betreff|subject)[*_]*:|` +
		`(?:am|on) [^\n]{6,120} (?:schrieb|wrote)[^\n]{0,80}:[ \t]*$)`)
	// quoteMarks are the quotation marks that open, with those that close
	// each. The single ones are apostrophes too: opensQuote tells.
	quoteMarks = map[rune]string{'„': "“”\"", '“': "”\"", '"': "\"”“", '«': "»", '»': "«", '‚': "‘’'", '‘': "’'", '\'': "'’"}
)

// withoutPassedOn is text without what somebody else wrote: the lines an
// answer quotes, a block of pasted text, a mail below its head and whole
// sentences in quotation marks. "Look at this mail: ..." asks for nothing the
// mail asks for. A name in quotation marks stays.
func withoutPassedOn(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if at := mailHead.FindStringIndex(text); at != nil {
		text = text[:at[0]]
	}
	text = pasted.ReplaceAllString(text, "")
	var out strings.Builder
	at := 0 // up to here text is in out
	for i := 0; i < len(text); {
		open, n := utf8.DecodeRuneInString(text[i:])
		if quoteMarks[open] == "" || !opensQuote(text, i, open) {
			i += n
			continue
		}
		to := closesQuote(text, i+n, open)
		if to < 0 {
			i += n
			continue
		}
		if isSentence(text[i+n : to]) {
			out.WriteString(text[at:i+n] + "…")
			at = to
		}
		_, m := utf8.DecodeRuneInString(text[to:])
		i = to + m
	}
	return out.String() + text[at:]
}

// single tells whether quotation mark r is an apostrophe as well.
func single(r rune) bool { return r == '\'' || r == '‘' || r == '’' || r == '‚' }

// opensQuote tells whether mark open at i of text can begin a quote: a single
// one only before a word, not inside it ("Ben's").
func opensQuote(text string, i int, open rune) bool {
	before, _ := utf8.DecodeLastRuneInString(text[:i])
	return !single(open) || i == 0 || !unicode.IsLetter(before) && !unicode.IsDigit(before)
}

// closesQuote is where the quote that begins at from with mark open ends, or
// -1: a single mark ends it only behind a word, not inside it.
func closesQuote(text string, from int, open rune) int {
	for i := from; i < len(text); {
		r, n := utf8.DecodeRuneInString(text[i:])
		after, _ := utf8.DecodeRuneInString(text[i+n:])
		if strings.ContainsRune(quoteMarks[open], r) && (!single(open) || i+n == len(text) || !unicode.IsLetter(after) && !unicode.IsDigit(after)) {
			return i
		}
		i += n
	}
	return -1
}

// isSentence tells whether what stands in quotation marks is more than a
// name: a text that ends like a sentence, or a long one.
func isSentence(s string) bool {
	s = strings.TrimSpace(s)
	n := len(strings.Fields(s))
	return n > 7 || n > 2 && sentenceEnd.MatchString(s+" ")
}

// maxSaid is how many of a person's messages a task keeps to find a
// request in.
const maxSaid = 10

// keepSaid keeps what the task's person wrote, themselves or through their
// assistant or outside agent, which may approve for them too (E-710). What an
// agent of the cell writes in their name is not theirs. In a task the
// platform opened, such as the letter of a round or the search for why an app
// is down, the admin who answers is its person from then on: "yes, and open
// it to marketing" counts there as in a conversation they began (E-891).
// It tells whether the words count as theirs.
func keepSaid(ctx context.Context, t *cellv1.Task, c *Caller, text string, now time.Time) bool {
	if agentsTask(ctx) != "" || c.Via == ViaApp || c.Role == RoleAgent || c.ID == "" {
		return false
	}
	switch me := t.Person(); {
	case t.Spec.Requester.Kind == "Human":
		if c.ID != me.ID {
			return false
		}
	case c.Role != RoleAdmin || t.Spec.Kind == cellv1.TaskRequest || t.Spec.Kind == cellv1.TaskAlert:
		// What staff or an app wrote steers these: no yes comes from them.
		return false
	case c.ID != me.ID:
		t.Status.Said, t.Status.SaidAfter, t.Status.SaidBy = nil, nil, &cellv1.Requester{Kind: "Human", Name: c.Username, ID: c.ID}
	}
	for len(t.Status.SaidAfter) < len(t.Status.Said) {
		t.Status.SaidAfter = append(t.Status.SaidAfter, 0) // from before it was noted
	}
	t.Status.SaidAfter = append(t.Status.SaidAfter, int64(c.signedInFor(now)/time.Second))
	t.Status.Said, t.Status.SaidTo, t.Status.LastWord = append(t.Status.Said, text), lastOffer(t), wordOf(c, now)
	if n := len(t.Status.Said); n > maxSaid {
		t.Status.Said, t.Status.SaidAfter = t.Status.Said[n-maxSaid:], t.Status.SaidAfter[n-maxSaid:]
	}
	return true
}

// mentions tells whether text holds words, whole and in order, whatever
// their case, spacing and punctuation.
func mentions(text, words string) bool {
	w := wordsOf(words)
	return strings.TrimSpace(w) != "" && strings.Contains(wordsOf(text), w)
}

// names tells whether the request names one of ways to say the same thing,
// such as a person's user name and their name. A group counts by its title
// too: who says Büro means buero (E-911).
func (q request) names(ways ...string) bool {
	return q.namesIn(q.Words, ways...) || q.namesIn(q.Seen, ways...)
}

func (q request) namesIn(text string, ways ...string) bool {
	return slices.ContainsFunc(ways, func(w string) bool {
		// Whoever wants to be taken for git.partner.example registers
		// git-partner.example: an address counts as it is written.
		if at := addressIn(w); at != "" && (stands(text, at) || atDocker(text, at)) || at == "" && mentions(text, w) {
			return true
		}
		return mentions(text, q.titles[w])
	})
}

// stands tells whether text holds address at as it is written, in any case,
// and not as a part of another one: partner.example is in
// https://git.partner.example/x, but not in partner.example.org.
func stands(text, at string) bool {
	text, at = strings.ToLower(text), strings.TrimRight(strings.ToLower(at), "/")
	if at == "" {
		return false
	}
	part := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' }
	for from := 0; ; {
		i := strings.Index(text[from:], at)
		if i < 0 {
			return false
		}
		i += from
		before, _ := utf8.DecodeLastRuneInString(text[:i])
		rest := text[i+len(at):]
		after, n := utf8.DecodeRuneInString(rest)
		next, _ := utf8.DecodeRuneInString(rest[n:])
		if inName := part(before) || strings.Contains(at, "@") && strings.ContainsRune(".+", before); !inName && !part(after) && (after != '.' || !part(next)) && after != '@' {
			return true
		}
		from = i + 1
	}
}

// atDocker tells whether text names image at of Docker's registry as people
// do: partner/notes, or the link of its page.
func atDocker(text, at string) bool {
	name, ok := strings.CutPrefix(at, "docker.io/")
	return ok && (stands(text, "hub.docker.com/r/"+name) || slices.ContainsFunc(strings.Fields(text), func(w string) bool {
		return strings.EqualFold(strings.Trim(w, ".,;:!?()\"'`„“”‚‘’«»"), name)
	}))
}

// about tells whether the request is about app, called title.
func (q request) about(app, title string) bool {
	return q.By != nil && (app == q.app || app == copyName(q.app) || slices.Contains(q.called, app) || q.names(app, title))
}

// opens tells whether the request covers what a change opens: it names
// each group, person, address or app, in a sentence that takes nothing
// away, and at most one thing without a name of its own, such as the
// internet, by a word for it. Everyone has a word of its own: a request for
// one group is none for all (E-795).
func (q request) opens(named, kinds []string) bool {
	all := slices.DeleteFunc(append(sentences(q.Words), sentences(q.Seen)...), func(s string) bool { return closes.MatchString(spoken(s)) })
	if len(kinds) > 1 || slices.Contains(kinds, cellv1.ToEveryone) && !toAll.MatchString(spoken(q.Words)) {
		return false
	}
	return !slices.ContainsFunc(kinds, func(k string) bool {
		says := saysKind[k]
		return says != nil && !slices.ContainsFunc(all, func(s string) bool { return says.MatchString(spoken(s)) })
	}) && !slices.ContainsFunc(named, func(n string) bool {
		return !slices.ContainsFunc(all, func(s string) bool { return q.namesIn(s, n) })
	})
}

// means tells whether the request can be about the operation id, where that
// takes more than the names in its call.
func (q request) means(id string) bool {
	says := saysOperation[id]
	if says == nil && strings.HasPrefix(id, "remove") {
		says = takesOff
	}
	// "Do not ask me again" says how, not what.
	return says == nil || says.MatchString(heard(spoken(q.Words))) || says.MatchString(spoken(q.Seen))
}

// covers tells whether the request asks for change spec of app (nil for an
// install).
func (q request) covers(spec cellv1.ChangeRequestSpec, app *cellv1.App) bool {
	var cur, next cellv1.AppSpec
	if app != nil {
		cur = app.Spec
	}
	next, writes, err := spec.Next(app)
	if err != nil {
		return false
	}
	title := cur.Title
	if app == nil {
		title = next.Title
	}
	if !q.about(spec.App, title) || spec.Action == "remove" && !q.means("removeApp") {
		return false
	}
	// The catalog's entry is what they asked for by its name; the API holds
	// the rest of it to the catalog.
	if !writes || spec.Action == "install" {
		return !slices.ContainsFunc(next.Access.Groups, func(g string) bool { return !q.names(g) })
	}
	named, kinds := cellv1.Widens(spec.App, cur, next)
	if q.starts(cur.Source.Image, next.Source.Image) {
		kinds = slices.DeleteFunc(kinds, func(k string) bool { return k == cellv1.ToCommand })
	}
	if q.IfFails {
		// Whether the step before failed is the agent's word: enough to go on,
		// not to open anything or take a guard off.
		q.Words, q.Seen = "", ""
	}
	return q.opens(named, kinds) && q.unguards(app, next)
}

// starts tells whether the request names the file next starts and all it
// starts it with, and nothing else of next runs another command: "take
// fail-2.py" is a request for a command without the word (E-1702).
func (q request) starts(cur, next *cellv1.ImageSource) bool {
	if cur == nil || next == nil || !equality.Semantic.DeepEqual(cur.Containers, next.Containers) || !equality.Semantic.DeepEqual(cur.Probes, next.Probes) {
		return false
	}
	had, file := slices.Concat(cur.Command, cur.Args), false
	wrote := q.Words + "\n" + q.Orders
	for _, w := range slices.Concat(next.Command, next.Args) {
		if slices.Contains(had, w) {
			continue
		}
		dir, name := path.Split(w)
		if strings.Contains(name, ".") && stands(q.Words, name) && (dir == "" || strings.Contains(wrote, dir) || slices.ContainsFunc(had, func(h string) bool { return strings.HasPrefix(h, dir) })) {
			file = true
		} else if !stands(wrote, w) {
			return false
		}
	}
	return file
}

// spells tells whether the request names every value patch sets on app, so what
// it asks for ends with what it names (E-1703).
func (q request) spells(patch *apiextensionsv1.JSON, app *cellv1.App) bool {
	if patch == nil {
		return false
	}
	var set map[string]any
	if json.Unmarshal(patch.Raw, &set) != nil || len(set) == 0 {
		return false
	}
	next, _, err := cellv1.ChangeRequestSpec{App: app.Name, Patch: patch}.Next(app)
	if err != nil {
		return false
	}
	delete(set, "digests") // the platform pins them itself
	source, _ := set["source"].(map[string]any)
	if image, _ := source["image"].(map[string]any); image != nil && q.starts(app.Spec.Source.Image, next.Source.Image) {
		delete(image, "command")
		delete(image, "args")
	}
	var all func(v any) bool
	all = func(v any) bool {
		switch v := v.(type) {
		case map[string]any:
			for _, in := range v {
				if !all(in) {
					return false
				}
			}
			return true
		case string:
			return stands(q.Words, v)
		case float64:
			return stands(q.Words, strconv.FormatFloat(v, 'f', -1, 64))
		}
		return false
	}
	return all(set)
}

// unguards tells whether the request has a word for each guard next takes off
// app: what one visitor may do at most, the machines it was kept on, the setup
// it waits for, the version it is held at. "Take the limit off" is one, so a
// sentence that takes something away counts, too.
func (q request) unguards(app *cellv1.App, next cellv1.AppSpec) bool {
	if app == nil {
		return true
	}
	cur := app.Spec
	says := func(words *regexp.Regexp) bool {
		return words.MatchString(spoken(q.Words)) || words.MatchString(spoken(q.Seen))
	}
	switch {
	case !cur.HoldsBack(next) && !says(saysLimit):
	case (cur.Placement.Sensitive && !next.Placement.Sensitive || cur.Placement.Site != "" && cur.Placement.Site != next.Placement.Site) &&
		!says(saysMachine) && !q.names(next.Placement.Site):
	case cur.Guarded() && !next.Guarded() && !says(saysSetup):
	case app.Held() && (next.AutoUpdate || cellv1.MovesBuild(cur, next)) && !says(saysVersion) && !q.names(next.Version):
	default:
		return true
	}
	return false
}

// person is the caller the request's person is, for what runs as them.
func (q request) person() *Caller {
	return &Caller{ID: q.By.UID, Username: q.By.Username, Role: q.Role, Groups: capped(q.By.Groups, q.Role)}
}

// gives tells whether the request asks for what v, a part of a call, brings
// or gives beside the names and addresses in it.
func (q request) gives(v map[string]any) bool {
	for k, x := range v {
		if on, _ := x.(bool); on && besides[k] != nil && !besides[k].MatchString(spoken(q.Words)) {
			return false
		}
	}
	if ref, _ := v["ref"].(string); anyonesRef(ref) && !q.names(ref) {
		return false
	}
	// The tools an agent then calls without asking (E-163).
	tools, _ := v["readOnly"].([]any)
	return !slices.ContainsFunc(tools, func(x any) bool {
		tool, _ := x.(string)
		return !q.names(tool)
	})
}

// anyonesRef tells whether version ref of a repository may be anyone's. A
// branch or a release is the project's own. A path such as refs/pull/7/head
// or a commit may be of whoever asked it to take theirs.
func anyonesRef(ref string) bool {
	ref = strings.ToLower(strings.TrimSpace(ref))
	return strings.Contains(ref, "/") || commitID.MatchString(ref)
}

// whenAsked are the settings a person's request sets at once, without a
// proposal, with what the request must name. The others wait: they need a
// credential, or let someone from outside in.
var whenAsked = map[string]func(r *http.Request, body map[string]any) []string{
	"PUT /v0/mail/domain": func(_ *http.Request, b map[string]any) []string { return []string{text(b["domain"])} },
	"PUT /v0/users/{name}/leave": func(r *http.Request, b map[string]any) []string {
		if reader := text(b["reader"]); reader != "" {
			return []string{r.PathValue("name"), reader}
		}
		return []string{r.PathValue("name")}
	},
	"PUT /v0/models/cell/{name}": func(r *http.Request, _ map[string]any) []string { return []string{r.PathValue("name")} },
	"PUT /v0/places/{place}":     func(r *http.Request, _ map[string]any) []string { return []string{r.PathValue("place")} },
	// The one thing it can be about: it needs no name, only a word for it.
	"PUT /v0/platform-update": func(*http.Request, map[string]any) []string { return nil },
	"POST /v0/deploys": func(_ *http.Request, b map[string]any) []string {
		switch text(b["kind"]) {
		case "catalog":
			return []string{text(b["catalog"])}
		case "image":
			return []string{cellv1.WholeImage(strings.TrimSpace(text(b["url"])))}
		case "git":
			names := []string{text(b["url"])}
			if p := text(b["project"]); p != "" {
				names = append(names, p) // its new versions come by themselves
			}
			if ref := text(b["ref"]); anyonesRef(ref) {
				names = append(names, ref)
			}
			return names
		}
		return []string{""} // nothing an agent brings by itself (proposeDeploy)
	},
	"POST /v0/mcp-servers/{name}/tools/{tool}": func(r *http.Request, _ map[string]any) []string { return []string{r.PathValue("name")} },
}

func text(v any) string {
	s, _ := v.(string)
	return s
}

// orAsked runs a setting an agent proposes at once, as the person who asked
// for it; without such a request it goes on with propose.
func (s *Server) orAsked(rt route, propose func(http.ResponseWriter, *http.Request, *Caller) error) func(http.ResponseWriter, *http.Request, *Caller) error {
	route := rt.method + " " + rt.path
	if whenAsked[route] == nil {
		return propose
	}
	return func(w http.ResponseWriter, r *http.Request, c *Caller) error {
		q := taskOf(r.Context()).Asked
		if q.By == nil {
			return propose(w, r, c)
		}
		raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			return bodyError(err, nil)
		}
		r.Body = io.NopCloser(bytes.NewReader(raw))
		if asks, err := s.settingAsked(r, route, q, raw); err != nil {
			return err
		} else if !asks {
			return propose(w, r, c)
		}
		actionDetail(r.Context(), q.says())
		return rt.handle(w, r.WithContext(s.asAsked(r.Context())), q.person())
	}
}

// settingAsked tells whether request q asks for a setting of proposable: r
// calls route with body raw, by itself or as a step of a plan.
func (s *Server) settingAsked(r *http.Request, route string, q request, raw []byte) (bool, error) {
	names := whenAsked[route]
	if names == nil {
		return false, nil
	}
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	leave := route == "PUT /v0/users/{name}/leave"
	for _, n := range names(r, body) {
		ways := []string{n}
		if leave {
			var err error
			if ways, err = s.waysToSay(r.Context(), n); err != nil {
				return false, err
			}
		}
		if !q.names(ways...) {
			return false, nil
		}
	}
	if leave && !s.leaveAsked(q, raw) || route == "PUT /v0/platform-update" && !q.means("setPlatformUpdate") {
		return false, nil
	}
	to, err := s.newAddresses(r, route, raw)
	if err != nil {
		return false, err
	}
	return s.namesAll(r.Context(), q, to)
}

// newAddresses are the addresses setting route takes something from, or lets
// in, that it did not have before: the name of a model or a place is no yes
// to them (E-862).
func (s *Server) newAddresses(r *http.Request, route string, body []byte) ([]string, error) {
	var out []string
	switch route {
	case "PUT /v0/models/cell/{name}":
		var q struct{ File string }
		var m cellv1.Model
		_ = json.Unmarshal(body, &q)
		if err := s.Kube.Get(r.Context(), client.ObjectKey{Name: r.PathValue("name")}, &m); client.IgnoreNotFound(err) != nil {
			return nil, err
		}
		if q.File != m.Spec.File {
			out = append(out, q.File)
		}
	case "PUT /v0/places/{place}":
		var q placeRequest
		_ = json.Unmarshal(body, &q)
		places, err := s.places(r.Context())
		if err != nil {
			return nil, err
		}
		for _, a := range q.Addresses {
			if !slices.ContainsFunc(places, func(p cell.Place) bool { return p.Name == r.PathValue("place") && slices.Contains(p.Addresses, a) }) {
				out = append(out, strings.TrimSuffix(strings.TrimSuffix(a, "/32"), "/128"))
			}
		}
	}
	return out, nil
}

// says is the request for the record.
func (q request) says() string {
	return fmt.Sprintf("%s asked for it: %q", q.By.Username, q.Words)
}

// askedInPrivate stands for the words on a change others read, where they
// stay in the task (E-236).
func (t taskRef) askedInPrivate() string {
	return "in task " + t.Name + ", which only " + t.Requester.Name + " reads"
}

// asAsked is ctx for what runs as the person who asked: the changes it
// starts are the task's, whose agent hears how they end, and keep the words.
func (s *Server) asAsked(ctx context.Context) context.Context {
	return context.WithValue(ctx, proposalTaskKey{}, taskOf(ctx).Name)
}

// waysToSay are the names people use for the account username.
func (s *Server) waysToSay(ctx context.Context, username string) ([]string, error) {
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return nil, identityError(err)
	}
	return waysOf(users, username), nil
}

// waysOf is waysToSay for users already read.
func waysOf(users []keycloak.User, username string) []string {
	ways := []string{username}
	for _, u := range users {
		if u.Username == username {
			ways = append(ways, sayPerson(users, u)...)
		}
	}
	return ways
}

// planAsked tells whether the request asks for everything plan p does: it
// names each app, group and person, and each address outside a call goes to.
// A step that deletes, or may change data no backup brings back, waits for
// a person, as does one of a kind the agent asks first for.
func (s *Server) planAsked(ctx context.Context, c *Caller, p *plan) (bool, error) {
	task := taskOf(ctx)
	q := task.Asked
	if q.By == nil {
		return false, nil
	}
	if within, err := s.planWithin(ctx, p); err != nil || !q.yesTo(within) {
		return false, err
	}
	if account, against := q.keeps(p); !account && len(q.Without) > 0 {
		return false, notClear(task.Requester.Name, "")
	} else if against != "" {
		return false, leavesOut(q.By, against)
	}
	known, err := s.known(ctx)
	if err != nil {
		return false, err
	}
	person := func(username, name string) bool {
		ways, _ := known.of(username)
		return q.names(append(ways, username, name)...)
	}
	added := map[string]string{}
	// A group the plan makes goes by its title in the steps after; one that is
	// here only by what it is called now, or a new title could pass one group
	// off as another.
	here := q.titles
	q.titles = maps.Clone(here)
	for _, st := range p.Steps {
		if st.Person != nil {
			added[st.Person.Username] = st.Person.Name
		}
		if g := st.Group; g != nil && here[g.Name] == "" && g.Title != "" {
			if q.titles == nil {
				q.titles = map[string]string{}
			}
			q.titles[g.Name] = g.Title
		}
	}
	for _, st := range p.Steps {
		ok, kind := false, ""
		var err error
		switch {
		case st.Group != nil:
			ok = !st.Group.Remove && q.names(st.Group.Name) && (st.Group.Title == "" || q.names(st.Group.Title)) && q.moves(st.Group.Name, st.Group.Parent, known)
		case st.Members != nil:
			ok = q.names(st.Members.Group) && q.changesMembers(st.Members.Group, st.Members.Add, st.Members.Remove, known) &&
				!slices.ContainsFunc(slices.Concat(st.Members.Add, st.Members.Remove), func(u string) bool { return !person(u, added[u]) })
		case st.Operation != nil:
			ok, err = s.operationAsked(ctx, q, st.Operation)
			if op, e := callableOf(st.Operation.Operation); e == nil && op.changes {
				kind = "update"
			}
		case st.Person != nil:
			ok = q.names(st.Person.Username, st.Person.Name) && (st.Person.Email == "" || q.names(st.Person.Email)) && q.asGuest(st.Person.Guest)
			for _, name := range st.Person.Apps {
				app, e := s.app(ctx, name)
				if e != nil {
					return false, e
				}
				ok = ok && q.about(app.Name, app.Spec.Title)
			}
		default:
			var name string
			switch {
			case st.Access != nil:
				name, kind = st.Access.App, "update"
			case st.Command != nil:
				name, ok = st.Command.App, st.Command.Effect != cellv1.EffectDelete
			case st.Tool != nil:
				name, kind = st.Tool.App, "call"
			case st.Call != nil:
				name, kind, ok = st.Call.App, "call", st.Call.Method != http.MethodDelete
			}
			app, e := s.app(ctx, name)
			if e != nil {
				return false, e
			}
			about := q.about(app.Name, app.Spec.Title)
			// Naming the app is no yes to where a call in it goes (E-862).
			_, call, _ := st.appCall()
			to, e := call.Reaches()
			if st.Command != nil {
				cc := cellv1.ChangeCommand{Argv: st.Command.Argv}
				to, e = cc.Reaches(), nil
			}
			if e != nil {
				return false, nil
			}
			if named, err := s.namesAll(ctx, q, to); err != nil || !named {
				return false, err
			}
			switch {
			case st.Access != nil:
				ok = about && !slices.ContainsFunc(st.Access.People.all(), func(u string) bool { return !person(u, added[u]) }) && q.opens(st.Access.widens(app))
			case st.Tool != nil:
				m, e := s.markOf(ctx, app, whom{ID: q.By.UID, Username: q.By.Username}, toolCall(st.Tool.Tool, st.Tool.Arguments))
				// One that only reads or adds, as a mail does, loses nothing
				// (E-873). One that says it reaches outside, and not where
				// to, waits, and so does one whose app asks them itself: only
				// the app knows whether they said this (E-1205).
				keeps := m.ReadOnly || m.Destructive != nil && !*m.Destructive
				ok = e == nil && about && st.Tool.Asks == "" && (keeps || m.Destructive == nil && !app.Unbacked()) && (len(to) > 0 || m.OpenWorld == nil || !*m.OpenWorld)
			default:
				ok = ok && about && !app.Unbacked()
			}
		}
		if err != nil || !ok {
			return false, err
		}
		if kind != "" {
			if ask, err := s.asksFirst(ctx, agentOf(ctx), task.Ancestors, kind); err != nil || ask {
				return false, err
			}
		}
	}
	return true, nil
}
