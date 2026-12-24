package modelprices

import (
	"maps"
	"math"
	"path"
	"slices"
	"strings"
	"sync"
)

// perEuro are the euro reference rates of the European Central Bank of
// 2026-12-18: what one euro is in each currency. A cell asks nobody for
// newer ones (guardrail 12); margin covers what they move until a release
// brings the next.
var perEuro = map[string]float64{
	"EUR": 1, "USD": 1.0704, "AUD": 1.6548, "BRL": 6.0752, "CAD": 1.5453, "CHF": 0.9293, "CNY": 7.1757, "CZK": 24.5, "DKK": 7.4756,
	"GBP": 0.83648, "HKD": 8.3868, "HUF": 365.7, "IDR": 19717.36, "ILS": 3.5508, "INR": 98.813, "ISK": 136.4, "JPY": 172.87,
	"KRW": 1439.74, "MXN": 21.3959, "MYR": 4.4807, "NOK": 10.7, "NZD": 1.9989, "PHP": 68.66, "PLN": 4.4383, "RON": 5.3497,
	"SEK": 11.283, "SGD": 1.3933, "THB": 36.608, "TRY": 55.0372, "ZAR": 18.9676,
}

// margin is what a price in another currency counts more than at the rate
// of the day it was taken, so that a limit holds when the dollar rises.
const margin = 1.1

// Rate is what a US dollar, the currency of the list, counts in currency;
// false for one without a rate.
func Rate(currency string) (float64, bool) {
	if currency == "USD" {
		return 1, true
	}
	r, ok := perEuro[currency]
	return r / perEuro["USD"] * margin, ok
}

// Convert is an amount of from in to at the rate, without the margin; both
// need a rate.
func Convert(v float64, from, to string) float64 { return v / perEuro[from] * perEuro[to] }

// Rates is Rate for every currency that has one.
func Rates() map[string]float64 {
	out := make(map[string]float64, len(perEuro))
	for c := range perEuro {
		r, _ := Rate(c)
		out[c] = Round(r)
	}
	return out
}

// Currencies are the ones with a rate, in the order of the alphabet.
func Currencies() []string { return slices.Sorted(maps.Keys(perEuro)) }

// In is p in currency, to four digits; as it is without a rate.
func (p Price) In(currency string) Price {
	r, ok := Rate(currency)
	if !ok || r == 1 {
		return p
	}
	p.Input, p.Output, p.CacheRead, p.CacheWrite = Round(p.Input*r), Round(p.Output*r), Round(p.CacheRead*r), Round(p.CacheWrite*r)
	return p
}

// Round is v to four digits.
func Round(v float64) float64 {
	if v <= 0 {
		return v
	}
	at := math.Pow(10, 3-math.Floor(math.Log10(v)))
	return math.Round(v*at) / at
}

// named are the prices by the model's name alone, without its maker and in
// small letters: the dearest of the providers that have it.
var named = sync.OnceValue(func() map[string]Price {
	out := map[string]Price{}
	l, err := Get()
	if err != nil {
		return out
	}
	for _, prices := range l.Prices {
		for name, p := range prices {
			name = strings.ToLower(path.Base(name))
			if was, ok := out[name]; !ok || p.Input+p.Output > was.Input+was.Output {
				out[name] = p
			}
		}
	}
	return out
})

// Named is the price of a model whose provider nobody knows any more: the
// dearest in the list.
func Named(model string) (Price, bool) {
	return Of(named(), strings.ToLower(path.Base(model)))
}

// guessShare is how many of the list's models cost at most what a model
// nobody knows the price of counts at.
const guessShare = 0.9

var guesses = sync.OnceValue(func() map[string]Price {
	in, out := map[string][]float64{}, map[string][]float64{}
	l, err := Get()
	if err != nil {
		return nil
	}
	for _, prices := range l.Prices {
		for _, p := range prices {
			in[p.Mode], out[p.Mode] = append(in[p.Mode], p.Input), append(out[p.Mode], p.Output)
		}
	}
	at := func(v []float64) float64 {
		slices.Sort(v)
		return v[int(guessShare*float64(len(v)-1))]
	}
	g := map[string]Price{}
	for mode := range in {
		g[mode] = Price{Input: at(in[mode]), Output: at(out[mode]), Mode: mode}
	}
	return g
})

// Guess is what a model of mode counts at when nobody knows its price: more
// than nine of ten in the list, so a limit rather comes early than never.
func Guess(mode string) Price { return guesses()[mode] }
