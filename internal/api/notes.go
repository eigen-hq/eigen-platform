package api

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// Notes keeps what agents and admins want later tasks to know (E-105), in
// the platform database.
type Notes interface {
	Notes(ctx context.Context, scopes []store.Scope, retired bool) ([]store.Note, error)
	AddNote(ctx context.Context, n store.Note) (store.Note, error)
	ReplaceNote(ctx context.Context, id int64, n store.Note, may func(store.Note) error) (store.Note, error)
	RetireNote(ctx context.Context, id int64, by, task string, may func(store.Note) error) (store.Note, error)
	RestoreNote(ctx context.Context, id int64, by string) (store.Note, error)
	DeleteNote(ctx context.Context, id int64) error
	// ForgetPerson deletes what the platform keeps for one account alone.
	ForgetPerson(ctx context.Context, id string) error
}

// maxNoteText keeps a note to a fact or two: every note of a scope goes
// into the prompt of every task about it.
const maxNoteText = 500

// noteScopes are the scopes of the notes a task reads, and the one it
// writes: a task about an app reads the cell's notes and the app's and
// writes the app's, so what one app's logs say ends up in no other app's
// tasks; a task about the whole cell reads and writes the cell's. The
// scope comes from the task, never from the agent.
func noteScopes(app string) (read []store.Scope, write store.Scope) {
	if app == "" {
		return []store.Scope{store.CellScope()}, store.CellScope()
	}
	return []store.Scope{store.CellScope(), store.AppScope(app)}, store.AppScope(app)
}

// notesFor are the live notes a task about app reads, with those about
// the person it works for (their account id, E-558); none without a
// database.
func (s *Server) notesFor(ctx context.Context, app, person string) ([]store.Note, error) {
	if s.Notes == nil {
		return []store.Note{}, nil
	}
	read, _ := noteScopes(app)
	if person != "" {
		read = append(read, store.PersonScope(person))
	}
	notes, err := s.Notes.Notes(ctx, read, false)
	if err != nil {
		return nil, upstream(http.StatusServiceUnavailable, err, "The notes cannot be read right now")
	}
	return notes, nil
}

func (s *Server) notes() (Notes, error) {
	if s.Notes == nil {
		return nil, errorf(http.StatusServiceUnavailable, "The cell's own database is missing | It keeps what agents and people note down. | Ask the Ops agent to check the installation.")
	}
	return s.Notes, nil
}

type noteRequest struct {
	Text string `json:"text"`
	// App is the app a person's note is about, empty for the whole cell.
	// An agent's note is about its task's app, or the cell for a task
	// about the cell; it may name that app again, no other.
	App string `json:"app"`
	// Kind is fact, word or rule (E-558); empty is fact.
	Kind string `json:"kind"`
	// Person: the note is about the person, not the cell or an app: the
	// task's person for an agent, the caller for a person.
	Person bool `json:"person"`
}

// noteKind checks a note's kind; empty is a fact.
func noteKind(kind string) (string, error) {
	switch kind {
	case "", store.KindFact:
		return store.KindFact, nil
	case store.KindWord, store.KindRule:
		return kind, nil
	}
	return "", errorf(http.StatusBadRequest, "kind is fact, word or rule")
}

func noteText(text string) (string, error) {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\x00", "�"))
	if !utf8.ValidString(text) {
		return "", errorf(http.StatusBadRequest, "text is not UTF-8")
	}
	if n := utf8.RuneCountInString(text); n == 0 || n > maxNoteText {
		return "", errorf(http.StatusBadRequest, "This note does not fit | It has %d characters, and 1 to %d go in. | Keep it to one fact.", n, maxNoteText)
	}
	return text, nil
}

func noteID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, errorf(http.StatusNotFound, "This note is not there any more | Someone deleted it. | Nothing to do here. | raw: %q", r.PathValue("id"))
	}
	return id, nil
}

