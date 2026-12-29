package api

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/feasts"
	"github.com/eigen-hq/eigen-platform/internal/say"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// When people's data may have got out (E-1263, GDPR Art. 33 and 34): the
// company has 72 hours to tell the authority, unless nobody is at risk. The
// platform opens a case by itself where it sees one, anybody can open one,
// and each says what to do next. What was decided stays on file.

// breachTime is how long the company has from when it knows (Art. 33(1)), and
// breachLast when it is time to report what is known.
const (
	breachTime = 72 * time.Hour
	breachLast = 24 * time.Hour
)

// The kinds of a case.
const (
	breachAttack = "attack" // an app was attacked, and cut off
	breachLost   = "lost"   // a computer is lost
	breachTold   = "told"   // somebody said so
)

// Breaches keeps the cases, in the platform database.
type Breaches interface {
	OpenBreach(ctx context.Context, b store.Breach) (store.Breach, bool, error)
	Breaches(ctx context.Context) ([]store.Breach, error)
	ChangeBreach(ctx context.Context, id int64, change func(*store.Breach) error) (store.Breach, error)
}

type breachView struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	State string `json:"state"`
	// What happened: the platform's words, or those of By.
	What   string `json:"what" said:"platform,Ours"`
	Ours   bool   `json:"-"`
	By     string `json:"by,omitempty"`
	App    string `json:"app,omitempty"`
	Device string `json:"device,omitempty"`
	// Known is since when the company knows, Due when the 72 hours end.
	Known time.Time `json:"knownAt"`
	Due   time.Time `json:"dueAt"`
	// Facts are what the platform knows about it.
	Facts     []breachFact `json:"facts"`
	Began     string       `json:"began,omitempty"`
	GotOut    string       `json:"gotOut,omitempty"`
	Sensitive string       `json:"sensitive,omitempty"`
	People    string       `json:"people,omitempty" said:"platform,Guessed"`
	Data      string       `json:"data,omitempty" said:"platform,Guessed"`
	// Guessed says that People and Data are the platform's guess, by the kind
	// of app it is about.
	Guessed bool   `json:"guessed"`
	Count   *int   `json:"count,omitempty"`
	Effects string `json:"effects,omitempty"`
	Done    string `json:"done,omitempty"`
	// Advice is what to do now, Open what the report still lacks.
	Advice    breachAdvice `json:"advice"`
	Open      []breachOpen `json:"open"`
	Decided   *time.Time   `json:"decidedAt,omitempty"`
	DecidedBy string       `json:"decidedBy,omitempty"`
	Reason    string       `json:"reason,omitempty" said:"platform,Itself"`
	// Itself says that the platform decided.
	Itself   bool       `json:"-"`
	Informed *time.Time `json:"informedAt,omitempty"`
}

type breachFact struct {
	Says string `json:"says" said:"platform"`
}

// breachAdvice is the one thing to do: find (out what happened), report (to
// the authority), inform (the people), close (nobody has to be told) or
// nothing.
type breachAdvice struct {
	Do    string `json:"do"`
	Title string `json:"title" said:"platform"`
	Why   string `json:"why" said:"platform"`
}

type breachOpen struct {
	// Key is the field it fills.
	Key  string `json:"key"`
	Text string `json:"text" said:"platform"`
}

var errNoBreaches = errors.New("no database")

func (s *Server) breachDB() (Breaches, error) {
	if s.Breaches == nil {
		return nil, upstream(http.StatusServiceUnavailable, errNoBreaches, "Your cases cannot be read right now: the platform's database does not answer")
	}
	return s.Breaches, nil
}

// breachMore is what the cases are read with: the record of processing knows
// whose data an app holds, the computers whether a disk was encrypted.
type breachMore struct {
	apps    map[string]processingActivity
	devices map[string]store.Device
}

