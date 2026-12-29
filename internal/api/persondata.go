package api

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"
	"unicode"

	"golang.org/x/sync/errgroup"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/inwords"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/say"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// What the platform keeps about one person, as one package (E-1261): a page
// to read and the same as data for a program (GDPR Art. 15 and 20). Everyone
// takes their own. For somebody who is locked out or removed an admin takes
// it, without what only that person may read. What is inside an app belongs to
// the app and is said to be there. Nothing of the package stays on the cell.

// personFormat names the layout of the package's data.
const personFormat = "cell-person/1"

// personData is the package's data, your-data.json.
type personData struct {
	Format      string    `json:"format"`
	Company     string    `json:"company,omitempty"`
	Cell        string    `json:"cell,omitempty"`
	GeneratedAt time.Time `json:"generatedAt"`
	GeneratedBy string    `json:"generatedBy"`
	// LeftOut counts what only the person may read, in a package an admin
	// makes.
	LeftOut       *personLeftOut       `json:"leftOut,omitempty"`
	Account       personAccount        `json:"account"`
	SignIns       []personSignIn       `json:"signIns"`
	Conversations []personTalk         `json:"conversations"`
	Notes         []store.Note         `json:"notes"`
	Knowledge     []store.ContextEntry `json:"knowledge"`
	Ratings       []personRating       `json:"ratings"`
	Promises      []store.Promise      `json:"promises"`
	Requests      []myRequest          `json:"requests"`
	Devices       []DeviceView         `json:"devices"`
	// Actions are what the person did, OnAccount what others did to their
	// account.
	Actions   []store.Action `json:"actions"`
	OnAccount []store.Action `json:"onAccount"`
	AIUse     []personAIUse  `json:"aiUse"`
	AppKeys   []appKeyView   `json:"appKeys"`
	Tools     []myToolView   `json:"tools"`
	Figures   []personFigure `json:"figures"`

	// apps are the apps that may hold more of them, by title.
	apps []string
	zone *time.Location
}

type personLeftOut struct {
	Conversations int `json:"conversations"`
	Notes         int `json:"notes"`
	Knowledge     int `json:"knowledge"`
	Companies     int `json:"companies"`
}

// personFigure is a figure of theirs for their assistant; Files are where the
// package has what they brought and what was made of it.
type personFigure struct {
	Name   string    `json:"name"`
	About  string    `json:"about,omitempty"`
	Wishes []string  `json:"wishes,omitempty"`
	At     time.Time `json:"at"`
	Files  []string  `json:"files"`

	id    string
	names []string
}

type personAccount struct {
	ID          string           `json:"id"`
	Username    string           `json:"username"`
	Name        string           `json:"name"`
	Email       string           `json:"email,omitempty"`
	Address     string           `json:"address,omitempty"`
	Groups      []string         `json:"groups"`
	Joined      time.Time        `json:"joined"`
	LastSignIn  *time.Time       `json:"lastSignIn,omitempty"`
	Active      bool             `json:"active"`
	Removed     *time.Time       `json:"removed,omitempty"`
	Preferences cell.Preferences `json:"preferences"`
	Companies   []myCompany      `json:"companies"`
	PasswordSet *time.Time       `json:"passwordSet,omitempty"`
	Phones      []myPhone        `json:"phones"`
	Sessions    []personSession  `json:"sessions"`
	Assistants  []personAccess   `json:"assistants"`
}

type personSession struct {
	browserOn
	Address  string    `json:"address"`
	Started  time.Time `json:"started"`
	LastSeen time.Time `json:"lastSeen"`
}

type personAccess struct {
	Name     string     `json:"name"`
	Since    time.Time  `json:"since"`
	LastUsed *time.Time `json:"lastUsed,omitempty"`
}

type personSignIn struct {
	At      time.Time `json:"at"`
	To      string    `json:"to"`
	Address string    `json:"address"`
	Failed  bool      `json:"failed"`
}

// personTalk is a conversation with the agents: what both said and which
// files went along. What the agent read on the way stays out, since it can
// be about others; which operations it called is there.
type personTalk struct {
	Name     string       `json:"name"`
	Parent   string       `json:"parent,omitempty"`
	Agent    string       `json:"agent"`
	At       time.Time    `json:"at"`
	Private  bool         `json:"private"`
	Words    []personWord `json:"messages"`
	Calls    []personCall `json:"calls"`
	LookedBy []lookView   `json:"lookedBy"`

	uid string
}

type personWord struct {
	At time.Time `json:"at"`
	// From is person, platform or agent.
	From  string       `json:"from"`
	Name  string       `json:"name,omitempty"`
	Text  string       `json:"text" said:"mixed"`
	Files []personFile `json:"files,omitempty"`
	// Answer is an agent's answer with all its parts.
	Answer json.RawMessage `json:"answer,omitempty"`
}

