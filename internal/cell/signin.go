package cell

import (
	"regexp"
	"strings"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// The first sign-in of an app (E-420): whichever way the app hands its
// first admin a login, the operator takes it over into the Secret
// SignInSecret of the app's namespace, key SignInKey. Only the operator
// writes it; the API reads it for people only, never for an agent.
const (
	SignInSecret = "cell-first-sign-in"
	SignInKey    = "state.json"
)

// SetupClient is the login client of the proxy in front of an app with a
// login of its own, or none, while it waits for its setup: a platform
// client (cell-), so no app's name can take it.
func SetupClient(app string) string { return "cell-setup-" + app }

// NativeClient is the login client of one of the app's own programs on
// people's devices (E-331).
func NativeClient(app, name string) string { return app + "_" + name }

// OpensTo are the groups whose people the app opens to right now, none for
// everyone who works here: the cell's admins alone while it waits for its
// setup (E-420), whomever its access already names. Whatever asks who may
// see something of an app asks this, never the access groups themselves.
func OpensTo(app *cellv1.AppSpec) []string {
	if app.Guarded() {
		return []string{AdminGroup}
	}
	return app.Access.Groups
}

// SignIn is what the operator took over of an app's first sign-in.
type SignIn struct {
	Values []SignInValue `json:"values,omitempty"`
	// Problem says what failed, why, and what to do next; empty while
	// nothing did.
	Problem string `json:"problem,omitempty" said:"platform"`
	// Tries of the setup command, when the last one ended, and Ran once
	// one ended well: it never runs again.
	Tries   int        `json:"tries,omitempty"`
	TriedAt *time.Time `json:"triedAt,omitempty"`
	Ran     bool       `json:"ran,omitempty"`
}

// SignInValue is one value a person signs in with the first time.
type SignInValue struct {
	PrintedValue
	// Login goes with the value, where the app names one.
	Login string `json:"login,omitempty"`
	// Source is the way it came: password, log, file, secret, command,
	// default, or reset for a password the platform set since (E-635).
	Source string `json:"source"`
	// Where it came from: a pod and container, a file, a Secret and key, or
	// the change that set it.
	Where string `json:"where,omitempty"`
}

// adminWords name an admin's login in a Secret's name or key; serviceWords
// a database's, a cache's or another service's own password, which is no
// one's sign-in.
var (
	adminWords   = regexp.MustCompile(`(?i)admin|initial|bootstrap|root|superuser|owner|setup`)
	serviceWords = regexp.MustCompile(`(?i)postgres|mysql|maria|redis|valkey|mongo|database|\bdb|db[-_.]|replica|smtp|mail|ldap|s3|minio|bucket|oauth|oidc|client|jwt|session|cookie|encrypt|signing|webhook|api[-_]?key`)
)

// AdminPassword tells whether key of the Secret name, made by an app or
// its chart, holds its admin's login (E-420): the key names a secret (the
// rule of the logs, E-413), and with the Secret's name it names an admin
// or the app itself (a chart's <app>-password), but no database, cache or
// other service. ponytail: words, not knowledge of each chart; a chart
// that names its admin otherwise shows nothing, its manifest's way file or
// command covers it.
func AdminPassword(app, name, key string) bool {
	both := name + "/" + key
	if !secretName.MatchString(key) || serviceWords.MatchString(both) {
		return false
	}
	return adminWords.MatchString(both) || len(app) >= 3 && strings.Contains(strings.ToLower(key), strings.ToLower(app))
}

// PlatformPod tells whether a pod with labels is one the platform runs in
// an app's namespace, not the app: its database, cache, a backup, the login
// proxy, its connector. Only labels a chart may not set count (the policy
// cell-chart-fence): any other would hide an app's pod from the malware check.
func PlatformPod(labels map[string]string) bool {
	c := labels["app.kubernetes.io/component"]
	_, postgres := labels["cnpg.io/cluster"]
	return c == "cell-backup" || c == "login-proxy" || c == Connector || postgres ||
		labels["cell.internal/database"] != "" || labels["cell.internal/cache"] != ""
}