func (s *Server) breachMore(ctx context.Context, bs []store.Breach) (breachMore, error) {
	m := breachMore{map[string]processingActivity{}, map[string]store.Device{}}
	if slices.ContainsFunc(bs, func(b store.Breach) bool { return b.App != "" && b.People == "" }) {
		p, err := s.processing(ctx)
		if err != nil {
			// The case and its clock matter more than a guess.
			s.log().Warn("whose data the apps of the open cases hold", "error", err)
			p = &processingView{}
		}
		for _, a := range p.Activities {
			m.apps[a.App] = a
		}
	}
	if s.Devices != nil && slices.ContainsFunc(bs, func(b store.Breach) bool { return b.Device != "" }) {
		ds, err := s.Devices.Devices(ctx, "")
		if err != nil {
			return m, err
		}
		for _, d := range ds {
			m.devices[d.ID] = d
		}
	}
	return m, nil
}

func (m breachMore) view(b store.Breach, now time.Time) breachView {
	v := breachView{ID: strconv.FormatInt(b.ID, 10), Kind: b.Kind, State: b.State, What: b.What, Ours: b.Kind != breachTold, By: b.By, App: b.App, Device: b.Device,
		Known: b.Opened, Due: b.Opened.Add(breachTime), Facts: []breachFact{}, Began: b.Began, GotOut: b.GotOut, Sensitive: b.Sensitive, People: b.People, Data: b.Data,
		Count: b.Count, Effects: b.Effects, Done: b.Done, Open: []breachOpen{}, Decided: b.Closed, DecidedBy: b.DecidedBy, Reason: b.Reason, Informed: b.Informed,
		Itself: b.DecidedBy == ""}
	fact := func(says string) { v.Facts = append(v.Facts, breachFact{says}) }
	locked := false
	switch b.Kind {
	case breachAttack:
		fact("The cell disconnected the app when it saw the attack: it reaches nothing, and nobody reaches it.")
	case breachLost:
		fact("Its person was signed out everywhere, and the computer locks itself as soon as it is on.")
		d, ok := m.devices[b.Device]
		switch {
		case ok && d.Report != nil && d.Report.Encrypted != nil && *d.Report.Encrypted:
			locked = true
			fact("Its disk is encrypted, so nobody can read it without the password.")
		case ok && d.Report != nil && d.Report.Encrypted != nil:
			fact("Its disk is not encrypted: whoever has it can read what is on it.")
		default:
			fact("Whether its disk is encrypted is not known.")
		}
		if ok && d.Care.Lost == nil {
			fact("It turned up again.")
		}
		if ok && d.Care.Erased != nil {
			fact("It was erased.")
		}
	}
	if a, ok := m.apps[b.App]; ok && b.App != "" && b.People == "" && b.Data == "" && a.People != "" {
		v.People, v.Data, v.Guessed = a.People, a.Data, a.Said
	}
	v.Advice = advise(b, locked, now)
	if b.State == store.BreachNotNeeded {
		return v
	}
	ask := func(open bool, key, text string) {
		if open {
			v.Open = append(v.Open, breachOpen{key, text})
		}
	}
	ask(b.GotOut == "" && !locked, "gotOut", "Did somebody get at people's data, or is some of it gone for good?")
	if b.GotOut != "no" && !locked {
		ask(b.Sensitive == "", "sensitive", "Is something in it like health, bank details, passwords or identity papers?")
		ask(v.People == "", "people", "Whose data is it?")
		ask(v.Data == "", "data", "Which data is it?")
		ask(b.Count == nil, "count", "About how many people does it concern?")
		ask(b.Began == "", "began", "When did it happen?")
		ask(b.Done == "", "done", "What did you do about it?")
	}
	return v
}