// personFile is a file of a conversation; Path is where the package has it,
// "" once its 30 days are over.
type personFile struct {
	Name string `json:"name"`
	Path string `json:"path,omitempty"`
	id   string
}

type personCall struct {
	At   time.Time `json:"at"`
	Call string    `json:"call"`
}

type personRating struct {
	Task    string    `json:"task"`
	Good    bool      `json:"good"`
	Comment string    `json:"comment,omitempty"`
	At      time.Time `json:"at"`
}

type personAIUse struct {
	Model  string `json:"model"`
	Input  int64  `json:"inputTokens"`
	Output int64  `json:"outputTokens"`
}

func (s *Server) createMyData(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if c.Via == ViaApp || c.Support != "" {
		return errorf(http.StatusForbidden, "Only you take what is kept about you | It holds everything the platform knows of you, your conversations too. | Take it in Settings.")
	}
	u, err := s.self(r, c)
	if err != nil {
		return err
	}
	// Only the list of everyone says when they last signed in.
	users, err := s.Identity.ListUsers(r.Context())
	if err != nil {
		return identityError(err)
	}
	if i := slices.IndexFunc(users, func(x keycloak.User) bool { return x.UID == u.UID }); i >= 0 {
		u = &users[i]
	}
	return s.sendPersonData(w, r, c, u)
}

// createUserData is the package of somebody who cannot take it any more.
func (s *Server) createUserData(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if c.Via == ViaApp || c.Support != "" {
		return errorf(http.StatusForbidden, "Only an admin of the company takes what is kept about somebody | It holds everything the platform knows of them. | An admin takes it under Team.")
	}
	name := r.PathValue("name")
	users, err := s.Identity.ListUsers(r.Context())
	if err != nil {
		return identityError(err)
	}
	u, ok := userNamed(users, name)
	switch {
	case !ok:
		return errorf(http.StatusNotFound, "Nobody here has this name | %q left, or was renamed. | See who is there (listUsers)", name)
	case u.Superuser || u.Machine || u.UID == "":
		return errorf(http.StatusConflict, "This is no person's account | %s belongs to the system or a program. | Pick a person.", name)
	case u.UID == c.ID:
		return s.sendPersonData(w, r, c, &u)
	case u.Active:
		who := cmp.Or(u.Name, u.Username)
		return &Error{Status: http.StatusConflict, Code: "takes-it-themselves", Msg: fmt.Sprintf("%s takes this themselves", who),
			Detail: "While somebody can sign in, only they get everything that is kept about them, their private conversations too.",
			Next:   []Step{{Text: "Tell them where it is: in Settings, under What is yours.", Operation: "createMyData"}}}
	}
	return s.sendPersonData(w, r, c, &u)
}

func (s *Server) sendPersonData(w http.ResponseWriter, r *http.Request, c *Caller, u *keycloak.User) error {
	ctx := r.Context()
	d, err := s.gatherPerson(ctx, c, u)
	if err != nil {
		return err
	}
	body, err := s.packPerson(ctx, d, cmp.Or(languageOf(ctx), "en"))
	if err != nil {
		return err
	}
	if d.LeftOut != nil {
		// Who reads the conversations of somebody else is kept (E-1080).
		for _, t := range d.Conversations {
			if err := s.Transcripts.NoteRead(ctx, t.uid, c.ID, c.Username, s.now()); err != nil {
				return err
			}
		}
	}
	name := fmt.Sprintf("data-%s-%s.zip", fileName(u.Username), d.GeneratedAt.In(d.zone).Format(time.DateOnly))
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body) // a client that left has its record already
	return nil
}

