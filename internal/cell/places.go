package cell

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"slices"
	"strings"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// PlacesConfig is the ConfigMap in SystemNamespace with the cell's places
// (E-545): named lists of addresses, such as "Office Berlin" or "Partner
// Acme", that apps' reach rules name. The API writes it; the operator and
// the API read it.
const PlacesConfig = "cell-places"

const placesKey = "places.json"

// Place is a named list of addresses or ranges (E-545).
type Place struct {
	Name      string   `json:"name"`
	Addresses []string `json:"addresses"`
	Why       string   `json:"why,omitempty"`
}

// ReadPlaces reads the cell's places from PlacesConfig's data.
func ReadPlaces(data map[string]string) ([]Place, error) {
	var ps []Place
	if raw := data[placesKey]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &ps); err != nil {
			return nil, fmt.Errorf("%s: %w", PlacesConfig, err)
		}
	}
	return ps, nil
}

// PlacesData is PlacesConfig's data for ps, sorted by name.
func PlacesData(ps []Place) (map[string]string, error) {
	slices.SortFunc(ps, func(a, b Place) int { return strings.Compare(a.Name, b.Name) })
	raw, err := json.Marshal(ps)
	return map[string]string{placesKey: string(raw)}, err
}

// PlaceRanges are the places' addresses by name, as rules see them.
func PlaceRanges(ps []Place) map[string][]netip.Prefix {
	out := map[string][]netip.Prefix{}
	for _, p := range ps {
		var rs []netip.Prefix
		for _, a := range p.Addresses {
			if r, err := cellv1.ParseRange(a); err == nil {
				rs = append(rs, r)
			}
		}
		out[p.Name] = rs
	}
	return out
}

// RuleEnv is what an app's rules name beyond the app (E-545): the places,
// the company network as reach network takes it, and the cell's domain.
func RuleEnv(places []Place, n cellv1.Network, lan bool, domain string) *cellv1.RuleEnv {
	env := &cellv1.RuleEnv{Places: PlaceRanges(places), Net: n, Domain: domain}
	for _, s := range n.Inside(lan) {
		if p, err := netip.ParsePrefix(s); err == nil {
			env.Network = append(env.Network, p)
		}
	}
	return env
}