// advise is the one thing to do about a case, by rule: what the law asks
// for, and the guidelines of the European Data Protection Board on it
// (9/2022).
func advise(b store.Breach, locked bool, now time.Time) breachAdvice {
	left := b.Opened.Add(breachTime).Sub(now)
	switch {
	case b.State == store.BreachNotNeeded:
		return breachAdvice{"nothing", "Nothing is left to do", "It stays on file with the reason, as the law wants it."}
	case b.State == store.BreachReported && b.GotOut == "yes" && b.Sensitive == "yes" && b.Informed == nil:
		return breachAdvice{"inform", "Tell the people it is about", "With such data they may be harmed, so they have to hear it from you soon and in plain words: what happened, what it can mean for them, and what they can do."}
	case b.State == store.BreachReported:
		return breachAdvice{"nothing", "Nothing is left to do", "If you learn more, send it to the authority. The report here takes it up."}
	case locked && b.GotOut != "yes":
		return breachAdvice{"close", "Nobody has to be told", "The disk is encrypted, so nobody can read what is on it. Note it as closed, and it stays on file with this reason."}
	case b.GotOut == "no":
		return breachAdvice{"close", "Nobody has to be told", "Nobody got at people's data and none is lost, so there is no risk for them. Note it as closed, and it stays on file with this reason."}
	case left <= 0:
		return breachAdvice{"report", "Report it today", "The 72 hours are over. A late report is still far better than none; the report says why it is late."}
	case left <= breachLast:
		return breachAdvice{"report", "Report it now with what you know", "Less than a day is left. What you do not know yet can follow later, the law allows that."}
	case b.GotOut == "yes" && b.Sensitive == "yes":
		return breachAdvice{"report", "Report it, then tell the people it is about", "With such data people may be harmed. The authority hears it within 72 hours, the people as soon as you can."}
	case b.GotOut == "yes":
		return breachAdvice{"report", "Report it to the authority", "People's data got out or is lost. The authority has to hear it within 72 hours of when you noticed. What you do not know yet can follow later."}
	}
	return breachAdvice{"find", "Find out whether somebody got at people's data", "That decides whether you have to report it. If it is still not clear on the last day, report it with what you know."}
}

// authorities are where a report goes, as pages that list them: which one is
// the company's depends on where it is based. country is that of the cell's
// time zone; where it says none, the reader's language is the best guess.
func authorities(country, lang string) []breachAuthority {
	eu := breachAuthority{"Authorities in Europe", "https://www.edpb.europa.eu/about-edpb/our-members_en"}
	de := breachAuthority{"Authorities in Germany", "https://www.datenschutzkonferenz-online.de/datenschutzaufsichtsbehoerden.html"}
	switch {
	case country == "DE" || country == "" && lang == "de":
		return []breachAuthority{de, eu}
	case country == "":
		return []breachAuthority{eu, de}
	}
	return []breachAuthority{eu}
}

type breachAuthority struct {
	Title string `json:"title" said:"platform"`
	URL   string `json:"url"`
}

type breachList struct {
	Breaches    []breachView      `json:"breaches"`
	Authorities []breachAuthority `json:"authorities"`
}

// readBreaches are all cases as they stand: the open ones first, then the
// newest.
func (s *Server) readBreaches(ctx context.Context) ([]breachView, error) {
	db, err := s.breachDB()
	if err != nil {
		return nil, err
	}
	bs, err := db.Breaches(ctx)
	if err != nil {
		return nil, err
	}
	more, err := s.breachMore(ctx, bs)
	if err != nil {
		return nil, err
	}
	out := []breachView{}
	for _, b := range bs {
		out = append(out, more.view(b, s.now()))
	}
	slices.SortStableFunc(out, func(a, b breachView) int {
		return cmp.Compare(btoi(a.State != store.BreachOpen), btoi(b.State != store.BreachOpen))
	})
	return out, nil
}

func (s *Server) listBreaches(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	bs, err := s.readBreaches(r.Context())
	if err != nil {
		return err
	}
	loc, err := s.zone(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, breachList{bs, authorities(feasts.Country(loc.String()), languageOf(r.Context()))})
	return nil
}

// breachText is the most a case takes in one answer.
const breachText = 2000

func breachWords(text string) (string, error) {
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) > breachText {
		return "", errorf(http.StatusBadRequest, "This is too long for the report | The authority wants it short, a page at most. | Say it in a few sentences. | raw: more than %d characters", breachText)
	}
	return text, nil
}

