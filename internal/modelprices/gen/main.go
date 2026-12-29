// Command gen writes what AI costs are counted with: rates.json from the
// European Central Bank's rates of the day (E-935) and, with a commit,
// prices.json from LiteLLM's price list there (E-177):
// go run ./internal/modelprices/gen [commit].
package main

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"sort"
	"strings"

	"github.com/eigen-hq/eigen-platform/internal/modelprices"
)

const (
	raw = "https://raw.githubusercontent.com/BerriAI/litellm/"
	ecb = "https://www.ecb.europa.eu/stats/eurofxref/eurofxref-daily.xml"
)

type entry struct {
	Provider   string   `json:"litellm_provider"`
	Mode       string   `json:"mode"`
	Tools      bool     `json:"supports_function_calling"`
	Until      string   `json:"deprecation_date"`
	Input      *float64 `json:"input_cost_per_token"`
	Output     *float64 `json:"output_cost_per_token"`
	CacheRead  *float64 `json:"cache_read_input_token_cost"`
	CacheWrite *float64 `json:"cache_creation_input_token_cost"`
	// Of models that make pictures.
	PictureIn  *float64 `json:"input_cost_per_image_token"`
	PictureOut *float64 `json:"output_cost_per_image_token"`
	Picture    *float64 `json:"output_cost_per_image"`
	PictureOf  *float64 `json:"input_cost_per_image"`
	// Of models that hear or speak.
	SecondIn  *float64 `json:"input_cost_per_second"`
	SecondOut *float64 `json:"output_cost_per_second"`
	Character *float64 `json:"input_cost_per_character"`
}

// provider is one whose prices the list holds: LiteLLM's names for it and
// the hosts its API answers at. Only prices and the kind of a model hang on
// it; the platform reaches any other provider all the same.
type provider struct{ names, hosts []string }

var providers = map[string]provider{
	"anthropic":  {[]string{"anthropic"}, []string{"api.anthropic.com"}},
	"cerebras":   {[]string{"cerebras"}, []string{"api.cerebras.ai"}},
	"cohere":     {[]string{"cohere", "cohere_chat"}, []string{"api.cohere.ai", "api.cohere.com"}},
	"deepinfra":  {[]string{"deepinfra"}, []string{"api.deepinfra.com"}},
	"deepseek":   {[]string{"deepseek"}, []string{"api.deepseek.com"}},
	"fireworks":  {[]string{"fireworks_ai", "fireworks_ai-embedding-models"}, []string{"api.fireworks.ai"}},
	"gemini":     {[]string{"gemini"}, []string{"generativelanguage.googleapis.com"}},
	"groq":       {[]string{"groq"}, []string{"api.groq.com"}},
	"mistral":    {[]string{"mistral"}, []string{"api.mistral.ai"}},
	"moonshot":   {[]string{"moonshot"}, []string{"api.moonshot.ai"}},
	"nebius":     {[]string{"nebius"}, []string{"api.studio.nebius.com", "api.tokenfactory.nebius.com"}},
	"openai":     {[]string{"openai"}, []string{"api.openai.com"}},
	"openrouter": {[]string{"openrouter"}, []string{"openrouter.ai"}},
	"scaleway":   {[]string{"scaleway"}, []string{"api.scaleway.ai"}},
	"together":   {[]string{"together_ai"}, []string{"api.together.ai", "api.together.xyz"}},
	"xai":        {[]string{"xai"}, []string{"api.x.ai"}},
}

// modes are the kinds of model the list keeps, by LiteLLM's words.
var modes = map[string]string{"chat": "", "responses": "", "embedding": modelprices.Embedding, "image_generation": modelprices.Pictures,
	"audio_transcription": modelprices.Hears, "audio_speech": modelprices.Speaks}

// perMillion turns a price per token into one per million tokens, rounded so
// that float noise stays out of the file.
func perMillion(v *float64) float64 {
	if v == nil {
		return 0
	}
	return math.Round(*v*1e6*1e6) / 1e6
}

