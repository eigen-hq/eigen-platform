package api

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"math"
	"mime"
	"net/http"
	"os"
	"path"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/media"
	"github.com/eigen-hq/eigen-platform/internal/modelprices"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// Listening and reading aloud by a provider (E-1732). The cell's own models do
// both until an admin names others for it (setModelJob); the calls then go the
// way of pictures (E-1731): through the model gateway, which holds the key, in
// the one budget. Neither the sound nor the text is kept.

// What a second heard and a character read count at when nobody says what they
// cost, in US dollars: more than most (LiteLLM's and OpenRouter's lists of
// 2026-12).
const (
	guessHeard = 0.0002
	guessRead  = 0.00005
	// aMinute is about how many characters are read in one.
	aMinute = 900
)

// patience is how long a provider gets for about seconds of sound before the
// next one is asked.
var patience = func(seconds float64) time.Duration {
	return min(30*time.Second+time.Duration(seconds/4*float64(time.Second)), 4*time.Minute)
}

// soundsDue is what sounds under way will cost: they are booked only once they
// are done, and nobody may start more meanwhile than the budget holds.
type soundsDue struct {
	// turn has one at a time look at the books and be added.
	turn sync.Mutex
	mu   sync.Mutex
	due  map[string]store.Made
}

func (d *soundsDue) all() []store.Made {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Collect(maps.Values(d.due))
}

// add keeps m until done is called.
func (d *soundsDue) add(m store.Made) (done func()) {
	m.ID = rand.Text()
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.due == nil {
		d.due = map[string]store.Made{}
	}
	d.due[m.ID] = m
	return func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		delete(d.due, m.ID)
	}
}

// readings are the texts a provider reads at once: their sound is in memory
// until it is whole, and the API has little.
var readings = make(chan struct{}, 3)

// inTurnFor is who does a job with sound, in turn.
func (s *Server) inTurnFor(v cell.ModelsView, job string) []jobModel {
	w := v.Ways[job]
	j := jobView{Share: w.Share}
	for _, x := range w.Models {
		j.Models = append(j.Models, jobModel{Model: x.Model, Provider: providerOf(x.Model), Weight: x.Weight, Voice: x.Voice})
	}
	if len(j.Models) == 0 {
		return []jobModel{{Model: cell.OwnVoice(job)}}
	}
	return s.rests.last(j.inTurn(), s.now())
}

// voiceAway is why nobody does a job with sound now, nil where somebody does.
func (s *Server) voiceAway(ctx context.Context, v cell.ModelsView, job string) *Error {
	if v.Outside(job) {
		return nil
	}
	if job == cell.JobSpeak {
		return s.extraAway(ctx, cell.ReadAloud, "Reading aloud", "Until then, read the answer here.")
	}
	return s.extraAway(ctx, cell.VoiceInput, "Voice input", "Until then, type your question.")
}

// bySound has a job with sound done by the first who does it. own is the
// cell's own model; ask asks a provider's and tells what it took. chars and
// length are what it is about, for its price.
func (s *Server) bySound(ctx context.Context, v cell.ModelsView, who payer, job string, about media.Used, chars int, own func() error, ask func(ctx context.Context, p media.Provider, x jobModel, model string) (media.Used, error)) error {
	seconds := about.Length + float64(chars)*60/aMinute
	attempt := func(x jobModel) (media.Used, error) {
		ctx, cancel := context.WithTimeout(ctx, patience(seconds))
		defer cancel()
		return ask(ctx, s.mediaProvider(v, x), x, cell.ProviderModel(x.Model))
	}
	var last error
	for _, x := range s.inTurnFor(v, job) {
		if x.Model == cell.OwnVoice(job) {
			if last = own(); last == nil {
				return nil
			}
			continue
		}
		booked, err := s.maySound(ctx, who, s.soundCost(v, x, job, about, chars, true))
		if err != nil {
			last = err // the next one may be free
			continue
		}
		used, err := attempt(x)
		if err == nil {
			s.rests.note(x.Model, time.Time{})
			s.bookSound(ctx, v, who, x, job, used, chars, true, booked)
			return nil
		}
		why := media.Why(err)
		if used.Length <= 0 {
			used.Length = about.Length
		}
		s.bookSound(ctx, v, who, x, job, used, chars, media.Paid(why), booked)
		s.log().Warn("a provider did not do a job with sound", "job", job, "model", x.Model, "why", why, "error", err)
		last = noSound(job, why, err.Error())
		if errors.Is(ctx.Err(), context.Canceled) {
			break // whoever asked is gone
		}
		if why != media.Refused && why != media.NoModel && why != media.Empty {
			s.rests.note(x.Model, s.now().Add(awayFor))
		}
		if ctx.Err() != nil {
			break
		}
	}
	return last
}