// createBreach takes what somebody noticed: everybody may, since whoever sent
// the mail to the wrong address knows first.
func (s *Server) createBreach(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		What string `json:"what"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	what, err := breachWords(req.What)
	if err != nil {
		return err
	}
	if what == "" {
		return errorf(http.StatusBadRequest, "What happened is missing | A sentence is enough, such as: I sent the wage list to the wrong address. | Say it in your own words (createBreach)")
	}
	db, err := s.breachDB()
	if err != nil {
		return err
	}
	b, _, err := db.OpenBreach(r.Context(), store.Breach{Opened: s.now().UTC().Truncate(time.Second), Kind: breachTold, What: what, By: c.Username, ByID: c.ID, State: store.BreachOpen})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": strconv.FormatInt(b.ID, 10), "knownAt": b.Opened, "dueAt": b.Opened.Add(breachTime)})
	return nil
}

func breachID(r *http.Request) int64 {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0
	}
	return id
}

func breachError(err error) error {
	if errors.Is(err, store.ErrNoBreach) {
		return errorf(http.StatusNotFound, "This case is not on file | It may be gone after its years, or the link is wrong. | See all cases (listBreaches)")
	}
	return err
}

// updateBreach takes what was found out and what was decided. What is left
// out stays, an empty word takes an answer back.
func (s *Server) updateBreach(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		Known     *time.Time `json:"knownAt"`
		Began     *string    `json:"began"`
		GotOut    *string    `json:"gotOut"`
		Sensitive *string    `json:"sensitive"`
		People    *string    `json:"people"`
		Data      *string    `json:"data"`
		Count     *int       `json:"count"`
		Effects   *string    `json:"effects"`
		Done      *string    `json:"done"`
		State     *string    `json:"state"`
		Reason    *string    `json:"reason"`
		Informed  *bool      `json:"informed"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	for _, t := range []*string{req.Began, req.People, req.Data, req.Effects, req.Done, req.Reason} {
		if t == nil {
			continue
		}
		var err error
		if *t, err = breachWords(*t); err != nil {
			return err
		}
	}
	for _, t := range []*string{req.GotOut, req.Sensitive} {
		if t != nil && !slices.Contains([]string{"", "yes", "no", "unknown"}, *t) {
			return errorf(http.StatusBadRequest, "This answer does not fit | It is yes, no, or that you do not know yet. | Pick what fits (updateBreach) | raw: gotOut and sensitive take yes, no, unknown or empty, not %q", *t)
		}
	}
	if req.State != nil && !slices.Contains([]string{store.BreachOpen, store.BreachReported, store.BreachNotNeeded}, *req.State) {
		return errorf(http.StatusBadRequest, "A case cannot stand like this | It is open, reported, or closed because nobody has to be told. | Pick what fits (updateBreach) | raw: state %q", *req.State)
	}
	if req.Count != nil && *req.Count < 0 {
		return errorf(http.StatusBadRequest, "This cannot be a number of people | It is zero or more. | Say about how many it concerns (updateBreach) | raw: count %d", *req.Count)
	}
	now := s.now().UTC().Truncate(time.Second)
	if req.Known != nil && req.Known.After(now) {
		return errorf(http.StatusBadRequest, "This moment is still to come | The 72 hours count from when somebody at your company noticed. | Pick when that was (updateBreach)")
	}
	db, err := s.breachDB()
	if err != nil {
		return err
	}
	ctx := r.Context()
	id := breachID(r)
	all, err := db.Breaches(ctx)
	if err != nil {
		return err
	}
	more, err := s.breachMore(ctx, slices.DeleteFunc(all, func(b store.Breach) bool { return b.ID != id }))
	if err != nil {
		return err
	}
	b, err := db.ChangeBreach(ctx, id, func(b *store.Breach) error {
		for _, x := range []struct {
			to   *string
			said *string
		}{{&b.Began, req.Began}, {&b.GotOut, req.GotOut}, {&b.Sensitive, req.Sensitive}, {&b.People, req.People}, {&b.Data, req.Data}, {&b.Effects, req.Effects}, {&b.Done, req.Done}} {
			if x.said != nil {
				*x.to = *x.said
			}
		}
		if req.Known != nil {
			b.Opened = req.Known.UTC()
		}
		if req.Count != nil {
			b.Count = req.Count
		}
		if req.Informed != nil {
			b.Informed = nil
			if *req.Informed {
				b.Informed = &now
			}
		}
		if req.State == nil {
			return nil
		}
		switch *req.State {
		case store.BreachOpen:
			b.State, b.Closed, b.DecidedBy, b.Reason = store.BreachOpen, nil, "", ""
			return nil
		case store.BreachNotNeeded:
			reason := ""
			if req.Reason != nil {
				reason = *req.Reason
			}
			if reason == "" {
				if v := more.view(*b, now); v.Advice.Do == "close" {
					reason = say.In(languageOf(ctx), closedBecause(b))
				}
			}
			if reason == "" {
				return errorf(http.StatusConflict, "Why nobody has to be told is missing | The authority may ask for the reason later, so it stays on file. | Say in a sentence why nobody is at risk (updateBreach)")
			}
			b.Reason = reason
		case store.BreachReported:
			b.Reason = ""
			if req.Reason != nil {
				b.Reason = *req.Reason
			}
		}
		b.State, b.Closed, b.DecidedBy = *req.State, &now, c.Username
		return nil
	})
	if err != nil {
		return breachError(err)
	}
	if b.App != "" {
		affects(ctx, "app/"+b.App)
	}
	writeJSON(w, http.StatusOK, more.view(b, now))
	return nil
}