// gatherPerson reads every source before anything is answered: one that
// cannot be read fails the whole, instead of a package with a hole nobody
// sees.
func (s *Server) gatherPerson(ctx context.Context, c *Caller, u *keycloak.User) (*personData, error) {
	own := u.UID == c.ID
	ts, err := s.transcripts()
	if err != nil {
		return nil, err
	}
	d := &personData{Format: personFormat, Cell: s.Domain, GeneratedAt: s.now().UTC().Truncate(time.Second), GeneratedBy: c.Username,
		SignIns: []personSignIn{}, Conversations: []personTalk{}, Notes: []store.Note{}, Knowledge: []store.ContextEntry{}, Ratings: []personRating{}, Promises: []store.Promise{},
		Requests: []myRequest{}, Devices: []DeviceView{}, Actions: []store.Action{}, OnAccount: []store.Action{}, AIUse: []personAIUse{}, AppKeys: []appKeyView{}, Tools: []myToolView{}, Figures: []personFigure{}}
	if !own {
		// Where else somebody works is no admin's business (E-1420).
		d.LeftOut = &personLeftOut{Companies: len(u.Companies)}
	}
	d.Account = personAccount{ID: u.UID, Username: u.Username, Name: u.Name, Email: u.Email, Address: u.Address, Groups: orNone(u.Groups), Joined: u.Joined.UTC(),
		LastSignIn: u.LastLogin, Active: u.Active, Removed: u.Removed, Preferences: preferencesOf(u), Companies: []myCompany{}, Phones: []myPhone{}, Sessions: []personSession{}, Assistants: []personAccess{}}
	if own {
		for _, o := range u.Companies {
			d.Account.Companies = append(d.Account.Companies, companyView(o))
		}
	}
	var titles map[string]string
	var signIns []keycloak.SignIn
	broken := func(err error) error {
		var known *Error
		if err == nil || errors.As(err, &known) {
			return err
		}
		return upstream(http.StatusServiceUnavailable, err, "Your data is not together yet: a part of the platform does not answer right now")
	}
	g, gctx := errgroup.WithContext(ctx)
	read := func(f func() error) { g.Go(func() error { return broken(f()) }) }
	read(func() (err error) { d.Company, err = cell.ReadCompany(gctx, s.Kube); return err })
	read(func() (err error) { d.zone, err = s.zone(gctx); return err })
	read(func() (err error) { titles, d.apps, err = s.personApps(gctx, u); return err })
	read(func() (err error) { signIns, err = s.Identity.SignInsOf(gctx, u.UID); return err })
	read(func() error { return s.personSignsIn(gctx, u, &d.Account) })
	read(func() error { return s.personTalks(gctx, ts, c, u, d) })
	read(func() error { return s.personActions(gctx, u, own, d) })
	read(func() error { return s.personKnown(gctx, ts, u, own, d) })
	read(func() (err error) { d.AppKeys, err = s.appKeysOf(gctx, u.UID); return err })
	read(func() error {
		tools, err := s.myTools(gctx, u.UID)
		for i := range tools {
			d.Tools = append(d.Tools, tools[i].view())
		}
		return err
	})
	read(func() (err error) { d.Figures, err = s.personFigures(gctx, u.UID); return err })
	read(func() error {
		now, err := s.requestsNow(gctx)
		if err != nil {
			return err
		}
		for i := range now.reqs {
			if now.reqs[i].Spec.Person.ID == u.UID {
				d.Requests = append(d.Requests, now.mine(&now.reqs[i]))
			}
		}
		return nil
	})
	if err := g.Wait(); err != nil {
		return nil, err
	}
	// What rests on a conversation goes by it: somebody else's package has
	// neither without the other.
	talks := map[string]string{}
	for _, t := range d.Conversations {
		talks[t.uid], talks[t.Name] = t.Name, t.Name
	}
	d.Promises = slices.DeleteFunc(d.Promises, func(p store.Promise) bool { return !own && talks[p.Task] == "" })
	d.Ratings = slices.DeleteFunc(d.Ratings, func(r personRating) bool { return !own && talks[r.Task] == "" })
	for i := range d.Ratings {
		d.Ratings[i].Task = cmp.Or(talks[d.Ratings[i].Task], d.Ratings[i].Task)
	}
	for _, in := range signIns {
		to := cmp.Or(titles[in.Client], in.Client)
		if in.Client == keycloak.ConsoleClient || in.Client == keycloak.StartClient {
			to = say.In(languageOf(ctx), "the platform's own pages")
		}
		d.SignIns = append(d.SignIns, personSignIn{At: in.At, To: to, Address: in.Address, Failed: in.Failed})
	}
	return d, nil
}

// personApps are the titles of the apps by name, and of those u opens: each
// may hold more about them.
func (s *Server) personApps(ctx context.Context, u *keycloak.User) (titles map[string]string, opens []string, err error) {
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return nil, nil, err
	}
	titles = map[string]string{}
	for i := range apps.Items {
		a := &apps.Items[i]
		if a.Hidden() || a.Spec.Owner != "" && a.Spec.Owner != u.Username {
			continue
		}
		titles[a.Name] = titleOf(a)
		if a.Status.URL == "" || a.Spec.CopyOf != nil || a.Block() || !a.DeletionTimestamp.IsZero() {
			continue
		}
		if u.Active {
			ok, err := s.mayUse(ctx, u.Username, a)
			if aboutOne(err) { // it may hold something all the same, so it is named
				ok, err = s.meantFor(ctx, a, u.Username, u.Groups), nil
			}
			if err != nil {
				return nil, nil, err
			}
			if !ok {
				continue
			}
		}
		opens = append(opens, titleOf(a))
	}
	slices.SortFunc(opens, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
	return titles, opens, nil
}

