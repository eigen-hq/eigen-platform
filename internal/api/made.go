package api

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/media"
	"github.com/eigen-hq/eigen-platform/internal/modelprices"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// Pictures and films (E-1731). The API has them made: it knows who does the
// job (E-1730), who may still spend, and books what each one cost with whoever
// asked. The provider's key stays in the model gateway, which passes on what
// the API asks and lets nobody else do so.

// MadeStore keeps them for a week; nil makes none.
type MadeStore interface {
	StartMade(ctx context.Context, m store.Made, may func(others []store.Made) error) error
	NoteMade(ctx context.Context, id, model, job string, micros int64) error
	EndMade(ctx context.Context, m store.Made, model string, data []byte) (bool, error)
	MadeOf(ctx context.Context, id string, whole bool) (store.Made, []byte, error)
	Making(ctx context.Context) ([]store.Made, error)
	Book(ctx context.Context, m store.Made, model string) error
	PruneMade(ctx context.Context, now time.Time) error
}

const (
	// madeAtOnce is how many one account may have under way.
	madeAtOnce = 4
	// pictureFor is how long a picture may take over all who try it, and
	// filmFor a film. Past it nobody waits, and it counts at its guess.
	pictureFor = 10 * time.Minute
	filmFor    = time.Hour
	// answerFor is how long a request waits for a picture.
	answerFor = 100 * time.Second
	// awayFor is how long a model that failed is asked last.
	awayFor   = time.Minute
	maxPrompt = 8000
	maxFrom   = 4
	maxMadeIn = 12 << 20
	maxLong   = 60 // seconds of a film
	// What one counts at when nobody says what it cost, in US dollars: more
	// than most (OpenRouter's lists of 2026-12).
	guessPicture = 0.20
	guessSecond  = 0.50
	usualSeconds = 8
)

// payer is who asks for one: an account of the gateway or an agent in a task.
type payer struct {
	account, agent, task, requester, owner string
}

// wish is a picture or film as the API takes it.
type wish struct {
	Kind    string `json:"kind"`
	Prompt  string `json:"prompt"`
	Shape   string `json:"shape"`
	Seconds int    `json:"seconds"`
	Silent  bool   `json:"silent"`
	// Model names one by its gateway name; empty for who does the job.
	Model string `json:"model"`
	// From are pictures to go by, First and Last what a film starts and ends
	// with: the ids of pictures made before, or data: URLs.
	From  []string `json:"from"`
	First string   `json:"first"`
	Last  string   `json:"last"`
}

type madeView struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	State string `json:"state"`
	Model string `json:"model,omitempty"`
	// Cost is in the budget's currency, once it is known.
	Cost     *float64 `json:"cost,omitempty"`
	Currency string   `json:"currency,omitempty"`
	Type     string   `json:"type,omitempty"`
	// Problem is why nothing came of it, and Next what to do.
	Problem string    `json:"problem,omitempty" said:"platform"`
	Next    string    `json:"next,omitempty" said:"platform"`
	At      time.Time `json:"at"`
	Until   time.Time `json:"until"`
}

// resting are the models that failed, until when they are asked last.
type resting struct {
	mu    sync.Mutex
	until map[string]time.Time
}

func (r *resting) note(model string, until time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.until == nil {
		r.until = map[string]time.Time{}
	}
	if until.IsZero() {
		delete(r.until, model)
	} else {
		r.until[model] = until
	}
}

func (r *resting) last(ms []jobModel, now time.Time) []jobModel {
	r.mu.Lock()
	defer r.mu.Unlock()
	rests := func(m jobModel) int { return btoi(now.Before(r.until[m.Model])) }
	out := slices.Clone(ms)
	slices.SortStableFunc(out, func(a, b jobModel) int { return rests(a) - rests(b) })
	return out
}

// makeMade has a picture or a film made for the caller.
func (s *Server) makeMade(w http.ResponseWriter, r *http.Request, c *Caller) error {
	done, err := placeFor(r)
	if err != nil {
		return err
	}
	defer done()
	var q wish
	if err := readJSONUpTo(r, &q, maxMadeIn); err != nil {
		return err
	}
	who := payer{account: cell.PersonAccountPrefix + c.Username, owner: c.Username}
	if a := agentOf(r.Context()); a != nil {
		t := taskOf(r.Context())
		who = payer{agent: a.Name, task: t.UID, requester: t.Person, owner: cmp.Or(t.Person, c.Username)}
	}
	m, err := s.have(r.Context(), who, q, answerFor)
	if err != nil {
		return err
	}
	affects(r.Context(), "made/"+m.ID)
	v, err := s.madeView(r.Context(), m)
	if err != nil {
		return err
	}
	status := http.StatusCreated
	if m.State == store.MadeMaking {
		status = http.StatusAccepted
	}
	writeJSON(w, status, v)
	return nil
}