// closedBecause is the reason on file of a case nobody has to hear of.
func closedBecause(b *store.Breach) string {
	if b.GotOut == "no" {
		return "Nobody got at people's data, and none is lost."
	}
	return "The disk is encrypted, so nobody can read what is on it."
}

// keepBreaches opens the cases the platform sees by itself, closes those that
// are none, and tells the admins: once when one is open, and once more on its
// last day.
func (s *Server) keepBreaches(ctx context.Context) error {
	if s.Breaches == nil {
		return nil
	}
	have, err := s.Breaches.Breaches(ctx)
	if err != nil {
		return err
	}
	byKey := map[string]*store.Breach{}
	for i := range have {
		byKey[have[i].Key] = &have[i]
	}
	now := s.now().UTC().Truncate(time.Second)
	if err := errors.Join(s.attackBreaches(ctx, byKey, now), s.lostBreaches(ctx, byKey, now)); err != nil {
		return err
	}
	if have, err = s.Breaches.Breaches(ctx); err != nil {
		return err
	}
	var reach *outreach
	for _, b := range have {
		step := 1
		if b.Opened.Add(breachTime).Sub(now) <= breachLast {
			step = 2
		}
		if b.State != store.BreachOpen || b.Told >= step {
			continue
		}
		if reach == nil {
			if reach, err = s.adminReach(ctx); err != nil {
				return err
			}
			reach.quiet = nil // the hours count at night too
		}
		if err := reach.tell(ctx, s, b.ByID, breachLetter(b, step, reach.cfg).Alike()); err != nil {
			return err
		}
		if _, err := s.Breaches.ChangeBreach(ctx, b.ID, func(b *store.Breach) error { b.Told = step; return nil }); err != nil {
			return err
		}
	}
	return nil
}

func breachLetter(b store.Breach, step int, cfg cell.Config) cell.Letter {
	l := cell.Letter{Subject: "People's data may have got out", Feels: cell.Alarmed, Say: []string{b.What,
		"If they did, the data protection authority has to know within 72 hours. Answer a few questions, and I write the report."},
		Facts: []cell.Fact{{Name: "Report by", Is: b.Opened.Add(72 * time.Hour).UTC().Format(cell.Stamp)}},
		See:   "Open the case", Link: fmt.Sprintf("https://%s/privacy/cases/%d", cfg.Host("console"), b.ID), Domain: cfg.Domain}
	if b.By != "" {
		l.Say[0] = b.By + " says: " + b.What
	}
	if step == 2 {
		l.Subject = "Less than a day left to report lost data"
		l.Say = []string{l.Say[0], "Report it with what you know; the rest can follow. If nobody is at risk, close the case with the reason."}
	}
	return l
}

