package api

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/store"
	"github.com/eigen-hq/eigen-platform/internal/studio"
)

// How a person's assistant looks (E-1720): one of the figures it comes with,
// or one of their own. A picture or a few words are enough for that: a picture
// model makes the figure from it, a film model has it rest, work, be glad, ask
// and sleep. Every film begins and ends as the same still, so each goes over
// into any other, and a new one can be made at any time.

// Figures keeps them.
type Figures interface {
	PutFigure(ctx context.Context, f store.Figure) error
	ChangeFigure(ctx context.Context, id string, change func(f *store.Figure) error) error
	Figures(ctx context.Context, person string) ([]store.Figure, error)
	FiguresInMaking(ctx context.Context) ([]store.Figure, error)
	DeleteFigure(ctx context.Context, person, id string) error
	PutFigureFile(ctx context.Context, figure, name, mediaType string, data []byte, room int64) error
	FigureFile(ctx context.Context, person, figure, name string) (store.FigureFile, []byte, error)
	DeleteFigureFile(ctx context.Context, figure, name string) error
}

// Studio makes pictures and films; internal/studio is one.
type Studio interface {
	Picture(ctx context.Context, prompt string, from ...studio.Picture) (studio.Picture, studio.Made, error)
	Film(ctx context.Context, prompt string, still studio.Picture, skip ...string) (job, model string, err error)
	Look(ctx context.Context, job string) (film []byte, cost float64, done bool, err error)
}

const (
	figureMade  = "made"
	figurePet   = "pet"
	figureModel = "model"

	maxFigures = 12
	maxScenes  = 24
	figureRoom = 2 << 30
	// filmTakes is how long a film may take before it is tried again.
	filmTakes = 20 * time.Minute
	filmTries = 2

	sceneMaking = "making"
	sceneReady  = "ready"
	sceneFailed = "failed"

	stillBase, stillWork, stillSleep = "base", "work", "sleep"
	stillSource                      = "source"
)

// scene is one film of a figure: a state of the assistant, or something it
// does now and then.
type scene struct {
	Name string `json:"name"`
	// Wish is what the person asked for, Season the days it is for.
	Wish   string `json:"wish,omitempty"`
	Season string `json:"season,omitempty"`
	State  string `json:"state"`
	// From is the still it begins and ends with.
	From  string    `json:"from"`
	Job   string    `json:"job,omitempty"`
	Model string    `json:"model,omitempty"`
	Tries int       `json:"tries,omitempty"`
	Since time.Time `json:"since,omitzero"`
	Why   string    `json:"why,omitempty"`
}

// figureDoc is what the store keeps of a figure.
type figureDoc struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
	// Username is whose budget it counts to.
	Username string `json:"username"`
	About    string `json:"about,omitempty"`
	Back     string `json:"back,omitempty"`
	File     string `json:"file,omitempty"`
	// Photo: it is made from a picture, which is kept.
	Photo bool `json:"photo,omitempty"`
	// Stills are the pictures that are there.
	Stills []string `json:"stills,omitempty"`
	Scenes []scene  `json:"scenes,omitempty"`
	Tries  int      `json:"tries,omitempty"`
	Why    string   `json:"why,omitempty"`
	Moves  []string `json:"moves,omitempty"`
	VRM    bool     `json:"vrm,omitempty"`
	Cost   float64  `json:"cost,omitempty"`
	// Seasons it had already, also those its person took away again.
	Seasons []string `json:"seasons,omitempty"`
}

func (d *figureDoc) scene(name string) *scene {
	if i := slices.IndexFunc(d.Scenes, func(s scene) bool { return s.Name == name }); i >= 0 {
		return &d.Scenes[i]
	}
	return nil
}

// making tells whether there is work left with it.
func (d *figureDoc) making() bool {
	return d.Kind == figureMade && d.Why == "" &&
		(!slices.Contains(d.Stills, stillBase) || slices.ContainsFunc(d.Scenes, func(s scene) bool { return s.State == sceneMaking }))
}

// figureLook is what a person chose, kept as a figure without files.
type figureLook struct {
	// Set is a figure the assistant comes with, Hue its colour; Own the id of
	// one of theirs, which wins.
	Set string `json:"set,omitempty"`
	Hue *int   `json:"hue,omitempty"`
	Own string `json:"own,omitempty"`
	// Plain: nothing new on holidays.
	Plain bool `json:"plain,omitempty"`
}

const lookPrefix = "look-"