// maySound refuses who has no money left for micros more, and else holds them
// until booked is called.
func (s *Server) maySound(ctx context.Context, who payer, micros int64) (booked func(), err error) {
	if micros <= 0 {
		return func() {}, nil
	}
	if s.Made == nil {
		return nil, errorf(http.StatusServiceUnavailable, "The AI is not ready yet | The cell is still starting. | Try again in a minute.")
	}
	s.sounds.turn.Lock()
	defer s.sounds.turn.Unlock()
	// Before the books, as begin does.
	others, err := s.Made.Making(ctx)
	if err != nil {
		return nil, dbDown(err)
	}
	others = append(others, s.sounds.all()...)
	b, err := s.budget(ctx)
	if err != nil {
		return nil, err
	}
	sp, err := s.spent(ctx, b)
	if err != nil {
		return nil, err
	}
	as, err := s.assistantsPay(ctx, b, who)
	if err != nil {
		return nil, err
	}
	if err := mayPay(b, sp, as, who, micros, others); err != nil {
		return nil, err
	}
	return s.sounds.add(store.Made{Account: who.account, Agent: who.agent, Micros: micros}), nil
}

// bookSound books what x took, once its price is known, and then calls booked.
func (s *Server) bookSound(ctx context.Context, v cell.ModelsView, who payer, x jobModel, job string, u media.Used, chars int, done bool, booked func()) {
	ctx = context.WithoutCancel(ctx)
	book := func() {
		defer booked()
		micros := s.soundCost(v, x, job, u, chars, done)
		if micros <= 0 || s.Made == nil {
			return
		}
		if err := s.Made.Book(ctx, store.Made{Account: who.account, Agent: who.agent, Task: who.task, Requester: who.requester, Micros: micros}, cell.MadePrefix+cell.ProviderModel(x.Model)); err != nil {
			s.log().Error("what a job with sound cost is not booked", "model", x.Model, "error", err)
			return
		}
		s.warnLater(ctx)
	}
	if u.Later == "" {
		book()
		return
	}
	s.mediaWork.Go(func() {
		u.Cost = s.mediaProvider(v, x).CostOf(ctx, u.Later)
		book()
	})
}

// soundCost is what x costs for it, in millionths of a US dollar: what the
// provider says, else by the lists, else a guess above most. done says that it
// did the job, or will.
func (s *Server) soundCost(v cell.ModelsView, x jobModel, job string, u media.Used, chars int, done bool) int64 {
	i := slices.IndexFunc(v.Providers, func(p cell.ProviderView) bool { return p.Name == x.Provider })
	if i >= 0 && v.Providers[i].Near() {
		return 0
	}
	micros := func(usd float64) int64 { return int64(math.Ceil(usd*1e6 - 1e-6)) }
	if u.Cost != nil && *u.Cost >= 0 && *u.Cost < 1e4 {
		return micros(*u.Cost)
	}
	if !done {
		return 0
	}
	var p modelprices.Price
	if l, err := modelprices.Get(); err == nil && i >= 0 {
		p, _ = modelprices.Of(l.At(v.Providers[i].Host()), cell.ProviderModel(x.Model))
	}
	if job == cell.JobListen {
		return micros(cmp.Or(p.Second, guessHeard) * u.Length)
	}
	if p.Character == 0 && p.Second > 0 && u.Length > 0 {
		return micros(p.Second * u.Length)
	}
	return micros(cmp.Or(p.Character, guessRead) * float64(chars))
}