// largeAsks are the requests with pictures or sound in them that are worked on: each
// takes several times its size in memory, and the API has little.
var largeAsks = make(chan struct{}, 3)

// placeFor waits until there is room to read r, whose end calls done.
func placeFor(r *http.Request) (done func(), err error) {
	if r.ContentLength >= 0 && r.ContentLength <= 1<<20 {
		return func() {}, nil
	}
	select {
	case largeAsks <- struct{}{}:
		return func() { <-largeAsks }, nil
	case <-r.Context().Done():
	case <-time.After(20 * time.Second):
	}
	return nil, errBusy()
}

func errBusy() *Error {
	return &Error{Status: http.StatusTooManyRequests, Code: "media-busy", Msg: "A lot is being worked on right now", Detail: "Nothing is wrong with yours.",
		Next: []Step{{Text: "Try again in a minute."}}, Retry: time.Minute}
}

// mine is the one of id if the caller may see it.
func (s *Server) mine(r *http.Request, c *Caller, whole bool) (store.Made, []byte, error) {
	if s.Made == nil {
		return store.Made{}, nil, errNoMade
	}
	m, data, err := s.Made.MadeOf(r.Context(), r.PathValue("id"), whole)
	if errors.Is(err, store.ErrNoMade) {
		return m, nil, errNoMade
	}
	if err != nil {
		return m, nil, dbDown(err)
	}
	owner, task := c.Username, ""
	if agentOf(r.Context()) != nil {
		t := taskOf(r.Context())
		owner, task = cmp.Or(t.Person, owner), t.UID
	}
	if m.Owner != owner && (task == "" || m.Task != task) {
		return store.Made{}, nil, errNoMade
	}
	return m, data, nil
}

var errNoMade = errorf(http.StatusNotFound, "This picture or video is not here | It is kept for a week, and only for whoever asked for it. | Have it made again (makeMedia)")

