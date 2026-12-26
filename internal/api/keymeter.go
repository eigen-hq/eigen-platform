package api

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// keyMeter counts, each pass, the tokens of keys from outside, which report
// nothing themselves, and stops the keys at their budget (E-232). The
// gateway's sums count since it started: the meter keeps the last ones and
// records what grew. The first read after the API starts only sets them, so
// tokens used while the API was down are not counted.
//
// ponytail: a key may overshoot its budget by what it spends in one pass;
// a tokens-per-hour limit bounds that.
func (s *Server) keyMeter() func(context.Context) error {
	var last map[series]sums
	return func(ctx context.Context) error {
		next, err := s.meterKeys(ctx, last)
		if err == nil {
			last = next
		}
		// Also without new tokens: a new month lets stopped keys go on.
		return errors.Join(err, s.stopKeysNow(ctx))
	}
}

// meterKeys records what the keys' sums grew since last and gives the sums
// to keep; on an error last stays, and the next pass counts what this one
// missed.
func (s *Server) meterKeys(ctx context.Context, last map[series]sums) (map[series]sums, error) {
	ts, err := s.gatewayTokens(ctx)
	if err != nil {
		return nil, err
	}
	if last == nil || s.Usage == nil {
		return ts, nil
	}
	own, err := s.ownModelApps(ctx)
	if err != nil {
		return nil, err
	}
	// An app removed, or without models, since the last tick still counts
	// on its owner for what it spent before (E-492); one there now counts on
	// its owner now.
	before := s.ownSeen
	s.ownSeen = maps.Clone(own)
	for name, owner := range before {
		if _, ok := own[name]; !ok {
			own[name] = owner
		}
	}
	us := keysGrown(last, ts)
	if len(us) == 0 {
		return ts, nil
	}
	for i, u := range us {
		if name, ok := strings.CutPrefix(u.Account, cell.AppAccountPrefix); ok && own[name] != "" {
			us[i].Account = own[name]
		}
	}
	if err := s.Usage.RecordGatewayUsage(ctx, us); err != nil {
		return nil, err
	}
	s.warnLater(ctx)
	return ts, nil
}

// keysGrown is what the sums of keys from outside grew from last to now. A sum
// below its last one counts in full: the gateway started again.
func keysGrown(last, now map[series]sums) []store.GatewayUsage {
	var out []store.GatewayUsage
	for k, t := range now {
		// The platform's own search, where a provider reads for it (E-483).
		search := k.account == cell.PlatformAccount && !strings.HasPrefix(k.model, cell.LocalModelPrefix)
		if !search && !strings.HasPrefix(k.account, cell.ClientPrefix) && !strings.HasPrefix(k.account, cell.AppAccountPrefix) {
			continue
		}
		if l, ok := last[k]; ok && t.input >= l.input && t.output >= l.output {
			t = sums{input: t.input - l.input, cached: t.cached - l.cached, written: t.written - l.written, output: t.output - l.output}
		}
		if t.input > 0 || t.output > 0 {
			out = append(out, store.GatewayUsage{Account: k.account, Model: k.model, Tokens: usedTokens(t.input, t.cached, t.written, t.output)})
		}
	}
	slices.SortFunc(out, func(a, b store.GatewayUsage) int {
		return strings.Compare(a.Account+" "+a.Model, b.Account+" "+b.Model)
	})
	return out
}

func (s *Server) stopKeysNow(ctx context.Context) error {
	b, err := s.budget(ctx)
	if err != nil {
		return err
	}
	return s.stopKeys(ctx, b)
}

// stopKeys marks the keys at their budget on ConfigMap ModelKeys, and all
// of them once the budget for everything is used up (E-1351); the operator
// leaves them out of the gateway, which then refuses them.
func (s *Server) stopKeys(ctx context.Context, b Budget) error {
	sp, err := s.spent(ctx, b)
	if err != nil {
		return err
	}
	// The API is the one who calls for the search: it stops itself.
	s.searchSpent.Store(sp.KnowledgeReached || sp.Reached)
	s.shareSearch(ctx)
	cm, err := s.modelKeysMap(ctx)
	if err != nil || cm.Name == "" {
		return err
	}
	// People's own apps are let in, not stopped: the gateway admits none
	// the API has not looked at. They stop together at their person's
	// limit, and all of them while no admin opened the models (E-492).
	own, err := s.ownModelApps(ctx)
	if err != nil {
		return err
	}
	// An assistant goes on while the feature is on and its person's
	// assistant limit holds (E-506).
	as, err := s.assistantSpend(ctx, b)
	if err != nil {
		return err
	}
	var allowed []string
	for _, name := range slices.Sorted(maps.Keys(own)) {
		if sp.Reached {
			break
		}
		if person, ok := strings.CutPrefix(own[name], cell.AssistantAccountPrefix); ok {
			if !as.reached(person) {
				allowed = append(allowed, name)
			}
			continue
		}
		person := strings.TrimPrefix(own[name], cell.OwnAccountPrefix)
		person = person[:max(strings.LastIndex(person, "/"), 0)]
		if b.OwnApps > 0 && !slices.Contains(sp.PeopleReached, person) {
			allowed = append(allowed, name)
		}
	}
	var stop []string
	for _, name := range slices.Sorted(maps.Keys(cm.Data)) {
		if sp.Reached || slices.Contains(sp.KeysReached, name) {
			stop = append(stop, name)
		}
	}
	stopApps := sp.AppsReached
	if sp.Reached {
		var apps cellv1.AppList
		if err := s.Kube.List(ctx, &apps); err != nil {
			return err
		}
		stopApps = nil
		for i := range apps.Items {
			if a := &apps.Items[i]; a.Spec.Owner == "" && a.Spec.Needs.ModelKey() {
				stopApps = append(stopApps, a.Name)
			}
		}
		slices.Sort(stopApps)
	}
	want := map[string]string{cell.ModelKeysStopped: strings.Join(stop, " "), cell.ModelAppsStopped: strings.Join(stopApps, " "),
		cell.ModelOwnAppsAllowed: strings.Join(allowed, " ")}
	patch := map[string]any{}
	for k, v := range want {
		switch {
		case cm.Annotations[k] == v:
		case v == "":
			patch[k] = nil
		default:
			patch[k] = v
		}
	}
	if len(patch) == 0 {
		return nil
	}
	return s.patchModelKeys(ctx, map[string]any{"metadata": map[string]any{"annotations": patch}})
}
