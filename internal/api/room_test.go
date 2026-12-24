package api

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/oci"
)

// An install that does not fit is refused with why and what makes room, or
// waits when that is wanted (E-791); the question alone changes nothing.
func TestRoomForInstall(t *testing.T) {
	const gi = int64(1) << 30
	ready := machine("m1", "amd64")
	ready.Status.Allocatable = corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("8Gi")}
	ready.Status.Conditions = []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}}
	rooms, err := json.Marshal([]cell.MachineRoom{{Name: "m1", Memory: 8 * gi, Requested: 7 * gi, Open: true,
		Apps: map[string]int64{"notes": 3 * gi, "wiki": gi / 4, "mine": 4 * gi}}})
	if err != nil {
		t.Fatal(err)
	}
	mine := installed("mine", "oidc")
	mine.Spec.Owner = "bob"
	running := []*cellv1.App{installed("notes", "oidc"), installed("wiki", "oidc"), mine}
	for _, a := range running {
		a.Status.Phase = cellv1.PhaseReady
	}
	h := newHarness(t, ready, running[0], running[1], running[2],
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: cell.ModelsRoom}, Data: map[string]string{cell.ModelsRoomKey: string(rooms)}})
	h.server.Join = &Join{}
	h.server.Resolve = func(context.Context, string) (*oci.Image, error) {
		return &oci.Image{Digest: pinDigest, Platforms: []string{"linux/amd64"}}, nil
	}
	big := map[string]any{"title": "Traces", "version": "1", "source": map[string]any{"image": map[string]any{"repository": "example/traces", "resources": map[string]any{"requests": map[string]any{"memory": "3Gi"}}}},
		"access": map[string]any{"subdomain": "traces", "port": 80, "auth": map[string]any{"mode": "proxy"}}}
	code, body := h.do("POST", "/v0/room", "agent", map[string]any{"apps": []any{map[string]any{"catalog": "notes"}, map[string]any{"name": "traces", "manifest": big}}})
	if code != 200 || field(body, "free", "memory") != float64(gi) || field(body, "size", "memory") != float64(8*gi) {
		t.Fatalf("room: %d %v", code, body)
	}
	fits := body.(map[string]any)["wishes"].([]any)
	if field(fits[0], "fits") != "yes" || field(fits[1], "fits") != "no" || field(fits[1], "code") != "memory" {
		t.Errorf("wishes: %v", fits)
	}
	if code, _ := h.do("POST", "/v0/room", "viewer", map[string]any{}); code != 400 {
		t.Errorf("a question about nothing: %d", code)
	}
	if code, _ := h.do("POST", "/v0/room", "viewer", map[string]any{"services": []string{"moon"}}); code != 400 {
		t.Errorf("an unknown service: %d", code)
	}
	// What the install refuses, the question refuses too: a field in the
	// wrong place would say it fits.
	wrong := maps.Clone(big)
	wrong["resources"] = map[string]any{"requests": map[string]any{"memory": "40Gi"}}
	for path, body := range map[string]any{"/v0/room": map[string]any{"apps": []any{map[string]any{"name": "traces", "manifest": wrong}}}, "/v0/apps": map[string]any{"name": "traces", "manifest": wrong}} {
		if code, out := h.do("POST", path, "admin", body); code != 400 || !strings.Contains(fmt.Sprint(out), "resources") {
			t.Errorf("%s with a field in the wrong place: %d %v", path, code, out)
		}
	}

	before := changesOf(t, h)
	code, body = h.do("POST", "/v0/apps", "admin", map[string]any{"name": "traces", "manifest": big})
	if code != 409 || field(body, "code") != "no-room" || !strings.Contains(field(body, "detail").(string), "3 GB of memory") || changesOf(t, h) != before {
		t.Fatalf("install without room: %d %v", code, body)
	}
	var ways []string
	for _, w := range body.(map[string]any)["ways"].([]any) {
		target, _ := field(w, "target").(string)
		ways = append(ways, field(w, "kind").(string)+target)
	}
	// Too little of wiki, and nobody pauses another person's app.
	if want := []string{"connect", "pausenotes"}; !slices.Equal(ways, want) {
		t.Errorf("ways %v, want %v", ways, want)
	}
	code, body = h.do("POST", "/v0/apps", "admin", map[string]any{"name": "traces", "manifest": big, "whenRoom": true})
	if code != 202 {
		t.Fatalf("install when there is room: %d %v", code, body)
	}

	// It waits, approved; its need counts for a machine, and an admin lets it go.
	var cr cellv1.ChangeRequest
	name := field(body, "name").(string)
	if err := h.kube.Get(t.Context(), client.ObjectKey{Name: name}, &cr); err != nil {
		t.Fatal(err)
	}
	cr.Status.Phase, cr.Status.Code = cellv1.RunPending, cellv1.CodeNoRoom
	if err := h.kube.Update(t.Context(), &cr); err != nil {
		t.Fatal(err)
	}
	need, why, err := h.server.waitingNeed(t.Context(), func(cellv1.ChangeRequest) bool { return false })
	if err != nil || need == nil || need.Memory != 5*gi || why != "Traces waits for room." {
		t.Errorf("waiting: %+v %q %v", need, why, err)
	}
	if code, body = h.do("POST", "/v0/apps", "admin", map[string]any{"name": "traces", "manifest": big, "whenRoom": true}); code != 409 || field(body, "code") != "already-waits" {
		t.Errorf("waiting twice: %d %v", code, body)
	}
	big["architectures"] = []string{"arm64"}
	if code, body = h.do("POST", "/v0/apps", "admin", map[string]any{"name": "other", "manifest": big, "whenRoom": true}); code != 409 {
		t.Errorf("waiting for a machine it can run on: %d %v", code, body)
	}
	if code, body = h.do("POST", "/v0/changes/"+name+"/reject", "admin", nil); code != 200 {
		t.Errorf("letting it go: %d %v", code, body)
	}
	if need, _, err = h.server.waitingNeed(t.Context(), func(cellv1.ChangeRequest) bool { return false }); err != nil || need != nil {
		t.Errorf("still waiting: %+v %v", need, err)
	}
}

