package keycloak

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

var lengthRule = regexp.MustCompile(`length\((\d+)\)`)

// passwordPolicy returns the realm's password policy and its minimum length.
func (c *Client) passwordPolicy(ctx context.Context) (string, int, error) {
	var realm struct {
		PasswordPolicy string `json:"passwordPolicy"`
	}
	if err := c.do(ctx, http.MethodGet, "", nil, &realm); err != nil {
		return "", 0, err
	}
	m := lengthRule.FindStringSubmatch(realm.PasswordPolicy)
	if m == nil {
		return "", 0, fmt.Errorf("keycloak: the password policy %q has no length", realm.PasswordPolicy)
	}
	n, err := strconv.Atoi(m[1])
	return realm.PasswordPolicy, n, err
}

// signInFlows are the platform's top-level sign-in flows: the template
// ones and every app's copy.
func (c *Client) signInFlows(ctx context.Context) ([]string, error) {
	var fs []struct {
		Alias string `json:"alias"`
	}
	if err := c.do(ctx, http.MethodGet, "authentication/flows", nil, &fs); err != nil {
		return nil, err
	}
	var out []string
	for _, f := range fs {
		if strings.HasPrefix(f.Alias, "cell-") {
			out = append(out, f.Alias)
		}
	}
	return out, nil
}

// factorSteps are a flow's "has a second factor" steps, whole: an update
// of a step writes every field of it (its priority among them).
func (c *Client) factorSteps(ctx context.Context, flow string) ([]map[string]any, error) {
	var es []map[string]any
	if err := c.do(ctx, http.MethodGet, "authentication/flows/"+esc(flow)+"/executions", nil, &es); err != nil {
		return nil, err
	}
	out := es[:0]
	for _, e := range es {
		if e["providerId"] == hasFactor {
			out = append(out, e)
		}
	}
	return out, nil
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
	steps, err := each(ctx, flows, func(ctx context.Context, flow string) ([]map[string]any, error) {
		es, err := c.factorSteps(ctx, flow)
		if notFound(err) {
			return nil, nil // its app was removed just now
		}
		return es, err
	})
	if err != nil {
		return LoginPolicy{}, err
	}
	all := slices.Concat(steps...)
	if len(all) == 0 {
		return LoginPolicy{}, errors.New("keycloak: no sign-in flow has a second-factor step")
	}
	return LoginPolicy{SecondFactorRequired: !slices.ContainsFunc(all, func(e map[string]any) bool { return e["requirement"] != "DISABLED" }), PasswordMinLength: n}, nil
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
	holds := map[string]PolicyChange{} // by what was changed: a flow, or the realm
	for _, e := range slices.Backward(events) {
		if e.Error != "" {
			continue
		}
		var to struct {
			Provider       string `json:"providerId"`
			Requirement    string `json:"requirement"`
			PasswordPolicy string `json:"passwordPolicy"`
		}
		if json.Unmarshal([]byte(e.Representation), &to) != nil {
			continue // recorded without its details
		}
		what, still := e.ResourcePath, false
		if m := lengthRule.FindStringSubmatch(to.PasswordPolicy); m != nil && before.PasswordMinLength != now.PasswordMinLength {
			what, still = "password", m[1] == strconv.Itoa(now.PasswordMinLength)
		} else if to.Provider == hasFactor && before.SecondFactorRequired != now.SecondFactorRequired {
			still = (to.Requirement == "DISABLED") == now.SecondFactorRequired
		} else {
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
	req := "REQUIRED"
	if p.SecondFactorRequired {
		req = "DISABLED"
	}
	flows, err := c.signInFlows(ctx)
	if err != nil {
		return LoginPolicy{}, err
	}
	for _, f := range flows {
		es, err := c.factorSteps(ctx, f)
		if err != nil {
			return LoginPolicy{}, err
		}
		for _, e := range es {
			if e["requirement"] == req {
				continue
			}
			e["requirement"] = req
			if err := c.do(ctx, http.MethodPut, "authentication/flows/"+esc(f)+"/executions", e, nil); err != nil {
				return LoginPolicy{}, err
			}
		}
	}
	policy, _, err := c.passwordPolicy(ctx)
	if err != nil {
		return LoginPolicy{}, err
	}
	policy = lengthRule.ReplaceAllString(policy, fmt.Sprintf("length(%d)", p.PasswordMinLength))
	if err := c.do(ctx, http.MethodPut, "", map[string]string{"passwordPolicy": policy}, nil); err != nil {
		return LoginPolicy{}, err
	}
	return p, nil
}