// Trim keeps the providers' models that talk, make vectors or pictures and
// have a price, and all that hear or speak: provider, then model name as the provider has it, then price.
func Trim(list []byte) (map[string]map[string]modelprices.Price, error) {
	var all map[string]json.RawMessage
	if err := json.Unmarshal(list, &all); err != nil {
		return nil, err
	}
	key := map[string]string{}
	for k, p := range providers {
		for _, n := range p.names {
			key[n] = k
		}
	}
	out := map[string]map[string]modelprices.Price{}
	for name, r := range all {
		var e entry
		if json.Unmarshal(r, &e) != nil || key[e.Provider] == "" {
			continue // "sample_spec" and the like are not models
		}
		name, theirs := strings.CutPrefix(name, e.Provider+"/")
		mode, kept := modes[e.Mode]
		// A path of another provider, or another region's price.
		if !theirs && strings.Contains(name, "/") || !kept {
			continue
		}
		if mode == modelprices.Pictures {
			// xAI's is listed as what a picture put in costs.
			picture := e.Picture
			if picture == nil && e.PictureOut == nil {
				picture = e.PictureOf
			}
			if picture == nil && e.PictureOut == nil {
				continue
			}
			k := key[e.Provider]
			if out[k] == nil {
				out[k] = map[string]modelprices.Price{}
			}
			p := modelprices.Price{Input: perMillion(e.Input), Mode: mode, Until: e.Until,
				PictureIn: perMillion(e.PictureIn), PictureOut: perMillion(e.PictureOut)}
			if picture != nil {
				p.Picture = *picture
			}
			out[k][name] = p
			continue
		}
		if mode == modelprices.Hears || mode == modelprices.Speaks {
			p := modelprices.Price{Mode: mode, Until: e.Until}
			for _, v := range []*float64{e.SecondOut, e.SecondIn} {
				if v != nil && *v > 0 {
					p.Second = *v
				}
			}
			if e.Character != nil {
				p.Character = *e.Character
			}
			// One counted by tokens stays without a price, but its kind helps.
			k := key[e.Provider]
			if out[k] == nil {
				out[k] = map[string]modelprices.Price{}
			}
			out[k][name] = p
			continue
		}
		if e.Input == nil || e.Output == nil && mode != modelprices.Embedding {
			continue
		}
		k := key[e.Provider]
		if out[k] == nil {
			out[k] = map[string]modelprices.Price{}
		}
		out[k][name] = modelprices.Price{Input: perMillion(e.Input), Output: perMillion(e.Output),
			CacheRead: perMillion(e.CacheRead), CacheWrite: perMillion(e.CacheWrite), Mode: mode, Tools: e.Tools, Until: e.Until}
	}
	return out, nil
}

func get(url string) ([]byte, error) {
	res, err := http.Get(url)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, res.Status)
	}
	return io.ReadAll(res.Body)
}

func main() {
	if len(os.Args) > 2 {
		fmt.Fprintln(os.Stderr, "usage: gen [litellm commit]")
		os.Exit(2)
	}
	err := rates()
	if err == nil && len(os.Args) == 2 {
		err = run(os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// Rates reads the bank's file of a day.
func Rates(file []byte) (modelprices.EuroRates, error) {
	var x struct {
		Day struct {
			Date  string `xml:"time,attr"`
			Rates []struct {
				Currency string  `xml:"currency,attr"`
				Rate     float64 `xml:"rate,attr"`
			} `xml:"Cube"`
		} `xml:"Cube>Cube"`
	}
	r := modelprices.EuroRates{Source: "ECB statistics", PerEuro: map[string]float64{"EUR": 1}}
	if err := xml.Unmarshal(file, &x); err != nil {
		return r, err
	}
	r.Date = x.Day.Date
	for _, c := range x.Day.Rates {
		r.PerEuro[c.Currency] = c.Rate
	}
	if r.Date == "" || r.PerEuro["USD"] <= 0 {
		return r, fmt.Errorf("no date or no dollar among %d rates: the file format changed?", len(x.Day.Rates))
	}
	return r, nil
}

func rates() error {
	file, err := get(ecb)
	if err != nil {
		return err
	}
	r, err := Rates(file)
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(r, "", " ")
	if err != nil {
		return err
	}
	fmt.Printf("%d currencies of %s\n", len(r.PerEuro), r.Date)
	return os.WriteFile("internal/modelprices/rates.json", append(b, '\n'), 0o644)
}

func run(commit string) error {
	list, err := get(raw + commit + "/model_prices_and_context_window.json")
	if err != nil {
		return err
	}
	licence, err := get(raw + commit + "/LICENSE")
	if err != nil {
		return err
	}
	prices, err := Trim(list)
	if err != nil {
		return err
	}
	if len(prices) != len(providers) {
		return fmt.Errorf("prices for %d of %d providers: the file format changed?", len(prices), len(providers))
	}
	// encoding/json sorts map keys, so the file is the same on every run.
	hosts := map[string][]string{}
	for k, p := range providers {
		hosts[k] = p.hosts
	}
	b, err := json.MarshalIndent(modelprices.List{Source: "https://github.com/BerriAI/litellm", Commit: commit, Hosts: hosts, Prices: prices}, "", " ")
	if err != nil {
		return err
	}
	if err := os.WriteFile("internal/modelprices/prices.json", append(b, '\n'), 0o644); err != nil {
		return err
	}
	notice := "The prices in prices.json come from LiteLLM (https://github.com/BerriAI/litellm), MIT licensed:\n\n" + string(licence)
	if err := os.WriteFile("internal/modelprices/LICENSE-LiteLLM", []byte(notice), 0o644); err != nil {
		return err
	}
	n := 0
	names := []string{}
	for p, m := range prices {
		n += len(m)
		names = append(names, p)
	}
	sort.Strings(names)
	fmt.Printf("%d models of %s at %s\n", n, strings.Join(names, ", "), commit)
	return nil
}