// personSignsIn fills in how the person signs in, never what with.
func (s *Server) personSignsIn(ctx context.Context, u *keycloak.User, a *personAccount) error {
	in, err := s.Identity.CredentialsOf(ctx, u.Username)
	if err != nil {
		return identityError(err)
	}
	if !in.PasswordSet.IsZero() {
		a.PasswordSet = &in.PasswordSet
	}
	for _, f := range in.Factors {
		a.Phones = append(a.Phones, myPhone(f))
	}
	open, err := s.sessionsOf(ctx, u.Username)
	if err != nil {
		return err
	}
	for _, x := range open {
		a.Sessions = append(a.Sessions, personSession{browserOn: x.browserOn, Address: x.Address, Started: x.Started, LastSeen: x.LastSeen})
	}
	them, err := s.Identity.Assistants(ctx, u.Username)
	if err != nil {
		return identityError(err)
	}
	for _, x := range them {
		a.Assistants = append(a.Assistants, personAccess{Name: x.Name, Since: x.Since, LastUsed: x.LastUsed})
	}
	return nil
}

// talksOf are all conversations of the account id, wherever they are kept.
func (s *Server) talksOf(ctx context.Context, id string) ([]cellv1.Task, error) {
	var here cellv1.TaskList
	if err := s.Kube.List(ctx, &here); err != nil {
		return nil, err
	}
	all, err := s.restoredTasks(ctx)
	if err != nil {
		return nil, err
	}
	for f := (store.PastFilter{Person: id, Limit: pastPage}); ; {
		past, err := s.pastTasks(ctx, f)
		if err != nil {
			return nil, err
		}
		all = append(all, past...)
		if len(past) < pastPage {
			break
		}
		f.Before = past[len(past)-1].CreationTimestamp.Time
	}
	seen := map[string]bool{}
	return slices.DeleteFunc(append(here.Items, all...), func(t cellv1.Task) bool {
		uid, by := string(t.UID), t.Person()
		if uid == "" || seen[uid] || by.Kind != "Human" || by.ID != id {
			return true
		}
		seen[uid] = true
		return false
	}), nil
}

func (s *Server) personTalks(ctx context.Context, ts Transcripts, c *Caller, u *keycloak.User, d *personData) error {
	talks, err := s.talksOf(ctx, u.UID)
	if err != nil {
		return err
	}
	slices.SortFunc(talks, func(a, b cellv1.Task) int {
		return cmp.Or(b.CreationTimestamp.Compare(a.CreationTimestamp.Time), cmp.Compare(a.Name, b.Name))
	})
	uids := []string{}
	for i := range talks {
		t := &talks[i]
		if staysBetween(c, t) {
			d.LeftOut.Conversations++
			continue
		}
		// ponytail: a year of one person's words in memory; stream them when
		// somebody writes far more.
		items, err := ts.Items(ctx, string(t.UID))
		if err != nil {
			return err
		}
		uids = append(uids, string(t.UID))
		d.Conversations = append(d.Conversations, talkOf(t, items))
	}
	reads, err := ts.ReadsOf(ctx, uids)
	if err != nil {
		return err
	}
	for i := range d.Conversations {
		t := &d.Conversations[i]
		for _, r := range reads {
			if r.Task == t.uid {
				t.LookedBy = append(t.LookedBy, lookView{Who: r.Name, At: r.At})
			}
		}
	}
	return nil
}

// talkOf is what was said in a conversation, out of its transcript.
func talkOf(t *cellv1.Task, items []store.Item) personTalk {
	out := personTalk{uid: string(t.UID), Name: t.Name, Parent: t.Spec.Parent, Agent: t.Status.Assignee, At: t.CreationTimestamp.UTC(), Private: t.IsPrivate(),
		Words: []personWord{}, Calls: []personCall{}, LookedBy: []lookView{}}
	for _, it := range items {
		var x item
		if json.Unmarshal(it.Item, &x) != nil {
			continue // a form of an older release
		}
		switch at := it.At.UTC(); {
		case x.Type == "message":
			w := personWord{At: at, From: "agent", Name: x.Name}
			if x.Role == "user" {
				// A later one without a name is the platform's note to the
				// model, as the news with the operator's name are.
				w.From = "person"
				if x.Name == "" && len(out.Words) > 0 || x.Name == operator {
					w.From, w.Name = "platform", ""
				}
			}
			var text []string
			for _, p := range x.Parts {
				if p.Attachment != "" {
					w.Files = append(w.Files, personFile{Name: cmp.Or(p.Name, "file"), id: p.Attachment})
				} else {
					text = append(text, p.Text)
				}
			}
			if w.Text = strings.TrimSpace(strings.Join(text, "\n")); w.Text != "" || len(w.Files) > 0 {
				out.Words = append(out.Words, w)
			}
		case x.Type == "function_call" && (x.Name == "answer" || x.Name == "ask"):
			var said struct{ Summary, Question string }
			if json.Unmarshal([]byte(x.Arguments), &said) != nil || said.Summary+said.Question == "" {
				continue // refused, and made again
			}
			out.Words = append(out.Words, personWord{At: at, From: "agent", Text: cmp.Or(said.Summary, said.Question), Answer: json.RawMessage(x.Arguments)})
		case x.Type == "function_call":
			out.Calls = append(out.Calls, personCall{At: at, Call: x.Name})
		}
	}
	if len(out.Words) == 0 && t.Spec.Input != "" {
		out.Words = append(out.Words, personWord{At: out.At, From: "person", Text: t.Spec.Input})
	}
	return out
}

