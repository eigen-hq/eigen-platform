package api

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/modelprices"
)

// offer is a model a provider has (E-483): what its own list says of it,
// completed from the price list of this release.
type offer struct {
	Name string `json:"name"`
	// Kind is chat, embedding, image, video, transcription, speech, other or, where nothing says, empty.
	Kind string `json:"kind"`
	// Input and Output are US dollars per million tokens.
	Input  *float64 `json:"input,omitempty"`
	Output *float64 `json:"output,omitempty"`
	// Picture is what a usual picture costs, in US dollars, where the price
	// list says it (E-1731).
	Picture *float64 `json:"picture,omitempty"`
	// Minute is about what a minute of sound costs that a model hears or
	// speaks, in US dollars (E-1732), and Voices who reads.
	Minute *float64 `json:"minute,omitempty"`
	Voices []string `json:"voices,omitempty"`

	created           int64
	tools             bool
	second, character float64
}

// offeredView is what a provider has for an admin who sets its models, and
// which two the platform suggests; empty where it knows none to suggest.
type offeredView struct {
	Name    string  `json:"name"`
	Problem string  `json:"problem,omitempty"`
	Models  []offer `json:"models"`
	Usual   string  `json:"usual,omitempty"`
	Fast    string  `json:"fast,omitempty"`
	// Image and Video are its models that make pictures and films unless an
	// admin names others (E-1730).
	Image string `json:"image,omitempty"`
	Video string `json:"video,omitempty"`
}

// offered is what the operator told of each provider in v, by its name; one
// it has not asked yet, or at another address, is missing.
func (s *Server) offered(ctx context.Context, v cell.ModelsView) (map[string]cell.Offered, error) {
	var cm corev1.ConfigMap
	if err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.ModelsOffered}, &cm); client.IgnoreNotFound(err) != nil {
		return nil, err
	}
	out := map[string]cell.Offered{}
	for _, p := range v.Providers {
		var o cell.Offered
		if cm.Data[p.Name] == "" {
			continue
		}
		if err := json.Unmarshal([]byte(cm.Data[p.Name]), &o); err != nil {
			return nil, fmt.Errorf("ConfigMap %s, %s: %w", cell.ModelsOffered, p.Name, err)
		}
		if o.From == p.From() {
			out[p.Name] = o
		}
	}
	return out, nil
}

// offers completes what p listed. Models the price list knows to have
// ended are out.
func (s *Server) offers(p cell.ProviderView, ms []cell.OfferedModel) ([]offer, error) {
	l, err := modelprices.Get()
	if err != nil {
		return nil, err
	}
	prices, today := l.At(p.Host()), s.now().UTC().Format("2006-01-02")
	var out []offer
	for _, m := range ms {
		o := offer{Name: m.Name, Kind: m.Kind, Input: m.Input, Output: m.Output, created: m.Created, tools: m.Tools}
		if listed, ok := modelprices.Of(prices, m.Name); ok {
			if listed.Until != "" && listed.Until < today {
				continue
			}
			o.Kind, o.tools = cmp.Or(o.Kind, listed.Mode, cell.ModelChats), o.tools || listed.Tools
			o.second, o.character = listed.Second, listed.Character
			if listed.Mode == modelprices.Hears || listed.Mode == modelprices.Speaks {
				// By the minute, below.
			} else if listed.Mode == modelprices.Pictures {
				if listed.Picture > 0 {
					o.Picture = &listed.Picture
				}
			} else if o.Input == nil || o.Output == nil {
				o.Input, o.Output = &listed.Input, &listed.Output
			}
		}
		// No list says it of a server of the company's own.
		if o.Kind == "" {
			o.Kind = kindByName(strings.ToLower(m.Name))
		}
		o.Voices = m.Voices
		switch o.Kind {
		case cell.ModelHears, cell.ModelSpeaks:
			// Those that write along over an open line answer no recording.
			if along.MatchString(m.Name) {
				o.Kind = cell.ModelOther
			} else {
				o.Minute = minute(o, m)
			}
			o.Input, o.Output = nil, nil
		// What a picture or film costs is not in its price per token.
		case cell.ModelDraws, cell.ModelFilms:
			o.Input, o.Output = nil, nil
		}
		out = append(out, o)
	}
	return out, nil
}

// along are the names of the models that listen over an open line.
var along = regexp.MustCompile(`realtime|streaming|-live\b`)

// minute is about what a minute of sound costs with a model that hears or
// speaks, nil where nothing says it in a unit one can count.
func minute(o offer, m cell.OfferedModel) *float64 {
	usd := 60 * o.second
	if o.Kind == cell.ModelSpeaks && o.character > 0 {
		usd = aMinute * o.character
	}
	// OpenRouter says it in the field of a token: a second or a character.
	if usd == 0 && m.Input != nil && *m.Input > 0 && *m.Input < 1000 && (m.Output == nil || *m.Output == 0) {
		usd = *m.Input / 1e6 * map[bool]float64{true: aMinute, false: 60}[o.Kind == cell.ModelSpeaks]
	}
	if usd == 0 {
		return nil
	}
	return &usd
}