// attackBreaches opens a case for an app that was attacked, once an agent or
// the rules were sure enough to cut it off: from there the company knows. One
// that turns out harmless closes itself. While the agent looks nobody is sure
// yet, and what it finds harmless opens none unless a person says otherwise
// (E-1500); the app stays cut off all the same.
func (s *Server) attackBreaches(ctx context.Context, byKey map[string]*store.Breach, now time.Time) error {
	var alerts cellv1.AlertList
	if err := s.Kube.List(ctx, &alerts); err != nil || len(alerts.Items) == 0 {
		return err
	}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return err
	}
	byName := map[string]*cellv1.App{}
	for i := range apps.Items {
		byName[apps.Items[i].Name] = &apps.Items[i]
	}
	allowed, err := cell.ReadAllowed(ctx, s.Kube)
	if err != nil {
		return err
	}
	applied, err := s.appliedCuts(ctx)
	if err != nil {
		return err
	}
	left, err := s.dataLeft(ctx, alerts.Items, byName)
	if err != nil {
		return err
	}
	// One attack sets off several rules, and all of them stand behind one cut:
	// that is the case, and it was none only once each of them was harmless.
	views, attack, sure := make([]alertView, len(alerts.Items)), map[string]bool{}, make([]bool, len(alerts.Items))
	for i := range alerts.Items {
		al := &alerts.Items[i]
		v := viewAlert(al, byName[al.Spec.App], allowed, applied, left)
		views[i] = v
		// The state stays that of the cut, so a person's verdict is read here.
		if al.Status.Cut != "" && v.State != "allowed" && (al.Status.Decided == nil || al.Status.Verdict != cellv1.VerdictHarmless) {
			attack[al.Status.Cut] = true
			first := al.CreationTimestamp.Time
			if al.Status.FirstAt != nil {
				first = al.Status.FirstAt.Time
			}
			judged, age := al.Status.Verdict != "", now.Sub(first)
			switch v.State {
			case "cut":
				sure[i] = judged || age >= cell.AlertWait
			case "left", "removed":
				// Removing the app takes nothing back that got out before.
				sure[i] = age < breachTime && (judged || age >= cell.AlertWait)
			case "back":
				sure[i] = age < breachTime && judged
			}
			sure[i] = sure[i] && al.Status.Verdict != cellv1.VerdictHarmless
		}
	}
	for i, v := range views {
		if v.Cut == "" {
			continue
		}
		key := "cut/" + v.Cut
		was := byKey[key]
		switch {
		case was == nil && sure[i]:
			if slices.ContainsFunc(slices.Collect(maps.Values(byKey)), func(b *store.Breach) bool {
				return b.Kind == breachAttack && b.App == v.App && b.State == store.BreachOpen
			}) {
				continue
			}
			b, _, err := s.Breaches.OpenBreach(ctx, store.Breach{Key: key, Opened: now, Kind: breachAttack, App: v.App, State: store.BreachOpen,
				What: fmt.Sprintf("%s %s, as attackers do.", v.Title, v.Text.Short)})
			if err != nil {
				return err
			}
			byKey[key] = &b
		case was != nil && was.State == store.BreachOpen && was.GotOut == "" && !attack[v.Cut]:
			if err := s.closeBreach(ctx, was.ID, "It was no attack: what the app did belongs to its work.", now); err != nil {
				return err
			}
			was.State = store.BreachNotNeeded
		}
	}
	return nil
}

