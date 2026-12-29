package modelprices

import (
	_ "embed"
	"encoding/json"
	"maps"
	"math"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
)

//go:embed rates.json
var ratesFile []byte

// EuroRates is the content of rates.json: the euro reference rates of the
// European Central Bank of one day, what one euro is in each currency.
type EuroRates struct {
	Source  string             `json:"source"`
	Date    string             `json:"date"`
	PerEuro map[string]float64 `json:"perEuro"`
}

// perEuro are the rates of the release. A cell asks nobody for newer ones
// (guardrail 12); margin covers what they move until a release brings the
// next, by make model-prices.
var perEuro = func() map[string]float64 {
	var r EuroRates
	if err := json.Unmarshal(ratesFile, &r); err != nil {
		panic("rates.json: " + err.Error()) // built in, and a test reads it
	}
	return r.PerEuro
}()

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
// dearest in the list. One newer than the list counts as the newest version
// of its line there: claude-sonnet-5-7 as claude-sonnet-5-6 (E-1350).
func Named(model string) (Price, bool) {
	name := strings.ToLower(path.Base(model))
	if p, ok := Of(named(), name); ok {
		return p, true
	}
	if m := dated.FindStringSubmatch(name); m != nil {
		name = m[1]
	}
	line, v := lineOf(name)
	if len(v) == 0 {
		return Price{}, false
	}
	n, ok := newest()[line]
	// An older one the list left out may have cost anything.
	return n.price, ok && slices.Compare(v, n.version) > 0
}

// number is a part of a model's name that says its version, not its size:
// 5 and 5.6, and neither 70b nor 4o.
var number = regexp.MustCompile(`^\d{1,2}(\.\d{1,2})*$`)

// lineOf splits a model's name into its line and its version:
// claude-sonnet and 5, 6 of claude-sonnet-5-6.
func lineOf(name string) (line string, version []int) {
	var rest []string
	for part := range strings.SplitSeq(name, "-") {
		if !number.MatchString(part) {
			rest = append(rest, part)
			continue
		}
		for n := range strings.SplitSeq(part, ".") {
			i, _ := strconv.Atoi(n)
			version = append(version, i)
		}
	}
	return strings.Join(rest, "-"), version
}

type versioned struct {
	version []int
	price   Price
}

// newest is the newest version of each line of the list's models.
var newest = sync.OnceValue(func() map[string]versioned {
	out := map[string]versioned{}
	for name, p := range named() {
		if dated.MatchString(name) {
			continue
		}
		line, v := lineOf(name)
		if n, ok := out[line]; len(v) > 0 && (!ok || slices.Compare(v, n.version) > 0) {
			out[line] = versioned{v, p}
		}
	}
	return out
})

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
