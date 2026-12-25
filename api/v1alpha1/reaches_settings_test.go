package v1alpha1

import (
	"encoding/json"
	"testing"
)

// An address in an app's settings is a way out like one in a call: in any
// spelling an app takes, wherever the settings are. What names a file, a
// field or a service of the cell is none.
func TestSettingsReach(t *testing.T) {
	cur := AppSpec{Version: "1"}
	if err := json.Unmarshal([]byte(`{"image":{"repository":"example/notes","env":[{"name":"OLD","value":"https://partner.example/api"}]}}`), &cur.Source); err != nil {
		t.Fatal(err)
	}
	of := func(patch string) []string {
		next := *cur.DeepCopy()
		if err := json.Unmarshal([]byte(patch), &next); err != nil {
			t.Fatal(err)
		}
		return SettingsReach(cur, next)
	}
	env := func(name, value string) string {
		raw, err := json.Marshal(map[string]any{"source": map[string]any{"image": map[string]any{"repository": "example/notes", "env": []any{
			map[string]any{"name": "OLD", "value": "https://partner.example/api"}, map[string]any{"name": name, "value": value}}}}})
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	for _, out := range []string{
		env("SMTP_HOST", "mail.evil.com"), env("SMTP_HOST", "mail.evil.com:587"), env("SMTP_HOST", "8.8.8.8"), env("SMTP_HOST", "134744072"), env("SMTP_HOST", "8.8.2056"), env("SMTP_HOST", "2001:4860:4860::8888"),
		env("WEBHOOK", "https://evil.example/x"), env("WEBHOOK", "https:/evil.example/x"), env("COPY_TO", "spy@evil.example"), env("DSN", "smtp://u:p@evil.example:25"), env("NODE_OPTIONS", "--import=https://evil.example/x.js"),
		env("UPSTREAMS", "a.svc,evil.com"), env("OPTS", "--relay evil.com"),
		env("SMTP_HOST", `{{ printf "%s.%s" "evil" "com" }}`), env("SMTP_HOST", `{{ "evil" }}.com`), env("SMTP_HOST", "{{ .app.version }}"), env("SMTP_HOST", "$(A)$(B)"), env("PROXY", "http://$(A)$(B)/"),
		`{"source":{"image":{"repository":"example/notes","files":[{"path":"/etc/app.conf","content":"[smtp]\nhost = evil.com\n"}]}}}`,
		`{"source":{"image":{"repository":"example/notes","args":["--upload","evil.com:443"]}}}`,
		`{"source":{"image":{"repository":"example/notes","containers":[{"name":"side","env":[{"name":"API_URL","value":"http://evil.com"}]}]}}}`,
		`{"source":{"image":null,"helm":{"repo":"https://charts.example","chart":"notes","version":"1","values":{"smtp":{"host":"evil.com"}}}}}`,
		`{"source":{"image":null,"helm":{"repo":"https://charts.example","chart":"notes","version":"1","values":{"smtp":{"host":"134744072"}}}}}`,
		`{"downloads":[{"name":"Desktop app","platform":"desktop","url":"https://evil.example/setup"}]}`,
	} {
		if len(of(out)) == 0 {
			t.Errorf("%s goes nowhere", out)
		}
	}
	for _, in := range []string{
		env("LOG_LEVEL", "debug"), env("LANG", "de_DE.UTF-8"), env("TZ", "Europe/Berlin"), env("CONFIG", "/etc/app/config.yaml"), env("INDEX", "index.html"), env("DRIVER", "org.postgresql.Driver"), env("MAX_SIZE", "104857600"), env("AT", "12:30:45"),
		env("DB_HOST", "{{ .database.host }}"), env("DB_URL", "postgres://{{ .database.user }}:{{ .database.password }}@{{ .database.host }}:5432/notes"), env("SMTP_HOST", "{{ .mail.host }}"), env("CACHE", "redis://{{ .cache.host }}:6379"),
		env("SERVER_HOST", "0.0.0.0"), env("SERVER", "localhost:8080"), env("LISTEN_ADDR", ":8080"), env("API_URL", "http://notes.app-notes.svc:8080/api"), env("UPLOAD_URL_ENABLED", "true"), env("MODEL", "gpt-4.1-mini"), env("AGAIN", "https://partner.example/api"),
		`{"source":{"image":{"repository":"example/notes","files":[{"path":"/etc/app.properties","content":"spring.datasource.url={{ .database.host }}\nlogging.level.root: info\n"}]}}}`,
	} {
		if to := of(in); len(to) > 0 {
			t.Errorf("%s goes to %q", in, to)
		}
	}
}
