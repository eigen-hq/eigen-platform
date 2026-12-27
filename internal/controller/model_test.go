package controller

import (
	"context"
	"crypto/sha256"
	"fmt"
	"path"
	"slices"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// A model runs as many copies of llama.cpp as it asks for, each with its
// own copy of the file and only the gateway in front; a copy no machine can
// take says why (E-230).
func TestModel(t *testing.T) {
	ctx := context.Background()
	storage := resource.MustParse("10Gi")
	m := &cellv1.Model{ObjectMeta: metav1.ObjectMeta{Name: "qwen", UID: "qwen-1"}, Spec: cellv1.ModelSpec{
		File: "https://huggingface.co/org/repo/resolve/abc123/qwen-q4.gguf", Replicas: ptr(int32(2)), Storage: &storage,
		Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("6Gi")}},
	}}
	waiting := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: "cell-model-qwen-1", Labels: map[string]string{"app.kubernetes.io/name": "cell-model-qwen"}},
		Status: corev1.PodStatus{Conditions: []corev1.PodCondition{{Type: corev1.PodScheduled, Status: corev1.ConditionFalse,
			Reason: corev1.PodReasonUnschedulable, Message: "0/1 nodes are available: 1 Insufficient memory."}}},
	}
	c := fakeClient(m, waiting)
	r := &ModelReconciler{Client: c, Image: "llama:1"}
	reconcile := func() (ctrl.Result, cellv1.ModelStatus) {
		t.Helper()
		res, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKey{Name: "qwen"}})
		if err != nil {
			t.Fatal(err)
		}
		if err := c.Get(ctx, client.ObjectKey{Name: "qwen"}, m); err != nil {
			t.Fatal(err)
		}
		return res, m.Status
	}
	// Starting: one copy finds no machine and says so; look again soon.
	if res, st := reconcile(); res.RequeueAfter != 15*time.Second || st.Ready != 0 || st.Waiting != "0/1 nodes are available: 1 Insufficient memory." {
		t.Errorf("starting: %+v %+v", res, st)
	}
	var sts appsv1.StatefulSet
	if err := c.Get(ctx, client.ObjectKey{Namespace: "cell-system", Name: "cell-model-qwen"}, &sts); err != nil {
		t.Fatal(err)
	}
	if !metav1.IsControlledBy(&sts, m) || *sts.Spec.Replicas != 2 || sts.Spec.PodManagementPolicy != appsv1.ParallelPodManagement {
		t.Errorf("statefulset %+v", sts.Spec)
	}
	if p := sts.Spec.PersistentVolumeClaimRetentionPolicy; p == nil || p.WhenDeleted != appsv1.DeletePersistentVolumeClaimRetentionPolicyType {
		t.Errorf("the copies' files stay behind: %+v", p)
	}
	if v := sts.Spec.VolumeClaimTemplates; len(v) != 1 || v[0].Name != "models" || !v[0].Spec.Resources.Requests.Storage().Equal(storage) {
		t.Errorf("volume %+v", v)
	}
	if l := sts.Spec.Template.Labels; l["app.kubernetes.io/name"] != "cell-model-qwen" || l["app.kubernetes.io/component"] != "model" {
		t.Errorf("labels %v: the network policy lets nobody but the gateway in by them", l)
	}
	pod := sts.Spec.Template.Spec
	ct := pod.Containers[0]
	file := ct.Args[1]
	if ct.Image != "llama:1" || ct.Args[0] != "-m" || !strings.HasPrefix(file, "/models/") || !strings.Contains(strings.Join(ct.Args, " "), "-mu "+m.Spec.File+" -a cell-qwen ") {
		t.Errorf("container %s %v", ct.Image, ct.Args)
	}
	// Another commit of the same file is kept apart: a mistyped new address
	// fails instead of serving the old file, and the old file goes.
	if other := llamaPod("llama:1", strings.Replace(m.Spec.File, "abc123", "def456", 1), "qwen", false, m.Spec.Resources).Containers[0].Args[1]; other == file {
		t.Errorf("both commits load %s", file)
	}
	dir := path.Dir(file)
	if ic := pod.InitContainers; len(ic) != 1 || !strings.Contains(ic[0].Command[2], "! -name "+path.Base(dir)+" ") || !strings.HasSuffix(ic[0].Command[2], "mkdir -p "+dir) {
		t.Errorf("an earlier file stays: %+v", ic)
	}
	// A file split in parts lands next to its first part, and llama.cpp's
	// cache stays off the read-only root.
	if len(ct.Env) != 1 || ct.Env[0] != (corev1.EnvVar{Name: "LLAMA_CACHE", Value: dir}) {
		t.Errorf("env %+v", ct.Env)
	}
	if !ct.Resources.Requests.Memory().Equal(resource.MustParse("6Gi")) {
		t.Errorf("resources %+v", ct.Resources)
	}
	var svc corev1.Service
	if err := c.Get(ctx, client.ObjectKey{Namespace: "cell-system", Name: "cell-model-qwen"}, &svc); err != nil {
		t.Fatal(err)
	}
	if !metav1.IsControlledBy(&svc, m) || svc.Spec.Selector["app.kubernetes.io/name"] != "cell-model-qwen" {
		t.Errorf("service %+v", svc)
	}
	// Both copies answer: nothing waits, and a crash shows within a minute.
	// A changed spec replaces the copies: one counts once it runs the update
	// revision, none before the StatefulSet saw the change.
	for i, tc := range []struct {
		revision   string
		generation int64
		pods       map[string]bool
		ready      int32
		requeue    time.Duration
	}{
		{"r1", 0, map[string]bool{"r1": true}, 2, time.Minute},
		{"r2", 0, map[string]bool{"r1": true, "r2": false}, 0, 15 * time.Second},
		{"r2", 0, map[string]bool{"r1": true, "r2": true}, 1, 15 * time.Second},
		{"r2", 1, map[string]bool{"r2": true}, 0, 15 * time.Second},
	} {
		if err := c.DeleteAllOf(ctx, &corev1.Pod{}, client.InNamespace("cell-system")); err != nil {
			t.Fatal(err)
		}
		n := 0
		for rev, ready := range tc.pods {
			status := corev1.ConditionFalse
			if ready {
				status = corev1.ConditionTrue
			}
			for range 2 / len(tc.pods) {
				p := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: fmt.Sprintf("cell-model-qwen-%d", n),
					Labels: map[string]string{"app.kubernetes.io/name": "cell-model-qwen", appsv1.ControllerRevisionHashLabelKey: rev}},
					Status: corev1.PodStatus{Conditions: []corev1.PodCondition{{Type: corev1.PodReady, Status: status}}}}
				if err := c.Create(ctx, p); err != nil {
					t.Fatal(err)
				}
				n++
			}
		}
		if err := c.Get(ctx, client.ObjectKeyFromObject(&sts), &sts); err != nil {
			t.Fatal(err)
		}
		sts.Status.UpdateRevision, sts.Status.ObservedGeneration = tc.revision, sts.Generation-tc.generation
		if err := c.Status().Update(ctx, &sts); err != nil {
			t.Fatal(err)
		}
		if res, st := reconcile(); res.RequeueAfter != tc.requeue || st.Ready != tc.ready || st.Waiting != "" {
			t.Errorf("%d: %+v %+v", i, res, st)
		}
	}
}