// A deploy whose step waits for memory on the first machine says how much is
// missing and which app could pause, to an admin (E-912).
func TestDeployWaitsForRoom(t *testing.T) {
	const gi = int64(1) << 30
	ready := machine("m1", "amd64")
	ready.Labels["node-role.kubernetes.io/control-plane"] = "true"
	ready.Status.Conditions = []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}}
	rooms, err := json.Marshal([]cell.MachineRoom{{Name: "m1", Memory: 8 * gi, Requested: 8*gi - gi/8, Open: true, Apps: map[string]int64{"notes": gi, "wiki": gi / 8}}})
	if err != nil {
		t.Fatal(err)
	}
	d := &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: "crm-1"}, Spec: cellv1.DeploySpec{Input: cellv1.DeployInput{Kind: "git", URL: "https://example.com/crm"}, Requester: cellv1.Requester{Kind: "Human", Name: "bob"}, Start: &cellv1.DeployStart{Name: "crm", By: "bob", Mode: "company", At: metav1.Now()}},
		Status: cellv1.DeployStatus{Stage: cellv1.DeployBuild, Summary: "It waits for memory.", NeedsMemory: gi / 2}}
	larger := d.DeepCopy()
	larger.Name, larger.Status.NeedsMemory = "crm-2", 4*gi
	h := newHarness(t, ready, installed("notes", "oidc"), installed("wiki", "oidc"), d, larger,
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: cell.ModelsRoom}, Data: map[string]string{cell.ModelsRoomKey: string(rooms)}})
	h.server.Join = &Join{}
	code, body := h.do("GET", "/v0/deploys/crm-1", "admin", nil)
	ways, _ := field(body, "room", "ways").([]any)
	if code != 200 || field(body, "waitsFor") != "no-room" || field(nth(field(body, "room", "wishes"), 0), "code") != "first-machine" || field(body, "room", "free", "memory") != float64(gi/8) {
		t.Fatalf("it waits: %d %v", code, body)
	}
	// Another machine does not help, nor does the app that frees too little.
	if len(ways) != 1 || field(ways[0], "kind") != "pause" || field(ways[0], "target") != "notes" {
		t.Errorf("ways: %v", ways)
	}
	if _, body := h.do("GET", "/v0/deploys/crm-2", "admin", nil); field(nth(field(body, "room", "ways"), 0), "kind") != "look" {
		t.Errorf("no single app is enough: %v", field(body, "room"))
	}
}
