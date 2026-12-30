package controller

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// Of several instances the one that writes says where the database is, and
// the app's own pods never do (E-1825).
func TestDatabaseOn(t *testing.T) {
	instance := func(node string, state corev1.PodPhase, labels map[string]string) corev1.Pod {
		return corev1.Pod{ObjectMeta: metav1.ObjectMeta{Labels: labels}, Spec: corev1.PodSpec{NodeName: node}, Status: corev1.PodStatus{Phase: state}}
	}
	page := instance("a", corev1.PodRunning, map[string]string{"app": "web"})
	copied := instance("b", corev1.PodRunning, map[string]string{"cnpg.io/cluster": "db", "cnpg.io/instanceRole": "replica"})
	writes := instance("c", corev1.PodRunning, map[string]string{"cnpg.io/cluster": "db", "cnpg.io/instanceRole": "primary"})
	for name, c := range map[string]struct {
		pods []corev1.Pod
		want string
	}{
		"the one that writes": {[]corev1.Pod{page, copied, writes}, "c"},
		"mysql":               {[]corev1.Pod{page, instance("d", corev1.PodRunning, map[string]string{labelDatabase: "mysql"})}, "d"},
		"none runs":           {[]corev1.Pod{page, instance("d", corev1.PodPending, map[string]string{labelDatabase: "mysql"})}, ""},
	} {
		if got := databaseOn(c.pods); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