// The gateway sends a model's name to its copies, from any key it knows,
// whether or not a provider is set; a new model needs no restart of the
// gateway, which would hold up every agent. A name of the cell's own never
// reaches the provider, even once its model is gone (E-230).
func TestModelsRouteModels(t *testing.T) {
	ctx := context.Background()
	gw := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: "cell-models"}}
	set := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: "cell-agent-llm"}, Data: map[string][]byte{"order": []byte("anthropic"), "anthropic.apiKey": []byte("k")}}
	c := fakeClient(gw, set)
	r := &ModelsReconciler{Client: c}
	type entry struct {
		Name     string
		Provider any
		Params   map[string]string
	}
	models := func() []entry {
		t.Helper()
		if _, err := r.Reconcile(ctx, ctrl.Request{}); err != nil {
			t.Fatal(err)
		}
		var s corev1.Secret
		if err := c.Get(ctx, client.ObjectKey{Namespace: "cell-system", Name: "cell-models"}, &s); err != nil {
			t.Fatal(err)
		}
		var conf struct {
			LLM struct{ Models []entry } `json:"llm"`
		}
		if err := yaml.Unmarshal(s.Data["config.yaml"], &conf); err != nil {
			t.Fatal(err)
		}
		return conf.LLM.Models
	}
	route := func() string {
		t.Helper()
		if err := c.Get(ctx, client.ObjectKeyFromObject(gw), gw); err != nil {
			t.Fatal(err)
		}
		return gw.Spec.Template.Annotations[annotationRoute]
	}
	models()
	before := route()
	for _, name := range []string{"qwen", "gemma"} {
		if err := c.Create(ctx, &cellv1.Model{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.ModelSpec{File: "https://x/" + name + ".gguf"}}); err != nil {
			t.Fatal(err)
		}
	}
	m := models()
	names := []string{}
	for _, e := range m {
		names = append(names, e.Name)
	}
	if !slices.Equal(names, []string{"cell-gemma", "cell-qwen", "cell-*", "default:anthropic", "anthropic/*", "*", cell.TranscriptionModel, cell.SpeechModel, names[len(names)-1]}) || !strings.HasPrefix(names[len(names)-1], routeMark) {
		t.Fatalf("models %v: a model's name comes before the provider's catch-all", names)
	}
	if !completions(m[1].Provider) || m[1].Params["baseUrl"] != "http://cell-model-qwen.cell-system.svc.cluster.local/v1" || m[1].Params["model"] != "cell-qwen" || m[1].Params["apiKey"] != "" {
		t.Errorf("qwen %+v", m[1])
	}
	// A name no model runs fails in the gateway: it reaches not the
	// provider.
	if m[2].Params["baseUrl"] != nowhere || m[2].Params["model"] != "" || m[2].Params["apiKey"] != "" {
		t.Errorf("a name of the cell's own may leave it: %+v", m[2])
	}
	if route() != before {
		t.Error("a new model restarted the gateway")
	}
	// Without a provider the models still answer.
	set.Data = map[string][]byte{}
	if err := c.Update(ctx, set); err != nil {
		t.Fatal(err)
	}
	if m := models(); len(m) != 6 || m[0].Name != "cell-gemma" || m[1].Name != "cell-qwen" || m[2].Name != "cell-*" {
		t.Errorf("without a provider: %+v", m)
	}
}