// noSound says why nothing was heard or read.
func noSound(job, why, raw string) *Error {
	e := notMade("", why, raw)
	e.Msg = "I could not turn this into words"
	again := "Say it again, or type it."
	if job == cell.JobSpeak {
		e.Msg, again = "I could not read this aloud", "Try again, or read it here."
	}
	switch why {
	case media.Refused:
		e.Status, e.Detail, e.Next = http.StatusBadGateway, "The AI model does not take it.", []Step{{Text: "Choose another model under AI.", Operation: "getModelJobs"}}
	case media.Empty:
		e.Detail, e.Next = "The AI model gave an empty answer.", []Step{{Text: again}}
	case media.TooLarge:
		e.Detail, e.Next = "It is longer than your cell takes.", []Step{{Text: "Take a shorter part."}}
	case media.NoCredit, media.NoKey, media.NoModel:
	default:
		e.Next = []Step{{Text: "Try again in a few minutes."}}
	}
	return e
}

// hear writes rec down, a recording of format.
func (s *Server) hear(ctx context.Context, v cell.ModelsView, who payer, rec []byte, format string, timed bool) (h media.Heard, err error) {
	err = s.bySound(ctx, v, who, cell.JobListen, media.Used{Length: media.LengthOf(rec)}, 0, func() (err error) {
		if e := s.extraAway(ctx, cell.VoiceInput, "Voice input", "Until then, type your question."); e != nil {
			return e
		}
		h, err = s.hearHere(ctx, rec, format)
		return err
	}, func(ctx context.Context, p media.Provider, _ jobModel, model string) (u media.Used, err error) {
		h, u, err = p.Hear(ctx, model, rec, format, timed)
		return u, err
	})
	return h, err
}

// read reads text aloud as WAV. asked is the voice an app wants.
func (s *Server) read(ctx context.Context, v cell.ModelsView, who payer, text, asked string) (sound io.ReadSeekCloser, err error) {
	told, err := s.offered(ctx, v)
	if err != nil {
		return nil, err
	}
	if v.Outside(cell.JobSpeak) {
		select {
		case readings <- struct{}{}:
			defer func() { <-readings }()
		case <-ctx.Done():
			return nil, noSound(cell.JobSpeak, media.Late, ctx.Err().Error())
		}
	}
	err = s.bySound(ctx, v, who, cell.JobSpeak, media.Used{}, utf8.RuneCountInString(text), func() error {
		if e := s.extraAway(ctx, cell.ReadAloud, "Reading aloud", "Until then, read the answer here."); e != nil {
			return e
		}
		wav, err := synthesize(ctx, cmp.Or(s.TTS, cell.TTSAddr), text, ownVoice(asked, text))
		if err != nil {
			return upstream(http.StatusBadGateway, err, "The voice did not answer")
		}
		sound = wav
		return nil
	}, func(ctx context.Context, p media.Provider, x jobModel, model string) (media.Used, error) {
		var voices []string
		if ms := told[x.Provider].Models; len(ms) > 0 {
			if i := slices.IndexFunc(ms, func(m cell.OfferedModel) bool { return m.Name == model }); i >= 0 {
				voices = ms[i].Voices
			}
		}
		wav, u, err := p.Say(ctx, model, voiceOf(x.Voice, asked, voices), text)
		if err != nil {
			return u, err
		}
		if sound, err = onDisk(wav); err != nil {
			s.log().Error("a sound is not kept until it is heard", "error", err)
			return u, &media.Error{Why: media.Empty, Said: err.Error()}
		}
		return u, nil
	})
	return sound, err
}

// onDisk has b in a file that is gone once it is closed: whoever listens takes
// it as slowly as they like.
func onDisk(b []byte) (_ io.ReadSeekCloser, err error) {
	f, err := os.CreateTemp("", "speech-*.wav")
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = f.Close()
		}
	}()
	if err := os.Remove(f.Name()); err != nil {
		return nil, err
	}
	if _, err := f.Write(b); err != nil {
		return nil, err
	}
	_, err = f.Seek(0, io.SeekStart)
	return f, err
}

// voiceOf is who reads: the voice an app asks for if the model has it, the one
// an admin chose, the model's first, or the one every server of the OpenAI
// speech API knows.
func voiceOf(chosen, asked string, has []string) string {
	if slices.Contains(has, asked) {
		return asked
	}
	if asked == voiceGerman || asked == voiceEnglish || len(has) > 0 {
		asked = "" // the cell's own, or none of this model's
	}
	if len(has) > 0 {
		asked = has[0]
	}
	return cmp.Or(chosen, asked, "alloy")
}

