package cell

import (
	"encoding/json"
	"slices"
	"strings"
)

// The jobs a company has for AI (E-1730). Each is done by itself, by
// whatever the providers set can do, until an admin names who does it.
const (
	JobThink = "think" // ModelAlias: finding causes, changing things, answering
	JobQuick = "quick" // FastAlias: titles, sorting
	JobImage = "image"
	JobVideo = "video"
	// What is said becomes text, and text is read aloud (E-1732): by the
	// cell's own models, so that no voice leaves it, until an admin names
	// others.
	JobListen = "listen"
	JobSpeak  = "speak"
)

// Jobs are all of them, as people read them.
var Jobs = []string{JobThink, JobQuick, JobImage, JobVideo, JobListen, JobSpeak}

// JobAlias is the name the model gateway answers a job under, "" for a job
// that the API does.
func JobAlias(job string) string {
	return map[string]string{JobThink: ModelAlias, JobQuick: FastAlias}[job]
}

// OwnVoice is the name of the cell's own model for a job with sound, "" for
// any other job.
func OwnVoice(job string) string {
	return map[string]string{JobListen: TranscriptionModel, JobSpeak: SpeechModel}[job]
}

// Outside tells whether a provider may do a job with sound: only where an
// admin named one.
func (v ModelsView) Outside(job string) bool {
	return slices.ContainsFunc(v.Ways[job].Models, func(x WayModel) bool { return x.Model != OwnVoice(job) })
}

// Spared tells whether an extra has nothing to do, since an admin named others
// for all of its job.
func Spared(ways map[string]Way, extra string) bool {
	job := map[string]string{VoiceInput: JobListen, ReadAloud: JobSpeak}[extra]
	w := ways[job]
	return len(w.Models) > 0 && !slices.ContainsFunc(w.Models, func(x WayModel) bool { return x.Model == OwnVoice(job) })
}

// Way is who does a job, where an admin chose (E-1730). None: automatic.
type Way struct {
	Models []WayModel `json:"models"`
	// Share splits the work by the weights; without it the first does it
	// all and the next ones take over in turn while the ones before fail.
	Share bool `json:"share,omitempty"`
}

// WayModel is a model by its gateway name, <provider>/<model> or
// cell-<name>, and its part of the work where it is shared.
type WayModel struct {
	Model  string `json:"model"`
	Weight int    `json:"weight,omitempty"`
	// Voice is who reads aloud, by the model's name for it; empty for its
	// first one.
	Voice string `json:"voice,omitempty"`
}

// ModelsWay starts the key of a job's Way in ModelSettings, as JSON.
const ModelsWay = "way."

const (
	maxWay    = 8
	maxWeight = 100
	maxVoice  = 100
)

// Check tells what is wrong with the way of job, or nil.
func (w Way) check(job string, m Models) error {
	if len(w.Models) > maxWay {
		return Unfit("These are too many models for one job | %d is the most. | Take some out.", maxWay)
	}
	seen := map[string]bool{}
	for _, x := range w.Models {
		if x.Voice != "" && (job != JobSpeak || len(x.Voice) > maxVoice) {
			return Unfit("This voice does not fit | Only a model that reads aloud has one, with a short name. | Leave it out. | raw: %s", x.Voice)
		}
		own := OwnVoice(job) != "" && x.Model == OwnVoice(job)
		if !own && !m.Names(x.Model) || JobAlias(job) == "" && strings.HasPrefix(x.Model, LocalModelPrefix) {
			return Unfit("There is no model of this name for the job | None of your providers has it. | Pick one from the list. | raw: %s for %s", x.Model, job)
		}
		if p, _, ok := strings.Cut(x.Model, "/"); ok && !own && JobAlias(job) == "" && m.Provider(p).Provider != ProviderOpenAI {
			return Unfit("%s does not do this job | It reads and writes text. | Pick a model of another provider.", p)
		}
		if seen[x.Model] {
			return Unfit("One model is there twice | Each does its part once. | Keep one of the two. | raw: %s", x.Model)
		}
		if w.Share && (x.Weight < 1 || x.Weight > maxWeight) {
			return Unfit("This part of the work does not fit | It is a whole number from 1 to %d. | Give it one of these. | raw: %s", maxWeight, x.Model)
		}
		seen[x.Model] = true
	}
	return nil
}

