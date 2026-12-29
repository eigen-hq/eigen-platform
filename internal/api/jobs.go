package api

import (
	"cmp"
	"context"
	"encoding/json"
	"math/rand/v2"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Who does what of the cell's AI (E-1730): thinking, quick work, pictures and
// films. Whoever connects one provider is done: each job is done by what that
// provider can do, and what is said and read aloud stays with the cell's own
// models (E-1732). An admin may name the models of a job, in turn or shared.

// jobView is one job and who does it.
type jobView struct {
	Job string `json:"job"`
	// Automatic: nobody chose, so the providers do it in their order.
	Automatic bool `json:"automatic"`
	// Share: the models share the work by their weights; else each takes
	// over while the ones before it fail.
	Share  bool       `json:"share"`
	Models []jobModel `json:"models"`
	// Missing is why nobody does it, and Next what to do.
	Missing string `json:"missing,omitempty" said:"platform"`
	Next    string `json:"next,omitempty" said:"platform"`
}

type jobModel struct {
	Model string `json:"model"`
	// Provider is its provider's name in the cell; empty for a model the cell
	// runs itself.
	Provider string `json:"provider,omitempty"`
	Weight   int    `json:"weight,omitempty"`
	// Voice is who reads aloud, where somebody chose.
	Voice string `json:"voice,omitempty"`
}

// The lines of models that make good pictures and films, the best first
// (E-1731): of a provider with many, the newest of the first line it has does
// the job by itself. A list and no rule, since neither price nor age tells
// what a picture looks like; whoever wants another one names it.
var (
	drawers = []string{"nano-banana", "gpt-image", "flash-image", "seedream", "flux", "grok-imagine", "qwen-image", "mai-image", "stable-diffusion", "sdxl"}
	filmers = []string{"seedance", "happywan", "hailuo", "kling", "wan", "ltx", "hunyuanvideo"}
	// notFirst are models beside a line's own: for one step alone, or not
	// done yet.
	notFirst = regexp.MustCompile(`preview|upscale|edit|vector|avatar|background|panorama`)
	dayName  = regexp.MustCompile(`-(\d{4}-\d{2}-\d{2}|\d{8}|\d{6})$`)
)

// kindOf is what a model has to be for a job.
func kindOf(job string) string {
	return map[string]string{cell.JobImage: cell.ModelDraws, cell.JobVideo: cell.ModelFilms, cell.JobListen: cell.ModelHears, cell.JobSpeak: cell.ModelSpeaks}[job]
}

// pickMedia is the model of os that does job by itself, "" for none.
func pickMedia(job string, os []offer) string {
	lines := map[string][]string{cell.JobImage: drawers, cell.JobVideo: filmers}[job]
	var able []offer
	for _, o := range os {
		if o.Kind == kindOf(job) && !strings.Contains(o.Name, ":") && !dayName.MatchString(o.Name) {
			able = append(able, o)
		}
	}
	slices.SortFunc(able, func(a, b offer) int { return cmp.Or(cmp.Compare(b.created, a.created), cmp.Compare(b.Name, a.Name)) })
	for _, line := range lines {
		for _, o := range able {
			if name := strings.ToLower(o.Name); strings.Contains(name, line) && !notFirst.MatchString(name) {
				return o.Name
			}
		}
	}
	if len(able) > 0 {
		return able[0].Name
	}
	return ""
}

// whoDoes is who does each job now.
func (s *Server) whoDoes(ctx context.Context, v cell.ModelsView) ([]jobView, error) {
	told, err := s.offered(ctx, v)
	if err != nil {
		return nil, err
	}
	out := []jobView{}
	for _, job := range cell.Jobs {
		way, chosen := v.Ways[job]
		j := jobView{Job: job, Automatic: !chosen, Share: way.Share, Models: []jobModel{}}
		switch {
		case chosen:
			for _, x := range way.Models {
				j.Models = append(j.Models, jobModel{Model: x.Model, Provider: providerOf(x.Model), Weight: x.Weight, Voice: x.Voice})
			}
		case cell.OwnVoice(job) != "":
			if e := s.voiceAway(ctx, v, job); e != nil && !strings.HasSuffix(e.Code, "-starts") {
				j.Missing, j.Next = e.Msg+".", "Choose a model of your AI provider, or switch it on under Machines."
				break
			}
			j.Models = []jobModel{{Model: cell.OwnVoice(job)}}
		case cell.JobAlias(job) != "":
			for _, m := range v.Serving(job) {
				j.Models = append(j.Models, jobModel{Model: m, Provider: providerOf(m)})
			}
		default:
			for _, p := range v.Providers {
				if p.Provider != cell.ProviderOpenAI {
					continue
				}
				os, err := s.offers(p, told[p.Name].Models)
				if err != nil {
					return nil, err
				}
				if m := pickMedia(job, os); m != "" {
					j.Models = append(j.Models, jobModel{Model: p.Name + "/" + m, Provider: p.Name})
				}
			}
		}
		if len(j.Models) == 0 && j.Missing == "" {
			j.Missing, j.Next = missing(job, v)
		}
		out = append(out, j)
	}
	return out, nil
}

// providerOf is the provider in a model's gateway name.
func providerOf(model string) string {
	if p, _, ok := strings.Cut(model, "/"); ok && !strings.HasPrefix(model, cell.LocalModelPrefix) {
		return p
	}
	return ""
}

// missing is why nobody does job, and what helps.
func missing(job string, v cell.ModelsView) (why, next string) {
	switch job {
	case cell.JobImage:
		why, next = "None of your AI providers makes pictures.", "Connect OpenRouter or OpenAI. One key is enough."
	case cell.JobVideo:
		why, next = "None of your AI providers makes videos.", "Connect OpenRouter. One key is enough."
	default:
		return "No AI is connected yet.", "Connect a provider."
	}
	if len(v.Providers) == 0 {
		why = "No AI is connected yet."
	}
	return why, next
}

func (s *Server) getModelJobs(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	v, _, err := s.models(r.Context())
	if err != nil {
		return err
	}
	js, err := s.whoDoes(r.Context(), v)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, js)
	return nil
}