// The films every figure has, and what happens in each.
var states = []struct{ name, from, happens string }{
	{"idle", stillBase, "It rests and is wide awake: it breathes, blinks, looks to one side with interest and back, and something small of it moves, such as an ear, a tail or a lock of hair."},
	{"work", stillWork, "It works with full attention at its small laptop: it types quickly, its eyes follow the screen, it gives a tiny nod."},
	{"happy", stillBase, "It is overjoyed: it crouches, jumps up once with real weight, lands softly, beams at the viewer and settles again."},
	{"ask", stillBase, "It wants the viewer's attention: it leans forward, looks right at them with big curious eyes, waves with one paw or hand, waits with its head to one side and settles again."},
	{"sleep", stillSleep, "It sleeps deeply: its body slowly rises and sinks with its breath, and once something small twitches in a dream."},
}

func stillPrompt(d *figureDoc, photo bool) string {
	p := "A character for an animated companion, at the level of the best animated feature films, so real that one wants to touch it: physically true material, single hairs, threads or pores, moist lively eyes with reflections, soft studio light, real weight. "
	if photo {
		p += "It is exactly who or what the picture shows and is recognised at once by those who know them: the same markings, colours, proportions, face and peculiarities, only a little more endearing, with an awake and friendly look. A thing without a face gets a subtle one that fits it. Leave out everything around it. "
	}
	if d.About != "" {
		p += "The person says about it: \"" + d.About + "\". "
	}
	return p + "It sits or stands upright, relaxed and facing the viewer, whole from top to bottom with every ear, tail and foot inside the picture, in the middle, with a margin of a tenth on each side. " + backdrop(d)
}

func backdrop(d *figureDoc) string {
	return "Behind and below it is nothing but the one even colour " + d.Back + ", edge to edge: no floor, no shadow, no gradient, no light of that colour on the character. No text, no frame, no second character."
}

func otherStill(d *figureDoc, name string) string {
	how := "It now sits behind a small, plain laptop, seen from the front and a little to the side, so that its face and both paws or hands on the keys are seen. "
	if name == stillSleep {
		how = "It now lies curled up asleep, eyes closed, comfortable, as its kind would. "
	}
	return "The very same character as in the picture, unchanged in every detail, size and light. " + how + "The whole of it is in the picture, in the middle. " + backdrop(d)
}

func filmPrompt(d *figureDoc, happens string) string {
	return happens + " The movement is natural, with weight and small follow-through, as animated by a master. It stays in its place and wholly in the picture, and ends exactly as it began. The camera does not move, there is no cut. " + backdrop(d)
}

// season is a time of the year at which a figure does something of its own.
type season struct {
	name, happens string
	// days are the first and the last day of it in a year.
	days func(year int) (from, to time.Time)
}

func fixed(m1 time.Month, d1 int, m2 time.Month, d2 int) func(int) (time.Time, time.Time) {
	return func(y int) (time.Time, time.Time) {
		return time.Date(y, m1, d1, 0, 0, 0, 0, time.UTC), time.Date(y, m2, d2, 0, 0, 0, 0, time.UTC)
	}
}

var seasons = []season{
	{"new-year", "A small sparkler appears in front of it; it watches the sparks with wide eyes, is delighted, and the sparkler burns out and is gone.", fixed(time.January, 1, time.January, 3)},
	{"easter", "A painted egg rolls in; it nudges it with curiosity, the egg wobbles, it is pleased, and the egg rolls out again.", func(y int) (time.Time, time.Time) {
		e := easter(y)
		return e.AddDate(0, 0, -7), e.AddDate(0, 0, 1)
	}},
	{"halloween", "A little carved pumpkin with a warm light rolls in; it starts back, sniffs at it, finds it funny, and the pumpkin rolls out again.", fixed(time.October, 25, time.October, 31)},
	{"christmas", "A shiny red Christmas bauble rolls in; it pats it playfully from one side to the other, sees itself in it, and the bauble rolls out again.", fixed(time.December, 6, time.December, 26)},
}

// easter is Easter Sunday (the Gregorian computus of Meeus).
func easter(y int) time.Time {
	a, b, c := y%19, y/100, y%100
	h := (19*a + b - b/4 - (b-(b+8)/25+1)/3 + 15) % 30
	l := (32 + 2*(b%4) + 2*(c/4) - h - c%4) % 7
	m := (a + 11*h + 22*l) / 451
	n := h + l - 7*m + 114
	return time.Date(y, time.Month(n/31), n%31+1, 0, 0, 0, 0, time.UTC)
}

// seasonNow is the season of a day, nil for none.
func seasonNow(day time.Time) *season {
	d := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	for i := range seasons {
		if from, to := seasons[i].days(d.Year()); !d.Before(from) && !d.After(to) {
			return &seasons[i]
		}
	}
	return nil
}

