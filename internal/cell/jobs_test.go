package cell

import (
	"slices"
	"strings"
	"testing"
)

func TestWays(t *testing.T) {
	data := map[string][]byte{
		"order":           []byte("claude router"),
		"claude.provider": []byte("anthropic"), "claude.model": []byte("claude-sonnet-5-6"), "claude.fast": []byte("claude-haiku-5-5"),
		"router.provider": []byte("openai"), "router.baseUrl": []byte("https://openrouter.ai/api/v1"), "router.model": []byte("z/big"),
	}
	v := ReadModels(data).View()
	// Nobody chose: every provider in turn, as before there were jobs.
	if got := v.Serving(JobQuick); !slices.Equal(got, []string{"claude/claude-haiku-5-5", "router/z/big"}) {
		t.Errorf("automatic: %v", got)
	}
	if got := v.Answering(""); !slices.Equal(got, []string{"claude-sonnet-5-6", "z/big"}) {
		t.Errorf("answering: %v", got)
	}
	data[ModelsWay+JobThink] = []byte(`{"models":[{"model":"router/z/big","weight":70},{"model":"claude/claude-sonnet-5-6","weight":30}],"share":true}`)
	data[ModelsWay+JobImage] = []byte(`{"models":[{"model":"gone/x"},{"model":"router/draws"}]}`)
	data[ModelsWay+JobVideo] = []byte(`{"models":[{"model":"gone/x"}]}`)
	m := ReadModels(data)
	if err := m.Check(); err != nil {
		t.Fatal(err)
	}
	v = m.View()
	if v.Model != "router/z/big" || !slices.Equal(v.Answering(ModelAlias), []string{"z/big", "claude-sonnet-5-6"}) {
		t.Errorf("chosen: %s %v", v.Model, v.Answering(ModelAlias))
	}
	if got := v.Answering(FastAlias); !slices.Equal(got, []string{"claude-haiku-5-5", "z/big"}) {
		t.Errorf("the other job stays automatic: %v", got)
	}
	if w := m.Ways[JobImage]; len(w.Models) != 1 || m.Ways[JobVideo].Models != nil {
		t.Errorf("a provider that is gone: %+v", m.Ways)
	}
	// Without its provider a way is automatic again.
	m.Providers = m.Providers[:1]
	if changed := m.PruneWays(nil); !slices.Equal(changed, []string{JobThink, JobImage}) || len(m.Ways[JobThink].Models) != 1 || m.Ways[JobThink].Share {
		t.Errorf("pruned: %v %+v", changed, m.Ways)
	}
	for name, w := range map[string]Way{
		"no model":  {Models: []WayModel{{Model: "claude/claude-sonnet-5-6"}}},
		"no weight": {Models: []WayModel{{Model: "router/a"}}, Share: true},
		"twice":     {Models: []WayModel{{Model: "router/a"}, {Model: "router/a"}}},
		"home":      {Models: []WayModel{{Model: "cell-gemma"}}},
	} {
		m := ReadModels(data)
		m.Ways = map[string]Way{JobImage: w}
		if m.Check() == nil {
			t.Errorf("%s: taken", name)
		}
	}
	if !(ProviderView{Provider: ProviderOpenAI, BaseURL: "https://openrouter.ai/api/v1"}).OpenRouter() || (ProviderView{Provider: ProviderOpenAI, BaseURL: "https://notopenrouter.ai/v1"}).OpenRouter() {
		t.Error("which one is OpenRouter")
	}
	if strings.Contains(MediaURL, "%") {
		t.Error(MediaURL)
	}
}

// The cell's own model of a job with sound has nothing to do only where others
// were named for all of it (E-1732), and stays named when a provider goes.
func TestSpared(t *testing.T) {
	own, other := WayModel{Model: TranscriptionModel}, WayModel{Model: "one/whisper-1"}
	for i, c := range []struct {
		way             []WayModel
		spared, outside bool
	}{{nil, false, false}, {[]WayModel{own}, false, false}, {[]WayModel{other, own}, false, true}, {[]WayModel{other}, true, true}} {
		ways := map[string]Way{JobListen: {Models: c.way}}
		if Spared(ways, VoiceInput) != c.spared || Spared(ways, ReadAloud) || Spared(ways, MalwareScan) || (ModelsView{Ways: ways}).Outside(JobListen) != c.outside {
			t.Errorf("%d: %v", i, c.way)
		}
	}
	m := Models{Ways: map[string]Way{JobListen: {Models: []WayModel{other, own}}}}
	if m.PruneWays(nil); len(m.Ways[JobListen].Models) != 1 || m.Ways[JobListen].Models[0] != own {
		t.Errorf("after the provider went: %v", m.Ways)
	}
}
