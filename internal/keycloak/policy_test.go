package keycloak

import (
	"testing"
)

// A flow asks everyone for the second factor only when its code step really
// runs for everyone, however somebody switched it off (E-1783).
func TestAsksFactor(t *testing.T) {
	type step = map[string]any
	flow := func(change func(forms, second, has, person, code step) []step) []step {
		at := func(level float64, provider, requirement string) step {
			return step{"level": level, "providerId": provider, "requirement": requirement}
		}
		cookie, forms, password := at(0, "auth-cookie", "ALTERNATIVE"), at(0, "", "ALTERNATIVE"), at(1, "auth-username-password-form", "REQUIRED")
		second, has, person, code := at(1, "", "CONDITIONAL"), at(2, hasFactor, "DISABLED"), at(2, "conditional-user-attribute", "REQUIRED"), at(2, "auth-otp-form", "REQUIRED")
		return append([]step{cookie, forms, password}, append(change(forms, second, has, person, code), at(0, "", "CONDITIONAL"), at(1, "conditional-user-role", "REQUIRED"))...)
	}
	for name, tc := range map[string]struct {
		change func(forms, second, has, person, code step) []step
		asks   bool
	}{
		"as it is installed": {func(_, second, has, person, code step) []step { return []step{second, has, person, code} }, true},
		"only who has one": {func(_, second, has, person, code step) []step {
			has["requirement"] = "REQUIRED"
			return []step{second, has, person, code}
		}, false},
		"the condition is gone": {func(_, second, _, person, code step) []step { return []step{second, person, code} }, true},
		"the code is off": {func(_, second, has, person, code step) []step {
			code["requirement"] = "DISABLED"
			return []step{second, has, person, code}
		}, false},
		"the code is gone": {func(_, second, has, person, _ step) []step { return []step{second, has, person} }, false},
		"the flow around it is off": {func(_, second, has, person, code step) []step {
			second["requirement"] = "DISABLED"
			return []step{second, has, person, code}
		}, false},
		"the flow around that is off": {func(forms, second, has, person, code step) []step {
			forms["requirement"] = "DISABLED"
			return []step{second, has, person, code}
		}, false},
		"all of it is gone": {func(_, _, _, _, _ step) []step { return nil }, false},
	} {
		if got := asksFactor(flow(tc.change)); got != tc.asks {
			t.Errorf("%s: asks %v", name, got)
		}
	}
}
