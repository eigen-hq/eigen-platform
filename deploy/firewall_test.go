package deploy

import (
	"path"
	"slices"
	"strings"
	"testing"
	"text/template"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/yaml"
)

// object decodes the object of a kind and name in a manifest.
func object(t *testing.T, file, kind, name string, into any) {
	t.Helper()
	for _, doc := range strings.Split(read(t, file), "\n---\n") {
		var m map[string]any
		if err := yaml.Unmarshal([]byte(doc), &m); err != nil {
			t.Fatal(err)
		}
		if m["kind"] == kind && dig(m, "metadata", "name") == name {
			if err := yaml.Unmarshal([]byte(doc), into); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
	t.Fatalf("no %s %s in %s", kind, name, file)
}

// The web firewall starts only when each configuration of ours it names is
// where it looks for it (E-940). What it lets through and refuses is
// replayed by test/detection.sh.
func TestFirewallConfigIsMounted(t *testing.T) {
	var cm corev1.ConfigMap
	object(t, "base/crowdsec.yaml", "ConfigMap", "cell-crowdsec", &cm)
	var d appsv1.Deployment
	object(t, "base/crowdsec.yaml", "Deployment", "cell-crowdsec", &d)
	var source struct {
		Configs []string `json:"appsec_configs"`
	}
	if err := yaml.Unmarshal([]byte(cm.Data["appsec.yaml"]), &source); err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, m := range d.Spec.Template.Spec.Containers[0].VolumeMounts {
		if path.Dir(m.MountPath) != "/etc/crowdsec/appsec-configs" {
			continue
		}
		for _, v := range d.Spec.Template.Spec.Volumes {
			if v.Name != m.Name || v.ConfigMap == nil {
				continue
			}
			for _, item := range v.ConfigMap.Items {
				var conf struct{ Name string }
				if item.Path == m.SubPath && yaml.Unmarshal([]byte(cm.Data[item.Key]), &conf) == nil {
					found[conf.Name] = true
				}
			}
		}
	}
	ours := slices.DeleteFunc(source.Configs, func(c string) bool { return !strings.HasPrefix(c, "cell/") })
	if len(ours) == 0 {
		t.Error("the firewall names no configuration of ours")
	}
	for _, c := range ours {
		if !found[c] {
			t.Errorf("%s is not mounted", c)
		}
	}
}

// A refused visitor reads what is true for them (E-940): their address is
// blocked for hours, or only this one request was not taken.
func TestRefusedPage(t *testing.T) {
	var cm corev1.ConfigMap
	object(t, "base/ingress-address.yaml", "ConfigMap", "cell-refused-pages", &cm)
	page, err := template.New("ban").Parse(cm.Data["ban.html"])
	if err != nil {
		t.Fatal(err)
	}
	const blocked, once = "This address is blocked for a while", "This did not go through"
	for reason, want := range map[string][2]string{"LAPI": {blocked, once}, "APPSEC": {once, blocked}} {
		var b strings.Builder
		if err := page.Execute(&b, map[string]string{"RemediationReason": reason, "ClientIP": "198.51.100.20"}); err != nil {
			t.Fatal(err)
		}
		got := b.String()
		if !strings.Contains(got, "<h1>"+want[0]) || strings.Contains(got, want[1]) || strings.Contains(got, "4 hours") != (reason == "LAPI") {
			t.Errorf("%s: %s", reason, got[strings.Index(got, "<main>"):])
		}
	}
}
