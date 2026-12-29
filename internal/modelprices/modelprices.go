// Package modelprices holds the price list of the models the platform runs,
// taken from LiteLLM (MIT, see LICENSE-LiteLLM) and fixed in each release
// (E-177). Regenerate it with make model-prices.
package modelprices

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"strings"
	"sync"
)

//go:embed prices.json
var file []byte

// List is the content of prices.json: prices per million tokens, by provider
// and model name, and the hosts each provider answers at.
type List struct {
	Source string                      `json:"source"`
	Commit string                      `json:"commit"`
	Hosts  map[string][]string         `json:"hosts"`
	Prices map[string]map[string]Price `json:"prices"`
}

// Embedding is the Mode of a model that makes vectors; one that talks has
// none.
const Embedding = "embedding"

// Pictures is the Mode of a model that makes pictures (E-1731).
const Pictures = "image"

// Hears and Speaks are the Modes of a model that writes down what is said
// and of one that reads aloud (E-1732).
const (
	Hears  = "transcription"
	Speaks = "speech"
)

// Price is what a model costs per million tokens, and what the list knows
// of it besides: whether it calls tools and the day it ends.
type Price struct {
	Input      float64 `json:"input"`
	Output     float64 `json:"output"`
	CacheRead  float64 `json:"cacheRead,omitempty"`
	CacheWrite float64 `json:"cacheWrite,omitempty"`
	Mode       string  `json:"mode,omitempty"`
	Tools      bool    `json:"tools,omitempty"`
	Until      string  `json:"until,omitempty"`
	// Of a model that makes pictures: what a million tokens of pictures read
	// and made cost, and what a usual picture costs.
	PictureIn  float64 `json:"pictureIn,omitempty"`
	PictureOut float64 `json:"pictureOut,omitempty"`
	Picture    float64 `json:"picture,omitempty"`
	// Of one that hears or speaks: a second of sound, or a character read.
	Second    float64 `json:"second,omitempty"`
	Character float64 `json:"character,omitempty"`
}

// Get reads the embedded list.
var Get = sync.OnceValues(func() (List, error) {
	var l List
	err := json.Unmarshal(file, &l)
	return l, err
})

// At is the prices of the provider that answers at host, nil for one the
// list does not know.
func (l List) At(host string) map[string]Price {
	for name, hosts := range l.Hosts {
		for _, h := range hosts {
			// A region is a host below it: eu.api.openai.com.
			if host == h || strings.HasSuffix(host, "."+h) {
				return l.Prices[name]
			}
		}
	}
	return nil
}

var dated = regexp.MustCompile(`^(.+)-(\d{4}-\d{2}-\d{2}|\d{8})$`)

// Of is model's price in prices: its own, or that of the name without the
// date of its version.
func Of(prices map[string]Price, model string) (Price, bool) {
	model = strings.TrimPrefix(model, "models/") // as Google lists its own
	if p, ok := prices[model]; ok {
		return p, true
	}
	if m := dated.FindStringSubmatch(model); m != nil {
		p, ok := prices[m[1]]
		return p, ok
	}
	return Price{}, false
}

// CacheOff is what the providers take off model's input price for a token
// they read from their cache, as a share of it: the least of those that
// list the model, 0 for one no list knows.
func CacheOff(model string) float64 {
	off, _ := cacheOf(model)
	return off
}

// writeMore is what putting a token into the cache costs more than reading
// it plain where no list says it: Anthropic's share, and most others'.
const writeMore = 0.25

// CacheMore is what the providers add to model's input price for a token
// they put into their cache, as a share of it: the most of those that list
// the model.
func CacheMore(model string) float64 {
	_, more := cacheOf(model)
	return more
}

func cacheOf(model string) (off, more float64) {
	l, err := Get()
	if err != nil {
		return 0, writeMore
	}
	found, wrote := false, false
	for _, prices := range l.Prices {
		p, ok := Of(prices, model)
		if !ok || p.Input <= 0 {
			continue
		}
		o := 0.0
		if p.CacheRead > 0 && p.CacheRead < p.Input {
			o = 1 - p.CacheRead/p.Input
		}
		if !found || o < off {
			off, found = o, true
		}
		if p.CacheWrite > 0 {
			more, wrote = max(more, p.CacheWrite/p.Input-1), true
		}
	}
	if !found {
		// A new version, or a name without its maker.
		if p, ok := Named(model); ok && p.Input > 0 {
			if p.CacheRead > 0 && p.CacheRead < p.Input {
				off = 1 - p.CacheRead/p.Input
			}
			if p.CacheWrite > 0 {
				more, wrote = max(0, p.CacheWrite/p.Input-1), true
			}
		}
	}
	if !wrote {
		more = writeMore
	}
	return off, more
}
