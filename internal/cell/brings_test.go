package cell

import (
	"encoding/json"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/catalog"
)

func patched(t *testing.T, app *cellv1.App, patch json.RawMessage) *cellv1.App {
	t.Helper()
	out := app.DeepCopy()
	if patch == nil {
		return out
	}
	next, _, err := cellv1.ChangeRequestSpec{Patch: &apiextensionsv1.JSON{Raw: patch}}.Next(app)
	if err != nil {
		t.Fatal(err)
	}
	out.Spec = next
	return out
}

// An update brings what the version needs, keeps what people and agents set,
// and leaves to an admin what would let the app do more (E-1170).
func TestBrings(t *testing.T) {
	env := func(kv ...string) (out []corev1.EnvVar) {
		for i := 0; i < len(kv); i += 2 {
			out = append(out, corev1.EnvVar{Name: kv[i], Value: kv[i+1]})
		}
		return out
	}
	memory := func(m string) corev1.ResourceRequirements {
		return corev1.ResourceRequirements{Limits: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse(m)}}
	}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "hr", UID: "u1"}, Spec: cellv1.AppSpec{Version: "0.1.2", Title: "Our people", Source: cellv1.Source{Image: &cellv1.ImageSource{
		Repository: "ghcr.io/x/hr", Env: append(env("LOG", "debug", "THEME", "blue", "OURS", "1", "OLD", "a"),
			corev1.EnvVar{Name: "KEY", Value: "plain"}), Resources: memory("1Gi"),
		Probes: &cellv1.Probes{Ready: &cellv1.Probe{Path: "/healthz"}}}},
		Needs:  cellv1.Needs{Outbound: []cellv1.Outbound{{Port: 587, Protocol: corev1.ProtocolTCP}}, Volumes: []cellv1.Volume{{Name: "data", Size: resource.MustParse("20Gi")}}},
		Access: cellv1.Access{Subdomain: "people", Groups: []string{"hr"}, Port: 8080, Auth: cellv1.Auth{Mode: "oidc"}}}}
	app.Annotations = map[string]string{cellv1.AnnotationChosen: `["source.image.env.THEME.value","source.image.env.GONE.name","source.image.env.GONE.value"]`}
	entry := &cellv1.App{Spec: cellv1.AppSpec{Version: "0.1.4", Title: "Eigen HR", Source: cellv1.Source{Image: &cellv1.ImageSource{
		Repository: "ghcr.io/x/hr", Env: append(env("TOOLS", "{{ .auth.appTools.url }}", "GONE", "x", "THEME", "red", "LOG", "info", "OLD", "b"),
			corev1.EnvVar{Name: "KEY", ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{Key: "k"}}}), Resources: memory("512Mi"),
		Probes: &cellv1.Probes{Ready: &cellv1.Probe{Command: []string{"ready"}}}}},
		Needs: cellv1.Needs{Outbound: []cellv1.Outbound{{Port: 587, Purpose: "mail"}}, Volumes: []cellv1.Volume{{Name: "data", Size: resource.MustParse("1Gi")}, {Name: "files", Size: resource.MustParse("1Gi")}},
			Credentials: []cellv1.Credential{{Name: "API_KEY"}}},
		Backup: cellv1.BackupPolicy{Hooks: []cellv1.BackupHook{{Name: "copy", When: "before", Container: "app", Command: []string{"backup"}}}},
		Access: cellv1.Access{Subdomain: "hr", Port: 8080, Auth: cellv1.Auth{Mode: "oidc"}, AppTools: []cellv1.AppTools{{App: "office"}}}}}
	// An agent set LOG in a change that went through.
	prev := app.DeepCopy()
	prev.Spec.Source.Image.Env[0].Value = "info"
	raw, err := json.Marshal(prev.Spec)
	if err != nil {
		t.Fatal(err)
	}
	patch, err := json.Marshal(map[string]any{"source": map[string]any{"image": map[string]any{"env": app.Spec.Source.Image.Env}}})
	if err != nil {
		t.Fatal(err)
	}
	changes := []cellv1.ChangeRequest{{Spec: cellv1.ChangeRequestSpec{App: "hr", Requester: cellv1.Requester{Kind: "Agent"}, Patch: &apiextensionsv1.JSON{Raw: patch}},
		Status: cellv1.ChangeRequestStatus{AppUID: "u1", Phase: cellv1.RunSucceeded, PreviousSpec: &apiextensionsv1.JSON{Raw: raw}}}}

	form, name := Form(app, entry, nil, changes)
	next := patched(t, app, form)
	i := next.Spec.Source.Image
	var got []string
	for _, e := range i.Env {
		if got = append(got, e.Name+"="+e.Value); e.ValueFrom != nil {
			got[len(got)-1] = e.Name + " from a secret " + e.Value
		}
	}
	if s := strings.Join(got, ", "); s != "TOOLS={{ .auth.appTools.url }}, THEME=blue, LOG=debug, OLD=b, KEY from a secret , OURS=1" {
		t.Errorf("settings: %s", s)
	}
	if m := i.Resources.Limits.Memory().String(); m != "1Gi" || i.Probes.Ready.Path != "" || len(i.Probes.Ready.Command) != 1 {
		t.Errorf("memory %s, probe %+v", m, i.Probes.Ready)
	}
	n := next.Spec.Needs
	if len(n.Volumes) != 2 || n.Volumes[0].Size.String() != "20Gi" || len(n.Outbound) != 1 || len(n.Credentials) != 1 || !n.Credentials[0].Optional {
		t.Errorf("needs: %+v", n)
	}
	if a := next.Spec.Access; next.Spec.Title != "Our people" || next.Spec.Version != "0.1.2" || a.Subdomain != "people" || len(a.Groups) != 1 || len(a.AppTools) != 0 || len(next.Spec.Backup.Hooks) != 1 {
		t.Errorf("app: %+v", next.Spec)
	}
	if why := app.BeyondCatalog(next.Spec); why != "" || name == "" {
		t.Errorf("the update is refused: %s", why)
	}
	asks := NewRights(app, entry, nil, changes)
	if string(asks) != `{"access":{"appTools":[{"app":"office"}]}}` {
		t.Errorf("asks for %s", asks)
	}
	if app.BeyondCatalog(patched(t, app, asks).Spec) == "" || app.BeyondCatalog(patched(t, app, json.RawMessage(`{"access":{"groups":["all"]}}`)).Spec) == "" {
		t.Error("the operator gives an app more, or to others, by itself")
	}
	// Someone who took a right away is not asked for it again.
	app.Annotations[cellv1.AnnotationChosen] = `["access.appTools"]`
	if asks := NewRights(app, entry, nil, changes); asks != nil {
		t.Errorf("asks again for %s", asks)
	}
	if form, _ := Form(app, entry, []cellv1.Deploy{{Spec: cellv1.DeploySpec{Start: &cellv1.DeployStart{Name: "hr", AppUID: "u1"}}}}, changes); form != nil {
		t.Error("an app from Deploy is set up anew")
	}
	// A setting that reads what the app waits for waits with it.
	entry.Spec.Needs.Traces = &cellv1.Traces{Path: "/in"}
	entry.Spec.Source.Image.Env = append(entry.Spec.Source.Image.Env, env("TRACES", "{{ .traces.secretName }}")...)
	if form, _ := Form(app, entry, nil, changes); strings.Contains(string(form), "TRACES") || !strings.Contains(string(form), "hooks") {
		t.Errorf("brings %s", form)
	}
	if asks := NewRights(app, entry, nil, changes); !strings.Contains(string(asks), "TRACES") || !strings.Contains(string(asks), `"traces"`) {
		t.Errorf("asks for %s", asks)
	}
}

