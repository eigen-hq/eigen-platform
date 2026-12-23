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
// set by hand is Set, what is missing stays Hand, and what nobody answered
// for is Unknown. Nobody is asked for a record that is there.
func Look(ctx context.Context, public mailcheck.Resolver, steps []Step) {
	var all sync.WaitGroup
	for i := range steps {
		s := &steps[i]
		if s.State != Hand {
			continue
		}
		all.Go(func() {
			set, err := answers(ctx, public, s.Record)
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
}

// answers tells whether public DNS holds r.
func answers(ctx context.Context, public mailcheck.Resolver, r Record) (bool, error) {
	same := func(v string) bool {
		return strings.EqualFold(strings.TrimSuffix(v, "."), r.Value[strings.LastIndex(r.Value, " ")+1:])
	}
	switch r.Type {
	case "A", "AAAA":
		// A wildcard answers for any name below it that has no record.
		addrs, err := public.LookupHost(ctx, strings.Replace(r.Name, "*.", "wildcard-check.", 1))
		want, bad := netip.ParseAddr(r.Value)
		return bad == nil && slices.ContainsFunc(addrs, func(v string) bool {
			a, err := netip.ParseAddr(v)
			return err == nil && a.Unmap() == want
		}), err
	case "PTR":
		names, err := public.LookupAddr(ctx, r.Name)
		return slices.ContainsFunc(names, same), err
	case "MX":
		mxs, err := public.LookupMX(ctx, r.Name)
		return slices.ContainsFunc(mxs, func(m *net.MX) bool { return same(m.Host) }), err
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
	}), err
}