// kindByName is what a model is for by its name, where nothing else says it:
// a model newer than the price list, or on a server of the company's own.
func kindByName(name string) string {
	for _, k := range []struct{ part, kind string }{
		{"embed", cell.ModelEmbeds}, {"gpt-image", cell.ModelDraws}, {"stable-diffusion", cell.ModelDraws}, {"sdxl", cell.ModelDraws}, {"qwen-image", cell.ModelDraws}, {"z-image", cell.ModelDraws}, {"flux", cell.ModelDraws},
		{"wan2", cell.ModelFilms}, {"wan-2", cell.ModelFilms}, {"ltx-", cell.ModelFilms}, {"hunyuanvideo", cell.ModelFilms},
		{"whisper", cell.ModelHears}, {"transcribe", cell.ModelHears}, {"parakeet", cell.ModelHears}, {"-asr", cell.ModelHears},
		{"tts", cell.ModelSpeaks}, {"kokoro", cell.ModelSpeaks}, {"orpheus", cell.ModelSpeaks}, {"piper", cell.ModelSpeaks}, {"chatterbox", cell.ModelSpeaks},
	} {
		if strings.Contains(name, k.part) {
			return k.kind
		}
	}
	return ""
}

// What a usual model costs at most and, if the provider has any as dear, at
// least, in US dollars per million tokens it writes: above are the few for
// the hardest work, below the small ones. A fast one is below that and
// costs at most a share of the usual one. Read off the price lists of
// 2026-12; only a suggestion hangs on it, which an admin sees with its
// price before they take it.
const (
	usualMost, usualLeast = 30, 5
	fastShare             = 0.25
)

// nextVersion is what follows a model's name in that of its next version:
// 5 in claude-sonnet-5-5 after claude-sonnet-5, and no date.
var nextVersion = regexp.MustCompile(`^\d{1,2}(-|$)`)

// suggest names the usual and the fast model of a provider that has os: the
// newest of each price range that calls tools. A usual one an admin chose
// stays, and the fast one is of the same maker. Nothing here knows a
// model's name (guardrail 9).
func suggest(os []offer, usual string) (string, string) {
	var able []offer
	makers := map[string]bool{}
	for _, o := range os {
		if o.Kind != cell.ModelChats || !o.tools || o.Input == nil || o.Output == nil || *o.Output <= 0 || strings.Contains(o.Name, ":") {
			continue
		}
		// A date, a trade or a surcharge on top of another one there is no
		// other model; a cheaper one is, and so is its next version.
		if slices.ContainsFunc(os, func(b offer) bool {
			rest, ok := strings.CutPrefix(o.Name, b.Name+"-")
			return ok && !nextVersion.MatchString(rest) && b.Output != nil && *o.Output >= *b.Output
		}) && o.Name != usual {
			continue
		}
		able = append(able, o)
		makers[maker(o.Name)] = true
	}
	newest := func(a, b offer) int {
		return cmp.Or(cmp.Compare(b.created, a.created), cmp.Compare(*b.Output, *a.Output), cmp.Compare(a.Name, b.Name))
	}
	slices.SortFunc(able, newest)
	// A provider of many makers' models says nothing about which to take.
	if usual == "" && len(makers) == 1 {
		dearest := 0.0
		for _, o := range able {
			if *o.Output <= usualMost {
				dearest = max(dearest, *o.Output)
			}
		}
		least := min(usualLeast, dearest/2)
		if i := slices.IndexFunc(able, func(o offer) bool { return *o.Output <= usualMost && *o.Output >= least }); i >= 0 {
			usual = able[i].Name
		}
	}
	i := slices.IndexFunc(os, func(o offer) bool { return o.Name == usual && o.Output != nil })
	if i < 0 {
		return usual, ""
	}
	for _, o := range able {
		if maker(o.Name) == maker(usual) && *o.Output < usualLeast && *o.Output <= fastShare**os[i].Output {
			return usual, o.Name
		}
	}
	return usual, ""
}

// maker is the part of a model's name before its last slash, as providers
// of many makers' models write it.
func maker(name string) string {
	i := strings.LastIndex(name, "/")
	return name[:i+1]
}

