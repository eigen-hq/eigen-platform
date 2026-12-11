package v1alpha1

import (
	"cmp"
	"fmt"
	"slices"

	corev1 "k8s.io/api/core/v1"
)

// Internet tells whether the app reaches the internet on ports 80 and 443
// (E-491): what its manifest says, else a company app does and a person's
// own app does not.
func (s *AppSpec) Internet() bool {
	if s.Needs.Internet != nil {
		return *s.Needs.Internet
	}
	return s.Owner == ""
}

// Inside tells whether an app reaches nothing outside the cell: a person's
// own app its owner opened nothing for. It is told no name from outside
// either, as a question for one can carry data out.
func (s *AppSpec) Inside() bool {
	return s.Owner != "" && !s.Internet() && len(s.Needs.Outbound) == 0
}

// The wishes of an own app that are no outbound port.
const WishInternet = "internet"

// Wish is something outside its own walls a person's own app wants, which
// its owner allows or not (E-491).
type Wish struct {
	// Key names it: internet, or an entry of needs.outbound as
	// outbound:993/TCP, outbound:445/TCP@nas.office.lan.
	// +kubebuilder:validation:MaxLength=300
	Key string `json:"key"`
	// Text is what it wants to reach, after "It wants to reach".
	// +kubebuilder:validation:MaxLength=600
	Text string `json:"text"`
}

// Key names an entry of needs.outbound among an app's wishes.
func (o Outbound) Key() string {
	k := fmt.Sprintf("outbound:%d/%s", o.Port, cmp.Or(o.Protocol, corev1.ProtocolTCP))
	if o.Address != "" {
		k += "@" + o.Address
	}
	return k
}

func (o Outbound) text() string {
	switch {
	case o.Address != "":
		return cmp.Or(o.Purpose, o.Address) + " in the company's own network"
	case o.Port == 0:
		return "any server on the internet, on every port"
	case o.Purpose != "":
		return o.Purpose + " on the internet"
	}
	return fmt.Sprintf("servers on the internet on port %d", o.Port)
}

// Wishes are what an own app reaches outside its own walls. Its database,
// its cache, its bucket and its files are its own: no question.
func (s *AppSpec) Wishes() []Wish {
	if s.Owner == "" {
		return nil
	}
	var out []Wish
	if s.Internet() {
		out = append(out, Wish{Key: WishInternet, Text: "the internet"})
	}
	for _, o := range s.Needs.Outbound {
		out = append(out, Wish{Key: o.Key(), Text: o.text()})
	}
	return out
}

// Refuse takes the wishes of these keys out of the spec.
func (s *AppSpec) Refuse(keys []string) {
	if slices.Contains(keys, WishInternet) {
		s.Needs.Internet = nil
	}
	s.Needs.Outbound = slices.DeleteFunc(s.Needs.Outbound, func(o Outbound) bool { return slices.Contains(keys, o.Key()) })
}

// Asks are the wishes of spec the person who started the deploy has not
// decided, after taking out the ones they refused. What they switched on
// themselves, and what the app they update reaches already (cur), is
// decided.
func (d *DeploySpec) Asks(spec *AppSpec, cur *AppSpec) []Wish {
	spec.Refuse(d.Answers.Refused)
	var has []Wish
	if cur != nil {
		has = cur.Wishes()
	}
	return slices.DeleteFunc(spec.Wishes(), func(w Wish) bool {
		return slices.Contains(d.Answers.Allowed, w.Key) || slices.ContainsFunc(has, func(h Wish) bool { return h.Key == w.Key }) ||
			w.Key == WishInternet && d.Start != nil && d.Start.Setup != nil && d.Start.Setup.Internet != nil && d.Start.Setup.Internet.Use
	})
}
