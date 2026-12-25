package v1alpha1

import (
	"slices"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// What the platform can undo applies itself, what a person starts needs
// their request, and what deletes for good or stays given needs their yes
// either way (E-690).
func TestWhyPerson(t *testing.T) {
	image := &App{ObjectMeta: metav1.ObjectMeta{Name: "wiki"}, Spec: AppSpec{Title: "Wiki", Version: "1.0",
		Source: Source{Image: &ImageSource{Repository: "example/wiki", Env: []corev1.EnvVar{{Name: "LOG", Value: "info"}},
			Containers: []Container{{Name: "worker", Repository: "example/worker", Tag: "1"}}}},
		Needs:      Needs{Database: &Database{Engine: "postgres"}, Volumes: []Volume{{Name: "data", Size: resource.MustParse("1Gi"), MountPath: "/data"}}},
		Access:     Access{Subdomain: "wiki", Port: 80, Auth: Auth{Mode: "oidc"}, Groups: []string{"sales"}},
		SafeConfig: SafeConfig{Env: []string{"LOG"}}}}
	chart := &App{ObjectMeta: metav1.ObjectMeta{Name: "git"}, Spec: AppSpec{Version: "1", Source: Source{Helm: &HelmSource{Repo: "https://c", Chart: "git", Version: "1"}}}}
	personal := image.DeepCopy()
	personal.Spec.Owner = "ada"
	// Without data of its own; the second works on a shared database.
	empty := image.DeepCopy()
	empty.Spec.Needs = Needs{}
	shares := empty.DeepCopy()
	shares.Spec.Needs.SharedDatabase = "sales"
	try := image.DeepCopy()
	try.Spec.CopyOf = &CopyOf{App: "x", Backup: "b", Trial: true}
	placed := image.DeepCopy()
	placed.Spec.Placement.Site = "frankfurt"
	chosen := image.DeepCopy()
	chosen.Annotations = map[string]string{AnnotationChosen: `["autoUpdate","source.image.env.LOG","source.image.resources.limits.memory","title"]`}

	const alone, asked, yes = "alone", "asked", "yes"
	for name, c := range map[string]struct {
		app    *App
		action string
		patch  string
		want   string
		edit   func(*ChangeRequestSpec)
	}{
		"restart":                {app: chart, action: "restart", want: alone},
		"new version with data":  {app: image, patch: `{"version":"2.0","digests":{"2.0":"sha256:0a"},"architectures":["amd64"]}`, want: alone},
		"new chart version":      {app: chart, patch: `{"version":"2","source":{"helm":{"version":"2"}}}`, want: alone},
		"chart values":           {app: chart, patch: `{"source":{"helm":{"values":{"a":1}}}}`, want: asked},
		"chart memory":           {app: chart, patch: `{"source":{"helm":{"values":{"runner":{"resources":{"limits":{"memory":"1Gi"}}}}}}}`, want: alone},
		"chart gpu":              {app: chart, patch: `{"source":{"helm":{"values":{"resources":{"limits":{"nvidia.com/gpu":"1"}}}}}}`, want: asked},
		"no backup, new version": {app: personal, patch: `{"version":"2.0"}`, want: yes},
		"no backup, resources":   {app: personal, patch: `{"source":{"image":{"resources":{"limits":{"memory":"1Gi"}}}}}`, want: alone},
		"a copy's new version":   {app: try, patch: `{"version":"2.0"}`, want: alone},
		"a tag that reads":       {app: image, patch: `{"source":{"image":{"tag":"{{ .database.user }}"}}}`, want: asked},
		"sidecar tag":            {app: image, patch: `{"source":{"image":{"containers":[{"name":"worker","repository":"example/worker","tag":"2"}]}}}`, want: alone},
		"sidecar image":          {app: image, patch: `{"source":{"image":{"containers":[{"name":"worker","repository":"evil/worker","tag":"1"}]}}}`, want: asked},
		"image":                  {app: image, patch: `{"source":{"image":{"repository":"evil/wiki"}}}`, want: asked},
		"safe setting":           {app: image, patch: `{"source":{"image":{"env":[{"name":"LOG","value":"debug"}]}}}`, want: alone},
		"other setting":          {app: image, patch: `{"source":{"image":{"env":[{"name":"LOG","value":"info"},{"name":"ADMIN","value":"x"}]}}}`, want: asked},
		"placement":              {app: image, patch: `{"placement":{"site":"berlin"}}`, want: alone},
		"off its site":           {app: placed, patch: `{"placement":{"site":"berlin"}}`, want: asked},
		"more disk":              {app: image, patch: `{"needs":{"volumes":[{"name":"data","size":"5Gi","mountPath":"/data"}],"database":{"size":"3Gi"}}}`, want: alone},
		"no volume":              {app: image, patch: `{"needs":{"volumes":null}}`, want: yes},
		"no database":            {app: image, patch: `{"needs":{"database":null}}`, want: yes},
		"groups":                 {app: image, patch: `{"access":{"groups":["sales","marketing"]}}`, want: asked},
		"reach narrows":          {app: image, patch: `{"access":{"reach":"network"}}`, want: alone},
		"internet":               {app: image, patch: `{"needs":{"internet":true}}`, want: asked},
		"port out":               {app: image, patch: `{"needs":{"outbound":[{"port":993}]}}`, want: asked},
		"version and groups":     {app: image, patch: `{"version":"2.0","access":{"groups":[]}}`, want: asked},
		"pause":                  {app: image, patch: `{"paused":true}`, want: asked},
		"health":                 {app: image, patch: `{"health":{"path":"/x"}}`, want: asked},
		"another check":          {app: image, patch: `{"source":{"image":{"probes":{"live":{"path":"/x"}}}}}`, want: alone},
		"a check's command":      {app: image, patch: `{"source":{"image":{"probes":{"live":{"command":["sh"]}}}}}`, want: asked},
		"its name":               {app: image, patch: `{"title":"Books"}`, want: asked},
		"what it is for":         {app: image, patch: `{"usedFor":"bookkeeping"}`, want: asked},
		"backups":                {app: image, patch: `{"backup":{"schedule":"weekly"}}`, want: yes},
		"safe list":              {app: image, patch: `{"safeConfig":{"env":["ADMIN"]}}`, want: yes},
		"owner":                  {app: image, patch: `{"owner":"bob"}`, want: yes},
		"held version":           {app: chosen, patch: `{"version":"2.0"}`, want: asked},
		"a person's setting":     {app: chosen, patch: `{"source":{"image":{"env":[{"name":"LOG","value":"debug"}]}}}`, want: asked},
		"a person's size":        {app: chosen, patch: `{"source":{"image":{"resources":{"limits":{"memory":"1Gi"}}}}}`, want: asked},
		"beside a person's size": {app: chosen, patch: `{"source":{"image":{"resources":{"limits":{"cpu":"1"}}}}}`, want: alone},
		"whole manifest":         {app: image, patch: `{}`, want: yes, edit: func(s *ChangeRequestSpec) { s.Replace = &apiextensionsv1.JSON{Raw: []byte(`{}`)} }},
		"remove":                 {app: image, action: "remove", want: asked},
		"remove a trial":         {app: try, action: "remove", want: alone},
		"delete data":            {app: image, action: "remove", want: yes, edit: func(s *ChangeRequestSpec) { s.DeleteData = true }},
		"restore":                {app: image, action: "restore", want: asked},
		"one file back":          {app: image, action: "restore", want: alone, edit: func(s *ChangeRequestSpec) { s.Path = "data/a" }},
		"direct":                 {app: image, action: "direct", want: yes},
		"reconnect":              {app: image, action: "reconnect", want: yes},
		"command":                {app: image, action: "command", want: asked, edit: func(s *ChangeRequestSpec) { s.Command = &ChangeCommand{Argv: []string{"occ"}, Effect: EffectChange} }},
		"deleting command":       {app: image, action: "command", want: yes, edit: func(s *ChangeRequestSpec) { s.Command = &ChangeCommand{Argv: []string{"occ"}, Effect: EffectDelete} }},
		"command, no backup":     {app: personal, action: "command", want: yes, edit: func(s *ChangeRequestSpec) { s.Command = &ChangeCommand{Argv: []string{"occ"}, Effect: EffectChange} }},
		"command, no data":       {app: empty, action: "command", want: asked, edit: func(s *ChangeRequestSpec) { s.Command = &ChangeCommand{Argv: []string{"occ"}, Effect: EffectChange} }},
		"command, shared data":   {app: shares, action: "command", want: yes, edit: func(s *ChangeRequestSpec) { s.Command = &ChangeCommand{Argv: []string{"occ"}, Effect: EffectChange} }},
		"help":                   {app: image, action: "command", want: alone, edit: func(s *ChangeRequestSpec) { s.Command = &ChangeCommand{Help: []string{"occ"}, Effect: EffectRead} }},
	} {
		s := ChangeRequestSpec{App: c.app.Name, Action: c.action}
		if c.patch != "" {
			s.Action, s.Patch = "update", &apiextensionsv1.JSON{Raw: []byte(c.patch)}
		}
		if c.edit != nil {
			c.edit(&s)
		}
		why := s.WhyPerson(c.app)
		s.AskedFor = "do it"
		still := s.WhyPerson(c.app)
		got := yes
		switch {
		case why == "":
			got = alone
		case still == "":
			got = asked
		}
		if got != c.want || why == "" && still != "" {
			t.Errorf("%s: %s, want %s (%q, asked for: %q)", name, got, c.want, why, still)
		}
	}
	why := ChangeRequestSpec{Action: "update", Patch: &apiextensionsv1.JSON{Raw: []byte(`{"title":"Docs"}`)}}.WhyPerson(chosen)
	if why != "a person set the app's name" {
		t.Errorf("why: %q", why)
	}
}

// What a person sets is remembered, but for the version, which only
// autoUpdate holds.
func TestChoose(t *testing.T) {
	app := &App{Spec: AppSpec{Version: "1", Source: Source{Image: &ImageSource{Repository: "a/b", Tag: "1"}}}}
	next := *app.Spec.DeepCopy()
	next.Version, next.Source.Image.Tag = "2", "2"
	app.Choose(next)
	if len(app.Annotations) != 0 {
		t.Errorf("a version is a choice: %v", app.Annotations)
	}
	next.Placement.Site, next.Needs.Volumes = "berlin", []Volume{{Name: "data", Size: resource.MustParse("1Gi")}}
	app.Choose(next)
	app.Spec = next
	next.AutoUpdate = true
	app.Choose(next)
	if got := app.Chosen(); !slices.Equal(got, []string{"autoUpdate", "needs.volumes.data.name", "needs.volumes.data.size", "placement.site"}) {
		t.Errorf("chosen: %v", got)
	}
}

// What a change opens is named, so the API finds it in the request.
func TestWidens(t *testing.T) {
	cur := AppSpec{Source: Source{Image: &ImageSource{Repository: "a/wiki"}}, Access: Access{Subdomain: "wiki", Port: 80, Auth: Auth{Mode: "oidc"}, Groups: []string{"sales"}, Reach: "network"}}
	next := *cur.DeepCopy()
	yes := true
	next.Access.Groups, next.Access.Domain, next.Access.Reach = []string{"sales", "marketing"}, "wiki.example.com", "anyone"
	next.Needs.Outbound, next.Needs.Internet = []Outbound{{Port: 445, Address: "nas.lan"}, {Port: 993}}, &yes
	next.Source.Image.Repository = "ghcr.io/other/pad"
	named, kinds := Widens("wiki", cur, next)
	if want := []string{"marketing", "wiki.example.com", "nas.lan", "993", "ghcr.io/other/pad"}; !slices.Equal(named, want) {
		t.Errorf("named %v, want %v", named, want)
	}
	if len(kinds) != 2 || !strings.Contains(kinds[0], "more places") || !strings.Contains(kinds[1], "internet") {
		t.Errorf("kinds %v", kinds)
	}
	shown := *cur.DeepCopy()
	shown.TraceModels = true
	if _, kinds := Widens("wiki", cur, shown); len(kinds) != 1 || !strings.Contains(kinds[0], "write to the app's AI") {
		t.Errorf("model calls shown: %v", kinds)
	}
	// Reading more into Knowledge widens rights, a place kept out does not (E-920).
	read, less := *cur.DeepCopy(), *cur.DeepCopy()
	read.Knowledge, less.Knowledge = &Knowledge{Read: true}, &Knowledge{Read: true, LeaveOut: []string{"salaries"}}
	if _, kinds := Widens("wiki", cur, read); len(kinds) != 1 || !strings.Contains(kinds[0], "findable") {
		t.Errorf("read into Knowledge: %v", kinds)
	}
	if !ReadsMore(&less, &read) || ReadsMore(&read, &less) || ReadsMore(&read, &cur) {
		t.Error("what reads more")
	}
	// Nor does saying what everyone in the app sees, saying it otherwise does (E-1194).
	ruled := *read.DeepCopy()
	ruled.Knowledge.Shared = []SharedData{{Table: "notes", Where: "private = false"}}
	if ReadsMore(&read, &ruled) || ReadsMore(&ruled, ruled.DeepCopy()) || !ReadsMore(&ruled, &read) {
		t.Error("what reads more, with a rule for what is shared")
	}
	if named, kinds := Widens("wiki", cur, cur); named != nil || kinds != nil {
		t.Errorf("nothing changed: %v %v", named, kinds)
	}
}

// What only the platform's side of an app changes needs no backup, and a
// setting waits for none where there is no place for one; another build,
// moved data and work on the data do (E-910).
func TestNeedsCopy(t *testing.T) {
	app := &App{ObjectMeta: metav1.ObjectMeta{Name: "wiki"}, Spec: AppSpec{Title: "Wiki", Version: "1.0",
		Source: Source{Image: &ImageSource{Repository: "example/wiki"}},
		Needs:  Needs{Volumes: []Volume{{Name: "data", Size: resource.MustParse("1Gi"), MountPath: "/data"}}},
		Access: Access{Subdomain: "wiki", Port: 80, Auth: Auth{Mode: "oidc"}}}}
	for name, c := range map[string]struct {
		action, patch string
		around, copy  bool
	}{
		"who opens it":  {patch: `{"access":{"groups":["sales"]}}`, around: true},
		"in Knowledge":  {patch: `{"knowledge":{"read":true}}`, around: true},
		"its name":      {patch: `{"title":"Handbook"}`, around: true},
		"name and more": {patch: `{"title":"Handbook","version":"2.0"}`, copy: true},
		"its port":      {patch: `{"access":{"port":81}}`},
		"a setting":     {patch: `{"source":{"image":{"env":[{"name":"LOG","value":"debug"}]}}}`},
		"a pause":       {patch: `{"paused":true}`},
		"a new version": {patch: `{"version":"2.0"}`, copy: true},
		"other data":    {patch: `{"needs":{"volumes":[]}}`, copy: true},
		"nothing":       {patch: `{}`},
		"a removal":     {action: "remove"},
		"a restore":     {action: "restore", copy: true},
		"a command":     {action: "command", copy: true},
	} {
		s := ChangeRequestSpec{App: "wiki", Action: c.action}
		if c.patch != "" {
			s.Action, s.Patch = "update", &apiextensionsv1.JSON{Raw: []byte(c.patch)}
		}
		if got := s.AroundApp(app.Spec); got != c.around {
			t.Errorf("%s: around the app %v", name, got)
		}
		if got := s.NeedsCopy(app); got != c.copy {
			t.Errorf("%s: needs a copy %v", name, got)
		}
	}
}