// Every entry of the catalog comes in whole from a bare app of its image, in
// an update and one yes, and an app that has it all is left alone.
func TestBringsTheCatalog(t *testing.T) {
	entries, err := catalog.Entries(catalog.FS)
	if err != nil {
		t.Fatal(err)
	}
	for i := range entries {
		e := &entries[i]
		if e.Spec.Source.Image == nil || e.Name == "hermes" {
			continue
		}
		rest := func(app *cellv1.App) (form, asks string) {
			f, _ := Form(app, e, nil, nil)
			return string(f), string(NewRights(app, e, nil, nil))
		}
		if form, asks := rest(e); form != "" || asks != "" {
			t.Errorf("%s: as the catalog has it, still brings %s, asks for %s", e.Name, form, asks)
		}
		old := e.DeepCopy()
		old.Spec.Needs, old.Spec.Backup, old.Spec.CommandRules = cellv1.Needs{}, cellv1.BackupPolicy{}, nil
		old.Spec.Access.AppTools, old.Spec.Access.PlatformAPI, old.Spec.Access.PlatformEvents = nil, nil, nil
		old.Spec.Source.Image = &cellv1.ImageSource{Repository: e.Spec.Source.Image.Repository, Tag: e.Spec.Source.Image.Tag}
		form, _ := Form(old, e, nil, nil)
		now := patched(t, old, form)
		if again, _ := rest(now); again != "" {
			t.Errorf("%s: brings more after its update: %s", e.Name, again)
		}
		if why := old.BeyondCatalog(now.Spec); why != "" {
			t.Errorf("%s: the update is refused: %s", e.Name, why)
		}
		if form, asks := rest(patched(t, now, NewRights(now, e, nil, nil))); form != "" || asks != "" {
			t.Errorf("%s: after the yes still brings %s, asks for %s", e.Name, form, asks)
		}
	}
}
