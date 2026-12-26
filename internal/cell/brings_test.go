package cell

import (
	"encoding/json"
	"fmt"
	"slices"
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
	app.Spec.Knowledge = &cellv1.Knowledge{Read: true, LeaveOut: []string{"salaries"}}
	app.Annotations = map[string]string{cellv1.AnnotationChosen: `["knowledge.read","knowledge.leaveOut","source.image.env.THEME.value","source.image.env.GONE.name","source.image.env.GONE.value"]`}
	entry := &cellv1.App{Spec: cellv1.AppSpec{Version: "0.1.4", Title: "Eigen HR", Source: cellv1.Source{Image: &cellv1.ImageSource{
		Repository: "ghcr.io/x/hr", Env: append(env("TOOLS", "{{ .auth.appTools.url }}", "GONE", "x", "THEME", "red", "LOG", "info", "OLD", "b"),
			corev1.EnvVar{Name: "KEY", ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{Key: "k"}}}), Resources: memory("512Mi"),
		Probes: &cellv1.Probes{Ready: &cellv1.Probe{Command: []string{"ready"}}}}},
		Needs: cellv1.Needs{Outbound: []cellv1.Outbound{{Port: 587, Purpose: "mail"}}, Volumes: []cellv1.Volume{{Name: "data", Size: resource.MustParse("1Gi")}, {Name: "files", Size: resource.MustParse("1Gi")}},
			Credentials: []cellv1.Credential{{Name: "API_KEY"}}},
		Backup: cellv1.BackupPolicy{Hooks: []cellv1.BackupHook{{Name: "copy", When: "before", Container: "app", Command: []string{"backup"}}}},
		Access: cellv1.Access{Subdomain: "hr", Port: 8080, Auth: cellv1.Auth{Mode: "oidc"}, AppTools: []cellv1.AppTools{{App: "office"}}}}}
	entry.Spec.Knowledge = &cellv1.Knowledge{Shared: []cellv1.SharedData{{Table: "notes", Where: "private = false"}}}
	app.Spec.UsedFor, app.Spec.Words = "People", map[string]cellv1.Words{"de": {UsedFor: "Personal"}}
	entry.Spec.UsedFor, entry.Spec.Words = "People and hours", map[string]cellv1.Words{"de": {UsedFor: "Personal und Zeiten"}}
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
	if k := next.Spec.Knowledge; !k.Read || len(k.LeaveOut) != 1 || len(k.Shared) != 1 {
		t.Errorf("knowledge: %+v", k)
	}
	if a := next.Spec.Access; next.Spec.Title != "Our people" || next.Spec.Version != "0.1.2" || a.Subdomain != "people" || len(a.Groups) != 1 || len(a.AppTools) != 0 || len(next.Spec.Backup.Hooks) != 1 {
		t.Errorf("app: %+v", next.Spec)
	}
	if why := app.BeyondCatalog(next.Spec); why != "" || name == "" {
		t.Errorf("the update is refused: %s", why)
	}
	// What it is for in each language comes too, until a person says it (E-1250).
	if s := next.Spec; s.UsedFor != "People and hours" || s.Words["de"].UsedFor != "Personal und Zeiten" {
		t.Errorf("what it is for: %q, %+v", s.UsedFor, s.Words)
	}
	ours := app.DeepCopy()
	ours.Annotations[cellv1.AnnotationChosen] = `["usedFor"]`
	said, _ := Form(ours, entry, nil, changes)
	if s := patched(t, ours, said).Spec; s.UsedFor != "People" || s.Words["de"].UsedFor != "Personal" {
		t.Errorf("what a person said it is for went: %q, %+v", s.UsedFor, s.Words)
	}
	asks := NewRights(app, entry, nil, changes)
	// An agent's update that brings it needs nobody, unless the app is held at
	// its version or the update lets it do more.
	agents := func(app *cellv1.App, patch json.RawMessage) string {
		return cellv1.ChangeRequestSpec{App: "hr", Action: "update", Patch: &apiextensionsv1.JSON{Raw: patch}}.WhyPersonCatalog(app)
	}
	if why := agents(app, form); why != "" {
		t.Errorf("an agent's update waits: %s", why)
	}
	held := app.DeepCopy()
	held.Annotations[cellv1.AnnotationChosen] = `["autoUpdate"]`
	if agents(app, asks) == "" || agents(held, json.RawMessage(`{"version":"0.2.0"}`)) == "" {
		t.Error("an agent gives an app more, or moves one a person holds")
	}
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

