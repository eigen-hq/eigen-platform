package dnszone

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"

	"github.com/eigen-hq/eigen-platform/internal/mailcheck"
)

// Look asks public DNS for the steps no connected zone holds: what someone
// set by hand is Set, what is missing stays Hand, an AAAA nobody set beside
// an A is Spare, as the A is enough, and what nobody answered for is Unknown. Nobody is asked for a record that is there.
func Look(ctx context.Context, public mailcheck.Resolver, steps []Step) {
	var all sync.WaitGroup
	for i := range steps {
		s := &steps[i]
		if s.State != Hand {
			continue
		}
		all.Go(func() {
			set, wrong, err := answers(ctx, public, s.Record)
			s.wrong = wrong
			var none *net.DNSError
			switch {
			case set:
				s.State = Set
			case err != nil && (!errors.As(err, &none) || !none.IsNotFound):
				s.State, s.Error = Unknown, err.Error()
			}
		})
	}
	all.Wait()
	for i := range steps {
		s := &steps[i]
		if s.State == Hand && s.Type == "AAAA" && !s.wrong && slices.ContainsFunc(steps, func(o Step) bool { return o.Name == s.Name && o.Type == "A" }) {
			s.State = Spare
		}
	}
}

// answers tells whether public DNS holds r; wrong, that an address of r's
// kind is there and leads elsewhere.
func answers(ctx context.Context, public mailcheck.Resolver, r Record) (set, wrong bool, err error) {
	same := func(v string) bool {
		return strings.EqualFold(strings.TrimSuffix(v, "."), r.Value[strings.LastIndex(r.Value, " ")+1:])
	}
	switch r.Type {
	case "A", "AAAA":
		// A wildcard answers for any name below it that has no record.
		addrs, err := public.LookupHost(ctx, strings.Replace(r.Name, "*.", "wildcard-check.", 1))
		want, bad := netip.ParseAddr(r.Value)
		for _, v := range addrs {
			if a, err := netip.ParseAddr(v); err == nil && bad == nil {
				a = a.Unmap()
				set, wrong = set || a == want, wrong || a != want && a.Is4() == want.Is4()
			}
		}
		return set, wrong, err
	case "PTR":
		names, err := public.LookupAddr(ctx, r.Name)
		return slices.ContainsFunc(names, same), false, err
	case "MX":
		mxs, err := public.LookupMX(ctx, r.Name)
		return slices.ContainsFunc(mxs, func(m *net.MX) bool { return same(m.Host) }), false, err
	}
	texts, err := public.LookupTXT(ctx, r.Name)
	return slices.ContainsFunc(texts, func(v string) bool {
		switch {
		case strings.HasPrefix(r.Value, "v=DMARC1"):
			return strings.HasPrefix(v, "v=DMARC1") // any policy counts
		case strings.HasPrefix(r.Value, "v=spf1"):
			return strings.HasPrefix(v, "v=spf1 ") && slices.Contains(strings.Fields(v), strings.Fields(r.Value)[1])
		}
		return strings.ReplaceAll(v, " ", "") == strings.ReplaceAll(r.Value, " ", "")
	}), false, err
}

// Held is what public DNS holds where r belongs: for a person who sets it by
// hand and has to find the entry that is in the way. TXT records of another
// kind at the name are no part of it.
func Held(ctx context.Context, public mailcheck.Resolver, r Record) []string {
	var out []string
	switch r.Type {
	case "A", "AAAA":
		addrs, _ := public.LookupHost(ctx, strings.Replace(r.Name, "*.", "wildcard-check.", 1))
		for _, v := range addrs {
			if a, err := netip.ParseAddr(v); err == nil && a.Unmap().Is4() == (r.Type == "A") {
				out = append(out, a.Unmap().String())
			}
		}
	case "PTR":
		names, _ := public.LookupAddr(ctx, r.Name)
		for _, n := range names {
			out = append(out, strings.TrimSuffix(n, "."))
		}
	case "MX":
		mxs, _ := public.LookupMX(ctx, r.Name)
		for _, m := range mxs {
			out = append(out, strings.TrimSuffix(m.Host, "."))
		}
	default:
		texts, _ := public.LookupTXT(ctx, r.Name)
		for _, v := range texts {
			if sameKind(r.Value, v) {
				out = append(out, v)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