type sceneView struct {
	Name   string `json:"name"`
	Wish   string `json:"wish,omitempty"`
	Season string `json:"season,omitempty"`
	State  string `json:"state"`
	// Now: it is shown these days; one of a season only in its days.
	Now bool   `json:"now"`
	Why string `json:"why,omitempty" said:"platform"`
}

type figureView struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Name string `json:"name"`
	// State: making until it can be shown, ready, or failed.
	State string `json:"state"`
	Why   string `json:"why,omitempty" said:"platform"`
	// Back is the colour its films stand before, which the page takes away.
	Back   string      `json:"back,omitempty"`
	File   string      `json:"file,omitempty"`
	Still  string      `json:"still,omitempty"`
	Scenes []sceneView `json:"scenes"`
	Moves  []string    `json:"moves"`
	VRM    bool        `json:"vrm,omitempty"`
	At     time.Time   `json:"at"`
}

type figuresView struct {
	Set     string       `json:"set,omitempty"`
	Hue     *int         `json:"hue,omitempty"`
	Own     string       `json:"own,omitempty"`
	Seasons bool         `json:"seasons"`
	Figures []figureView `json:"figures"`
	// CanMake: a figure can be made from a picture now; CannotWhy says why not.
	CanMake   bool   `json:"canMake"`
	CannotWhy string `json:"cannotWhy,omitempty" said:"platform"`
	// Missing: the cell has no AI for it yet, which an admin adds.
	Missing bool `json:"missing,omitempty"`
}

func (s *Server) figures() (Figures, error) {
	if s.Figures == nil {
		return nil, errorf(http.StatusServiceUnavailable, "The cell's own database is missing | It keeps what agents and people note down. | Ask the Ops agent to check the installation.")
	}
	return s.Figures, nil
}

// studio is what makes pictures and films, nil while the cell has nothing for it.
func (s *Server) studio(ctx context.Context) (Studio, error) {
	if s.Studio != nil {
		return s.Studio(ctx)
	}
	v, _, err := s.models(ctx)
	if err != nil {
		return nil, err
	}
	if v.Settings().Studio() == nil {
		return nil, nil
	}
	return studio.Studio{Base: cell.StudioURL, Key: s.ModelKey, Client: studio.Client()}, nil
}

// mayMake says why nothing can be made for username now, nil when it can;
// missing when the cell has no AI for it.
func (s *Server) mayMake(ctx context.Context, username string) (no *Error, missing bool, err error) {
	st, err := s.studio(ctx)
	if err != nil {
		return nil, false, err
	}
	if st == nil {
		return errorf(http.StatusConflict, "Pictures cannot come alive here yet | Your company has no AI for pictures and films. | An admin adds one on the AI page."), true, nil
	}
	a, err := s.assistantOf(ctx, username)
	if err != nil {
		return nil, false, err
	}
	if a == nil {
		return errorf(http.StatusConflict, "You have no assistant yet | It waits until you want one. | Switch it on under Your assistant."), false, nil
	}
	b, err := s.budget(ctx)
	if err != nil {
		return nil, false, err
	}
	m, err := s.assistantSpend(ctx, b)
	if err != nil {
		return nil, false, err
	}
	if m.reached(username) {
		return errorf(http.StatusConflict, "Your assistant used up its money for this month | Making films costs money. | Raise its limit, or try again next month (updateMyAssistant)"), false, nil
	}
	sp, err := s.spent(ctx, b)
	if err != nil {
		return nil, false, err
	}
	if sp.Reached {
		return errorf(http.StatusConflict, "The AI budget for this month is used up | Making films costs money. | Ask an admin to raise the budget, or try again next month."), false, nil
	}
	return nil, false, nil
}

func (s *Server) lookOf(ctx context.Context, person string) (look figureLook, own []store.Figure, err error) {
	fs, err := s.figures()
	if err != nil {
		return look, nil, err
	}
	all, err := fs.Figures(ctx, person)
	if err != nil {
		return look, nil, err
	}
	for _, f := range all {
		if f.ID == lookPrefix+person {
			_ = json.Unmarshal(f.Doc, &look)
		} else {
			own = append(own, f)
		}
	}
	return look, own, nil
}

func (s *Server) putLook(ctx context.Context, person string, look figureLook) error {
	raw, err := json.Marshal(look)
	if err != nil {
		return err
	}
	return s.Figures.PutFigure(ctx, store.Figure{ID: lookPrefix + person, Person: person, Doc: raw})
}

