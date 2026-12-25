package keycloak

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// A new cell's realm says the same as the platform sets on one that runs.
func TestTheRealmSaysHowLongPeopleStay(t *testing.T) {
	raw, err := os.ReadFile("../../deploy/base/identity.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]time.Duration{"ssoSessionMaxLifespan": LongestSession, "ssoSessionIdleTimeoutRememberMe": StaysUnused, "ssoSessionMaxLifespanRememberMe": LongestStay} {
		if line := fmt.Sprintf("%q: %.0f,", key, want.Seconds()); !strings.Contains(string(raw), line) {
			t.Errorf("identity.yaml does not say %s", line)
		}
	}
	if !strings.Contains(string(raw), `"rememberMe": true,`) {
		t.Error("the sign-in page of a new cell does not offer to stay signed in")
	}
}
