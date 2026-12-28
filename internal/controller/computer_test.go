package controller

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

func withComputer() *cellv1.App {
	return &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "helper"}, Spec: cellv1.AppSpec{Version: "2",
		Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "r/helper", Tag: "v{{ .app.version }}"}},
		Needs:  cellv1.Needs{Computer: &cellv1.Computer{User: 10000, Home: "/opt/data", Env: []cellv1.ComputerEnv{{Name: "TZ", Value: "{{ .assistant.timeZone }}"}, {Name: "P", Value: "$(HOME)"}}}}}}
}

// What runs on a computer is taken for a stranger's (E-1616): a kernel of its
// own, never root, no key of the app or the cell; a new image reaches it, its
// key and disk stay, and all of it goes with the need.
func TestComputer(t *testing.T) {
	ctx, app := context.Background(), withComputer()
	r := &AppReconciler{Client: fakeClient(&corev1.Service{ObjectMeta: metav1.ObjectMeta{Namespace: "app-helper", Name: "helper"}})}
	data := map[string]any{"app": map[string]any{"version": "2"}, "assistant": map[string]any{"timeZone": "Europe/Berlin"}}
	if ready, msg, err := r.ensureComputer(ctx, app, data); err != nil || ready || msg != "starting" {
		t.Fatalf("a new computer: %v %q %v", ready, msg, err)
	}
	at := client.ObjectKey{Namespace: "app-helper", Name: computerName}
	var d appsv1.Deployment
	var keys corev1.Secret
	var disk corev1.PersistentVolumeClaim
	for _, o := range []client.Object{&d, &keys, &disk, &corev1.Service{}} {
		if err := r.Get(ctx, at, o); err != nil {
			t.Fatal(err)
		}
	}
	pod := d.Spec.Template
	c := pod.Spec.Containers[0]
	if pod.Spec.RuntimeClassName == nil || *pod.Spec.RuntimeClassName != cell.Sandbox || !*pod.Spec.SecurityContext.RunAsNonRoot || *pod.Spec.SecurityContext.RunAsUser != 10000 || *pod.Spec.AutomountServiceAccountToken {
		t.Errorf("its pod is no sandbox: %+v", pod.Spec)
	}
	if c.Image != "r/helper:v2" || c.Env[1].Value != "2147483648" || c.Env[2].Value != "Europe/Berlin" || c.Env[3].Value != "$$(HOME)" {
		t.Errorf("its image and settings: %s %v", c.Image, c.Env)
	}
	if pod.Labels[cellv1.LabelApp] != "" || cell.PlatformPod(pod.Labels) || !cell.ForPrograms(pod.Labels) {
		t.Errorf("its labels: %v", pod.Labels)
	}
	signer, err := ssh.ParsePrivateKey(keys.Data["key"])
	if len(keys.Data) == 0 {
		signer, err = ssh.ParsePrivateKey([]byte(keys.StringData["key"]))
	}
	if err != nil || signer.PublicKey().Type() != "ssh-ed25519" {
		t.Errorf("the key that lets the app in: %v", err)
	}
	raw, _ := json.Marshal(pod)
	if strings.Contains(string(raw), `"key":"key"`) || strings.Contains(string(raw), "secretKeyRef") {
		t.Error("the computer holds the app's key")
	}

	app.Spec.Version = "3"
	data["app"] = map[string]any{"version": "3"}
	if _, _, err := r.ensureComputer(ctx, app, data); err != nil {
		t.Fatal(err)
	}
	var again corev1.Secret
	if err := r.Get(ctx, at, &d); err != nil || d.Spec.Template.Spec.Containers[0].Image != "r/helper:v3" {
		t.Errorf("the new version: %v %s", err, d.Spec.Template.Spec.Containers[0].Image)
	}
	if err := r.Get(ctx, at, &again); err != nil || string(again.Data["key"]) != string(keys.Data["key"]) {
		t.Errorf("the key changed: %v", err)
	}
	if claims, err := dataClaims(ctx, r, app); err != nil || len(claims) > 0 {
		t.Errorf("a backup takes %v, %v", claims, err)
	}

	app.Spec.Needs.Computer = nil
	if ready, _, err := r.ensureComputer(ctx, app, data); err != nil || !ready {
		t.Fatalf("without one: %v %v", ready, err)
	}
	for _, o := range []client.Object{&d, &keys, &disk, &corev1.Service{}} {
		if err := r.Get(ctx, at, o); !apierrors.IsNotFound(err) {
			t.Errorf("%T stays: %v", o, err)
		}
	}
}

// A computer reaches the web and nothing of the cell; an assistant's too,
// whose own pod does not, until an admin turns the web off.
func TestComputerReach(t *testing.T) {
	app := withComputer()
	np := computerEgress(app, cellv1.Network{}, nil, true)
	raw, _ := json.Marshal(np.Spec.Egress)
	if len(np.Spec.Egress) != 2 || !strings.Contains(string(raw), "10.0.0.0/8") || strings.Contains(string(raw), cell.SystemNamespace) {
		t.Errorf("it reaches %s", raw)
	}
	for _, o := range network(app, cellv1.Network{}, nil) {
		p, ok := o.(*networkingv1.NetworkPolicy)
		if !ok || p.Name != appEgress {
			continue
		}
		if !slices.ContainsFunc(p.Spec.PodSelector.MatchExpressions, func(e metav1.LabelSelectorRequirement) bool {
			return e.Key == componentLabel && e.Operator == metav1.LabelSelectorOpNotIn && slices.Contains(e.Values, computerName)
		}) {
			t.Error("the app's own rules open the cell to its computer")
		}
	}
	app.Annotations = map[string]string{cellv1.AnnotationCutOff: "x"}
	if np := computerEgress(app, cellv1.Network{}, nil, true); len(np.Spec.Egress) > 0 {
		t.Errorf("cut off, it reaches %v", np.Spec.Egress)
	}
	app.Annotations = nil

	app.Spec.Owner, app.Spec.Assistant = "lena", &cellv1.AssistantSettings{}
	off := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.WebAccess}, Data: map[string]string{"enabled": "false"}}
	for want, r := range map[bool]*AppReconciler{true: {Client: fakeClient()}, false: {Client: fakeClient(off)}} {
		if web, err := r.computerWeb(context.Background(), app); err != nil || web != want {
			t.Errorf("web %v, want %v: %v", web, want, err)
		}
	}
	if np := computerEgress(app, cellv1.Network{}, nil, false); len(np.Spec.Egress) > 0 {
		t.Errorf("without the web, it reaches %v", np.Spec.Egress)
	}
}