// noteError turns the store's refusals into API errors.
func noteError(err error) error {
	switch {
	case errors.Is(err, store.ErrNoNote):
		return errorf(http.StatusNotFound, "This note is not there any more | It was forgotten or changed meanwhile. | Load the page again.")
	case errors.Is(err, store.ErrFull):
		return errorf(http.StatusConflict, "There is no room for another note | The agents keep only so many, so that they stay useful. | Change or forget one that no longer helps. | raw: %v", err)
	case errors.Is(err, store.ErrNoteState):
		return errorf(http.StatusConflict, "This note was changed meanwhile | What you wanted no longer fits it. | Load the page again and look at it. | raw: %v", err)
	}
	return err
}

// agentMay is what an agent may change: live notes of agents in the scope
// its task writes, about an app a task about the cell worked in (E-602), or
// about its task's person. A person's note stays as the person wrote it.
func (s *Server) agentMay(ctx context.Context, task taskRef) func(store.Note) error {
	_, write := noteScopes(task.App)
	return func(n store.Note) error {
		own := n.Scope == write
		if !own && task.only() == "" && n.Scope.Kind == store.ScopeApp {
			var err error
			if own, err = s.actedIn(ctx, task, n.Scope.Name); err != nil {
				return err
			}
		}
		// About the person only in a task about the cell, as createNote keeps it.
		if !own && (task.only() != "" || task.Requester.Kind != "Human" || n.Scope != store.PersonScope(task.Requester.ID)) {
			return errorf(http.StatusForbidden, "note %d is not about what task %s is about", n.ID, task.Name)
		}
		if n.WriterKind != store.ByAgent {
			return errorf(http.StatusForbidden, "note %d is a person's: an agent does not change it", n.ID)
		}
		return nil
	}
}

// notOthers keeps what is kept about a person to that person (E-558): the
// note operations of an admin do not reach another person's notes.
func notOthers(c *Caller) func(store.Note) error {
	return func(n store.Note) error {
		if n.Scope.Kind == store.ScopePerson && n.Scope.Name != c.ID {
			return errorf(http.StatusNotFound, "This note is not there any more | It was deleted. | Nothing to do here. | raw: note %d", n.ID)
		}
		return nil
	}
}

// inAppCalls are the parts of an app's path by which a call reaches into the
// app: its commands, finding them out, its tools and its API (E-531, E-535),
// and what it says while it runs, which a person's task about the cell reads
// too (E-780).
var inAppCalls = []string{"commands", "help", "tools", "api", "logs", "events"}

// insideOf are the apps the task reached into: a call of it inside each went
// through. A call that was refused, or only read the app's page, does not
// count (E-602).
func (s *Server) insideOf(ctx context.Context, task taskRef) ([]string, error) {
	ts, err := s.transcripts()
	if err != nil {
		return nil, err
	}
	steps, err := ts.Steps(ctx, task.UID, false)
	if err != nil {
		return nil, err
	}
	var apps []string
	for _, st := range steps {
		_, uri, _ := strings.Cut(st.Call, " ")
		path, _, _ := strings.Cut(uri, "?")
		rest, in := strings.CutPrefix(path, "/v0/apps/")
		app, rest, _ := strings.Cut(rest, "/")
		part, _, _ := strings.Cut(rest, "/")
		if in && st.Code >= 200 && st.Code < 300 && slices.Contains(inAppCalls, part) && !slices.Contains(apps, app) {
			apps = append(apps, app)
		}
	}
	return apps, nil
}

// actedIn tells whether the task worked in the app (E-602).
func (s *Server) actedIn(ctx context.Context, task taskRef, app string) (bool, error) {
	apps, err := s.insideOf(ctx, task)
	return slices.Contains(apps, app), err
}

