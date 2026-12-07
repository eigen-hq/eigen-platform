package api

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	k8sfake "k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

// People get what an app printed for them; agents, assistants and viewers
// do not, and the platform's own pods in the namespace do not count.
func TestPrintedValuesRead(t *testing.T) {
	notes := installed("notes", "oidc")
	mine := installed("mine", "proxy")
	mine.Spec.Owner = "none-user"
	pod := func(app, name, container string, labels map[string]string) *corev1.Pod {
		return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "app-" + app, Labels: labels},
			Spec:   corev1.PodSpec{Containers: []corev1.Container{{Name: container}}},
			Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{Name: container, RestartCount: 1}}}}
	}
	pods := []*corev1.Pod{pod("notes", "notes-0", "notes", nil), pod("mine", "mine-0", "notes", nil),
		pod("notes", "db-1", "postgres", map[string]string{"app.kubernetes.io/managed-by": "cloudnative-pg"})}
	h := newHarness(t, notes, mine, pods[0], pods[1], pods[2])
	cs := k8sfake.NewSimpleClientset(pods[0], pods[1], pods[2])
	cs.PrependReactor("get", "pods", func(a k8stesting.Action) (bool, runtime.Object, error) {
		if a.GetSubresource() != "log" {
			return false, nil, nil
		}
		opts := a.(k8stesting.GenericAction).GetValue().(*corev1.PodLogOptions)
		if opts.LimitBytes == nil || opts.TailLines != nil {
			t.Errorf("reads the end of a log, not its start: %+v", opts)
		}
		log := "   Setup token: q7Rk2mZx9LwT3vPb8NcY4hJd\n"
		if opts.Container == "postgres" {
			log = "Generated password: Db7xQ2mV9pLr4sKw\n"
		}
		return true, &runtime.Unknown{Raw: []byte(log)}, nil
	})
	h.server.Pods = cs.CoreV1()

	for _, c := range []struct {
		token, app string
		want       int
	}{{"admin", "notes", 200}, {"none", "mine", 200}, {"none", "notes", 403}, {"viewer", "notes", 403},
		{"agent", "notes", 403}, {"assistant", "notes", 403}} {
		code, body := h.do("GET", "/v0/apps/"+c.app+"/printed-values", c.token, nil)
		if code != c.want {
			t.Errorf("%s reads what %s printed: %d %v", c.token, c.app, code, body)
			continue
		}
		if code != 200 {
			continue
		}
		// The run before a restart prints it again: it counts once.
		values, _ := body.(map[string]any)["values"].([]any)
		if len(values) != 1 {
			t.Fatalf("%s: %v", c.app, body)
		}
		v := values[0].(map[string]any)
		if v["label"] != "Setup token" || v["value"] != "q7Rk2mZx9LwT3vPb8NcY4hJd" || v["pod"] != c.app+"-0" || v["container"] != "notes" {
			t.Errorf("%s: %v", c.app, v)
		}
	}
}
