package controller

import (
	"context"
	"os"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The extras run only where memory is left (E-700). The numbers are the test
// cell's on 2026-12-22, when voice input took the first machine to 98 % and
// the sign-in went down with it.
func TestExtras(t *testing.T) {
	ctx := context.Background()
	node := func(name, alloc string) *corev1.Node {
		return &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: name}, Status: corev1.NodeStatus{Allocatable: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse(alloc)},
			Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}}}}
	}
	pod := func(ns, name, on, mem string) *corev1.Pod {
		return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name, Labels: map[string]string{"app.kubernetes.io/name": name}},
			Spec: corev1.PodSpec{NodeName: on, Containers: []corev1.Container{{Name: "c", Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse(mem)}}}}}}
	}
	setting := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Extras}}
	objs := []client.Object{setting, node("first", "4657Mi"), pod(cell.SystemNamespace, "core", "first", "3540Mi")}
	// As the release ships them.
	raw, err := os.ReadFile("../../deploy/base/speech.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, doc := range strings.Split(string(raw), "\n---\n") {
		var d appsv1.Deployment
		if strings.Contains(doc, "kind: Deployment") {
			if err := yaml.Unmarshal([]byte(doc), &d); err != nil {
				t.Fatal(err)
			}
			if d.Spec.Replicas != nil || d.Spec.Template.Spec.PriorityClassName != cell.PriorityBackground {
				t.Errorf("%s: an update must not start it, and it goes before the apps: %v %s", d.Name, d.Spec.Replicas, d.Spec.Template.Spec.PriorityClassName)
			}
			objs = append(objs, &d)
		}
	}
	c := fakeClient(objs...)
	e := &Extras{Client: c, Reader: c}
	sync := func() map[string]cell.ExtraState {
		t.Helper()
		if err := e.Sync(ctx); err != nil {
			t.Fatal(err)
		}
		st, err := cell.ReadExtras(ctx, c)
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	// at is where a service is to run, "-" when it does not.
	at := func(name string) string {
		t.Helper()
		var d appsv1.Deployment
		if err := c.Get(ctx, system(name), &d); err != nil {
			t.Fatal(err)
		}
		if d.Spec.Replicas != nil && *d.Spec.Replicas == 0 {
			return "-"
		}
		return d.Spec.Template.Spec.NodeSelector["kubernetes.io/hostname"]
	}
	mode := func(name, m string) {
		t.Helper()
		if err := c.Patch(ctx, setting, client.RawPatch("application/merge-patch+json", []byte(`{"data":{"`+name+`":"`+m+`"}}`))); err != nil {
			t.Fatal(err)
		}
	}
	create := func(o client.Object) {
		t.Helper()
		if err := c.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
	}
	remove := func(o client.Object) {
		t.Helper()
		if err := c.Delete(ctx, o); err != nil {
			t.Fatal(err)
		}
	}
	speech := func(on string) *corev1.Pod {
		p := pod(cell.SystemNamespace, "cell-speech", on, "1Gi")
		p.Status.Conditions = []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}}
		return p
	}

	// Nobody asked for them (E-797).
	st := sync()
	if st[cell.VoiceInput].Phase != cell.ScanPhaseOff || st[cell.ReadAloud].Phase != cell.ScanPhaseOff || at("cell-speech") != "-" || at("cell-tts") != "-" {
		t.Fatalf("nobody chose them: %+v", st)
	}
	mode(cell.VoiceInput, cell.ScanAuto)
	mode(cell.ReadAloud, cell.ScanAuto)
	// One small machine: the bytes are there, the fifth is not.
	st = sync()
	if v := st[cell.VoiceInput]; v.Phase != cell.ScanPhaseNoRoom || v.Need != 1<<30 || v.Free != 1117<<20 || v.Machine != "first" || !strings.Contains(v.Why, "a fifth") || at("cell-speech") != "-" || at("cell-tts") != "-" {
		t.Fatalf("one small machine: %+v", st)
	}
	// A second machine takes both, although the first has the bytes for one.
	second := node("second", "5681Mi")
	create(second)
	if st = sync(); st[cell.VoiceInput].Phase != cell.ScanPhaseStarting || at("cell-speech") != "second" || at("cell-tts") != "second" {
		t.Fatalf("a second machine: %+v %s %s", st, at("cell-speech"), at("cell-tts"))
	}
	p := speech("second")
	create(p)
	if st = sync(); st[cell.VoiceInput].Phase != cell.ScanPhaseOn {
		t.Fatalf("it runs: %+v", st)
	}
	// Apps up to nine tenths leave it alone; past that it gives way.
	app := pod("app-a", "a", "second", "3900Mi")
	create(app)
	if st = sync(); st[cell.VoiceInput].Phase != cell.ScanPhaseOn {
		t.Errorf("at nine tenths: %+v", st)
	}
	more := pod("app-b", "b", "second", "400Mi")
	create(more)
	if st = sync(); st[cell.VoiceInput].Phase != cell.ScanPhaseNoRoom || at("cell-speech") != "-" {
		t.Errorf("past nine tenths: %+v", st)
	}
	remove(p)
	// What an admin set stays: on where there is no fifth, off where there is room.
	mode(cell.VoiceInput, cell.ScanOn)
	if st = sync(); st[cell.VoiceInput].Phase != cell.ScanPhaseStarting || at("cell-speech") != "second" {
		t.Errorf("on anyway: %+v %s", st, at("cell-speech"))
	}
	remove(app)
	remove(more)
	mode(cell.VoiceInput, cell.ScanOff)
	for range 2 {
		if st = sync(); st[cell.VoiceInput].Phase != cell.ScanPhaseOff || at("cell-speech") != "-" || at("cell-tts") != "second" {
			t.Errorf("off: %+v", st)
		}
	}
	mode(cell.VoiceInput, cell.ScanAuto)
	if st = sync(); at("cell-speech") != "second" {
		t.Errorf("auto again: %+v", st)
	}
	// By itself it runs for the apps with speech, and not where an admin named
	// a provider's model for all of its work (E-1732).
	create(&cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "notes"}, Spec: cellv1.AppSpec{Needs: cellv1.Needs{Speech: true}}})
	mode(cell.VoiceInput, "")
	if st = sync(); at("cell-speech") != "second" {
		t.Errorf("an app needs it: %+v", st)
	}
	ways := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ModelSettings}, Data: map[string][]byte{cell.ModelsOrder: []byte("one"), "one.provider": []byte("openai"), cell.ModelsWay + cell.JobListen: []byte(`{"models":[{"model":"one/whisper-1"}]}`)}}
	create(ways)
	if st = sync(); at("cell-speech") != "-" {
		t.Errorf("somebody else listens: %+v", st)
	}
	remove(ways)
	// Its machine goes: it waits instead of hanging on a machine that is gone.
	remove(second)
	if st = sync(); st[cell.VoiceInput].Phase != cell.ScanPhaseNoRoom || at("cell-speech") != "-" {
		t.Errorf("the machine left: %+v", st)
	}
}

// The malware scan gets the room before voice input does (E-700), unless an
// admin insists on voice input.
func TestScanBeforeVoice(t *testing.T) {
	voice := corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Labels: map[string]string{"app.kubernetes.io/name": "cell-speech"}}}
	pods := []corev1.Pod{voice, {ObjectMeta: metav1.ObjectMeta{Namespace: "app-a", Labels: map[string]string{"app.kubernetes.io/name": "cell-speech"}}}}
	if got := withoutExtras(pods, nil); len(got) != 1 || got[0].Namespace != "app-a" || len(pods) != 2 {
		t.Errorf("auto makes way: %v", got)
	}
	if got := withoutExtras(pods, map[string]string{cell.VoiceInput: cell.ScanOn}); len(got) != 2 {
		t.Errorf("an admin's on stays: %v", got)
	}
}