// doorRead reads aloud for an app, as the OpenAI speech API has it.
func (s *Server) doorRead(w http.ResponseWriter, r *http.Request, who payer) error {
	text, voice, bad := speechAsk(r)
	if bad != nil {
		return bad
	}
	v, _, err := s.models(r.Context())
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(r.Context(), speakFor)
	defer cancel()
	wav, err := s.read(ctx, v, who, text, voice)
	if err != nil {
		return err
	}
	sendWAV(w, wav)
	return nil
}

// doorHear writes down a recording for an app, as the OpenAI transcription API
// has it.
func (s *Server) doorHear(w http.ResponseWriter, r *http.Request, who payer) error {
	done, err := placeFor(r)
	if err != nil {
		return err
	}
	defer done()
	r.Body = http.MaxBytesReader(w, r.Body, maxRecording+1<<20)
	if err := r.ParseMultipartForm(maxRecording + 1<<20); err != nil {
		if errors.As(err, new(*http.MaxBytesError)) {
			return tooLong()
		}
		return errorf(http.StatusBadRequest, "The recording did not arrive | It comes in a form, as the field file. | Send it again. | raw: %v", err)
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	answer := cmp.Or(r.FormValue("response_format"), "json")
	if !slices.Contains([]string{"json", "verbose_json", "text"}, answer) {
		return errorf(http.StatusBadRequest, "The words come in no such form | There are json, verbose_json and text. | Choose one of them. | raw: response_format %q", answer)
	}
	f, head, err := r.FormFile("file")
	if err != nil {
		return errorf(http.StatusBadRequest, "There is no recording in this | It comes in a form, as the field file. | Send it again. | raw: %v", err)
	}
	defer func() { _ = f.Close() }()
	rec, err := io.ReadAll(f)
	if err != nil {
		return err
	}
	if len(rec) == 0 {
		return heardNothing()
	}
	format := strings.ToLower(strings.TrimPrefix(path.Ext(head.Filename), "."))
	if format == "" {
		kind, _, _ := mime.ParseMediaType(head.Header.Get("Content-Type"))
		_, format, _ = strings.Cut(kind, "/")
	}
	v, _, err := s.models(r.Context())
	if err != nil {
		return err
	}
	h, err := s.hear(r.Context(), v, who, rec, cmp.Or(format, "wav"), answer == "verbose_json")
	if err != nil {
		return err
	}
	switch answer {
	case "text":
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, h.Text+"\n")
	case "json":
		writeJSON(w, http.StatusOK, map[string]string{"text": h.Text})
	default:
		writeJSON(w, http.StatusOK, map[string]any{"task": "transcribe", "text": h.Text, "duration": media.LengthOf(rec), "segments": h.Segments})
	}
	return nil
}

// speechAsk reads an OpenAI speech request: the text and the voice it names.
func speechAsk(r *http.Request) (text, voice string, bad *Error) {
	var in struct {
		Input          string   `json:"input"`
		Voice          any      `json:"voice"`
		ResponseFormat string   `json:"response_format"`
		Speed          *float64 `json:"speed"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&in); err != nil {
		return "", "", errorf(http.StatusBadRequest, "request body: %v", err)
	}
	text = strings.TrimSpace(in.Input)
	switch {
	case text == "":
		return "", "", errorf(http.StatusBadRequest, "Nothing is written yet | I need a few words to start. | Tell me what this is about.")
	case utf8.RuneCountInString(text) > maxSpeech:
		return "", "", errorf(http.StatusRequestEntityTooLarge, "input has more than %d characters", maxSpeech)
	case in.ResponseFormat != "" && in.ResponseFormat != "wav":
		return "", "", errorf(http.StatusBadRequest, "response_format %q: the cell's voice gives wav only", in.ResponseFormat)
	case in.Speed != nil && *in.Speed != 1:
		return "", "", errorf(http.StatusBadRequest, "speed: the cell's voice reads at speed 1 only")
	}
	voice, _ = in.Voice.(string)
	return text, voice, nil
}