// forEveryTask refuses an agent's note that every later task would read, or
// every one of its person, once the task reached into an app: what an app says
// stays in the notes about it (E-105), or one line in a log steers all that
// comes after. What the person said goes: they asked for a note, or it is in
// their own words.
func (s *Server) forEveryTask(ctx context.Context, task taskRef, text string) error {
	if task.Out {
		return nil
	}
	apps, err := s.insideOf(ctx, task)
	if err != nil || len(apps) == 0 {
		return err
	}
	if theirs, err := s.theirWords(ctx, task, text); err != nil || theirs {
		return err
	}
	return &Error{Status: http.StatusForbidden, Code: "note-of-an-app", Msg: "This note belongs to an app, not to everything",
		Detail: "You looked into " + strings.Join(apps, ", ") + " here, and what an app says stays in the notes about it.",
		Next: []Step{{Text: "Keep it as a note of that app: give its name as app.", Operation: "createNote"},
			{Text: "Is it what the person of this task told you? Then write it in their own words."}}}
}

// joining are the words that hold a note together and say nothing by
// themselves: "the cloud" means Files.
const joining = "a an the and or of in on for to is are means mean stands called says said wants it they this that " +
	"der die das den dem ein eine und oder von im auf für zu ist sind heißt meint bedeutet steht sagt will es sie dies"

// theirWords tells whether text says nothing but what the task's person wrote
// in it, with the names of the company's apps.
func (s *Server) theirWords(ctx context.Context, task taskRef, text string) (bool, error) {
	wrote, _, err := s.wrote(ctx, task.Name)
	if err != nil || len(wrote) == 0 {
		return false, err
	}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return false, err
	}
	known := append(wrote, task.Requester.Name, joining)
	for i := range apps.Items {
		if a := &apps.Items[i]; a.Spec.Owner == "" {
			known = append(known, a.Name, a.Spec.Title)
		}
	}
	have := strings.Fields(wordsOf(strings.Join(known, " ")))
	return !slices.ContainsFunc(strings.Fields(wordsOf(text)), func(w string) bool { return !slices.Contains(have, w) }), nil
}

// mayTouch checks a note before an operation the store does not check.
func mayTouch(ctx context.Context, ns Notes, id int64, may func(store.Note) error) error {
	notes, err := ns.Notes(ctx, nil, true)
	if err != nil {
		return err
	}
	for _, n := range notes {
		if n.ID == id {
			return may(n)
		}
	}
	return nil // the store answers for a note that is not there
}

func (s *Server) listNotes(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ns, err := s.notes()
	if err != nil {
		return err
	}
	notes, err := ns.Notes(r.Context(), nil, true)
	if err != nil {
		return err
	}
	// What is kept about a person is theirs to read (E-558, E-63).
	notes = slices.DeleteFunc(notes, func(n store.Note) bool { return n.Scope.Kind == store.ScopePerson && n.Scope.Name != c.ID })
	writeJSON(w, http.StatusOK, notes)
	return nil
}