func (s *Server) viewFigure(f store.Figure, today *season) figureView {
	var d figureDoc
	_ = json.Unmarshal(f.Doc, &d)
	v := figureView{ID: f.ID, Kind: d.Kind, Name: d.Name, State: sceneReady, Why: d.Why, Back: d.Back, File: d.File, Scenes: []sceneView{}, Moves: orNone(d.Moves), VRM: d.VRM, At: f.At}
	switch {
	case slices.Contains(d.Stills, stillBase):
		v.Still = stillBase
	case d.Photo:
		v.Still = stillSource
	}
	for _, c := range d.Scenes {
		v.Scenes = append(v.Scenes, sceneView{Name: c.Name, Wish: c.Wish, Season: c.Season, State: c.State, Why: c.Why, Now: c.Season == "" || today != nil && today.name == c.Season})
	}
	if d.Kind == figureMade {
		idle := d.scene("idle")
		switch {
		case d.Why != "":
			v.State = sceneFailed
		case idle == nil || idle.State != sceneReady:
			v.State = sceneMaking
		}
	}
	return v
}

func (s *Server) seasonToday(ctx context.Context) (*season, error) {
	loc, err := s.zone(ctx)
	if err != nil {
		return nil, err
	}
	return seasonNow(s.now().In(loc)), nil
}