func (s *Server) getMade(w http.ResponseWriter, r *http.Request, c *Caller) error {
	m, _, err := s.mine(r, c, false)
	if err != nil {
		return err
	}
	v, err := s.madeView(r.Context(), m)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

func (s *Server) getMadeFile(w http.ResponseWriter, r *http.Request, c *Caller) error {
	m, data, err := s.mine(r, c, true)
	if err != nil {
		return err
	}
	return sendMade(w, m, data)
}

func sendMade(w http.ResponseWriter, m store.Made, data []byte) error {
	if m.State == store.MadeFailed {
		return notMade(m.Kind, m.Why, "")
	}
	if m.State != store.MadeDone {
		return errorf(http.StatusConflict, "It is not done yet | A video takes a few minutes. | Look again in a moment (getMedia)")
	}
	w.Header().Set("Content-Type", m.Type)
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	_, _ = w.Write(data)
	return nil
}

func (s *Server) madeView(ctx context.Context, m store.Made) (madeView, error) {
	v := madeView{ID: m.ID, Kind: m.Kind, State: m.State, Model: m.Model, Type: m.Type, At: m.At.UTC(), Until: m.At.Add(store.MadeKept).UTC()}
	if m.State == store.MadeMaking {
		return v, nil
	}
	b, err := s.budget(ctx)
	if err != nil {
		return v, err
	}
	p, _ := b.price(cell.MadePrefix)
	cost := p.cost(store.Tokens{Output: m.Micros})
	v.Cost, v.Currency = &cost, b.Currency
	if m.State == store.MadeFailed {
		e := notMade(m.Kind, m.Why, "")
		v.Problem, v.Next = e.Msg+". "+e.Detail, e.Next[0].Text
	}
	return v, nil
}

// notMade says why nothing came of a picture or a film.
func notMade(kind, why, raw string) *Error {
	e := &Error{Status: http.StatusBadGateway, Code: "media-" + why, Raw: raw, Msg: "The picture could not be made"}
	if kind == cell.JobVideo {
		e.Msg = "The video could not be made"
	}
	models := func(text string) []Step { return []Step{{Text: text, Operation: "getModelJobs"}} }
	switch why {
	case media.Refused:
		e.Status, e.Detail, e.Next = http.StatusUnprocessableEntity, "The AI does not take this description or these pictures.", []Step{{Text: "Describe it in other words.", Operation: "makeMedia"}}
	case media.NoCredit:
		e.Detail, e.Next = "Your account at the AI provider has no credit left.", models("Add credit there, then try again.")
	case media.NoKey:
		e.Detail, e.Next = "The AI provider does not take the key.", models("Enter a new key under AI.")
	case media.NoModel:
		e.Detail, e.Next = "The AI provider does not have this model for it.", models("Choose another model under AI.")
	case media.Empty:
		e.Detail, e.Next = "The AI answered without one.", []Step{{Text: "Describe it in other words, or choose another model.", Operation: "makeMedia"}}
	case media.TooLarge:
		e.Detail, e.Next = "It is larger than your cell takes.", []Step{{Text: "Ask for a shorter or simpler one.", Operation: "makeMedia"}}
	case overBudget:
		e.Status, e.Code, e.Detail, e.Next = http.StatusPaymentRequired, "ai-budget", "One AI failed, and the budget does not hold the next one.", []Step{{Text: "Raise the limit, or wait for the next month.", Operation: "setModelsBudget"}}
	default:
		e.Status, e.Code, e.Detail, e.Next = http.StatusServiceUnavailable, "media-down", "The AI provider does not answer right now.", []Step{{Text: "Try again in a few minutes.", Operation: "makeMedia"}}
	}
	return e
}

// overBudget is why nothing came of one whose next model costs too much.
const overBudget = "budget"

// have has q made for who, and waits up to wait for a picture. A picture comes with the answer unless it takes
// long; a film is made in the background.
func (s *Server) have(ctx context.Context, who payer, q wish, wait time.Duration) (store.Made, error) {
	var none store.Made
	if s.Made == nil {
		return none, errorf(http.StatusServiceUnavailable, "Pictures and videos are not ready yet | The cell is still starting. | Try again in a minute.")
	}
	ask, err := s.readWish(ctx, who, q)
	if err != nil {
		return none, err
	}
	v, _, err := s.models(ctx)
	if err != nil {
		return none, err
	}
	turn, err := s.makers(ctx, v, q)
	if err != nil {
		return none, err
	}
	m := store.Made{ID: strings.ToLower(rand.Text()), Account: who.account, Agent: who.agent, Task: who.task, Requester: who.requester, Owner: who.owner,
		Kind: q.Kind, Model: turn[0].Model, State: store.MadeMaking, Micros: s.priced(v, turn[0], q.Kind, media.Used{Seconds: q.Seconds}, true), At: s.now()}
	if err := s.begin(ctx, who, m); err != nil {
		return none, err
	}
	// Whoever asked may leave: the provider takes its money all the same, so
	// it is made to the end and booked.
	done := make(chan store.Made, 1)
	s.mediaWork.Go(func() {
		long, cancel := context.WithTimeout(context.WithoutCancel(ctx), pictureFor)
		defer cancel()
		done <- s.draw(long, v, who, m, turn, ask)
	})
	if q.Kind == cell.JobVideo {
		// Who takes it is known within moments, and a no is worth waiting for.
		select {
		case m = <-done:
		case <-time.After(15 * time.Second):
		case <-ctx.Done():
		}
		return m, nil
	}
	select {
	case m = <-done:
	case <-time.After(wait):
	case <-ctx.Done():
	}
	return m, nil
}

// draw has m made by the first of turn that does it, and keeps what came of
// it. A film is only begun here.
func (s *Server) draw(ctx context.Context, v cell.ModelsView, who payer, m store.Made, turn []jobModel, ask media.Ask) store.Made {
	var spent int64
	var last error
	for i, x := range turn {
		if i > 0 {
			// The next one has a price of its own: no way past the budget.
			next := m
			next.Model, next.Micros = x.Model, spent+s.priced(v, x, m.Kind, media.Used{Seconds: ask.Seconds}, true)
			if err := s.begin(ctx, who, next); err != nil {
				if e := (*Error)(nil); errors.As(err, &e) && e.Code == "ai-budget" {
					last = &media.Error{Why: overBudget, Said: "the next one costs too much"}
				}
				break
			}
			m = next
		}
		p := s.mediaProvider(v, x)
		_, ask.Model, _ = strings.Cut(x.Model, "/")
		var used media.Used
		var file media.File
		var job string
		if m.Kind == cell.JobVideo {
			job, used, last = p.Film(ctx, ask)
		} else {
			file, used, last = p.Picture(ctx, ask)
		}
		if last == nil {
			s.rests.note(x.Model, time.Time{})
			m.Micros = spent + s.priced(v, x, m.Kind, used, true)
			if m.Kind == cell.JobVideo {
				m.Job = job
				if err := s.Made.NoteMade(context.WithoutCancel(ctx), m.ID, m.Model, m.Job, m.Micros); err != nil {
					s.log().Error("a video under way is not kept", "model", x.Model, "error", err)
				}
				return m
			}
			m.State, m.Type = store.MadeDone, file.Type
			return s.endMade(ctx, m, file.Data)
		}
		// One that answered without a picture took its money.
		why := media.Why(last)
		if used.Seconds == 0 {
			used.Seconds = ask.Seconds
		}
		spent += s.priced(v, x, m.Kind, used, media.Paid(why))
		s.log().Warn("a picture or video is not made", "model", x.Model, "why", why, "error", last)
		if why == media.Late || ctx.Err() != nil {
			break // it may still be made there, and one is enough to pay
		}
		// One that cannot do just this one is as good as before for others.
		if why != media.Refused && why != media.NoModel && !media.Paid(why) {
			s.rests.note(x.Model, s.now().Add(awayFor))
		}
	}
	m.State, m.Why, m.Micros = store.MadeFailed, media.Why(last), spent
	return s.endMade(ctx, m, nil)
}

// endMade keeps what came of m and books it.
func (s *Server) endMade(ctx context.Context, m store.Made, data []byte) store.Made {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
	defer cancel()
	if _, err := s.Made.EndMade(ctx, m, cell.MadePrefix+cell.ProviderModel(m.Model), data); err != nil {
		// It stays under way; keepMade ends it, and books it at its guess.
		s.log().Error("a picture or video is not kept", "id", m.ID, "error", err)
		m.State = store.MadeMaking
		return m
	}
	s.warnLater(ctx)
	return m
}

// keepMade looks after the films under way and ends what a pod that went left
// behind: what nobody heard of again counts at its guess, since the provider
// may have taken its money.
func (s *Server) keepMade(ctx context.Context) error {
	if s.Made == nil {
		return nil
	}
	all, err := s.Made.Making(ctx)
	if err != nil || len(all) == 0 {
		return err
	}
	v, _, err := s.models(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, m := range all {
		age := s.now().Sub(m.At)
		if m.Job == "" {
			if age > pictureFor+2*time.Minute {
				m.State, m.Why = store.MadeFailed, media.Down
				s.endMade(ctx, m, nil)
			}
			continue
		}
		x := jobModel{Model: m.Model, Provider: providerOf(m.Model)}
		film, used, done, err := s.mediaProvider(v, x).Look(ctx, m.Job)
		switch {
		case !done && age > filmFor:
			m.State, m.Why = store.MadeFailed, media.Down
			s.endMade(ctx, m, nil)
		case !done:
			errs = append(errs, err)
		default:
			// What it was expected to cost stays where the provider does not
			// say; one that failed costs what the provider says.
			if used.Cost != nil || err != nil && !media.Paid(media.Why(err)) {
				m.Micros = s.priced(v, x, m.Kind, used, false)
			}
			m.State, m.Type = store.MadeDone, film.Type
			if err != nil {
				m.State, m.Why, m.Type = store.MadeFailed, media.Why(err), ""
				s.log().Warn("a video is not made", "model", m.Model, "error", err)
			}
			s.endMade(ctx, m, film.Data)
		}
	}
	return errors.Join(errs...)
}

// mediaProvider is the way to the provider of x through the gateway.
func (s *Server) mediaProvider(v cell.ModelsView, x jobModel) media.Provider {
	p := media.Provider{Base: cmp.Or(s.MediaGateway, cell.ProvidersURL) + url.PathEscape(x.Provider), Key: s.ModelKey, Client: mediaClient}
	if i := slices.IndexFunc(v.Providers, func(y cell.ProviderView) bool { return y.Name == x.Provider }); i >= 0 {
		p.OpenRouter = v.Providers[i].OpenRouter()
	}
	return p
}

var mediaClient = media.Client()

// makers are who makes q, in turn.
func (s *Server) makers(ctx context.Context, v cell.ModelsView, q wish) ([]jobModel, error) {
	if q.Model != "" {
		p := providerOf(q.Model)
		i := slices.IndexFunc(v.Providers, func(x cell.ProviderView) bool { return x.Name == p })
		if i < 0 || v.Providers[i].Provider != cell.ProviderOpenAI {
			return nil, errorf(http.StatusBadRequest, "There is no model of this name for it | None of your providers has it. | Leave the model out, or pick one from the list (getOfferedModels) | raw: %s", q.Model)
		}
		told, err := s.offered(ctx, v)
		if err != nil {
			return nil, err
		}
		if err := s.fits(q.Kind, v.Providers[i], told[p], cell.ProviderModel(q.Model)); err != nil {
			return nil, err
		}
		return []jobModel{{Model: q.Model, Provider: p}}, nil
	}
	js, err := s.whoDoes(ctx, v)
	if err != nil {
		return nil, err
	}
	j := js[slices.IndexFunc(js, func(j jobView) bool { return j.Job == q.Kind })]
	if len(j.Models) == 0 {
		return nil, &Error{Status: http.StatusConflict, Code: "no-" + q.Kind + "-ai", Msg: strings.TrimSuffix(j.Missing, "."), Detail: "Everything else of the AI works on.",
			Next: []Step{{Text: j.Next, Operation: "setModels"}}}
	}
	return s.rests.last(j.inTurn(), s.now()), nil
}

// readWish checks q and brings its pictures along.
func (s *Server) readWish(ctx context.Context, who payer, q wish) (a media.Ask, err error) {
	q.Prompt = strings.TrimSpace(q.Prompt)
	switch {
	case q.Kind != cell.JobImage && q.Kind != cell.JobVideo:
		return a, errorf(http.StatusBadRequest, "Say what it is to be | A picture or a video. | Choose one of them. | raw: kind: %s or %s", cell.JobImage, cell.JobVideo)
	case q.Prompt == "":
		return a, errorf(http.StatusBadRequest, "The description is missing | The AI has to know what to show. | Describe it in a sentence or two. | raw: prompt")
	case len(q.Prompt) > maxPrompt:
		return a, errorf(http.StatusBadRequest, "This description is too long | %d characters is the most. | Keep what matters. | raw: prompt", maxPrompt)
	case q.Shape != "" && !slices.Contains(media.Shapes, q.Shape):
		return a, errorf(http.StatusBadRequest, "This shape is not known | It is square, wide or tall. | Choose one of them, or leave it out. | raw: shape")
	case q.Seconds < 0 || q.Seconds > maxLong:
		return a, errorf(http.StatusBadRequest, "This length does not work | A video is up to %d seconds long. | Choose a shorter one, or leave it out. | raw: seconds", maxLong)
	case len(q.From) > maxFrom:
		return a, errorf(http.StatusBadRequest, "These are too many pictures | %d is the most to go by. | Take some out. | raw: from", maxFrom)
	case q.Kind == cell.JobImage && (q.First != "" || q.Last != ""):
		return a, errorf(http.StatusBadRequest, "Only a video starts and ends with a picture | A picture goes by the ones in from. | Put them there. | raw: first, last")
	}
	a = media.Ask{Prompt: q.Prompt, Shape: q.Shape, Seconds: q.Seconds, Silent: q.Silent}
	for _, ref := range q.From {
		f, err := s.pictureOf(ctx, who, ref)
		if err != nil {
			return a, err
		}
		a.From = append(a.From, f)
	}
	for ref, to := range map[string]**media.File{q.First: &a.First, q.Last: &a.Last} {
		if ref == "" {
			continue
		}
		f, err := s.pictureOf(ctx, who, ref)
		if err != nil {
			return a, err
		}
		*to = &f
	}
	if q.First != "" && q.First == q.Last {
		a.First, a.Last = cmp.Or(a.First, a.Last), cmp.Or(a.Last, a.First)
	}
	return a, nil
}

// pictureOf is the picture ref names: one made before for the same owner, a
// file sent to the agents by them, or a data: URL. Never an address, which the
// API would then open.
func (s *Server) pictureOf(ctx context.Context, who payer, ref string) (media.File, error) {
	var data []byte
	if rest, ok := strings.CutPrefix(ref, "data:"); ok {
		_, b64, _ := strings.Cut(rest, ";base64,")
		var err error
		if data, err = base64.StdEncoding.DecodeString(b64); err != nil {
			data = nil
		}
	} else {
		m, raw, err := s.Made.MadeOf(ctx, ref, true)
		if err != nil && !errors.Is(err, store.ErrNoMade) {
			return media.File{}, dbDown(err)
		}
		if err == nil && m.Owner == who.owner && m.State == store.MadeDone && m.Kind == cell.JobImage {
			data = raw
		}
	}
	kind := http.DetectContentType(data)
	if !slices.Contains([]string{"image/png", "image/jpeg", "image/webp"}, kind) {
		return media.File{}, errorf(http.StatusBadRequest, "This is no picture to go by | It takes PNG, JPEG or WebP, or a picture made here in the last week. | Send another one. | raw: %s", ref[:min(len(ref), 60)])
	}
	return media.File{Data: data, Type: kind}, nil
}

// priced is what a picture or film of x cost, in millionths of a US dollar:
// what the provider says, else by the price list, else a guess above most.
// made says that one came of it, or will: without, only what the provider
// says counts.
func (s *Server) priced(v cell.ModelsView, x jobModel, kind string, u media.Used, made bool) int64 {
	i := slices.IndexFunc(v.Providers, func(p cell.ProviderView) bool { return p.Name == x.Provider })
	if i >= 0 && v.Providers[i].Near() {
		return 0
	}
	micros := func(usd float64) int64 { return int64(math.Ceil(usd*1e6 - 1e-6)) }
	if u.Cost != nil && *u.Cost >= 0 && *u.Cost < 1e4 {
		return micros(*u.Cost)
	}
	tokens := u.Text + u.Pictures + u.Output
	if !made && tokens == 0 {
		return 0
	}
	if kind == cell.JobVideo {
		return micros(guessSecond * float64(cmp.Or(u.Seconds, usualSeconds)))
	}
	model := cell.ProviderModel(x.Model)
	var p modelprices.Price
	ok := false
	if l, err := modelprices.Get(); err == nil && i >= 0 {
		p, ok = modelprices.Of(l.At(v.Providers[i].Host()), model)
	}
	if !ok {
		p, ok = modelprices.Named(model)
	}
	if ok && p.Mode == modelprices.Pictures {
		if tokens > 0 && p.PictureOut > 0 {
			return micros((float64(u.Text)*p.Input + float64(u.Pictures)*cmp.Or(p.PictureIn, p.Input) + float64(u.Output)*p.PictureOut) / 1e6)
		}
		if p.Picture > 0 {
			return micros(p.Picture)
		}
	}
	return micros(guessPicture)
}

// begin keeps m as being made if who may have one more and has the money left
// for it: 402 or 429 otherwise.
func (s *Server) begin(ctx context.Context, who payer, m store.Made) error {
	// What is under way counts, since it is booked only once it is done. It is
	// looked at before the books, so one that ends meanwhile is in one of them.
	before, err := s.Made.Making(ctx)
	if err != nil {
		return dbDown(err)
	}
	before = append(before, s.sounds.all()...)
	b, err := s.budget(ctx)
	if err != nil {
		return err
	}
	sp, err := s.spent(ctx, b)
	if err != nil {
		return err
	}
	as, err := s.assistantsPay(ctx, b, who)
	if err != nil {
		return err
	}
	err = s.Made.StartMade(ctx, m, func(others []store.Made) error {
		n := 0
		for _, o := range others {
			n += btoi(o.Account == who.account && o.Agent == who.agent)
		}
		if n >= madeAtOnce {
			return &Error{Status: http.StatusTooManyRequests, Code: "media-busy", Msg: "Enough is being made already", Detail: "Four pictures or videos at a time is the most.",
				Next: []Step{{Text: "Try again once one of them is done."}}, Retry: 20 * time.Second}
		}
		for _, o := range before {
			if o.ID != m.ID && !slices.ContainsFunc(others, func(x store.Made) bool { return x.ID == o.ID }) {
				others = append(others, o)
			}
		}
		return mayPay(b, sp, as, who, m.Micros, others)
	})
	if e := (*Error)(nil); err != nil && !errors.As(err, &e) {
		return dbDown(err)
	}
	return err
}

// assistantsPay is what the assistants may spend and spent, where who is one.
func (s *Server) assistantsPay(ctx context.Context, b Budget, who payer) (assistantMoney, error) {
	if _, ok := cutAssistant(who.account); !ok {
		return assistantMoney{}, nil
	}
	return s.assistantSpend(ctx, b)
}

// mayPay refuses who has no money left for one that costs about micros beside
// the others under way.
func mayPay(b Budget, sp Spent, as assistantMoney, who payer, micros int64, others []store.Made) error {
	if micros <= 0 {
		return nil
	}
	p, _ := b.price(cell.MadePrefix)
	coming, own := p.cost(store.Tokens{Output: micros}), p.cost(store.Tokens{Output: micros})
	for _, m := range others {
		cost := p.cost(store.Tokens{Output: m.Micros})
		coming += cost
		if m.Account == who.account && m.Agent == who.agent {
			own += cost
		}
	}
	// Past it, not up to it: the last one of a month may use it up.
	past := func(spent, more, limit float64) bool { return limit > 0 && spent+more > limit+cent }
	limit, what := 0.0, ""
	next := Step{Text: "Raise the limit, or wait for the next month.", Operation: "setModelsBudget"}
	name := func(prefix string) string { return strings.TrimPrefix(who.account, prefix) }
	switch {
	case past(sp.All, coming, b.Monthly):
		limit, what = b.Monthly, "everything that uses AI"
	case who.agent != "" && past(sp.Agents[who.agent], own, b.Agents[who.agent]):
		limit, what = b.Agents[who.agent], "this agent"
	case strings.HasPrefix(who.account, cell.ClientPrefix) && past(sp.Keys[name(cell.ClientPrefix)], own, b.Keys[name(cell.ClientPrefix)]):
		limit, what = b.Keys[name(cell.ClientPrefix)], "this key"
	case strings.HasPrefix(who.account, cell.AppAccountPrefix) && past(sp.Apps[name(cell.AppAccountPrefix)], own, b.Apps[name(cell.AppAccountPrefix)]):
		limit, what = b.Apps[name(cell.AppAccountPrefix)], "this app"
	case strings.HasPrefix(who.account, cell.OwnAccountPrefix):
		person, _, _ := strings.Cut(name(cell.OwnAccountPrefix), "/")
		if b.OwnApps <= 0 || past(sp.People[person], own, b.OwnApps) {
			limit, what = b.OwnApps, "your own apps"
		}
	case strings.HasPrefix(who.account, cell.AssistantAccountPrefix):
		if person := name(cell.AssistantAccountPrefix); as.reached(person) || past(as.spent[person], own, as.limit[person]) {
			limit, what, next.Operation = as.limit[person], "your assistant", "updateMyAssistant"
		}
	}
	if what == "" && who.agent != "" && who.requester != "" {
		if gone := b.gone(sp, who.agent, who.requester); gone != nil {
			limit, what = gone.limit, "this department"
		}
	}
	if what == "" {
		return nil
	}
	return &Error{Status: http.StatusPaymentRequired, Code: "ai-budget", Msg: "The AI budget does not hold this any more", Detail: "This month's limit for " + what + " is " + amount(limit, b.Currency) + ".",
		Next: []Step{next}}
}

// MediaDoor is where apps and keys from outside ask for pictures and films, as
// the OpenAI API has it, on the port only the model gateway reaches: it checked
// the key and says whose it is (cell.AccountHeader).
func (s *Server) MediaDoor() http.Handler {
	mux := http.NewServeMux()
	handle := func(pattern string, f func(w http.ResponseWriter, r *http.Request, who payer) error) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			who, err := s.payerOf(r)
			if err == nil {
				err = f(w, r, who)
			}
			if err == nil {
				return
			}
			var e *Error
			if !errors.As(err, &e) {
				s.log().Error("a picture or video for an app", "error", err)
				e = errorf(http.StatusInternalServerError, "This did not work | The fault is on our side. | Try again in a minute.")
			}
			// The OpenAI error shape, which the apps' SDKs read.
			text := e.Msg + ". " + e.Detail
			if len(e.Next) > 0 {
				text += " " + e.Next[0].Text
			}
			writeJSON(w, e.Status, map[string]any{"error": map[string]string{"message": strings.TrimSpace(text), "type": "invalid_request_error", "code": codeOf(e)}})
		})
	}
	handle("POST /v1/images/generations", s.doorPicture)
	handle("POST /v1/images/edits", s.doorPicture)
	handle("POST /v1/videos", s.doorFilm)
	// What the gateway sends on where an admin named who listens or reads aloud
	// (E-1732).
	handle("POST "+cell.SoundPath+"/audio/transcriptions", s.doorHear)
	handle("POST "+cell.SoundPath+"/audio/speech", s.doorRead)
	handle("GET /v1/videos/{id}", func(w http.ResponseWriter, r *http.Request, who payer) error {
		m, _, err := s.doorMade(r, who, false)
		if err == nil {
			writeJSON(w, http.StatusOK, openAIFilm(m))
		}
		return err
	})
	handle("GET /v1/videos/{id}/content", func(w http.ResponseWriter, r *http.Request, who payer) error {
		m, data, err := s.doorMade(r, who, true)
		if err != nil {
			return err
		}
		return sendMade(w, m, data)
	})
	return mux
}