func (s *Server) createNote(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ns, err := s.notes()
	if err != nil {
		return err
	}
	var req noteRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	text, err := noteText(req.Text)
	if err != nil {
		return err
	}
	kind, err := noteKind(req.Kind)
	if err != nil {
		return err
	}
	if req.Person && req.App != "" {
		return errorf(http.StatusBadRequest, "a note is about a person or an app, not both")
	}
	n := store.Note{Text: text, Kind: kind, WriterKind: store.ByPerson, Writer: c.Username}
	if agentOf(r.Context()) != nil {
		task := taskOf(r.Context())
		_, n.Scope = noteScopes(task.App)
		if req.App != "" && req.App != task.App {
			// A task about the cell keeps what it learned in an app as a note
			// of that app, for the apps it worked in, no other (E-602).
			acted := false
			if task.only() == "" && appName.MatchString(req.App) {
				if acted, err = s.actedIn(r.Context(), task, req.App); err != nil {
					return err
				}
			}
			if !acted {
				return errorf(http.StatusForbidden, "task %s is about %s: a note in it is too, or about an app it worked in", task.Name, about(task.App))
			}
			n.Scope = store.AppScope(req.App)
		}
		if req.Person {
			if task.Requester.Kind != "Human" || task.Requester.ID == "" {
				return errorf(http.StatusBadRequest, "task %s works for no person: keep the note about %s", task.Name, about(task.App))
			}
			// Every later task of the person reads it: what an app's logs
			// say stays in that app's notes (E-105).
			if task.only() != "" {
				return errorf(http.StatusForbidden, "task %s is about app %s: a note about the person is kept in a task about the cell", task.Name, task.App)
			}
			n.Scope = store.PersonScope(task.Requester.ID)
		}
		if n.Scope.Kind != store.ScopeApp {
			if err := s.forEveryTask(r.Context(), task, text); err != nil {
				return err
			}
		}
		if err := s.noNoteForAWish(r.Context(), task, text); err != nil {
			return err
		}
		n.WriterKind, n.Task = store.ByAgent, task.Name
	} else if req.Person {
		if c.ID == "" {
			return errorf(http.StatusBadRequest, "This account keeps no notes | It was not made by the platform's sign-in. | Sign in with your own account.")
		}
		n.Scope = store.PersonScope(c.ID)
	} else if req.App == "" {
		n.Scope = store.CellScope()
	} else if !appName.MatchString(req.App) {
		return errorf(http.StatusBadRequest, "app %q is no app name", req.App)
	} else {
		n.Scope = store.AppScope(req.App)
	}
	out, err := ns.AddNote(r.Context(), n)
	if err != nil {
		return noteError(err)
	}
	affects(r.Context(), "note/"+strconv.FormatInt(out.ID, 10))
	writeJSON(w, http.StatusCreated, out)
	return nil
}

var (
	// theirAssistant and callsIt are "call my assistant Ada" in a text of
	// wordsOf.
	theirAssistant = regexp.MustCompile(` (?:my|mein\p{L}*) (?:(?:own|personal|ai|eigen\p{L}*|persönlich\p{L}*|ki) )*(?:assistant|assistent\p{L}*) `)
	callsIt        = anyOf(`name\p{L}* call\p{L}* rename\p{L}* nenn\p{L}* benenn\p{L}* umbenenn\p{L}* heiß\p{L}* heiss\p{L}*`)
)

// noNoteForAWish refuses a note that stands in for giving someone's own
// assistant the name they want: it keeps the wish and changes nothing, and
// they read that it is done.
func (s *Server) noNoteForAWish(ctx context.Context, task taskRef, text string) error {
	if task.Person == "" {
		return nil
	}
	wrote, _, err := s.wrote(ctx, task.Name)
	if err != nil || len(wrote) == 0 {
		return err
	}
	said, note := wordsOf(wrote[len(wrote)-1]), wordsOf(text)
	if !theirAssistant.MatchString(said) || !callsIt.MatchString(said) || !strings.Contains(note, " assist") {
		return nil
	}
	a, err := s.assistantOf(ctx, task.Person)
	if err != nil || a == nil || strings.Contains(note, wordsOf(titleOf(a))) {
		return err
	}
	return &Error{Status: http.StatusConflict, Code: "not-by-note", Msg: "A note does not rename their assistant",
		Detail: "It is an app of its own, " + a.Name + ", and still called " + titleOf(a) + ".",
		Next:   []Step{{Text: "Give it the name they want. No note is needed then.", Operation: "updateMyAssistant"}}}
}