// personActions are what the person did and what others did to their account,
// from the audit log. A name somebody had before them is not theirs: nothing
// from before the account counts. When their access is to end is told by
// whoever set it, not by a package.
func (s *Server) personActions(ctx context.Context, u *keycloak.User, own bool, d *personData) error {
	if s.Actions == nil {
		return nil
	}
	for f := (store.ActionFilter{Person: u.Username, Since: u.Joined, Limit: 1000}); ; {
		page, err := s.Actions.Actions(ctx, f)
		if err != nil {
			return err
		}
		if err := s.became(ctx, page); err != nil {
			return err
		}
		for _, a := range page {
			if a.ActorKind == store.ByPerson && a.Actor == u.Username {
				d.Actions = append(d.Actions, a)
			} else if a, ok := onAccount(a, u.Username, own); ok {
				d.OnAccount = append(d.OnAccount, a)
			}
		}
		if len(page) < f.Limit {
			return nil
		}
		f.Before = page[len(page)-1].ID
	}
}

// onAccount is what action a of somebody else did to username, without what it
// did to others. One go does several things (E-1033), so what may not be told
// is looked for in each of its parts, not only in its name.
func onAccount(a store.Action, username string, own bool) (store.Action, bool) {
	secret := func(action string) bool { return own && (action == "setLeave" || action == "cancelLeave") }
	theirs := func(targets []string) []string {
		var out []string
		for _, t := range targets {
			if !strings.HasPrefix(t, "user/") || t == "user/"+username {
				out = append(out, t)
			}
		}
		return out
	}
	var parts []store.Part
	hidden := secret(a.Action)
	for _, p := range a.Parts {
		switch {
		case !slices.Contains(p.Targets, "user/"+username):
		case secret(p.Action):
			hidden = true
		default:
			p.Targets = theirs(p.Targets)
			parts = append(parts, p)
		}
	}
	if hidden && len(parts) == 0 {
		return a, false
	}
	if withParts[a.Action] || a.Action == "undoAction" {
		a.Detail = "" // it tells of the whole go
	}
	a.Targets, a.Parts = theirs(a.Targets), parts
	return a, true
}

// personKnown is what else the platform's database holds by the account.
func (s *Server) personKnown(ctx context.Context, ts Transcripts, u *keycloak.User, own bool, d *personData) error {
	if s.Notes != nil {
		notes, err := s.Notes.Notes(ctx, []store.Scope{store.PersonScope(u.UID)}, true)
		if err != nil {
			return err
		}
		if own {
			d.Notes = append(d.Notes, notes...)
		} else {
			d.LeftOut.Notes = len(notes)
		}
	}
	if s.ContextIndex != nil {
		entries, err := s.ContextIndex.ContextEntries(ctx, store.ContextQuery{User: u.UID, Owners: []string{u.UID}, Limit: 100_000})
		if err != nil {
			return err
		}
		for _, e := range entries {
			if !own && len(e.Readers) == 0 {
				d.LeftOut.Knowledge++
				continue
			}
			e.Mine = own
			d.Knowledge = append(d.Knowledge, e)
		}
	}
	ratings, err := ts.Ratings(ctx)
	if err != nil {
		return err
	}
	for _, r := range ratings {
		if r.PersonID == u.UID {
			d.Ratings = append(d.Ratings, personRating{Task: r.Task, Good: r.Up, Comment: r.Comment, At: r.At})
		}
	}
	if s.Promises != nil {
		promises, err := s.Promises.Promises(ctx, store.PromiseFilter{PersonID: u.UID})
		if err != nil {
			return err
		}
		d.Promises = append(d.Promises, promises...)
	}
	if s.Devices != nil {
		_, set, err := s.deviceConfig(ctx)
		if err != nil {
			return err
		}
		devices, err := s.Devices.Devices(ctx, u.UID)
		if err != nil {
			return err
		}
		for _, x := range devices {
			d.Devices = append(d.Devices, deviceView(x, set, s.now()))
		}
	}
	if s.Usage == nil {
		return nil
	}
	since := s.now().AddDate(-1, 0, 0)
	spent, err := s.Usage.Spent(ctx, since)
	if err != nil {
		return err
	}
	outside, err := s.Usage.GatewaySpent(ctx, since)
	if err != nil {
		return err
	}
	add := func(who, model string, in, out int64) {
		if who != u.Username {
			return
		}
		i := slices.IndexFunc(d.AIUse, func(x personAIUse) bool { return x.Model == model })
		if i < 0 {
			d.AIUse, i = append(d.AIUse, personAIUse{Model: model}), len(d.AIUse)
		}
		d.AIUse[i].Input, d.AIUse[i].Output = d.AIUse[i].Input+in, d.AIUse[i].Output+out
	}
	for _, x := range spent {
		add(x.Requester, x.Model, x.Input, x.Output)
	}
	for _, x := range outside {
		add(x.Account, x.Model, x.Input, x.Output)
	}
	return nil
}