// payerOf is whose key asked, by what the gateway says: a person's own app
// counts with its person (E-492).
func (s *Server) payerOf(r *http.Request) (payer, error) {
	account := r.Header.Get(cell.AccountHeader)
	name, app := strings.CutPrefix(account, cell.AppAccountPrefix)
	if !app && !strings.HasPrefix(account, cell.ClientPrefix) {
		return payer{}, errorf(http.StatusForbidden, "This key makes no pictures or videos | It belongs to no app. | Use an app's key, or one for a program outside.")
	}
	who := payer{account: account, owner: account}
	if app {
		own, err := s.ownModelApps(r.Context())
		if err != nil {
			return payer{}, err
		}
		who.account = cmp.Or(own[name], account)
	}
	return who, nil
}

func (s *Server) doorMade(r *http.Request, who payer, whole bool) (store.Made, []byte, error) {
	if s.Made == nil {
		return store.Made{}, nil, errNoMade
	}
	m, data, err := s.Made.MadeOf(r.Context(), r.PathValue("id"), whole)
	if err != nil && !errors.Is(err, store.ErrNoMade) {
		return m, nil, dbDown(err)
	}
	if err != nil || m.Owner != who.owner || m.Kind != cell.JobVideo {
		return store.Made{}, nil, errNoMade
	}
	return m, data, nil
}