// lostBreaches opens a case for a computer reported lost. With an encrypted
// disk nobody is at risk: it goes on file as closed at once.
func (s *Server) lostBreaches(ctx context.Context, byKey map[string]*store.Breach, now time.Time) error {
	if s.Devices == nil {
		return nil
	}
	ds, err := s.Devices.Devices(ctx, "")
	if err != nil {
		return err
	}
	for _, d := range ds {
		if d.Care.Lost == nil {
			continue
		}
		key := fmt.Sprintf("device/%s@%d", d.ID, d.Care.Lost.Unix())
		if byKey[key] != nil {
			continue
		}
		b := store.Breach{Key: key, Opened: d.Care.Lost.UTC(), Kind: breachLost, Device: d.ID, State: store.BreachOpen, What: deviceName(d) + " is reported lost"}
		if d.Report != nil && d.Report.Encrypted != nil && *d.Report.Encrypted {
			b.State, b.Closed, b.Reason = store.BreachNotNeeded, &now, closedBecause(&b)
		}
		if _, _, err := s.Breaches.OpenBreach(ctx, b); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) closeBreach(ctx context.Context, id int64, why string, now time.Time) error {
	_, err := s.Breaches.ChangeBreach(ctx, id, func(b *store.Breach) error {
		b.State, b.Closed, b.DecidedBy, b.Reason = store.BreachNotNeeded, &now, "", why
		return nil
	})
	return err
}

// waitingBreaches are the open cases, for the admins. On its last day one
// counts as new, so that it is said once more.
func (s *Server) waitingBreaches(ctx context.Context, add func(inboxItem)) error {
	if s.Breaches == nil {
		return nil
	}
	bs, err := s.readBreaches(ctx)
	if err != nil {
		return err
	}
	for _, v := range bs {
		if v.Advice.Do == "nothing" {
			continue
		}
		id := "breach:" + v.ID
		if v.State == store.BreachReported {
			id += ":inform"
		} else if v.Due.Sub(s.now()) <= breachLast {
			id += ":last"
		}
		by := inboxBy{Kind: "operator", Name: "Operator"}
		if v.By != "" {
			by = byName(v.By)
		}
		it := inboxItem{ID: id, Kind: "breach", Title: v.Advice.Title, Ours: true, Why: v.What, App: v.App, By: by, At: v.Known, Open: refp("listBreaches"), Actions: []inboxAction{}}
		if v.State == store.BreachOpen {
			it.Due = &v.Due
		}
		if v.Advice.Do == "close" {
			it.Actions = append(it.Actions, act("close", "Close it", ref("updateBreach", "id", v.ID), map[string]any{"state": store.BreachNotNeeded}))
		}
		add(it)
	}
	return nil
}

// createBreachReport answers the report on a case as a page to send to the
// authority or to fill its form from (Art. 33(3)).
func (s *Server) createBreachReport(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ctx := r.Context()
	bs, err := s.readBreaches(ctx)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(bs, func(v breachView) bool { return v.ID == r.PathValue("id") })
	if i < 0 {
		return breachError(store.ErrNoBreach)
	}
	var cm corev1.ConfigMap
	if err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.Processing}, &cm); client.IgnoreNotFound(err) != nil {
		return err
	}
	company, err := cell.ReadCompany(ctx, s.Kube)
	if err != nil {
		return err
	}
	return s.breachPage(w, r, "report-"+bs[i].ID, func(p *personData, lang string) personPage {
		return bs[i].page(p, lang, company, cm.Data[processingContact], cm.Data[processingOfficer], s.now())
	})
}

// createBreachRegister answers all cases as one page: the file the law wants
// every company to keep (Art. 33(5)).
func (s *Server) createBreachRegister(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	bs, err := s.readBreaches(r.Context())
	if err != nil {
		return err
	}
	return s.breachPage(w, r, "register", func(d *personData, lang string) personPage {
		in := func(words string) string { return say.In(lang, words) }
		p := personPage{Lang: lang, Title: in("Cases of lost or exposed data"), Made: d.at(lang, s.now()),
			Lead: in("Every case in which people's data may have got out or got lost, what was done about it and why it was reported or not (GDPR, Art. 33(5)).")}
		if len(bs) == 0 {
			p.Note = in("There was none.")
		}
		part := personPart{Title: in("Cases"), Head: []string{in("Known since"), in("What happened"), in("Whose data"), in("What was done"), in("How it ended")}}
		for _, v := range bs {
			end := in("still open")
			switch v.State {
			case store.BreachReported:
				end = in("reported to the authority") + ", " + d.at(lang, *v.Decided) + "\n" + v.Reason
			case store.BreachNotNeeded:
				end = in("closed, nobody had to be told") + ", " + d.at(lang, *v.Decided) + "\n" + v.reason(lang)
			}
			if v.Informed != nil {
				end += "\n" + in("the people were told") + ", " + d.at(lang, *v.Informed)
			}
			part.Rows = append(part.Rows, []personCell{{Text: d.at(lang, v.Known)}, {Text: v.what(lang)}, {Text: cmp.Or(v.people(lang), in("not known"))}, {Text: v.done(lang)}, {Text: strings.TrimSpace(end)}})
		}
		if len(bs) > 0 {
			p.Parts = []personPart{part}
		}
		return p
	})
}