//go:embed persondata.html
var personHTML string

var personPages = template.Must(template.New("person").Parse(personHTML))

// personRows bounds a table of the page; the data has every row.
const personRows = 50

// personPart is one kind of thing the page tells of.
type personPart struct {
	Title, Says string
	// Keeps is how long it stays.
	Keeps string
	Head  []string
	Rows  [][]personCell
	More  string
}

type personCell struct{ Text, Link string }

type personPage struct {
	Lang, Title, Lead, Made string
	// Note is what somebody has to know before they rely on the page.
	Note  string
	Parts []personPart
	// Rest are the parts in words only.
	Rest []personPart
	// Back and Talk are a conversation's page.
	Back string
	Talk []personLine
}

type personLine struct {
	Who, At, Text string
	Mine          bool
	Files         []personFile
}

// packPerson writes the package in the language of who takes it: the page to
// read, a page per conversation, its files and all of it as data.
func (s *Server) packPerson(ctx context.Context, d *personData, lang string) ([]byte, error) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	put := func(name string, body []byte) error {
		w, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: d.GeneratedAt})
		if err != nil {
			return err
		}
		_, err = w.Write(body)
		return err
	}
	for i := range d.Conversations {
		t := &d.Conversations[i]
		for j := range t.Words {
			for k := range t.Words[j].Files {
				f := &t.Words[j].Files[k]
				if s.Attachments == nil {
					continue
				}
				_, body, err := s.Attachments.AttachmentData(ctx, f.id)
				if errors.Is(err, store.ErrNoFile) {
					continue // its 30 days are over
				}
				if err != nil {
					return nil, upstream(http.StatusServiceUnavailable, err, "Your data is not together yet: a file of a conversation cannot be read right now")
				}
				f.Path = fmt.Sprintf("conversations/%s/%d-%d-%s", t.Name, j+1, k+1, inZip(f.Name))
				if err := put(f.Path, body); err != nil {
					return nil, err
				}
			}
		}
		page, err := personHTMLOf(d.talkPage(t, lang))
		if err != nil {
			return nil, err
		}
		if err := put("conversations/"+t.Name+".html", page); err != nil {
			return nil, err
		}
	}
	for i := range d.Figures {
		f := &d.Figures[i]
		for _, name := range f.names {
			x, body, err := s.Figures.FigureFile(ctx, d.Account.ID, f.id, name)
			if errors.Is(err, store.ErrNoFigure) {
				continue // made from words, or deleted meanwhile
			}
			if err != nil {
				return nil, upstream(http.StatusServiceUnavailable, err, "Your data is not together yet: a file of a figure cannot be read right now")
			}
			_, kind, _ := strings.Cut(x.MediaType, "/")
			at := fmt.Sprintf("figures/%d/%s.%s", i+1, name, strings.TrimPrefix(kind, "gltf-"))
			f.Files = append(f.Files, at)
			if err := put(at, body); err != nil {
				return nil, err
			}
		}
	}
	page, err := personHTMLOf(d.page(lang))
	if err != nil {
		return nil, err
	}
	data, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := errors.Join(put("your-data.html", page), put("your-data.json", data), z.Close()); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func personHTMLOf(p personPage) ([]byte, error) {
	var buf bytes.Buffer
	err := personPages.Execute(&buf, p)
	return buf.Bytes(), err
}

// inZip is a file's name as every system unpacks it.
func inZip(name string) string {
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"|?*`, r) || unicode.IsControl(r) {
			return '-'
		}
		return r
	}, path.Base(fileName(name)))
	return cmp.Or(strings.Trim(name, ". "), "file")
}

// at is a moment as who reads the package has it on the clock.
func (d *personData) at(lang string, t time.Time) string {
	if t.IsZero() {
		return ""
	}
	text := t.UTC().Format(cell.Stamp)
	if lang == "de" {
		return say.Times(lang, text, d.zone)
	}
	return inwords.LocalTimes(text, d.zone)
}

// title is what a conversation is about: how its person began it.
func (t *personTalk) title() string {
	for _, w := range t.Words {
		if w.Text != "" {
			line, _, _ := strings.Cut(w.Text, "\n")
			if r := []rune(line); len(r) > 90 {
				return strings.TrimSpace(string(r[:90])) + " …"
			}
			return line
		}
	}
	return t.Name
}