// doorAsk reads what an app's SDK sends: JSON, or a form with files.
func (s *Server) doorAsk(w http.ResponseWriter, r *http.Request, who payer, kind string) (q wish, n int, err error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxMadeIn)
	q.Kind = kind
	var in struct {
		Model   string `json:"model"`
		Prompt  string `json:"prompt"`
		Size    string `json:"size"`
		N       any    `json:"n"`
		Seconds any    `json:"seconds"`
		Images  []struct {
			URL string `json:"image_url"`
		} `json:"images"`
		Reference any `json:"input_reference"`
	}
	add := func(url string) {
		if url != "" {
			q.From = append(q.From, url)
		}
	}
	if t, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); t == "multipart/form-data" {
		if err := r.ParseMultipartForm(maxMadeIn); err != nil {
			return q, 0, errorf(http.StatusBadRequest, "This request does not read | It may be too large. | Send smaller pictures. | raw: %v", err)
		}
		defer func() { _ = r.MultipartForm.RemoveAll() }()
		in.Model, in.Prompt, in.Size, in.N, in.Seconds = r.FormValue("model"), r.FormValue("prompt"), r.FormValue("size"), r.FormValue("n"), r.FormValue("seconds")
		for _, field := range []string{"image", "image[]", "input_reference"} {
			for _, h := range r.MultipartForm.File[field] {
				f, err := h.Open()
				if err != nil {
					return q, 0, err
				}
				data, err := io.ReadAll(f)
				_ = f.Close()
				if err != nil {
					return q, 0, err
				}
				add("data:;base64," + base64.StdEncoding.EncodeToString(data))
			}
		}
	} else if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		return q, 0, errorf(http.StatusBadRequest, "This request does not read | It is too large, or not in the form this takes. | Send it as the OpenAI API takes it. | raw: %v", err)
	}
	for _, x := range in.Images {
		add(x.URL)
	}
	switch x := in.Reference.(type) {
	case string:
		add(x)
	case map[string]any:
		u, _ := x["image_url"].(string)
		add(u)
	}
	q.Prompt = in.Prompt
	if wide, tall, ok := strings.Cut(in.Size, "x"); ok {
		a, _ := strconv.Atoi(wide)
		b, _ := strconv.Atoi(tall)
		q.Shape = map[int]string{-1: media.Tall, 0: media.Square, 1: media.Wide}[cmp.Compare(a, b)]
	}
	q.Seconds, n = whole(in.Seconds), max(whole(in.N), 1)
	if n > madeAtOnce {
		return q, 0, errorf(http.StatusBadRequest, "These are too many at a time | %d is the most. | Ask for fewer. | raw: n", madeAtOnce)
	}
	// Only a key an admin made for a program outside names a provider's model;
	// an app gets who does the job, whatever name it was built with (E-230).
	if strings.HasPrefix(who.account, cell.ClientPrefix) && strings.Contains(in.Model, "/") {
		q.Model = in.Model
	}
	return q, n, nil
}

