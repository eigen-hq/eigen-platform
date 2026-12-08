package cell

import (
	"fmt"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// An app runs on a machine of its architecture and site, a sensitive one
// only on a trusted machine, a personal one never on a trusted machine
// (E-350).
func TestAllows(t *testing.T) {
	arm := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{corev1.LabelArchStable: "arm64"}}}
	fraTrusted, fra, none := Machine{Site: "fra", Trusted: true}, Machine{Site: "fra"}, Machine{}
	for _, c := range []struct {
		name string
		spec cellv1.AppSpec
		m    Machine
		want bool
	}{
		{"anything anywhere", cellv1.AppSpec{}, none, true},
		{"its site", cellv1.AppSpec{Placement: cellv1.Placement{Site: "fra"}}, fra, true},
		{"another site", cellv1.AppSpec{Placement: cellv1.Placement{Site: "hel"}}, fra, false},
		{"no site set", cellv1.AppSpec{Placement: cellv1.Placement{Site: "fra"}}, none, false},
		{"sensitive on trusted", cellv1.AppSpec{Placement: cellv1.Placement{Sensitive: true}}, fraTrusted, true},
		{"sensitive on untrusted", cellv1.AppSpec{Placement: cellv1.Placement{Sensitive: true}}, fra, false},
		{"personal on trusted", cellv1.AppSpec{Owner: "alice"}, fraTrusted, false},
		{"personal on untrusted", cellv1.AppSpec{Owner: "alice"}, fra, true},
		{"company app on trusted", cellv1.AppSpec{}, fraTrusted, true},
		{"its architecture", cellv1.AppSpec{Architectures: []cellv1.Architecture{"arm64"}}, none, true},
		{"another architecture", cellv1.AppSpec{Architectures: []cellv1.Architecture{"amd64"}}, none, false},
	} {
		if got := Allows(&c.spec, arm, c.m); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// Planned work is an admin's window while it lasts, else what the
// machine's watchdog says while it renews it, in its own shape (E-420).
func TestPlannedWork(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	mark := func(checked, kind string, began time.Duration) *corev1.Node {
		return &corev1.Node{ObjectMeta: metav1.ObjectMeta{Annotations: map[string]string{
			PlannedAnnotation: fmt.Sprintf("%s %s %d", checked, kind, now.Add(-began).Unix())}}}
	}
	fresh := fmt.Sprint(now.Add(-time.Minute).Unix())
	ready := func(n *corev1.Node, since time.Time) *corev1.Node {
		n.Status.Conditions = []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue, LastTransitionTime: metav1.NewTime(since)}}
		return n
	}
	back := func(n *corev1.Node) *corev1.Node { return ready(n, now.Add(-30*time.Second)) }
	window := Machine{Planned: &Window{Until: now.Add(time.Hour), By: "anna"}}
	for _, c := range []struct {
		name string
		n    *corev1.Node
		m    Machine
		want string
	}{
		{"none", &corev1.Node{}, Machine{}, ""},
		{"a window", &corev1.Node{}, window, "window"},
		{"a window that ended", &corev1.Node{}, Machine{Planned: &Window{Until: now, By: "anna"}}, ""},
		{"a package upgrade", mark(fresh, "packages", time.Hour), Machine{}, "packages"},
		{"a package upgrade past 2 hours", mark(fresh, "packages", 3*time.Hour), Machine{}, ""},
		{"a long shutdown counts while renewed", mark(fresh, "shutdown", 3*time.Hour), Machine{}, "shutdown"},
		{"a mark not renewed", mark(fmt.Sprint(now.Add(-11*time.Minute).Unix()), "shutdown", 0), Machine{}, ""},
		{"a kind it does not know", mark(fresh, "holiday", 0), Machine{}, ""},
		{"no number", mark("soon", "packages", 0), Machine{}, ""},
		{"the window wins", mark(fresh, "packages", 0), window, "window"},
		{"a machine back from its reboot", back(mark(fresh, "shutdown", 0)), Machine{}, ""},
		{"a machine ready all through its update", ready(mark(fresh, "packages", 0), now.Add(-time.Hour)), Machine{}, "packages"},
	} {
		got := ""
		if w := PlannedWork(c.n, c.m, now); w != nil {
			got = w.Kind
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
