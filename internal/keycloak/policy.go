package keycloak

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The login policy lives in the realm: its password policy (length(N)) and
// the step "has a second factor" of every sign-in flow (cell-*). That step
// makes the second factor optional: disabled, everyone but agents must set
// one up and use it.

// ErrFactorStep: a sign-in flow lost the step that asks for the second
// factor, so no setting of it can.
var ErrFactorStep = errors.New("a sign-in flow has no second-factor step")

// ErrWeakPassword is returned for a password shorter than the rules.
var ErrWeakPassword = errors.New("the password is too short")

// LoginPolicy is how people sign in.
type LoginPolicy struct {
	// SecondFactorRequired: a person without one sets one up at the next
	// sign-in, before getting in.
	SecondFactorRequired bool `json:"secondFactorRequired"`
	// PasswordMinLength counts for every new password, not the ones set.
	PasswordMinLength int `json:"passwordMinLength"`
}

// hasFactor is the condition "the account has a second factor".
const hasFactor = "conditional-user-configured"

// codeSteps ask for the code of the second factor.
var codeSteps = []any{"auth-otp-form", "direct-grant-validate-otp"}

var lengthRule = regexp.MustCompile(`length\((\d+)\)`)

// passwordPolicy returns the realm's password policy and its minimum length, 0
// when somebody took that rule out.
func (c *Client) passwordPolicy(ctx context.Context) (string, int, error) {
	var realm struct {
		PasswordPolicy string `json:"passwordPolicy"`
	}
	if err := c.do(ctx, http.MethodGet, "", nil, &realm); err != nil {
		return "", 0, err
	}
	return realm.PasswordPolicy, minLength(realm.PasswordPolicy), nil
}

func minLength(policy string) int {
	n := 0
	if m := lengthRule.FindStringSubmatch(policy); m != nil {
		n, _ = strconv.Atoi(m[1]) // digits
	}
	return n
}

// signInFlows are the platform's top-level sign-in flows: the template
// ones and every app's copy. The one for a forgotten password is none: it
// leads back to them.
func (c *Client) signInFlows(ctx context.Context) ([]string, error) {
	var fs []struct {
		Alias string `json:"alias"`
	}
	if err := c.do(ctx, http.MethodGet, "authentication/flows", nil, &fs); err != nil {
		return nil, err
	}
	var out []string
	for _, f := range fs {
		if strings.HasPrefix(f.Alias, "cell-") && f.Alias != resetFlow {
			out = append(out, f.Alias)
		}
	}
	return out, nil
}

// flowSteps are a flow's steps from top to bottom, whole: an update of a step
// writes every field of it (its priority among them).
func (c *Client) flowSteps(ctx context.Context, flow string) ([]map[string]any, error) {
	var es []map[string]any
	err := c.do(ctx, http.MethodGet, "authentication/flows/"+esc(flow)+"/executions", nil, &es)
	return es, err
}

// around are the places in es of the flows the step i is in, the closest first.
func around(es []map[string]any, i int) []int {
	level := func(i int) float64 { l, _ := es[i]["level"].(float64); return l }
	var out []int
	for at, l := i, level(i); at >= 0 && l > 0; at-- {
		if level(at) < l {
			out, l = append(out, at), level(at)
		}
	}
	return out
}

// asksFactor tells whether a flow of these steps lets nobody in without the
// second factor: its code step is required, no flow around it is switched off,
// and no condition "has a second factor" beside it is on.
func asksFactor(es []map[string]any) bool {
	off := func(i int) bool { return es[i]["requirement"] == "DISABLED" }
	for i, e := range es {
		in := around(es, i)
		if !slices.Contains(codeSteps, e["providerId"]) || e["requirement"] != "REQUIRED" || slices.ContainsFunc(in, off) {
			continue
		}
		free := false
		for j := range es {
			free = free || es[j]["providerId"] == hasFactor && !off(j) && slices.Equal(around(es, j), in)
		}
		if !free {
			return true
		}
	}
	return false
}

// LoginPolicy reads the policy back from the realm. A second factor is
// required only when every way in asks for it: one app's own sign-in that
// lets people in without is a door beside the others (E-1783).
func (c *Client) LoginPolicy(ctx context.Context) (LoginPolicy, error) {
	_, n, err := c.passwordPolicy(ctx)
	if err != nil {
		return LoginPolicy{}, err
	}
	flows, err := c.signInFlows(ctx)
	if err != nil {
		return LoginPolicy{}, err
	}
	asks, err := each(ctx, flows, func(ctx context.Context, flow string) (bool, error) {
		es, err := c.flowSteps(ctx, flow)
		if notFound(err) {
			return true, nil // its app was removed just now
		}
		return asksFactor(es), err
	})
	if err != nil {
		return LoginPolicy{}, err
	}
	if len(asks) == 0 {
		return LoginPolicy{}, errors.New("keycloak: the realm has no sign-in flow of the platform")
	}
	return LoginPolicy{SecondFactorRequired: !slices.Contains(asks, false), PasswordMinLength: n}, nil
}