func (s *Server) breachPage(w http.ResponseWriter, r *http.Request, name string, page func(d *personData, lang string) personPage) error {
	zone, err := s.zone(r.Context())
	if err != nil {
		return err
	}
	lang := cmp.Or(languageOf(r.Context()), "en")
	body, err := personHTMLOf(page(&personData{zone: zone}, lang))
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="data-breach-%s.html"`, name))
	_, err = w.Write(body)
	return err
}

func (v *breachView) what(lang string) string {
	if v.Ours {
		return say.In(lang, v.What)
	}
	return v.What
}

func (v *breachView) reason(lang string) string {
	if v.Itself {
		return say.In(lang, v.Reason)
	}
	return v.Reason
}

func (v *breachView) people(lang string) string {
	who := []string{}
	for _, t := range []string{v.People, v.Data} {
		if t != "" && v.Guessed {
			t = say.In(lang, t)
		}
		if t != "" {
			who = append(who, t)
		}
	}
	if v.Count != nil {
		who = append(who, say.In(lang, fmt.Sprintf("About %d people", *v.Count)))
	}
	return strings.Join(who, "\n")
}

// done is what was done about it: by people, and by the platform itself.
func (v *breachView) done(lang string) string {
	lines := []string{}
	if v.Done != "" {
		lines = append(lines, v.Done)
	}
	for _, f := range v.Facts {
		lines = append(lines, say.In(lang, f.Says))
	}
	return strings.Join(lines, "\n")
}

// page is the report, in the order of Art. 33(3).
func (v *breachView) page(d *personData, lang, company, contact, officer string, now time.Time) personPage {
	in := func(words string) string { return say.In(lang, words) }
	open := in("not known yet, will follow")
	row := func(what, says string) []personCell {
		return []personCell{{Text: in(what)}, {Text: cmp.Or(says, open)}}
	}
	answer := func(a string) string {
		switch a {
		case "yes":
			return in("Yes.")
		case "no":
			return in("No.")
		}
		return ""
	}
	p := personPage{Lang: lang, Title: in("Report of a personal data breach"), Made: d.at(lang, now),
		Lead: in("To the data protection authority (GDPR, Art. 33). Most authorities have a form on their website: the answers for it stand here in its usual order.")}
	if len(v.Open) > 0 && v.State != store.BreachNotNeeded {
		p.Note = in("This is a first report. What is not known yet follows later (GDPR, Art. 33(4)).")
	}
	switch officer {
	case "":
	case noContract:
		officer = in("none, the company does not need one")
	}
	effects := v.Effects
	if effects == "" && v.GotOut != "no" {
		effects = in("Others may write to these people under a false name or misuse what they know about them.")
		if v.Sensitive == "yes" {
			effects = in("These people may lose money, be impersonated or be exposed with what is private.")
		}
	}
	count := ""
	if v.Count != nil {
		count = in(fmt.Sprintf("About %d people", *v.Count))
	}
	whose, which := v.People, v.Data
	if v.Guessed {
		whose, which = in(whose), in(which)
	}
	what := [][]personCell{row("What happened", v.what(lang)), row("When it happened", v.Began), row("Known since", d.at(lang, v.Known))}
	if late := now.Sub(v.Due); late > 0 && v.State != store.BreachReported {
		what = append(what, row("Why the report comes later than 72 hours", v.Reason))
	}
	p.Parts = []personPart{
		{Title: in("Who reports"), Rows: [][]personCell{row("Company", company), row("Contact", contact), row("Data protection officer", officer)}},
		{Title: in("What happened"), Rows: append(what, row("Did somebody get at the data, or is it lost?", answer(v.GotOut)))},
		{Title: in("Whose data it is"), Rows: [][]personCell{row("Whose data", whose), row("Which data", which), row("Health, bank details, passwords or identity papers among it", answer(v.Sensitive)), row("How many people", count)}},
		{Title: in("What it can mean for them"), Rows: [][]personCell{{{Text: in("Likely consequences")}, {Text: cmp.Or(effects, open)}}}},
		{Title: in("What was done"), Rows: [][]personCell{row("Done and planned", v.done(lang)), row("The people were told", func() string {
			if v.Informed != nil {
				return d.at(lang, *v.Informed)
			}
			return in("not yet")
		}())}},
	}
	return p
}