// whole is a number an SDK sends as one or as text.
func whole(v any) int {
	switch x := v.(type) {
	case float64:
		return int(max(min(x, 1e6), -1e6))
	case string:
		n, _ := strconv.Atoi(x)
		return n
	}
	return 0
}

func (s *Server) doorPicture(w http.ResponseWriter, r *http.Request, who payer) error {
	done, err := placeFor(r)
	if err != nil {
		return err
	}
	defer done()
	q, n, err := s.doorAsk(w, r, who, cell.JobImage)
	if err != nil {
		return err
	}
	out := []map[string]string{}
	for range n {
		// To the end: an app that hears nothing asks, and pays, again.
		m, err := s.have(r.Context(), who, q, pictureFor)
		if err == nil && m.State != store.MadeDone {
			err = notMade(m.Kind, m.Why, "")
		}
		if err != nil && len(out) > 0 {
			break // what there is, is paid for
		}
		if err != nil {
			return err
		}
		_, data, err := s.Made.MadeOf(r.Context(), m.ID, true)
		if err != nil {
			return dbDown(err)
		}
		out = append(out, map[string]string{"b64_json": base64.StdEncoding.EncodeToString(data)})
	}
	writeJSON(w, http.StatusOK, map[string]any{"created": s.now().Unix(), "data": out})
	return nil
}

