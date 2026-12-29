package modelprices

import (
	"math"
	"testing"
)

// Another currency counts at the rate and a little more, an unknown model
// more than most, and a known one what the dearest provider takes.
func TestCounting(t *testing.T) {
	// The rates move with every make model-prices, so only their size is known.
	for currency, about := range map[string]float64{"USD": 1, "EUR": 0.9, "CHF": 0.9, "JPY": 160} {
		if r, ok := Rate(currency); !ok || r < about*0.7 || r > about*1.4 {
			t.Errorf("a dollar in %s: %v %v, want about %v", currency, r, ok, about)
		}
	}
	if _, ok := Rate("XXX"); ok {
		t.Error("a rate for no currency")
	}
	euro, _ := Rate("EUR")
	if p := (Price{Input: 3, Output: 15}).In("EUR"); math.Abs(p.Input-3*euro) > 0.01 || math.Abs(p.Output-15*euro) > 0.01 {
		t.Errorf("in euros: %+v", p)
	}
	if p, ok := Named("Llama-3.3-70B-Instruct-20261201"); !ok || p.Output <= 0 {
		t.Errorf("a model by its name alone: %+v %v", p, ok)
	}
	if p, ok := Named("scripted"); ok {
		t.Errorf("a price for no model: %+v", p)
	}
	talks, embeds := Guess(""), Guess(Embedding)
	if talks.Input < 1 || talks.Input > 10 || talks.Output <= talks.Input || talks.Output > 50 || embeds.Input <= 0 || embeds.Input >= talks.Input {
		t.Errorf("guesses: %+v and %+v", talks, embeds)
	}
}