// updateNote replaces a note's text: the old text is retired, and an admin
// can restore it.
func (s *Server) updateNote(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ns, err := s.notes()
	if err != nil {
		return err
	}
	id, err := noteID(r)
	if err != nil {
		return err
	}
	var req struct {
		Text string `json:"text"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	text, err := noteText(req.Text)
	if err != nil {
		return err
	}
	n := store.Note{Text: text, WriterKind: store.ByPerson, Writer: c.Username}
	may := notOthers(c)
	if agentOf(r.Context()) != nil {
		task := taskOf(r.Context())
		mine, all := s.agentMay(r.Context(), task), s.forEveryTask(r.Context(), task, text) // before the store holds its lock
		n.WriterKind, n.Task, may = store.ByAgent, task.Name, func(old store.Note) error {
			if err := mine(old); err != nil || old.Scope.Kind == store.ScopeApp {
				return err
			}
			return all
		}
	}
	out, err := ns.ReplaceNote(r.Context(), id, n, may)
	if err != nil {
		return noteError(err)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// deleteNote retires a live note: later tasks no longer read it, and an
// admin can restore it. A retired note is 409: only purgeNote deletes.
func (s *Server) deleteNote(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ns, err := s.notes()
	if err != nil {
		return err
	}
	id, err := noteID(r)
	if err != nil {
		return err
	}
	var task string
	may := notOthers(c)
	if agentOf(r.Context()) != nil {
		t := taskOf(r.Context())
		task, may = t.Name, s.agentMay(r.Context(), t)
	}
	if _, err := ns.RetireNote(r.Context(), id, c.Username, task, may); err != nil {
		return noteError(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// purgeNote deletes a retired note for good. It is an operation of its own,
// so a forget sent twice never deletes; the store checks in the deletion
// that the note is retired, so a restore in between keeps it (409).
func (s *Server) purgeNote(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ns, err := s.notes()
	if err != nil {
		return err
	}
	id, err := noteID(r)
	if err != nil {
		return err
	}
	if err := mayTouch(r.Context(), ns, id, notOthers(c)); err != nil {
		return err
	}
	if err := ns.DeleteNote(r.Context(), id); err != nil {
		return noteError(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// restoreNote undoes a change: the retired note is live again, and the
// note that replaced it, if any, is retired.
func (s *Server) restoreNote(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ns, err := s.notes()
	if err != nil {
		return err
	}
	id, err := noteID(r)
	if err != nil {
		return err
	}
	if err := mayTouch(r.Context(), ns, id, notOthers(c)); err != nil {
		return err
	}
	out, err := ns.RestoreNote(r.Context(), id, c.Username)
	if err != nil {
		return noteError(err)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func about(app string) string {
	if app == "" {
		return "the whole cell"
	}
	return "app " + app
}

// myNotes are what agents and the caller kept about the caller (E-558),
// the forgotten ones too until they go for good, so they can come back.
func (s *Server) myNotes(r *http.Request, c *Caller) (Notes, []store.Note, error) {
	ns, err := s.notes()
	if err != nil {
		return nil, nil, err
	}
	if c.Role == RoleAgent || c.ID == "" {
		return nil, nil, errorf(http.StatusForbidden, "This account keeps no notes | It was not made by the platform's sign-in. | Sign in with your own account.")
	}
	mine, err := ns.Notes(r.Context(), []store.Scope{store.PersonScope(c.ID)}, true)
	return ns, mine, err
}

func (s *Server) listMyNotes(w http.ResponseWriter, r *http.Request, c *Caller) error {
	_, mine, err := s.myNotes(r, c)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, mine)
	return nil
}

// forgetMyNote retires a note about the caller: later tasks no longer read
// it. The caller can bring it back until it goes for good.
func (s *Server) forgetMyNote(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ns, _, err := s.myNotes(r, c)
	if err != nil {
		return err
	}
	id, err := noteID(r)
	if err != nil {
		return err
	}
	out, err := ns.RetireNote(r.Context(), id, c.Username, "", func(n store.Note) error {
		if n.Scope != store.PersonScope(c.ID) {
			return errorf(http.StatusNotFound, "There is no such note about you | It may be forgotten already. | Load the page again. | raw: note %d", id)
		}
		return nil
	})
	if err != nil {
		return noteError(err)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// restoreMyNote brings a forgotten note about the caller back.
func (s *Server) restoreMyNote(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ns, mine, err := s.myNotes(r, c)
	if err != nil {
		return err
	}
	id, err := noteID(r)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(mine, func(n store.Note) bool { return n.ID == id }) {
		return errorf(http.StatusNotFound, "There is no such note about you | It may be forgotten already. | Load the page again. | raw: note %d", id)
	}
	out, err := ns.RestoreNote(r.Context(), id, c.Username)
	if err != nil {
		return noteError(err)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}
