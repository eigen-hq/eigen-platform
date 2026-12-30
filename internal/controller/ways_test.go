package controller

import (
	"strings"
	"testing"

	"sigs.k8s.io/yaml"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

func waysModels(base func(string) string) cell.Models {
	return cell.Models{
		Providers: []cell.ModelProvider{
			{Name: "one", Provider: cell.ProviderOpenAI, BaseURL: base("one"), Model: "m1", APIKey: "key-one"},
			{Name: "two", Provider: cell.ProviderOpenAI, BaseURL: base("two"), Model: "m2"},
			{Name: "claude", Provider: cell.ProviderAnthropic, Model: "claude-sonnet-5-6", APIKey: "key-claude"},
		},
		Ways: map[string]cell.Way{
			cell.JobThink: {Share: true, Models: []cell.WayModel{{Model: "one/big", Weight: 70}, {Model: "two/large", Weight: 30}}},
			cell.JobQuick: {Models: []cell.WayModel{{Model: "two/small"}}},
		},
	}
}

// Work an admin shares goes to each model by its weight and, while one fails,
// to the others (E-1730); pictures and films have a port of their own, where
// only the platform reaches a provider (E-1731).
func TestModelsConfigWays(t *testing.T) {
	m := waysModels(func(n string) string { return "https://" + n + ".example.com/api/v1" })
	keys := []modelsKey{{account: "cell-api", key: []byte("p")}, {account: "app-wiki", key: []byte("w"), app: "wiki"}}
	raw, err := modelsConfig(m, keys, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	type target struct {
		Model            string
		Priority, Weight int
	}
	var conf struct {
		LLM struct {
			VirtualModels []struct {
				Name    string
				Routing struct{ Failover, Weighted *struct{ Targets []target } }
			} `json:"virtualModels"`
		} `json:"llm"`
		Routes []struct {
			Matches  []struct{ Path struct{ PathPrefix string } }
			Policies struct {
				Authorization struct{ Rules []struct{ Allow string } }
				URLRewrite    struct{ Path struct{ Prefix string } }
			}
			Backends []struct {
				Host     string
				Policies struct{ BackendAuth struct{ Key string } }
			}
		}
	}
	if err := yaml.Unmarshal(raw, &conf); err != nil {
		t.Fatal(err)
	}
	got := map[string][]target{}
	for _, v := range conf.LLM.VirtualModels {
		if v.Routing.Weighted != nil {
			got[v.Name] = v.Routing.Weighted.Targets
		} else {
			got[v.Name] = v.Routing.Failover.Targets
		}
	}
	for name, want := range map[string][]target{
		"default":        {{"default:part-1", 0, 70}, {"default:part-2", 0, 30}},
		"default:part-1": {{"default:one/big", 0, 0}, {"default:two/large", 1, 0}},
		"default:part-2": {{"default:two/large", 0, 0}, {"default:one/big", 1, 0}},
		"fast":           {{"fast:two/small", 0, 0}},
	} {
		if len(got[name]) != len(want) {
			t.Fatalf("%s: %+v", name, got[name])
		}
		for i := range want {
			if got[name][i] != want[i] {
				t.Errorf("%s: %+v, want %+v", name, got[name], want)
			}
		}
	}
	if len(conf.Routes) != 3 {
		t.Fatalf("routes: %+v", conf.Routes)
	}
	one, api := conf.Routes[0], conf.Routes[2]
	if one.Matches[0].Path.PathPrefix != "/to/one/" || one.Policies.URLRewrite.Path.Prefix != "/api/v1/" || one.Backends[0].Host != "one.example.com:443" ||
		one.Backends[0].Policies.BackendAuth.Key != "key-one" || one.Policies.Authorization.Rules[0].Allow != `apiKey.account == "cell-api"` {
		t.Errorf("to a provider: %+v", one)
	}
	if api.Backends[0].Host != cell.MediaHost || strings.Contains(api.Policies.Authorization.Rules[0].Allow, "cell-a") {
		t.Errorf("to the API: %+v", api)
	}
	// An app's key opens pictures and videos there, not what the gateway and the mail server tell the API.
	if len(api.Matches) != 2 || api.Matches[0].Path.PathPrefix != "/v1/images" || api.Matches[1].Path.PathPrefix != "/v1/videos" {
		t.Errorf("an app reaches %+v", api.Matches)
	}
}

// A model the cell runs answers for its job with no provider beside it.
func TestModelsConfigOnlyOwn(t *testing.T) {
	m := cell.Models{Ways: map[string]cell.Way{cell.JobThink: {Models: []cell.WayModel{{Model: "cell-qwen"}}}}}
	raw, err := modelsConfig(m, []modelsKey{{account: "cell-api", key: []byte("p")}}, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	var conf struct {
		LLM struct {
			VirtualModels []struct{ Name string } `json:"virtualModels"`
		} `json:"llm"`
	}
	if err := yaml.Unmarshal(raw, &conf); err != nil {
		t.Fatal(err)
	}
	if len(conf.LLM.VirtualModels) != 1 || conf.LLM.VirtualModels[0].Name != cell.ModelAlias {
		t.Errorf("answers for %+v", conf.LLM.VirtualModels)
	}
}

// Where an admin named who listens, an app's recordings go to the API, with
// the app's account over whatever it says itself; what it has read aloud stays
// with the cell's voice (E-1732).
func TestModelsConfigSound(t *testing.T) {
	m := waysModels(func(n string) string { return "https://" + n + ".example.com/api/v1" })
	m.Ways[cell.JobListen] = cell.Way{Models: []cell.WayModel{{Model: "one/whisper-1"}}}
	raw, err := modelsConfig(m, []modelsKey{{account: "app-notes", key: []byte("n"), app: "notes", speech: true}, {account: "app-wiki", key: []byte("w"), app: "wiki"}}, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	var conf struct {
		LLM struct {
			Models []struct {
				Name   string
				Params struct {
					BaseURL string `json:"baseUrl"`
				}
				RequestHeaders struct{ Set map[string]string } `json:"requestHeaders"`
				Authorization  struct{ Rules []struct{ Allow string } }
			}
		}
	}
	if err := yaml.Unmarshal(raw, &conf); err != nil {
		t.Fatal(err)
	}
	to := map[string][]string{}
	for _, x := range conf.LLM.Models {
		for _, r := range x.Authorization.Rules {
			if !strings.Contains(r.Allow, "/v1/audio/") {
				continue
			}
			if strings.Contains(r.Allow, "app-wiki") {
				t.Errorf("an app without speech: %s", r.Allow)
			}
			to[x.Name] = append(to[x.Name], x.Params.BaseURL+" "+x.RequestHeaders.Set[cell.AccountHeader]+" "+r.Allow[strings.LastIndex(r.Allow, "/"):])
		}
	}
	api, voice := "http://"+cell.MediaHost+cell.SoundPath+" app-notes /transcriptions\"", cell.VoiceURL+"  /speech\""
	if got := strings.Join(to["*"], ", "); got != api+", "+voice {
		t.Errorf("by its path: %s", got)
	}
	if to[cell.TranscriptionModel][0] != api || to[cell.SpeechModel][0] != voice {
		t.Errorf("by its name: %v", to)
	}
}
