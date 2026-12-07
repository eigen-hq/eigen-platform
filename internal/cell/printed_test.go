package cell

import (
	"strings"
	"testing"
)

// The values below are made up; their shapes are what the apps print.
func TestPrintedValues(t *testing.T) {
	banner := `Microsoft login is not configured (MS_CLIENT_ID/MS_CLIENT_SECRET).

────────────────────────────────────────────────────────────────────
 Slider has no instance admin yet. Sign in at

   https://office.example.com

 – Slider asks every account for the setup token below until someone
 enters it. Whoever does becomes the admin of this instance.

   Setup token: q7Rk2mZx9LwT3vPb8NcY4hJd

 (Shown until an instance admin exists. Keep it private.)
────────────────────────────────────────────────────────────────────
Slider API listening on http://localhost:8787 (data: /data, media: /data/media)
<launching> /opt/chrome/chrome --password-store=basic --use-mock-keychain --no-first-run
postgres://app:@db-rw:5432/app connected
Authorization: Bearer
`
	jenkins := `*************************************************************

Jenkins initial setup is required. An admin user has been created and a password generated.
Please use the following password to proceed to installation:

3f9a1c0e7b2d4a6f8e5c1b9d0a7f3e2c

This may also be found at: /var/jenkins_home/secrets/initialAdminPassword

*************************************************************`
	for _, c := range []struct {
		name, log string
		want      [][2]string // label, value
	}{
		{"setup token in a banner, twice", banner + banner, [][2]string{{"Setup token", "q7Rk2mZx9LwT3vPb8NcY4hJd"}}},
		{"value on a line of its own", jenkins, [][2]string{{"password", "3f9a1c0e7b2d4a6f8e5c1b9d0a7f3e2c"}}},
		{"token in a URL", "    Or copy and paste: http://127.0.0.1:8888/lab?token=4c1f9e2b7a3d5f8e6c0b9a1d2e3f4a5b6c7d8e9f",
			[][2]string{{"token", "4c1f9e2b7a3d5f8e6c0b9a1d2e3f4a5b6c7d8e9f"}}},
		{"same line", "[INFO] Bootstrap Password: kq8w2nx7tl5zj4vb9rmc", [][2]string{{"Bootstrap Password", "kq8w2nx7tl5zj4vb9rmc"}}},
		{"JSON line", `{"level":"info","msg":"first start","adminPassword":"Zp4tQ8mV1xLr7sKw"}`, [][2]string{{"adminPassword", "Zp4tQ8mV1xLr7sKw"}}},
		{"no random value", "--password-store=basic\nsecretName: db-credentials\nkey file: /etc/keys/app.pem\nsession token refreshed", nil},
		{"a long line above a plain hash", "commit\n0123456789abcdef0123456789abcdef01234567", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := PrintedValues(c.log)
			if len(got) != len(c.want) {
				t.Fatalf("got %+v, want %v", got, c.want)
			}
			for i, w := range c.want {
				if got[i].Label != w[0] || got[i].Value != w[1] {
					t.Errorf("value %d: got %q %q, want %q %q", i, got[i].Label, got[i].Value, w[0], w[1])
				}
				// What people see here, an agent reads withheld.
				if out, _ := WithholdSecrets(c.log); strings.Contains(out, w[1]) {
					t.Errorf("an agent reads %q", w[1])
				}
			}
		})
	}
	if got := PrintedValues(banner)[0].Context; !strings.Contains(got, "Whoever does becomes the admin") || strings.HasPrefix(got, "\n") {
		t.Errorf("context is %q", got)
	}
}
