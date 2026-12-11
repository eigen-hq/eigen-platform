package api

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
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
	// Kind is chat, embedding, other or, where nothing says, empty.
	Kind string `json:"kind"`
	// Input and Output are US dollars per million tokens.
	Input   *float64 `json:"input,omitempty"`
	Output  *float64 `json:"output,omitempty"`
	created int64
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
		o := offer{Name: m.Name, Kind: m.Kind, Input: m.Input, Output: m.Output, created: m.Created}
		if listed, ok := modelprices.Of(prices, m.Name); ok {
			if listed.Until != "" && listed.Until < today {
				continue
			}
			o.Kind = cmp.Or(o.Kind, listed.Mode, cell.ModelChats)
			if o.Input == nil || o.Output == nil {
				o.Input, o.Output = &listed.Input, &listed.Output
			}
		}
		// No list says it of a server of the company's own.
		if o.Kind == "" && strings.Contains(strings.ToLower(m.Name), "embed") {
			o.Kind = cell.ModelEmbeds
		}
		out = append(out, o)
	}
	return out, nil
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
// chose, so its cost counts from the first call (E-169). A price an admin
// set stays, and the list is in US dollars alone.
func (s *Server) takePrice(ctx context.Context, p cell.ProviderView, model string, b *Budget) (changed bool, err error) {
	if _, ok := b.price(model); ok || b.Currency != "USD" {
		return false, nil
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
	if b.Prices == nil {
		b.Prices = map[string]Price{}
	}
	b.Prices[model] = Price{Input: *os[i].Input, Output: *os[i].Output}
	return true, nil
}
