package cell

import (
	"strings"
	"testing"
)

// A password an app prints in a sentence reaches no model either (E-103,
// E-413): that is how MySQL, qBittorrent and many others hand out their first
// one. What only talks about passwords stays readable.
func TestPasswordInASentenceIsWithheld(t *testing.T) {
	for line, secret := range map[string]string{
		"2026-11-19T12:00:00Z 6 [Note] [Server] A temporary password is generated for root@localhost: q!Rs7k<Lp2aZ":  "q!Rs7k<Lp2aZ",
		"The WebUI administrator password was not set. A temporary password is provided for this session: NbVq3TzRf": "NbVq3TzRf",
		"Randomly generated password for user 'admin': wJ4kP0zQx9":                                                   "wJ4kP0zQx9",
		"The admin password is wJ4kP0zQx9.":                           "wJ4kP0zQx9",
		"Generated admin password wJ4kP0zQx9":                         "wJ4kP0zQx9",
		"Das Passwort lautet \"wJ4kP0zQx9\"":                          "wJ4kP0zQx9",
		"mysqldump --user root --password wJ4kP0zQx9 --all-databases": "wJ4kP0zQx9",
		"Your setup key: 9f3c-77aa-b2c1":                              "9f3c-77aa-b2c1",
		`{"level":"info","msg":"The admin password is wJ4kP0zQx9"}`:   "wJ4kP0zQx9",
		"password changed to Winter2026! for anna":                    "Winter2026!",
	} {
		if got, ok := WithholdSecrets(line); !ok || strings.Contains(got, secret) {
			t.Errorf("%q reads %q", line, got)
		}
	}
	for _, line := range []string{
		`FATAL: password authentication failed for user "notes2024"`,
		"Password must have 8 characters, one of them a digit",
		"token expires at: 2026-11-19T12:00:00Z",
		"The password is read from /run/secrets/password1",
		"password is required for user notes12345",
		"Token is expired, sign in again",
	} {
		if got, ok := WithholdSecrets(line); ok {
			t.Errorf("%q reads %q", line, got)
		}
	}
	if got := PrintedValues("A temporary password is provided for this session: NbVq3TzRf"); len(got) != 1 || got[0].Value != "NbVq3TzRf" {
		t.Errorf("people do not get it either: %+v", got)
	}
}