func (s *Server) offeredView(p cell.ProviderView, o cell.Offered) (offeredView, error) {
	v := offeredView{Name: p.Name, Problem: o.Problem}
	var err error
	if v.Models, err = s.offers(p, o.Models); err != nil {
		return v, err
	}
	if v.Models == nil {
		v.Models = []offer{}
	}
	// Of several that would do, Anthropic's is the one a cell without a
	// choice works with (E-778), whichever came out last.
	usual := p.Model
	if usual == "" && p.Provider == cell.ProviderAnthropic && slices.ContainsFunc(v.Models, func(o offer) bool { return o.Name == cell.DefaultModel }) {
		usual = cell.DefaultModel
	}
	v.Usual, v.Fast = suggest(v.Models, usual)
	if p.Provider == cell.ProviderOpenAI {
		v.Image, v.Video = pickMedia(cell.JobImage, v.Models), pickMedia(cell.JobVideo, v.Models)
	}
	return v, nil
}

// getOffered tells what each provider set has, from the operator's daily
// look at its list.
func (s *Server) getOffered(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	v, _, err := s.models(r.Context())
	if err != nil {
		return err
	}
	told, err := s.offered(r.Context(), v)
	if err != nil {
		return err
	}
	out := []offeredView{}
	for _, p := range v.Providers {
		if o, ok := told[p.Name]; ok {
			one, err := s.offeredView(p, o)
			if err != nil {
				return err
			}
			out = append(out, one)
		}
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// askOffered asks a provider for its models with the key an admin just
// typed, which is kept nowhere. Without one, a provider that is set
// answers from what the operator read last.
func (s *Server) askOffered(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var req modelsRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	// Which model it is to be is what this answers.
	chosen := req.Model
	req.Model, req.Fast = cmp.Or(req.Model, "any"), ""
	p, err := req.provider()
	if err != nil {
		return err
	}
	if p.Provider == cell.ProviderCell {
		return errorf(http.StatusBadRequest, "provider: the cell's own model has no list")
	}
	view := cell.ProviderView{Name: p.Name, Provider: p.Provider, BaseURL: p.BaseURL, Model: chosen}
	var o cell.Offered
	known := false
	if p.APIKey == "" {
		told, err := s.offered(r.Context(), cell.ModelsView{Providers: []cell.ProviderView{view}})
		if err != nil {
			return err
		}
		o, known = told[p.Name]
	}
	if !known {
		if o.Models, err = s.listModels(r.Context(), p); err != nil {
			return providerSaidNo(p, "", err)
		}
	}
	v, err := s.offeredView(view, o)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

func (s *Server) listModels(ctx context.Context, p cell.ModelProvider) ([]cell.OfferedModel, error) {
	if s.ListModels != nil {
		return s.ListModels(ctx, p)
	}
	return p.List(ctx)
}

// embedders are the models of os that make vectors, the cheapest first: a
// search needs no big one. A free one is out, since it is often paid with
// what it reads, and so is a variant (name:variant) of one that is there,
// such as one that answers tomorrow.
func embedders(os []offer) []offer {
	var out []offer
	for _, o := range os {
		base, _, variant := strings.Cut(o.Name, ":")
		if variant && slices.ContainsFunc(os, func(x offer) bool { return x.Name == base }) {
			continue
		}
		if o.Kind == cell.ModelEmbeds && (o.Input == nil || *o.Input > 0) {
			out = append(out, o)
		}
	}
	slices.SortStableFunc(out, func(a, b offer) int {
		switch {
		case a.Input == nil || b.Input == nil:
			if c := cmp.Compare(btoi(a.Input == nil), btoi(b.Input == nil)); c != 0 {
				return c
			}
		case *a.Input != *b.Input:
			return cmp.Compare(*a.Input, *b.Input)
		}
		return cmp.Or(cmp.Compare(b.created, a.created), cmp.Compare(len(a.Name), len(b.Name)))
	})
	return out
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// takePrice gives the budget the list's price of a model an admin just
// chose, so its cost counts from the first call (E-169), in the budget's
// currency (E-935). A price an admin set stays; a server of their own costs
// nothing per token.
func (s *Server) takePrice(ctx context.Context, p cell.ProviderView, model string, b *Budget) (changed bool, err error) {
	if _, ok := b.price(model); ok {
		return false, nil
	}
	if b.Prices == nil {
		b.Prices = map[string]Price{}
	}
	if p.Near() {
		b.Prices[model] = Price{}
		return true, nil
	}
	told, err := s.offered(ctx, cell.ModelsView{Providers: []cell.ProviderView{p}})
	if err != nil {
		return false, err
	}
	// A model the provider does not list may still be in the price list.
	ms := told[p.Name].Models
	if !slices.ContainsFunc(ms, func(m cell.OfferedModel) bool { return m.Name == model }) {
		ms = append(ms, cell.OfferedModel{Name: model})
	}
	os, err := s.offers(p, ms)
	if err != nil {
		return false, err
	}
	i := slices.IndexFunc(os, func(o offer) bool { return o.Name == model && o.Input != nil && o.Output != nil })
	if i < 0 {
		return false, nil
	}
	l := modelprices.Price{Input: *os[i].Input, Output: *os[i].Output}.In(b.Currency)
	b.Prices[model] = Price{Input: l.Input, Output: l.Output}
	return true, nil
}