func (d *personData) talkPage(t *personTalk, lang string) personPage {
	in := func(words string) string { return say.In(lang, words) }
	p := personPage{Lang: lang, Title: t.title(), Made: d.at(lang, t.At), Back: in("Back to everything")}
	for _, w := range t.Words {
		l := personLine{Who: in("The agent"), At: d.at(lang, w.At), Text: w.Text, Files: w.Files}
		switch w.From {
		case "person":
			l.Who, l.Mine = cmp.Or(d.Account.Name, d.Account.Username), true
			if w.Name != "" && w.Name != d.Account.Username {
				l.Who, l.Mine = w.Name, false
			}
		case "platform":
			l.Who = in("News from the platform")
		}
		p.Talk = append(p.Talk, l)
	}
	return p
}

func (d *personData) page(lang string) personPage {
	in := func(words string) string { return say.In(lang, words) }
	at := func(t time.Time) string { return d.at(lang, t) }
	when := func(t *time.Time) string {
		if t == nil {
			return ""
		}
		return at(*t)
	}
	who := cmp.Or(d.Account.Name, d.Account.Username)
	p := personPage{Lang: lang, Title: in(fmt.Sprintf("What is kept about %s", who)), Made: at(d.GeneratedAt),
		Lead: in("This is everything the platform keeps about you, as it was at the moment below. It runs your company's apps and knows you from there. The same is in your-data.json, for a program to read.")}
	if d.LeftOut != nil {
		p.Note = in("An admin made this for you, because you cannot sign in any more. What only you may read is not in it.")
		if n := d.LeftOut.Conversations + d.LeftOut.Notes + d.LeftOut.Knowledge; n > 0 {
			p.Note += " " + in(fmt.Sprintf("Private conversations, notes and pages left out: %d. Nobody else can open them. If you want them, ask to be let in once more.", n))
		}
	}
	add := func(x personPart) {
		if len(x.Rows) == 0 {
			return
		}
		if n := len(x.Rows) - personRows; n > 0 {
			x.Rows, x.More = x.Rows[:personRows], in(fmt.Sprintf("More of them in your-data.json: %d.", n))
		}
		p.Parts = append(p.Parts, x)
	}
	row := func(texts ...string) []personCell {
		out := make([]personCell, len(texts))
		for i, t := range texts {
			out[i].Text = t
		}
		return out
	}

	a := d.Account
	account := personPart{Title: in("Your account"), Says: in("So that you can sign in, and the apps know who you are."), Keeps: in("It stays as long as you work here, and 20 days longer.")}
	for _, x := range [][2]string{{in("Name"), a.Name}, {in("Username"), a.Username}, {in("Mail goes to"), a.Email}, {in("Address on the platform"), a.Address},
		{in("Groups"), strings.Join(a.Groups, ", ")}, {in("Account made"), at(a.Joined)}, {in("Last sign-in"), when(a.LastSignIn)}, {in("Password set"), when(a.PasswordSet)}} {
		if x[1] != "" {
			account.Rows = append(account.Rows, row(x[0], x[1]))
		}
	}
	for _, x := range a.Phones {
		account.Rows = append(account.Rows, row(in("Two-factor sign-in"), strings.TrimSpace(x.Name+" "+at(x.Added))))
	}
	for _, x := range a.Assistants {
		account.Rows = append(account.Rows, row(in("Assistant with access"), x.Name+", "+at(x.Since)))
	}
	for _, x := range a.Companies {
		account.Rows = append(account.Rows, row(in("Other company you switch to"), x.Name+", "+x.Domain))
	}
	for _, x := range d.AppKeys {
		account.Rows = append(account.Rows, row(in("Key you gave for an app"), x.Title))
	}
	for _, x := range d.Tools {
		account.Rows = append(account.Rows, row(in("Tool you connected"), x.Title+", "+at(x.Since)))
	}
	add(account)

	talks := personPart{Title: in("Your conversations with the agents"), Says: in("What you and the agents wrote, each on a page of its own. What the agents looked up on the way is not in it: that can be about others."),
		Keeps: in("They go a year after the last word, files after 30 days. You can delete each one sooner."), Head: []string{in("Began"), in("About"), in("Who else opened it")}}
	for i := range d.Conversations {
		t := &d.Conversations[i]
		if t.Parent != "" {
			continue // what an agent asked another one for: the data has it
		}
		var looked []string
		for _, l := range t.LookedBy {
			looked = append(looked, l.Who+", "+at(l.At))
		}
		r := row(at(t.At), t.title(), strings.Join(looked, "; "))
		r[1].Link = "conversations/" + t.Name + ".html"
		talks.Rows = append(talks.Rows, r)
	}
	add(talks)

	notes := personPart{Title: in("What the agents remember about you"), Says: in("So that you do not have to say it twice."), Keeps: in("It stays until you or they forget it."), Head: []string{in("Since"), in("Note")}}
	for _, n := range d.Notes {
		text := n.Text
		if n.RetiredAt != nil {
			text += " (" + in("forgotten, goes for good after 30 days") + ")"
		}
		notes.Rows = append(notes.Rows, row(at(n.CreatedAt), text))
	}
	add(notes)

	pages := personPart{Title: in("What you wrote in Knowledge"), Says: in("What you wrote down for yourself or for others."), Keeps: in("It stays until you delete it."), Head: []string{in("Changed"), in("Title"), in("Text")}}
	for _, e := range d.Knowledge {
		pages.Rows = append(pages.Rows, row(at(e.UpdatedAt), e.Title, e.Body))
	}
	add(pages)

	asks := personPart{Title: in("What you asked the IT for"), Says: in("Your requests and what became of them."), Keeps: in("They go a year after they are settled."), Head: []string{in("Asked"), in("For what"), in("How it stands")}}
	for _, q := range d.Requests {
		title := q.Title
		if q.Ours {
			title = in(title)
		}
		asks.Rows = append(asks.Rows, row(at(q.CreatedAt), title, in(q.Says)))
	}
	add(asks)

	devices := personPart{Title: in("Your computers"), Says: in("What your computer tells, so that the company's data on it is safe."), Keeps: in("It stays as long as the computer belongs to the company."), Head: []string{in("Computer"), in("System"), in("Added"), in("Last heard")}}
	for _, x := range d.Devices {
		devices.Rows = append(devices.Rows, row(strings.TrimSpace(cmp.Or(x.Name, x.ID)+" "+x.Model), strings.TrimSpace(x.OS+" "+x.Version), at(x.Joined), at(x.Seen)))
	}
	add(devices)

	ins := personPart{Title: in("When you signed in"), Says: in("So that somebody else in your account stands out. A failed try can be your typo or somebody else's."), Keeps: in("They go after 120 days."), Head: []string{in("When"), in("Where"), in("From the address"), in("Worked")}}
	for _, x := range d.SignIns {
		worked := in("Yes")
		if x.Failed {
			worked = in("No")
		}
		ins.Rows = append(ins.Rows, row(at(x.At), x.To, x.Address, worked))
	}
	add(ins)

	use := personPart{Title: in("How much AI you used"), Says: in("For what it costs. Only numbers, not what you wrote."), Keeps: in("They go after a year."), Head: []string{in("Model"), in("Read"), in("Written")}}
	for _, x := range d.AIUse {
		use.Rows = append(use.Rows, row(x.Model, fmt.Sprint(x.Input), fmt.Sprint(x.Output)))
	}
	add(use)

	tell := func(title, says string) { p.Rest = append(p.Rest, personPart{Title: title, Says: says}) }
	tell(in("What you changed"), in(fmt.Sprintf("The platform notes what you do here (%d so far) and what others do to your account (%d so far). All of it stands in your-data.json, under actions and onAccount. It is kept this year and the three after it, so that it can be settled later who did what.", len(d.Actions), len(d.OnAccount))))
	if len(d.Ratings)+len(d.Promises) > 0 {
		tell(in("Small things"), in(fmt.Sprintf("Also in your-data.json: the answers you rated (%d) and what an agent promised you (%d).", len(d.Ratings), len(d.Promises))))
	}
	if len(d.apps) > 0 {
		tell(in("What is in the apps"), in(fmt.Sprintf("What you keep in an app, and what it knows of you, belongs to that app and is not in here. Take it there, or ask an admin to: %s.", cell.AndList(d.apps))))
	}
	tell(in("Your mails"), in("If you have a mailbox here, your mails are in it. A mail program takes all of them along."))
	tell(in("What cannot be sorted by person"), in("The log of single calls and what apps write into their logs are not sorted by person. They go after 7 days. Backups hold everything as it was on their day, and go by themselves."))
	tell(in("Who gets it"), in("People who look after your company's IT can see it, except what is private. What you write to an agent also goes to the AI model your company connected, and backups lie where your company keeps them."))
	tell(in("What you can ask for"), in("Is something wrong, or should it go? Your company decides about it, and an admin can do it. You can also object, or turn to the data protection authority. If a date is set on which your access ends, an admin can tell you."))
	return p
}

func (s *Server) personFigures(ctx context.Context, person string) ([]personFigure, error) {
	out := []personFigure{}
	if s.Figures == nil {
		return out, nil
	}
	_, own, err := s.lookOf(ctx, person)
	if err != nil {
		return nil, err
	}
	for _, f := range own {
		var d figureDoc
		if err := json.Unmarshal(f.Doc, &d); err != nil {
			return nil, err
		}
		x := personFigure{Name: d.Name, About: d.About, At: f.At, Files: []string{}, id: f.ID, names: []string{stillSource}}
		if d.File != "" {
			x.names = []string{d.File}
		}
		for _, name := range d.Stills {
			x.names = append(x.names, stillFile(name))
		}
		for _, c := range d.Scenes {
			if c.Wish != "" {
				x.Wishes = append(x.Wishes, c.Wish)
			}
			if c.State == sceneReady {
				x.names = append(x.names, c.Name)
			}
		}
		out = append(out, x)
	}
	return out, nil
}
