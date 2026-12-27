package v1alpha1

import (
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"reflect"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

// A copy has no domain of its own, also none it moved from: the schema
// refuses both on a copy (E-318).
func TestCopySpecDropsDomains(t *testing.T) {
	a := &App{Spec: AppSpec{Access: Access{Subdomain: "wiki", Domain: "wiki.example.com", Aliases: []string{"old.example.com"}}}}
	a.Name = "wiki"
	spec := a.CopySpec("wiki-1", "-copy", "copy")
	if spec.Access.Domain != "" || len(spec.Access.Aliases) != 0 || spec.Access.Subdomain != "wiki-copy" {
		t.Errorf("copy access %+v", spec.Access)
	}
	if len(a.Spec.Access.Aliases) != 1 {
		t.Errorf("original changed: %+v", a.Spec.Access)
	}
}

// A copy reaches no one's mailbox, and an install that reaches people's
// mailboxes waits for a person, an agent's too (E-446).
func TestMailboxesNeedAPerson(t *testing.T) {
	a := &App{Spec: AppSpec{Needs: Needs{Mailboxes: true}}}
	if a.CopySpec("office-1", "-copy", "copy").Needs.Mailboxes {
		t.Error("a copy keeps needs.mailboxes")
	}
	a.Spec.Needs.Mail, a.Spec.Needs.Optional = true, []string{"mailboxes", "mail"}
	if o := a.CopySpec("office-1", "-copy", "copy").Needs.Optional; !reflect.DeepEqual(o, []string{"mail"}) {
		t.Errorf("a copy's optional needs %v, want those it still declares", o)
	}
	if len(a.Spec.Needs.Optional) != 2 {
		t.Errorf("original changed: %v", a.Spec.Needs.Optional)
	}
	install := func(patch string) ChangeRequestSpec {
		return ChangeRequestSpec{Action: "install", Patch: &apiextensionsv1.JSON{Raw: []byte(patch)}}
	}
	if install(`{"needs":{"mailboxes":true}}`).WhyPerson(nil) == "" {
		t.Error("an install with mailboxes applies itself")
	}
	if install(`{"needs":{"mail":true}}`).WhyPerson(nil) != "" {
		t.Error("an install without mailboxes waits")
	}
}

// A port reaches past the departments when it opens or moves, also onto the
// pods of another service it inherits; closing or redescribing one does not.
func TestOpensPorts(t *testing.T) {
	rtc := Port{Name: "rtc", Port: 7881, Protocol: corev1.ProtocolTCP, TargetPort: 7881}
	media := Port{Name: "media", Port: 7882, Protocol: corev1.ProtocolUDP}
	before := Access{Service: "web", Ports: []Port{rtc, media}}
	implicit := rtc
	implicit.Protocol, implicit.TargetPort, implicit.Description = "", 0, "for calls"
	moved := rtc
	moved.Port = 7883
	for name, c := range map[string]struct {
		after Access
		want  bool
	}{
		"same":             {before, false},
		"closes one":       {Access{Service: "web", Ports: []Port{media}}, false},
		"closes all":       {Access{Service: "web"}, false},
		"defaults spelled": {Access{Service: "web", Ports: []Port{implicit, media}}, false},
		"opens one":        {Access{Service: "web", Ports: []Port{rtc, media, {Name: "turn", Port: 5349, Protocol: corev1.ProtocolTCP}}}, true},
		"moves one":        {Access{Service: "web", Ports: []Port{moved, media}}, true},
		"other service":    {Access{Service: "admin", Ports: []Port{rtc, media}}, true},
		"named by the app": {Access{Service: "{{ .app.name }}", Ports: []Port{rtc, media}}, false},
		"one by the app":   {Access{Service: "web", Ports: []Port{{Name: "rtc", Port: 7881, Service: "{{ .app.name }}"}, media}}, false},
	} {
		if got := OpensPorts("web", before, c.after); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

// An extra host skips the cell login like a port: adding or moving one
// needs an admin, renaming or dropping one does not.
func TestOpensHosts(t *testing.T) {
	call := Host{Name: "call", Subdomain: "call", Port: 7880}
	before := Access{Service: "web", Port: 80, Hosts: []Host{call}}
	spelled := Host{Name: "signal", Subdomain: "call", Kind: "http", Port: 7880, Service: "{{ .app.name }}"}
	for name, c := range map[string]struct {
		after Access
		want  bool
	}{
		"same":             {before, false},
		"drops it":         {Access{Service: "web", Port: 80}, false},
		"defaults spelled": {Access{Service: "web", Port: 80, Hosts: []Host{spelled}}, false},
		"adds one":         {Access{Service: "web", Port: 80, Hosts: []Host{call, {Name: "turn", Subdomain: "turn", Kind: "tcp"}}}, true},
		"moves subdomain":  {Access{Service: "web", Port: 80, Hosts: []Host{{Name: "call", Subdomain: "rtc", Port: 7880}}}, true},
		"tcp now":          {Access{Service: "web", Port: 80, Hosts: []Host{{Name: "call", Subdomain: "call", Kind: "tcp", Port: 7880}}}, true},
		"other service":    {Access{Service: "admin", Port: 80, Hosts: []Host{call}}, true},
	} {
		if got := OpensPorts("web", before, c.after); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

// A service name reads the app's name only: a change, say of the version,
// cannot move it onto other pods.
func TestServiceName(t *testing.T) {
	for tmpl, want := range map[string]string{"": "git", "web": "web", "{{ .app.name }}-http": "git-http", "{{ .app.namespace }}": "app-git", "{{ .app.version }}": "",
		// Nor onto somebody else's: the platform asks at http://<name>.<namespace>.svc (E-1075).
		"keycloak.cell-system.svc:8080/admin?": "", "cell-api.cell-system.svc#": "", "evil/x": "", "a b": "", "a.b": "", "-a": ""} {
		got, err := ServiceName(tmpl, "git")
		if (err != nil) != (want == "") || err == nil && got != want {
			t.Errorf("%q: %q, %v; want %q", tmpl, got, err, want)
		}
	}
}

// Backup hooks run code in the app's containers: a change of them waits
// for a person, for an app and for its copy alike (E-402).
func TestHooksNeedPerson(t *testing.T) {
	patch := &apiextensionsv1.JSON{Raw: []byte(`{"backup":{"hooks":[{"name":"x","when":"before","container":"app","command":["sh"]}]}}`)}
	app := &App{Spec: AppSpec{Needs: Needs{Volumes: []Volume{{Name: "data"}}}}}
	hooks := ChangeRequestSpec{Action: "update", Patch: patch, AskedFor: "run this around the backup"}
	if hooks.WhyPerson(app) == "" {
		t.Error("an app's hooks applied themselves")
	}
	cp := &App{Spec: AppSpec{CopyOf: &CopyOf{App: "a"}}}
	if hooks.WhyPerson(cp) == "" {
		t.Error("a copy's hooks applied themselves")
	}
}

// A database without a size has the operator's 1Gi: growing it starts
// there, and a smaller size is no growth (E-383).
func TestGrownFromNoSize(t *testing.T) {
	db := func(size string) AppSpec {
		d := &Database{Engine: "postgres"}
		if size != "" {
			d.Size = resource.MustParse(size)
		}
		return AppSpec{Needs: Needs{Database: d}}
	}
	if g := Grown(db(""), db("2Gi")); len(g) != 1 || g[0] != "the database from 1 GB to 2 GB" {
		t.Errorf("grown: %v", g)
	}
	if g := Grown(db(""), db("512Mi")); len(g) != 0 {
		t.Errorf("512Mi grows a database of 1Gi: %v", g)
	}
	prev := db("")
	prev.KeepSizes(db("2Gi"))
	if got := prev.Needs.Database.Size.String(); got != "2Gi" {
		t.Errorf("kept %s", got)
	}
	// The same room, written out: a rollback to no size would shrink the
	// field, which the App's rule refuses, so the rollback never ended.
	prev = db("")
	prev.KeepSizes(db("1Gi"))
	if got := prev.Needs.Database.Size.String(); got != "1Gi" {
		t.Errorf("kept %s of 1Gi", got)
	}
}

// Only a new build applies itself from a followed source (E-385): another
// version, digest, architectures and tag; any other field is an admin's.
func TestBuildOnly(t *testing.T) {
	app := &App{Spec: AppSpec{Version: "a1", Digests: map[string]Digest{"a1": "sha256:1"},
		Source: Source{Image: &ImageSource{Repository: "registry.cell-system/apps/wiki", Tag: "a1",
			Env: []corev1.EnvVar{{Name: "MODE", Value: "prod"}}}},
		Access: Access{Auth: Auth{Mode: "proxy"}, Port: 8080}}}
	for patch, want := range map[string]bool{
		`{"version":"b2","digests":{"b2":"sha256:2"},"architectures":["arm64"],"source":{"image":{"tag":"b2"}}}`: true,
		`{"version":"b2","digests":{"a1":null,"b2":"sha256:2"}}`:                                                 true,
		`{"version":"b2","source":{"image":{"repository":"evil/wiki"}}}`:                                         false,
		`{"version":"b2","source":{"image":{"env":[{"name":"MODE","value":"debug"}]}}}`:                          false,
		`{"version":"b2","access":{"groups":["everyone"]}}`:                                                      false,
		`{"needs":{"outbound":[{"port":25}]}}`:                                                                   false,
		`not json`:                                                                                               false,
	} {
		cr := ChangeRequestSpec{Action: "update", Patch: &apiextensionsv1.JSON{Raw: []byte(patch)}}
		if got := cr.BuildOnly(app) == ""; got != want {
			t.Errorf("%s: build only %v, want %v (%s)", patch, got, want, cr.BuildOnly(app))
		}
	}
	if (ChangeRequestSpec{Action: "install", Patch: &apiextensionsv1.JSON{Raw: []byte(`{}`)}}).BuildOnly(nil) == "" {
		t.Error("an install applies itself")
	}
}

// A reach that lets in nobody new applies itself, whatever data the app
// keeps; one that opens wider waits for a person (E-95, E-528).
func TestReachNarrows(t *testing.T) {
	for _, c := range []struct {
		mode, from, to string
		narrows        bool
	}{
		{"proxy", "", "network", true},
		{"proxy", "", "anyone", false},
		{"proxy", "network", "signedIn", false},
		{"oidc", "", "signedIn", true},
		{"oidc", "", "network", true},
		{"oidc", "signedIn", "network", false},
		{"oidc", "network", "anyone", false},
		{"none", "", "anyone", false},
	} {
		s := AppSpec{Access: Access{Reach: c.from, Auth: Auth{Mode: c.mode}}}
		if got := s.Narrows(c.to); got != c.narrows {
			t.Errorf("%s from %q to %s: %v", c.mode, c.from, c.to, got)
		}
		a := &App{Spec: s}
		a.Spec.Needs.Database = &Database{Engine: "postgres"}
		patch := &apiextensionsv1.JSON{Raw: []byte(`{"access":{"reach":"` + c.to + `"}}`)}
		cr := ChangeRequestSpec{Action: "update", Patch: patch}
		// "anyone" on an app without a login says what it was: no change.
		if why := cr.WhyPerson(a); (why == "") != c.narrows {
			t.Errorf("%s from %q to %s: %q", c.mode, c.from, c.to, why)
		}
	}
	if (&AppSpec{Access: Access{Auth: Auth{Mode: "proxy"}}}).Open() || !(&AppSpec{Access: Access{Reach: "anyone", Auth: Auth{Mode: "proxy"}}}).Open() {
		t.Error("open: a proxy app is open only without the cell login")
	}
}

// A manager's yes may narrow, never widen, read on the whole spec after
// the change (E-528).
func TestWidensReach(t *testing.T) {
	spec := func(mode, reach string) *AppSpec {
		return &AppSpec{Access: Access{Reach: reach, Auth: Auth{Mode: mode}}}
	}
	for _, c := range []struct {
		before, after *AppSpec
		widens        bool
	}{
		{spec("proxy", ""), spec("proxy", "network"), false},
		{spec("proxy", "network"), spec("proxy", ""), true},
		{spec("proxy", ""), spec("proxy", "anyone"), true},
		{spec("oidc", "network"), spec("oidc", "anyone"), true},
		{spec("oidc", "signedIn"), spec("oidc", "network"), true},
		{spec("proxy", "network"), spec("oidc", "network"), true},
		{spec("oidc", ""), spec("oidc", "signedIn"), false},
	} {
		if got := WidensReach(c.before, c.after); got != c.widens {
			t.Errorf("%+v to %+v: %v", c.before.Access, c.after.Access, got)
		}
	}
}

// Commands like one an admin approved run by themselves (E-531): word for
// word, but for the words the admin opened, which take a plain value, in
// the same container as the same user. Only an admin gives such a rule: an
// install that brings one, or an update that adds one, is an admin's.
func TestCommandRules(t *testing.T) {
	r := CommandRule{Argv: []string{"/var/www/html/occ", "group:adduser", "editors", "anna"}, Open: []int32{3}, User: "www-data", Effect: EffectChange}
	for name, c := range map[string]struct {
		argv            []string
		container, user string
		want            bool
	}{
		"itself":            {[]string{"/var/www/html/occ", "group:adduser", "editors", "anna"}, "", "www-data", true},
		"like it":           {[]string{"/var/www/html/occ", "group:adduser", "editors", "Ben Ode"}, "", "www-data", true},
		"in its container":  {[]string{"/var/www/html/occ", "group:adduser", "editors", "ben"}, "app", "www-data", true},
		"a pinned word":     {[]string{"/var/www/html/occ", "group:adduser", "admin", "ben"}, "", "www-data", false},
		"a value more":      {[]string{"/var/www/html/occ", "group:adduser", "editors", "ben", "x"}, "", "www-data", false},
		"an option":         {[]string{"/var/www/html/occ", "group:adduser", "editors", "--force"}, "", "www-data", false},
		"a path":            {[]string{"/var/www/html/occ", "group:adduser", "editors", "/etc/passwd"}, "", "www-data", false},
		"another command":   {[]string{"/var/www/html/occ", "group:delete", "editors", "ben"}, "", "www-data", false},
		"another user":      {[]string{"/var/www/html/occ", "group:adduser", "editors", "ben"}, "", "root", false},
		"another container": {[]string{"/var/www/html/occ", "group:adduser", "editors", "ben"}, "cron", "www-data", false},
	} {
		if got := r.Matches(c.argv, c.container, c.user); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
	if got := r.Like(); got != "/var/www/html/occ group:adduser editors <any>" {
		t.Errorf("like: %q", got)
	}
	// Every word stays as approved unless the admin opens it; the program
	// never opens, nor a word that is no plain value.
	found := &ChangeCommand{Argv: []string{"/var/www/html/occ", "group:adduser", "editors", "anna", "--force"}, User: "www-data", Effect: EffectChange}
	if got := found.Openable(); !reflect.DeepEqual(got, []int32{1, 2, 3}) {
		t.Errorf("openable: %v", got)
	}
	if rr, ok := found.Rule(nil); !ok || rr.Open != nil || rr.Matches([]string{"/var/www/html/occ", "group:adduser", "editors", "ben", "--force"}, "", "www-data") {
		t.Errorf("a rule with nothing open: %+v %v", rr, ok)
	}
	for _, open := range [][]int32{{0}, {4}, {5}} {
		if _, ok := found.Rule(open); ok {
			t.Errorf("opened %v", open)
		}
	}
	if rr, ok := found.Rule([]int32{3, 3}); !ok || !reflect.DeepEqual(rr.Open, []int32{3}) || !rr.Matches([]string{"/var/www/html/occ", "group:adduser", "editors", "ben", "--force"}, "", "www-data") {
		t.Errorf("a rule with the person open: %+v %v", rr, ok)
	}
	if (&ChangeCommand{Help: []string{"occ"}, Effect: EffectRead}).Openable() != nil || (&ChangeCommand{Argv: []string{"occ"}, Trusted: true, Effect: EffectRead}).Openable() != nil {
		t.Error("help or a trusted command offers a rule")
	}
	app := &App{Spec: AppSpec{Title: "Notes"}}
	with := `{"commandRules":[{"argv":["occ"],"effect":"read"}]}`
	if (ChangeRequestSpec{Action: "install", Patch: &apiextensionsv1.JSON{Raw: []byte(with)}, AskedFor: "x"}).WhyPerson(nil) == "" {
		t.Error("an install with a rule applied itself")
	}
	if got := (ChangeRequestSpec{Action: "update", Patch: &apiextensionsv1.JSON{Raw: []byte(with)}}).ForAdmin(app); got == "" {
		t.Error("a rule added by an update is not an admin's")
	}
	app.Spec.CommandRules = []CommandRule{r}
	if got := (ChangeRequestSpec{Action: "update", Patch: &apiextensionsv1.JSON{Raw: []byte(`{"commandRules":[]}`)}}).ForAdmin(app); got != "" {
		t.Errorf("taking a rule back is an admin's: %s", got)
	}
	// A command the agent found out runs by itself only when trusted.
	if (&ChangeCommand{Argv: []string{"occ"}, Effect: EffectRead}).ByItself() || !(&ChangeCommand{Help: []string{"occ"}, Effect: EffectRead}).Quiet() ||
		(&ChangeCommand{Argv: []string{"occ"}, Trusted: true, Effect: EffectChange}).Quiet() {
		t.Error("ByItself and Quiet")
	}
	if got := ArgvText([]string{"occ", "group:add", "Sales Team", "x\u202ey"}); got != `occ group:add "Sales Team" "x\u202ey"` {
		t.Errorf("argv text: %q", got)
	}
}

// The command that gets an admin's new password is an admin's to set
// (E-635): a change of it never applies itself, not even on an app without
// data, and SetsReset tells it from one that leaves it or takes it away.
func TestSetsReset(t *testing.T) {
	reset := []string{"occ", "user:resetpassword", "admin"}
	raw := `{"firstSignIn":{"login":"admin","reset":["occ","user:resetpassword","admin"]}}`
	if (ChangeRequestSpec{Action: "update", Patch: &apiextensionsv1.JSON{Raw: []byte(raw)}, AskedFor: "x"}).WhyPerson(&App{}) == "" {
		t.Error("a new reset command applies itself")
	}
	with := func(f *FirstSignIn) *AppSpec { return &AppSpec{FirstSignIn: f} }
	for name, c := range map[string]struct {
		from, to *FirstSignIn
		want     bool
	}{
		"added":            {nil, &FirstSignIn{Reset: reset}, true},
		"other command":    {&FirstSignIn{Reset: []string{"occ"}}, &FirstSignIn{Reset: reset}, true},
		"other container":  {&FirstSignIn{Reset: reset}, &FirstSignIn{Reset: reset, Container: "cron"}, true},
		"the same":         {&FirstSignIn{Reset: reset}, &FirstSignIn{Reset: reset, Pending: true}, false},
		"taken away":       {&FirstSignIn{Reset: reset}, nil, false},
		"never one at all": {nil, &FirstSignIn{Way: "wizard"}, false},
	} {
		if got := SetsReset(with(c.from), with(c.to)); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
