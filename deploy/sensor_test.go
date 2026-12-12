package deploy

import (
	"slices"
	"strings"
	"testing"

	"sigs.k8s.io/yaml"

	"github.com/eigen-hq/eigen-platform/internal/sensor"
)

// The sensor's rules exist twice: as Falco's for apps on the machine, and
// in Go for the sandbox's reports (E-516). Both hold the same lists, and
// node.sh points every sandbox at the socket the watcher listens on, with
// what the watcher reads.
func TestSensor(t *testing.T) {
	var docs []map[string]any
	for _, doc := range strings.Split(read(t, "base/sensor.yaml"), "\n---\n") {
		var m map[string]any
		if err := yaml.Unmarshal([]byte(doc), &m); err != nil {
			t.Fatal(err)
		}
		docs = append(docs, m)
	}
	var rules []map[string]any
	for _, d := range docs {
		if dig(d, "metadata", "name") == "cell-sensor-falco" {
			if err := yaml.Unmarshal([]byte(dig(d, "data", "rules.yaml").(string)), &rules); err != nil {
				t.Fatal(err)
			}
		}
	}
	lists := map[string][]string{}
	tags := map[string]bool{}
	for _, r := range rules {
		if name, ok := r["list"].(string); ok {
			for _, item := range r["items"].([]any) {
				lists[name] = append(lists[name], item.(string))
			}
		}
		for _, tag := range asList(r["tags"]) {
			tags[strings.TrimPrefix(tag, "cell.")] = true
		}
	}
	for name, want := range sensor.Lists {
		if !slices.Equal(lists[name], want) {
			t.Errorf("Falco's list %s is %v, internal/sensor's %v", name, lists[name], want)
		}
	}
	for _, rule := range sensor.Rules {
		if !tags[rule] {
			t.Errorf("no Falco rule is tagged cell.%s", rule)
		}
	}
	if want := "sandbox_watch='" + sensor.PodInitConfig(sensor.Socket) + "'"; !strings.Contains(string(node), want) {
		t.Errorf("node.sh does not point the sandboxes at the watcher as internal/sensor does: %s", want)
	}
	ds := read(t, "base/sensor.yaml")
	if !strings.Contains(ds, "{name: SANDBOX_SOCKET, value: "+sensor.Socket+"}") {
		t.Errorf("the watcher does not listen on %s", sensor.Socket)
	}
}

func asList(v any) (out []string) {
	l, _ := v.([]any)
	for _, x := range l {
		out = append(out, x.(string))
	}
	return out
}