// PolicyChange is when the policy last became what it is, and who did it.
type PolicyChange struct {
	At time.Time
	// By is the account; "" for an admin of another realm, or with Key.
	By string
	// Key: it was made with the platform's own key, with nobody's name on it.
	Key bool
}

// PolicyChanged looks in the realm's admin events after since for how the
// policy became now, which was before; nil when they hold no word of it
// (E-1783). It is the oldest of the changes that still hold: turned off, on
// and off again, it is off since the last time.
func (c *Client) PolicyChanged(ctx context.Context, before, now LoginPolicy, since time.Time) (*PolicyChange, error) {
	events, names, err := c.adminEvents(ctx, since, "", "AUTH_EXECUTION", "REALM")
	if err != nil {
		return nil, err
	}
	holds := map[string]PolicyChange{} // by what was changed: a step of a flow, or the realm
	for _, e := range slices.Backward(events) {
		if e.Error != "" {
			continue
		}
		var to struct {
			Provider       string  `json:"providerId"`
			Requirement    string  `json:"requirement"`
			PasswordPolicy *string `json:"passwordPolicy"`
		}
		if json.Unmarshal([]byte(e.Representation), &to) != nil {
			continue // recorded without its details
		}
		what, still, factor := e.ResourcePath+" "+to.Provider, false, before.SecondFactorRequired != now.SecondFactorRequired
		switch {
		case to.PasswordPolicy != nil && before.PasswordMinLength != now.PasswordMinLength:
			what, still = "password", minLength(*to.PasswordPolicy) == now.PasswordMinLength
		case to.Provider == hasFactor && factor:
			still = (to.Requirement == "DISABLED") == now.SecondFactorRequired
		case slices.Contains(codeSteps, any(to.Provider)) && factor:
			still = (to.Requirement == "REQUIRED") == now.SecondFactorRequired
		default:
			continue
		}
		if _, ok := holds[what]; !still {
			delete(holds, what)
		} else if !ok {
			holds[what] = PolicyChange{At: time.UnixMilli(e.Time).UTC(), By: names[e.AuthDetails.UserID], Key: e.AuthDetails.ClientID == PlatformClient}
		}
	}
	var first *PolicyChange
	for _, ch := range holds {
		if first == nil || ch.At.Before(first.At) {
			first = &ch
		}
	}
	return first, nil
}

// SetLoginPolicy changes both.
func (c *Client) SetLoginPolicy(ctx context.Context, p LoginPolicy) (LoginPolicy, error) {
	// LockPolicy keeps two changes of the policy from mixing their writes.
	unlock, err := c.lock(ctx, LockPolicy)
	if err != nil {
		return LoginPolicy{}, err
	}
	defer unlock()
	// The template first: an app installed meanwhile copies it as it is then.
	if err := c.setFactor(ctx, appFlow, p.SecondFactorRequired); err != nil {
		return LoginPolicy{}, err
	}
	flows, err := c.signInFlows(ctx)
	if err != nil {
		return LoginPolicy{}, err
	}
	var broken error // the others are set all the same
	for _, f := range flows {
		if err := c.setFactor(ctx, f, p.SecondFactorRequired); errors.Is(err, ErrFactorStep) {
			broken = err
		} else if err != nil && !notFound(err) {
			return LoginPolicy{}, err
		}
	}
	policy, _, err := c.passwordPolicy(ctx)
	if err != nil {
		return LoginPolicy{}, err
	}
	switch rule := fmt.Sprintf("length(%d)", p.PasswordMinLength); {
	case lengthRule.MatchString(policy):
		policy = lengthRule.ReplaceAllString(policy, rule)
	case policy == "":
		policy = rule
	default:
		policy += " and " + rule
	}
	if err := c.do(ctx, http.MethodPut, "", map[string]string{"passwordPolicy": policy}, nil); err != nil {
		return LoginPolicy{}, err
	}
	return p, broken
}

// setFactor has a flow ask everyone for the second factor, or only those who
// have one. What somebody switched off in it is switched on again.
func (c *Client) setFactor(ctx context.Context, flow string, required bool) error {
	es, err := c.flowSteps(ctx, flow)
	if err != nil {
		return err
	}
	want := map[int]string{}
	for i, e := range es {
		switch {
		case e["providerId"] == hasFactor:
			want[i] = map[bool]string{true: "DISABLED", false: "REQUIRED"}[required]
		case slices.Contains(codeSteps, e["providerId"]):
			want[i] = "REQUIRED"
			for _, in := range around(es, i) {
				if es[in]["requirement"] == "DISABLED" {
					want[in] = "CONDITIONAL"
				}
			}
		}
	}
	for _, i := range slices.Sorted(maps.Keys(want)) {
		if es[i]["requirement"] == want[i] {
			continue
		}
		es[i]["requirement"] = want[i]
		if err := c.do(ctx, http.MethodPut, "authentication/flows/"+esc(flow)+"/executions", es[i], nil); err != nil {
			return err
		}
	}
	if asksFactor(es) != required {
		return fmt.Errorf("%w: %s", ErrFactorStep, flow)
	}
	return nil
}
