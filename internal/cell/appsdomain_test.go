package cell

import "testing"

// Own apps answer under a second registrable domain, never under the cell's
// site, where they would share its cookies (E-500).
func TestAppsDomain(t *testing.T) {
	for apps, problem := range map[string]bool{"": true, "apps.example.org": true, "example.org": true, "example-apps.com": false, "apps.example.co.uk": false} {
		c := Config{Domain: "cell.example.org", AppsDomain: apps}
		if got := c.AppsDomainProblem() != ""; got != problem {
			t.Errorf("%q: problem %v, want %v (%s)", apps, got, problem, c.AppsDomainProblem())
		}
		want := "notes.cell.example.org"
		if !problem {
			want = "notes." + apps
		}
		if got := c.AppHost("notes", true); got != want {
			t.Errorf("%q: own app at %s, want %s", apps, got, want)
		}
		if got := c.AppHost("notes", false); got != "notes.cell.example.org" {
			t.Errorf("%q: company app at %s", apps, got)
		}
	}
}