// setModelJob names who does a job; no models make it automatic again.
func (s *Server) setModelJob(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ctx, job := r.Context(), r.PathValue("job")
	if !slices.Contains(cell.Jobs, job) {
		return errorf(http.StatusNotFound, "There is no job of this name for AI | There are thinking, quick work, pictures, videos, listening and reading aloud. | See who does what (getModelJobs) | raw: %s", job)
	}
	var way cell.Way
	if err := readJSON(r, &way); err != nil {
		return err
	}
	if len(way.Models) < 2 {
		way.Share = false
	}
	before, version, err := s.models(ctx)
	if err != nil {
		return err
	}
	told, err := s.offered(ctx, before)
	if err != nil {
		return err
	}
	next := before.Settings()
	next.Ways = map[string]cell.Way{}
	for k, w := range before.Ways {
		next.Ways[k] = w
	}
	delete(next.Ways, job)
	data := map[string]any{cell.ModelsWay + job: nil}
	if len(way.Models) > 0 {
		for i := range way.Models {
			if !way.Share {
				way.Models[i].Weight = 0
			}
		}
		next.Ways[job] = way
		raw, err := json.Marshal(way)
		if err != nil {
			return err
		}
		data[cell.ModelsWay+job] = raw
	}
	if err := next.Check(); err != nil {
		return unfit(err)
	}
	b, err := s.budget(ctx)
	if err != nil {
		return err
	}
	priced := false
	for _, x := range way.Models {
		name, model, ok := strings.Cut(x.Model, "/")
		i := slices.IndexFunc(before.Providers, func(p cell.ProviderView) bool { return p.Name == name })
		if !ok || i < 0 {
			continue
		}
		if err := s.fits(job, before.Providers[i], told[name], model); err != nil {
			return err
		}
		// So that its cost counts from the first call (E-485).
		if cell.JobAlias(job) != "" {
			took, err := s.listPrices(ctx, before.Providers[i], &b, model)
			if err != nil {
				return err
			}
			priced = priced || took
		}
	}
	if priced {
		if err := s.saveBudget(ctx, b); err != nil {
			return err
		}
	}
	return s.writeModels(w, r, data, version, before, next)
}

// fits refuses a model that p's own list has not, or has for something else:
// every call would fail. A list that says nothing refuses nothing.
func (s *Server) fits(job string, p cell.ProviderView, told cell.Offered, model string) error {
	if len(told.Models) == 0 {
		return nil
	}
	os, err := s.offers(p, told.Models)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(os, func(o offer) bool { return o.Name == model })
	if i < 0 {
		return &Error{Status: http.StatusBadRequest, Code: "ai-model", Msg: "This model is not there", Detail: "The provider " + p.Name + " does not list it, or it ended.",
			Next: []Step{{Text: "Pick one it has.", Operation: "getOfferedModels"}}, Raw: model}
	}
	want := cmp.Or(kindOf(job), cell.ModelChats)
	if k := os[i].Kind; k != "" && k != want {
		return &Error{Status: http.StatusBadRequest, Code: "ai-model", Msg: "This model does not do that", Detail: map[string]string{
			cell.ModelDraws: "It makes pictures.", cell.ModelFilms: "It makes videos.", cell.ModelHears: "It writes down what is said.", cell.ModelSpeaks: "It reads aloud.", cell.ModelOther: "It does another job.", cell.ModelEmbeds: "It only helps to search.", cell.ModelChats: "It reads and writes text."}[k],
			Next: []Step{{Text: "Pick one for this job.", Operation: "getOfferedModels"}}, Raw: model + " is " + k + ", not " + want}
	}
	return nil
}

// inTurn is the order in which models are asked for one piece of work: as
// they stand, or, shared, one drawn by its weight first and then the others.
func (j jobView) inTurn() []jobModel {
	out := slices.Clone(j.Models)
	if !j.Share {
		return out
	}
	sum := 0
	for _, m := range out {
		sum += m.Weight
	}
	if sum <= 0 {
		return out
	}
	n := rand.IntN(sum)
	for i, m := range out {
		if n -= m.Weight; n < 0 {
			return append([]jobModel{m}, slices.Delete(out, i, i+1)...)
		}
	}
	return out
}