// The API server refuses a model it could not run, place or route and fills
// in one copy with room for its file, which stays as it is.
func TestModelAdmission(t *testing.T) {
	ctx := context.Background()
	mem := corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("4Gi")}}
	for _, bad := range []struct {
		name, file string
		res        corev1.ResourceRequirements
	}{{"Big", "https://x/m.gguf", mem}, {"plain", "http://x/m.gguf", mem},
		{"query", "https://x/m.gguf?download=1", mem}, {"user", "https://someone@x/m.gguf", mem}, {"nomemory", "https://x/m.gguf", corev1.ResourceRequirements{}},
		{"zeromemory", "https://x/m.gguf", corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("0")}}}} {
		if err := k8s.Create(ctx, &cellv1.Model{ObjectMeta: metav1.ObjectMeta{Name: bad.name}, Spec: cellv1.ModelSpec{File: bad.file, Resources: bad.res}}); err == nil {
			t.Errorf("%+v: admitted", bad)
		}
	}
	m := &cellv1.Model{ObjectMeta: metav1.ObjectMeta{Name: "admitted"}, Spec: cellv1.ModelSpec{File: "https://huggingface.co/o/r/resolve/abc/m.gguf", Resources: mem}}
	if err := k8s.Create(ctx, m); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = k8s.Delete(ctx, m) })
	if *m.Spec.Replicas != 1 || !m.Spec.Storage.Equal(resource.MustParse("8Gi")) {
		t.Errorf("defaults %+v", m.Spec)
	}
	// A StatefulSet keeps the size of its volumes.
	bigger := resource.MustParse("16Gi")
	m.Spec.Storage = &bigger
	if err := k8s.Update(ctx, m); err == nil {
		t.Error("storage changed")
	}
}

// Why a copy stopped is told while it does not answer, the kubelet's reason
// before the log, which says nothing of memory that ran out (E-1560).
func TestModelStopped(t *testing.T) {
	ended := func(reason, said string) corev1.ContainerState {
		return corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 1, Reason: reason, Message: said}}
	}
	for want, c := range map[string]corev1.ContainerStatus{
		"":              {State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}},
		"OOMKilled":     {LastTerminationState: ended("OOMKilled", "loading")},
		"no such model": {State: ended("Error", " no such model\n")},
		"exit code 1":   {LastTerminationState: ended("Error", "")},
	} {
		if got := stopped([]corev1.ContainerStatus{c}); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	if got := stopped([]corev1.ContainerStatus{{Ready: true, LastTerminationState: ended("Error", "once")}}); got != "" {
		t.Errorf("one that answers again: %q", got)
	}
}

// A model that makes vectors (E-482) reads each text whole, has the route
// for them and answers no chat; the platform asks for them with a key of
// its own, which the hour's tokens for agents and apps do not hold back.
func TestEmbeddingModel(t *testing.T) {
	args := strings.Join(llamaPod("llama:1", "https://x/e.gguf", "cell-e", true, corev1.ResourceRequirements{}).Containers[0].Args, " ")
	if !strings.Contains(args, "--embeddings -c 2048 -b 2048 -ub 2048") || strings.Contains(args, "--jinja") {
		t.Errorf("args %s", args)
	}
	ctx := context.Background()
	c := fakeClient(&appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: "cell-models"}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: "cell-agent-llm"}, Data: map[string][]byte{"order": []byte("anthropic"), "anthropic.apiKey": []byte("k"), "tokensPerHour": []byte("5")}},
		&cellv1.Model{ObjectMeta: metav1.ObjectMeta{Name: "e"}, Spec: cellv1.ModelSpec{File: "https://x/e.gguf", Embeddings: true}})
	if _, err := (&ModelsReconciler{Client: c, PlatformKey: "platform"}).Reconcile(ctx, ctrl.Request{}); err != nil {
		t.Fatal(err)
	}
	var s corev1.Secret
	if err := c.Get(ctx, client.ObjectKey{Namespace: "cell-system", Name: "cell-models"}, &s); err != nil {
		t.Fatal(err)
	}
	conf := string(s.Data["config.yaml"])
	hash := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte("platform")))
	for _, want := range []string{"type: embeddings", "account: " + cell.PlatformAccount, hash, "'*'"} {
		if !strings.Contains(conf, want) {
			t.Errorf("no %s in\n%s", want, conf)
		}
	}
}