// However an app of the catalog is set up otherwise than its entry, what an
// update or a yes brings it leaves it able to run; what cannot be filled on it
// stays away, before anything changes (E-1171). Umami, installed without the
// cell's sign-in, once stopped over an address of it.
func TestBringsOnlyWhatRuns(t *testing.T) {
	entries, err := catalog.Entries(catalog.FS)
	if err != nil {
		t.Fatal(err)
	}
	tree := func(t *testing.T, s cellv1.AppSpec) (m map[string]any) {
		raw, err := json.Marshal(s)
		if err != nil || json.Unmarshal(raw, &m) != nil {
			t.Fatal(err)
		}
		return m
	}
	for i := range entries {
		t.Run(entries[i].Name, func(t *testing.T) {
			t.Parallel()
			e := entries[i].DeepCopy()
			if e.Name == "hermes" {
				e.Spec.Owner, e.Spec.Assistant = "anna", &cellv1.AssistantSettings{} // as the API starts it
			}
			if why := e.Unfilled(); why != "" {
				t.Errorf("%s: its own manifest has no value for %s", e.Name, why)
			}
			if e.Spec.Source.Image == nil {
				return
			}
			// Every way an app can lack what its entry has: another sign-in, and
			// each need and right gone, alone or one name of it.
			type lack struct {
				name string
				from func(m map[string]any)
			}
			lacks := []lack{{"as it is", func(map[string]any) {}}}
			for _, mode := range []string{"none", "proxy", "oidc"} {
				lacks = append(lacks, lack{"signs in with " + mode, func(m map[string]any) {
					a := m["access"].(map[string]any)
					a["auth"] = map[string]any{"mode": mode}
				}})
			}
			for _, in := range []string{"needs", "access"} {
				part, _ := tree(t, e.Spec)[in].(map[string]any)
				for k, v := range part {
					if k == "auth" || k == "port" || k == "subdomain" {
						continue
					}
					lacks = append(lacks, lack{in + "." + k, func(m map[string]any) { delete(m[in].(map[string]any), k) }})
					list, _ := v.([]any)
					for j := range list {
						lacks = append(lacks, lack{fmt.Sprintf("%s.%s[%d]", in, k, j), func(m map[string]any) {
							p := m[in].(map[string]any)
							p[k] = slices.Delete(slices.Clone(p[k].([]any)), j, j+1)
						}})
					}
				}
			}
			for _, l := range lacks {
				// Its settings as an earlier version had them, or as the entry has
				// them but for those it could not have run with.
				for _, bare := range []bool{true, false} {
					for _, chosen := range []bool{true, false} {
						app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: e.Name, UID: "u1"}}
						m := tree(t, e.Spec)
						l.from(m)
						raw, err := json.Marshal(m)
						if err != nil || json.Unmarshal(raw, &app.Spec) != nil {
							t.Fatal(err)
						}
						if img := app.Spec.Source.Image; bare {
							app.Spec.Source.Image = &cellv1.ImageSource{Repository: img.Repository, Tag: img.Tag}
						} else if app.Unfilled() != "" {
							continue
						}
						if chosen {
							app.Annotations = map[string]string{cellv1.AnnotationChosen: fmt.Sprintf("[%q]", strings.Split(l.name, "[")[0])}
						}
						at := fmt.Sprintf("%s, %s, bare %t, chosen %t", e.Name, l.name, bare, chosen)
						form, _ := Form(app, e, nil, nil)
						asks := NewRights(app, e, nil, nil)
						now := patched(t, app, form)
						for when, next := range map[string]*cellv1.App{"after its update": now, "after a yes": patched(t, app, asks), "after both": patched(t, now, asks),
							"after a yes to what is left": patched(t, now, NewRights(now, e, nil, nil))} {
							if why := next.Unfilled(); why != "" {
								t.Errorf("%s: %s no value for %s", at, when, why)
							}
						}
						if l.name == "as it is" && bare && form == nil {
							t.Errorf("%s: brings nothing", at)
						}
					}
				}
			}
		})
	}

	// The case it is about: nothing at all comes, so nothing restarts.
	umami := entries[slices.IndexFunc(entries, func(a cellv1.App) bool { return a.Name == "umami" })]
	old := umami.DeepCopy()
	old.Spec.Source.Image = &cellv1.ImageSource{Repository: umami.Spec.Source.Image.Repository, Env: []corev1.EnvVar{{Name: "DATABASE_HOST", Value: "{{ .database.host }}"}}}
	old.Spec.Access.Auth, old.Spec.Access.Groups, old.Spec.Needs.Volumes, old.Spec.MCP = cellv1.Auth{Mode: "none"}, nil, nil, nil
	if form, _ := Form(old, &umami, nil, nil); form != nil || NewRights(old, &umami, nil, nil) != nil {
		t.Errorf("Umami without the cell's sign-in is brought %s", form)
	}

	// Mail a person switched off stays off with the settings that read it, and
	// holds up nothing else.
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "a", UID: "u1", Annotations: map[string]string{cellv1.AnnotationChosen: `["needs.mail"]`}},
		Spec: cellv1.AppSpec{Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "r"}}}}
	entry := app.DeepCopy()
	entry.Spec.Needs.Mail = true
	entry.Spec.Source.Image.Env = []corev1.EnvVar{{Name: "SMTP", Value: "{{ .mail.host }}"}, {Name: "NEW", Value: "{{ .cell.domain }}"}}
	entry.Spec.Source.Image.Containers = []cellv1.Container{{Name: "worker", Env: []corev1.EnvVar{{Name: "FROM", Value: "{{ .mail.from }}"}, {Name: "JOBS", Value: "2"}}}}
	form, _ := Form(app, entry, nil, nil)
	if s := string(form); !strings.Contains(s, "NEW") || !strings.Contains(s, "JOBS") || strings.Contains(s, "mail") {
		t.Errorf("without mail: %s", form)
	}
}