// readWays reads the ways out of ModelSettings' data; one that does not read
// is automatic.
func readWays(data map[string][]byte) map[string]Way {
	var out map[string]Way
	for _, job := range Jobs {
		var w Way
		if raw := data[ModelsWay+job]; len(raw) == 0 || json.Unmarshal(raw, &w) != nil || len(w.Models) == 0 {
			continue
		}
		if out == nil {
			out = map[string]Way{}
		}
		out[job] = w
	}
	return out
}

// PruneWays takes the models out of the ways that no provider has any more
// and tells which jobs it changed; a job left with none is automatic again.
func (m *Models) PruneWays(gone func(model string) bool) (changed []string) {
	ways := map[string]Way{}
	for _, job := range Jobs {
		w, ok := m.Ways[job]
		if !ok {
			continue
		}
		left := slices.DeleteFunc(slices.Clone(w.Models), func(x WayModel) bool {
			return x.Model != OwnVoice(job) && !m.Names(x.Model) || gone != nil && gone(x.Model)
		})
		if len(left) != len(w.Models) {
			changed = append(changed, job)
			w = Way{Models: left, Share: w.Share && len(left) > 1}
		}
		if len(left) > 0 {
			ways[job] = w
		}
	}
	m.Ways = nil
	if len(ways) > 0 {
		m.Ways = ways
	}
	return changed
}

// Serving are the gateway names of the models that answer the job an alias
// stands for, in turn: the ones an admin named, else each provider's.
func (v ModelsView) Serving(job string) []string {
	var out []string
	if w, ok := v.Ways[job]; ok {
		for _, x := range w.Models {
			out = append(out, x.Model)
		}
		return out
	}
	for _, p := range v.Providers {
		m := p.Model
		if job == JobQuick && p.Fast != "" {
			m = p.Fast
		}
		if p.Provider != ProviderCell {
			m = p.Name + "/" + m
		}
		out = append(out, m)
	}
	return out
}

// The media door (E-1731): pictures and films. The API does the job, since
// it knows who may spend what; the model gateway checks the caller's key,
// tells the API whose it is and passes on what the API asks a provider,
// with the provider's key, which stays there.
const (
	// MediaPort is the gateway's port for both.
	MediaPort = 3001
	// MediaURL is where apps ask for pictures and films: the OpenAI images
	// and videos API.
	MediaURL = "http://cell-models." + SystemNamespace + ".svc.cluster.local:3001/v1"
	// ProvidersURL and a provider's name is where the platform alone reaches
	// that provider's own API.
	ProvidersURL = "http://cell-models." + SystemNamespace + ".svc.cluster.local:3001/to/"
	// SoundPath is where the gateway sends an app's recordings and texts on
	// MediaHost where an admin named who does the job (E-1732).
	SoundPath = "/sound/v1"
	// MediaHost is the API's port only the gateway reaches, AccountHeader
	// who asks there: the gateway sets it over whatever a caller sent.
	MediaHost     = "cell-api." + SystemNamespace + ".svc.cluster.local:8081"
	AccountHeader = "X-Cell-Account"
	// MadePrefix starts the name of a picture's, a film's or a voice's model in what
	// the cell's AI spent: such a one costs an amount, not tokens. Each
	// millionth of a US dollar counts as one token written.
	MadePrefix = "made/"
)

// OpenRouter tells a provider that speaks OpenRouter's own API for pictures
// and films: no standard covers films, and it reaches many makers' models
// with one key. The one adapter of its kind (guardrail 9, internal/media).
func (p ProviderView) OpenRouter() bool {
	host := p.Host()
	return p.Provider == ProviderOpenAI && (host == "openrouter.ai" || strings.HasSuffix(host, ".openrouter.ai"))
}