func (s *Server) listMyFigures(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	look, own, err := s.lookOf(ctx, c.ID)
	if err != nil {
		return err
	}
	if err := s.greetSeason(ctx, c, look, own); err != nil {
		s.log().Warn("no greeting for the holidays", "error", err)
	}
	today, err := s.seasonToday(ctx)
	if err != nil {
		return err
	}
	v := figuresView{Set: look.Set, Hue: look.Hue, Own: look.Own, Seasons: !look.Plain, Figures: []figureView{}}
	for _, f := range own {
		v.Figures = append(v.Figures, s.viewFigure(f, today))
	}
	no, missing, err := s.mayMake(ctx, c.Username)
	if err != nil {
		return err
	}
	v.CanMake, v.Missing = no == nil, missing
	if no != nil {
		v.CannotWhy = no.Msg + ". " + no.Detail
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

func noFigure() *Error {
	return errorf(http.StatusNotFound, "This figure is not there any more | It was deleted. | Look at the ones you have (listMyFigures)")
}

// chooseMyFigure says how the caller's assistant looks.
func (s *Server) chooseMyFigure(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	var req struct {
		Set     *string `json:"set"`
		Hue     *int    `json:"hue"`
		Own     *string `json:"own"`
		Seasons *bool   `json:"seasons"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	look, own, err := s.lookOf(ctx, c.ID)
	if err != nil {
		return err
	}
	if req.Set != nil {
		look.Set, look.Own = *req.Set, ""
	}
	if req.Hue != nil {
		look.Hue = req.Hue
	}
	if req.Own != nil {
		if *req.Own != "" && !slices.ContainsFunc(own, func(f store.Figure) bool { return f.ID == *req.Own }) {
			return noFigure()
		}
		look.Own = *req.Own
	}
	if req.Seasons != nil {
		look.Plain = !*req.Seasons
	}
	if err := s.putLook(ctx, c.ID, look); err != nil {
		return err
	}
	return s.listMyFigures(w, r, c)
}

// addMyFigure takes whatever its person has: a picture or only words, from
// which it is made, or a figure that is finished.
func (s *Server) addMyFigure(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	fs, err := s.figures()
	if err != nil {
		return err
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxFigureFile))
	if errors.As(err, new(*http.MaxBytesError)) {
		return errorf(http.StatusRequestEntityTooLarge, "This file is too large | %d MB is the most. | Pick a smaller one.", maxFigureFile>>20)
	}
	if err != nil {
		return errorf(http.StatusBadRequest, "The file did not arrive whole | The connection may have broken off. | Send it again. | raw: %v", err)
	}
	about := strings.TrimSpace(cut(r.URL.Query().Get("about"), 600))
	b := brought{kind: figureMade}
	if len(data) > 0 || about == "" {
		if b, err = readFigure(data, fileName(r.URL.Query().Get("name"))); err != nil {
			return err
		}
	}
	look, own, err := s.lookOf(ctx, c.ID)
	if err != nil {
		return err
	}
	if len(own) >= maxFigures {
		return errorf(http.StatusConflict, "You have %d figures already | More do not fit. | Delete one you no longer need (deleteMyFigure)", maxFigures)
	}
	d := figureDoc{Kind: b.kind, Name: cut(b.name, 80), Username: c.Username, About: about, Moves: b.moves, VRM: b.vrm}
	if b.kind == figureMade {
		if no, _, err := s.mayMake(ctx, c.Username); err != nil {
			return err
		} else if no != nil {
			return no
		}
		d.Back = backGreen
		if len(data) > 0 {
			if b.data, d.Back, err = forModel(data); err != nil {
				return err
			}
			b.mediaType, d.Photo = "image/jpeg", true
		}
		if len(data) == 0 {
			d.Name = cut(about, 40)
		}
		for _, st := range states {
			d.Scenes = append(d.Scenes, scene{Name: st.name, State: sceneMaking, From: st.from})
		}
	} else {
		d.File = "figure"
	}
	raw, err := json.Marshal(d)
	if err != nil {
		return err
	}
	// Only once its file is there does the pass take it up.
	f := store.Figure{ID: strings.ToLower(rand.Text()), Person: c.ID, Doc: raw}
	if err := fs.PutFigure(ctx, f); err != nil {
		return err
	}
	if len(b.data) > 0 {
		name := cmp.Or(d.File, stillSource)
		if err := fs.PutFigureFile(ctx, f.ID, name, b.mediaType, b.data, figureRoom); err != nil {
			_ = fs.DeleteFigure(context.WithoutCancel(ctx), c.ID, f.ID)
			if errors.Is(err, store.ErrNoRoom) {
				return errorf(http.StatusInsufficientStorage, "There is no room for more figures | The ones people here made take all their room. | Delete one you no longer need (deleteMyFigure)")
			}
			return err
		}
	}
	if d.making() {
		f.Making = true
		if err := fs.PutFigure(ctx, f); err != nil {
			return err
		}
	} else {
		// A finished one is what they want to see; one that is made is shown
		// once it lives.
		look.Own = f.ID
		if err := s.putLook(ctx, c.ID, look); err != nil {
			return err
		}
	}
	affects(ctx, "figure/"+f.ID)
	f.At = s.now()
	writeJSON(w, http.StatusCreated, s.viewFigure(f, nil))
	return nil
}

func (s *Server) deleteMyFigure(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx, id := r.Context(), r.PathValue("id")
	look, _, err := s.lookOf(ctx, c.ID)
	if err != nil {
		return err
	}
	if strings.HasPrefix(id, lookPrefix) {
		return noFigure()
	}
	if err := s.Figures.DeleteFigure(ctx, c.ID, id); errors.Is(err, store.ErrNoFigure) {
		return noFigure()
	} else if err != nil {
		return err
	}
	if look.Own == id {
		look.Own = ""
		if err := s.putLook(ctx, c.ID, look); err != nil {
			return err
		}
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) getMyFigureFile(w http.ResponseWriter, r *http.Request, c *Caller) error {
	fs, err := s.figures()
	if err != nil {
		return err
	}
	f, data, err := fs.FigureFile(r.Context(), c.ID, r.PathValue("id"), r.PathValue("name"))
	if errors.Is(err, store.ErrNoFigure) {
		return noFigure()
	}
	if err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", f.MediaType)
	h.Set("Content-Length", strconv.Itoa(len(data)))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "sandbox")
	h.Set("Cache-Control", "private, max-age=604800")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
	return nil
}

// changeDoc changes a figure of person ("" for whosever) while nobody else does.
func (s *Server) changeDoc(ctx context.Context, person, id string, change func(d *figureDoc) error) (out store.Figure, err error) {
	fs, err := s.figures()
	if err != nil {
		return out, err
	}
	err = fs.ChangeFigure(ctx, id, func(f *store.Figure) error {
		if person != "" && f.Person != person || strings.HasPrefix(id, lookPrefix) {
			return store.ErrNoFigure
		}
		var d figureDoc
		if err := json.Unmarshal(f.Doc, &d); err != nil {
			return err
		}
		if err := change(&d); err != nil {
			return err
		}
		if f.Doc, err = json.Marshal(d); err != nil {
			return err
		}
		f.Making = d.making()
		out = *f
		return nil
	})
	return out, err
}

// addMyFigureScene has a made figure do something new.
func (s *Server) addMyFigureScene(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	var req struct {
		Wish string `json:"wish"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	wish := strings.TrimSpace(req.Wish)
	if wish == "" || len([]rune(wish)) > 300 {
		return errorf(http.StatusBadRequest, "What should it do? | A few words are enough, 300 letters at most. | Try: it plays with a ball of wool.")
	}
	if no, _, err := s.mayMake(ctx, c.Username); err != nil {
		return err
	} else if no != nil {
		return no
	}
	return s.answerFigure(w, r, c, func(d *figureDoc) error {
		switch {
		case d.Kind != figureMade:
			return errorf(http.StatusConflict, "This figure cannot learn anything new | It was finished when you brought it. | Make one from a picture (addMyFigure)")
		case !slices.Contains(d.Stills, stillBase):
			return errorf(http.StatusConflict, "Your figure is not finished yet | It is being made. | Try again in a few minutes.")
		case len(d.Scenes) >= maxScenes:
			return errorf(http.StatusConflict, "Your figure can do %d things already | More do not fit. | Take one away first (deleteMyFigureScene)", maxScenes)
		}
		d.Scenes = append(d.Scenes, scene{Name: "s-" + strings.ToLower(rand.Text())[:10], Wish: wish, State: sceneMaking, From: stillBase})
		return nil
	})
}

func (s *Server) answerFigure(w http.ResponseWriter, r *http.Request, c *Caller, change func(d *figureDoc) error, after ...func() error) error {
	f, err := s.changeDoc(r.Context(), c.ID, r.PathValue("id"), change)
	if errors.Is(err, store.ErrNoFigure) {
		return noFigure()
	}
	if err != nil {
		return err
	}
	for _, do := range after {
		if err := do(); err != nil {
			return err
		}
	}
	today, err := s.seasonToday(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, s.viewFigure(f, today))
	return nil
}

func (s *Server) deleteMyFigureScene(w http.ResponseWriter, r *http.Request, c *Caller) error {
	name := r.PathValue("scene")
	return s.answerFigure(w, r, c, func(d *figureDoc) error {
		x := d.scene(name)
		if x == nil || x.Wish == "" && x.Season == "" {
			return errorf(http.StatusNotFound, "Your figure does not do this | You took it away already, or it is one of the things every figure does. | Look at what it does (listMyFigures)")
		}
		d.Scenes = slices.DeleteFunc(d.Scenes, func(o scene) bool { return o.Name == name })
		return nil
	}, func() error { return s.Figures.DeleteFigureFile(r.Context(), r.PathValue("id"), name) })
}

// retryMyFigure goes on where the making of a figure stopped.
func (s *Server) retryMyFigure(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if no, _, err := s.mayMake(r.Context(), c.Username); err != nil {
		return err
	} else if no != nil {
		return no
	}
	return s.answerFigure(w, r, c, func(d *figureDoc) error {
		d.Why, d.Tries = "", 0
		for i := range d.Scenes {
			if x := &d.Scenes[i]; x.State == sceneFailed {
				x.State, x.Why, x.Tries, x.Job = sceneMaking, "", 0, ""
			}
		}
		return nil
	})
}

// makingFigures goes on with every figure that is being made: a figure at a
// time is one goroutine's, since a picture takes a minute.
type makingFigures struct {
	mu   sync.Mutex
	busy map[string]bool
}

func (s *Server) makeFigures() func(context.Context) error {
	m := &makingFigures{busy: map[string]bool{}}
	return func(ctx context.Context) error {
		if s.Figures == nil {
			return nil
		}
		fs, err := s.Figures.FiguresInMaking(ctx)
		if err != nil || len(fs) == 0 {
			return err
		}
		st, err := s.studio(ctx)
		if err != nil {
			return err
		}
		for _, f := range fs {
			m.mu.Lock()
			skip := m.busy[f.ID]
			m.busy[f.ID] = true
			m.mu.Unlock()
			if skip {
				continue
			}
			go func() {
				defer func() {
					m.mu.Lock()
					delete(m.busy, f.ID)
					m.mu.Unlock()
				}()
				if err := s.goOnMaking(ctx, st, f); err != nil && ctx.Err() == nil && !errors.Is(err, store.ErrNoFigure) {
					s.log().Warn("a figure is not made yet", "figure", f.ID, "error", err)
				}
			}()
		}
		return nil
	}
}

// madeNothing is why the studio made nothing, for the person.
func madeNothing(err error) string {
	switch studio.Why(err) {
	case studio.NoCredit:
		return "The account of your company's AI for pictures and films has no credit. An admin adds some, then try again."
	case studio.NoKey:
		return "The AI for pictures and films does not take your company's key any more. An admin enters a new one, then try again."
	case studio.Refused:
		return "The AI does not make this one. Try another picture or other words."
	}
	return "The AI for pictures and films does not answer right now. Try again in a few minutes."
}

// goOnMaking does with f what can be done now. What it finds out is written
// down at once, so a restart goes on from there and pays nothing twice.
func (s *Server) goOnMaking(ctx context.Context, st Studio, f store.Figure) error {
	var d figureDoc
	if err := json.Unmarshal(f.Doc, &d); err != nil {
		return err
	}
	fail := func(why string) error {
		_, err := s.changeDoc(ctx, "", f.ID, func(d *figureDoc) error { d.Why = why; return nil })
		return err
	}
	if st == nil {
		return fail("Your company has no AI for pictures and films any more. An admin adds one on the AI page.")
	}
	if !slices.Contains(d.Stills, stillBase) {
		var from []studio.Picture
		switch p, err := s.still(ctx, f, stillSource); {
		case err == nil:
			from = append(from, p)
		case !errors.Is(err, store.ErrNoFigure):
			return err
		}
		if err := s.makeStill(ctx, st, f, &d, stillBase, stillPrompt(&d, len(from) > 0), from...); err != nil {
			if s.hopeless(ctx, f.ID, err, d.Tries) {
				return fail(madeNothing(err))
			}
			return err
		}
	}
	base, err := s.still(ctx, f, stillBase)
	if err != nil {
		return err
	}
	// The films of the first still start while the other two are made.
	var all sync.WaitGroup
	errs := make([]error, 3)
	for i, from := range []string{stillBase, stillWork, stillSleep} {
		if !slices.ContainsFunc(d.Scenes, func(x scene) bool { return x.From == from && x.State == sceneMaking }) {
			continue
		}
		all.Go(func() { errs[i] = s.filmsOf(ctx, st, f, d, from, base) })
	}
	all.Wait()
	return errors.Join(errs...)
}

// hopeless counts a failed try of the figure's first picture; after some, or
// for a no that stays one, its person hears of it.
func (s *Server) hopeless(ctx context.Context, id string, err error, tries int) bool {
	if studio.Why(err) != studio.Down || tries+1 >= 4 {
		return true
	}
	_, _ = s.changeDoc(ctx, "", id, func(d *figureDoc) error { d.Tries++; return nil })
	return false
}

func (s *Server) still(ctx context.Context, f store.Figure, name string) (studio.Picture, error) {
	x, data, err := s.Figures.FigureFile(ctx, f.Person, f.ID, stillFile(name))
	return studio.Picture{Data: data, Type: x.MediaType}, err
}

// stillFile is the name of a still's file: a film of the same name has its own.
func stillFile(name string) string {
	if name == stillWork || name == stillSleep {
		return "still-" + name
	}
	return name
}

func (s *Server) makeStill(ctx context.Context, st Studio, f store.Figure, d *figureDoc, name, prompt string, from ...studio.Picture) error {
	p, made, err := st.Picture(ctx, prompt, from...)
	if err != nil {
		return err
	}
	if err := s.payFigure(ctx, d.Username, made); err != nil {
		return err
	}
	if err := s.Figures.PutFigureFile(ctx, f.ID, stillFile(name), p.Type, p.Data, figureRoom); err != nil {
		return err
	}
	_, err = s.changeDoc(ctx, "", f.ID, func(d *figureDoc) error {
		if !slices.Contains(d.Stills, name) {
			d.Stills = append(d.Stills, name)
		}
		d.Cost, d.Tries = d.Cost+made.Cost, 0
		return nil
	})
	return err
}

// payFigure books what was made on its person's assistant (E-506).
func (s *Server) payFigure(ctx context.Context, username string, made studio.Made) error {
	if s.Usage == nil || made.Cost <= 0 {
		return nil
	}
	return s.Usage.RecordGatewayUsage(ctx, []store.GatewayUsage{{Account: cell.AssistantAccountPrefix + username, Model: cell.MadePrefix + made.Model, Tokens: store.Tokens{Output: int64(made.Cost * 1e6)}}})
}

func happens(x scene) string {
	for _, st := range states {
		if st.name == x.Name {
			return st.happens
		}
	}
	for _, se := range seasons {
		if se.name == x.Season {
			return se.happens
		}
	}
	return "This happens, as the person wishes it: \"" + x.Wish + "\". What it needs for that comes into the picture and leaves it again."
}

// filmsOf starts the films that begin with one still and takes in those that
// are done.
func (s *Server) filmsOf(ctx context.Context, st Studio, f store.Figure, d figureDoc, from string, base studio.Picture) error {
	still := base
	if from != stillBase {
		if !slices.Contains(d.Stills, from) {
			if err := s.makeStill(ctx, st, f, &d, from, otherStill(&d, from), base); err != nil {
				return s.scenesFail(ctx, f.ID, from, err)
			}
		}
		var err error
		if still, err = s.still(ctx, f, from); err != nil {
			return err
		}
	}
	var errs []error
	for _, x := range d.Scenes {
		if x.From != from || x.State != sceneMaking {
			continue
		}
		errs = append(errs, s.goOnFilm(ctx, st, f, d, x, still))
	}
	return errors.Join(errs...)
}

// scenesFail counts a try for every film that waits for a still.
func (s *Server) scenesFail(ctx context.Context, id, from string, why error) error {
	_, err := s.changeDoc(ctx, "", id, func(d *figureDoc) error {
		for i := range d.Scenes {
			if x := &d.Scenes[i]; x.From == from && x.State == sceneMaking {
				d.fails(x, why)
			}
		}
		return nil
	})
	return err
}

// fails counts a failed try of a film; after the last it is left out. The
// figure lives without any film but the one in which it rests.
func (d *figureDoc) fails(x *scene, err error) {
	x.Tries++
	x.Job = ""
	why := studio.Why(err)
	if x.Tries < filmTries && why != studio.NoCredit && why != studio.NoKey {
		return
	}
	x.State, x.Why = sceneFailed, madeNothing(err)
	if x.Name == "idle" {
		d.Why = x.Why
	}
}

func (s *Server) goOnFilm(ctx context.Context, st Studio, f store.Figure, d figureDoc, x scene, still studio.Picture) error {
	change := func(do func(d *figureDoc, x *scene)) error {
		_, err := s.changeDoc(ctx, "", f.ID, func(d *figureDoc) error {
			if y := d.scene(x.Name); y != nil { // its person may have taken it away
				do(d, y)
			}
			return nil
		})
		return err
	}
	if x.Job == "" {
		var skip []string
		if x.Model != "" { // another maker for the second try
			skip = append(skip, x.Model)
		}
		job, model, err := st.Film(ctx, filmPrompt(&d, happens(x)), still, skip...)
		return change(func(d *figureDoc, y *scene) {
			y.Model = model
			if err != nil {
				d.fails(y, err)
				return
			}
			y.Job, y.Since = job, s.now()
		})
	}
	film, cost, done, err := st.Look(ctx, x.Job)
	switch {
	case done && err != nil:
		return change(func(d *figureDoc, y *scene) { d.fails(y, err) })
	case !done && s.now().Sub(x.Since) > filmTakes:
		return change(func(d *figureDoc, y *scene) { d.fails(y, &studio.Error{Why: studio.Down, Said: "it took too long"}) })
	case !done:
		return err
	}
	made := studio.Made{Model: x.Model, Cost: cost}
	if err := s.Figures.PutFigureFile(ctx, f.ID, x.Name, "video/mp4", film, figureRoom); err != nil {
		return err
	}
	if err := change(func(d *figureDoc, y *scene) {
		y.State, y.Job, y.Why, d.Cost = sceneReady, "", "", d.Cost+cost
	}); err != nil {
		return err
	}
	if err := s.payFigure(ctx, d.Username, made); err != nil {
		return err
	}
	if x.Name == "idle" { // it lives: that is what they waited for
		look, _, err := s.lookOf(ctx, f.Person)
		if err != nil {
			return err
		}
		look.Own = f.ID
		return s.putLook(ctx, f.Person, look)
	}
	return nil
}

// greetSeason has the figure somebody chose do something for the holidays, once
// for each figure and season, when they look at it and money is left (E-643).
func (s *Server) greetSeason(ctx context.Context, c *Caller, look figureLook, own []store.Figure) error {
	today, err := s.seasonToday(ctx)
	if err != nil || today == nil || look.Plain || look.Own == "" {
		return err
	}
	i := slices.IndexFunc(own, func(f store.Figure) bool { return f.ID == look.Own })
	if i < 0 {
		return nil
	}
	var d figureDoc
	if json.Unmarshal(own[i].Doc, &d) != nil || d.Kind != figureMade || !slices.Contains(d.Stills, stillBase) || d.making() || slices.Contains(d.Seasons, today.name) || len(d.Scenes) >= maxScenes {
		return nil
	}
	if no, _, err := s.mayMake(ctx, c.Username); err != nil || no != nil {
		return err
	}
	f, err := s.changeDoc(ctx, c.ID, own[i].ID, func(d *figureDoc) error {
		if !slices.Contains(d.Seasons, today.name) {
			d.Seasons = append(d.Seasons, today.name)
			d.Scenes = append(d.Scenes, scene{Name: "season-" + today.name, Season: today.name, State: sceneMaking, From: stillBase})
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("something for the holidays: %w", err)
	}
	own[i] = f
	return nil
}