func (s *Server) doorFilm(w http.ResponseWriter, r *http.Request, who payer) error {
	done, err := placeFor(r)
	if err != nil {
		return err
	}
	defer done()
	q, _, err := s.doorAsk(w, r, who, cell.JobVideo)
	if err != nil {
		return err
	}
	m, err := s.have(r.Context(), who, q, 0)
	if err != nil {
		return err
	}
	if m.State == store.MadeFailed {
		return notMade(m.Kind, m.Why, "")
	}
	writeJSON(w, http.StatusOK, openAIFilm(m))
	return nil
}

// openAIFilm is m as the OpenAI videos API tells a job.
func openAIFilm(m store.Made) map[string]any {
	v := map[string]any{"id": m.ID, "object": "video", "created_at": m.At.Unix(), "model": cell.ProviderModel(m.Model), "progress": 0,
		"status": map[string]string{store.MadeMaking: "in_progress", store.MadeDone: "completed", store.MadeFailed: "failed"}[m.State]}
	switch m.State {
	case store.MadeDone:
		v["progress"] = 100
	case store.MadeFailed:
		e := notMade(m.Kind, m.Why, "")
		v["error"] = map[string]string{"code": codeOf(e), "message": e.Msg + ". " + e.Detail}
	}
	return v
}

func (s *Server) pruneMade(ctx context.Context) error {
	if s.Made == nil {
		return nil
	}
	return s.Made.PruneMade(ctx, s.now())
}
