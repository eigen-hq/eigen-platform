package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	jsonpatch "github.com/evanphx/json-patch/v5"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/oci"
)

const pinDigest = "sha256:ab12cd34ef56ab12cd34ef56ab12cd34ef56ab12cd34ef56ab12cd34ef56ab12"

func machine(name, arch string) *corev1.Node {
	return &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: name, Labels: map[string]string{corev1.LabelArchStable: arch}}, Status: corev1.NodeStatus{NodeInfo: corev1.NodeSystemInfo{Architecture: arch}}}
}

// A version people set is fixed to its image's digest when they ask, and a
// wrong tag or a registry that does not answer fails before anything is
// recorded (E-417).
func TestVersionPinnedWhenAsked(t *testing.T) {
	notes := installed("notes", "oidc")
	notes.Spec.Digests = map[string]cellv1.Digest{"1.0": cellv1.Digest("sha256:" + strings.Repeat("0", 64))}
	h := newHarness(t, notes, machine("m1", "amd64"), machine("m2", "arm64"))
	var asked []string
	answer := func(_ context.Context, ref string) (*oci.Image, error) {
		asked = append(asked, ref)
		switch {
		case strings.HasSuffix(ref, ":9.9"):
			return nil, fmt.Errorf("%w: docker.io/example/notes has no manifests/9.9", oci.ErrPermanent)
		case strings.HasSuffix(ref, ":2.0"):
			return nil, errors.New("registry docker.io: 503 Service Unavailable")
		case strings.HasSuffix(ref, ":3.0"):
			return &oci.Image{Digest: pinDigest, Platforms: []string{"linux/amd64"}}, nil
		}
		return &oci.Image{Digest: pinDigest, Platforms: []string{"linux/amd64", "linux/arm64"}}, nil
	}
	h.server.Resolve = answer
	recorded := func(body any) *cellv1.ChangeRequest {
		t.Helper()
		var cr cellv1.ChangeRequest
		if err := h.kube.Get(t.Context(), client.ObjectKey{Name: field(body, "name").(string)}, &cr); err != nil {
			t.Fatal(err)
		}
		return &cr
	}

	code, body := h.do("PATCH", "/v0/apps/notes", "admin", map[string]any{"patch": map[string]any{"version": "1.4.2"}})
	if code != 202 || field(body, "risk") != "medium" {
		t.Fatalf("version: %d %v", code, body)
	}
	cr := recorded(body)
	if want := `{"version":"1.4.2","digests":{"1.4.2":"` + pinDigest + `"}}`; !jsonpatch.Equal(cr.Spec.Patch.Raw, []byte(want)) {
		t.Errorf("patch %s, want %s", cr.Spec.Patch.Raw, want)
	}
	if cr.Annotations[cellv1.AnnotationAppGeneration] == "" {
		t.Error("the admin's own change runs on the app as it was when they asked")
	}
	if len(asked) != 1 || asked[0] != "example/notes:1.4.2" {
		t.Errorf("asked %v", asked)
	}

	// What the API dry-ran is what the change writes.
	cur, _ := json.Marshal(notes.Spec)
	got, err := jsonpatch.MergePatch(cur, cr.Spec.Patch.Raw)
	if err != nil {
		t.Fatal(err)
	}
	var next cellv1.AppSpec
	if err := json.Unmarshal(got, &next); err != nil || next.Digests["1.0"] != notes.Spec.Digests["1.0"] || next.Digests["1.4.2"] != pinDigest {
		t.Errorf("the rollback's image goes: %v %v", next.Digests, err)
	}

	// A version whose images run on amd64 only narrows the app's machines,
	// and the patch goes on the app as it was read.
	code, body = h.do("PATCH", "/v0/apps/notes", "admin", map[string]any{"patch": map[string]any{"version": "3.0"}})
	if code != 202 {
		t.Fatalf("amd64 only: %d %v", code, body)
	}
	if cr := recorded(body); !strings.Contains(string(cr.Spec.Patch.Raw), `"architectures":["amd64"]`) || cr.Annotations[cellv1.AnnotationAppGeneration] == "" {
		t.Errorf("amd64 only: %s %v", cr.Spec.Patch.Raw, cr.Annotations)
	}

	before := changesOf(t, h)
	for _, c := range []struct {
		version, want string
		code          int
	}{
		{"9.9", "does not have it, or it is not public. Nothing changed: it runs as before.", 409},
		{"2.0", "Nothing changed: it runs as before.", 502},
	} {
		code, body := h.do("PATCH", "/v0/apps/notes", "admin", map[string]any{"patch": map[string]any{"version": c.version}})
		if msg, _ := field(body, "error").(string); code != c.code || !strings.Contains(fmt.Sprint(body), c.want) || !strings.Contains(msg, "version "+c.version) {
			t.Errorf("%s: %d %v", c.version, code, body)
		}
	}
	if n := changesOf(t, h); n != before {
		t.Errorf("a failed reading recorded a change: %d, was %d", n, before)
	}

	// A digest of another version is no part of a version update.
	if code, body := h.do("PATCH", "/v0/apps/notes", "admin", map[string]any{"patch": map[string]any{"version": "1.4.2",
		"digests": map[string]any{"1.4.2": pinDigest, "1.0": pinDigest}}}); code != 202 || field(body, "risk") != "high" {
		t.Errorf("other digest: %d %v", code, body)
	}

	// Who opens the app moves no image: no registry is asked.
	asked = nil
	h.haveGroups("finance")
	if code, body := h.do("PATCH", "/v0/apps/notes", "admin", map[string]any{"patch": map[string]any{"access": map[string]any{"groups": []string{"finance"}}}}); code != 202 || len(asked) != 0 {
		t.Errorf("groups: %d %v, asked %v", code, body, asked)
	}
}

func changesOf(t *testing.T, h *harness) int {
	t.Helper()
	var all cellv1.ChangeRequestList
	if err := h.kube.List(t.Context(), &all); err != nil {
		t.Fatal(err)
	}
	return len(all.Items)
}

// An own manifest is pinned and placed by its images (E-417); a catalog
// install is not read again, so it still applies itself for an agent.
func TestOwnManifestPlacedByItsImages(t *testing.T) {
	h := newHarness(t, machine("m1", "amd64"), machine("m2", "arm64"))
	h.server.Resolve = func(_ context.Context, ref string) (*oci.Image, error) {
		if !strings.HasPrefix(ref, "example/legacy:") {
			t.Errorf("asked for %s", ref)
		}
		return &oci.Image{Digest: pinDigest, Platforms: []string{"linux/amd64"}}, nil
	}
	own := map[string]any{"title": "Legacy", "version": "4.1", "source": map[string]any{"image": map[string]any{"repository": "example/legacy"}},
		"access": map[string]any{"subdomain": "legacy", "port": 80, "auth": map[string]any{"mode": "proxy"}}}
	code, body := h.do("POST", "/v0/apps", "admin", map[string]any{"name": "legacy", "manifest": own})
	if code != 202 {
		t.Fatalf("own manifest: %d %v", code, body)
	}
	var cr cellv1.ChangeRequest
	if err := h.kube.Get(t.Context(), client.ObjectKey{Name: field(body, "name").(string)}, &cr); err != nil {
		t.Fatal(err)
	}
	var spec cellv1.AppSpec
	if err := json.Unmarshal(cr.Spec.Patch.Raw, &spec); err != nil || spec.Digests["4.1"] != pinDigest || len(spec.Architectures) != 1 || spec.Architectures[0] != "amd64" {
		t.Errorf("install: %s %v", cr.Spec.Patch.Raw, err)
	}

	if code, body := h.do("POST", "/v0/apps", "admin", map[string]any{"catalog": "notes"}); code != 202 {
		t.Errorf("catalog: %d %v", code, body)
	}

	// Machines of arm64 alone: refused before anyone decides.
	arm := newHarness(t, machine("m2", "arm64"))
	arm.server.Resolve = h.server.Resolve
	code, body = arm.do("POST", "/v0/apps", "admin", map[string]any{"name": "legacy", "manifest": own})
	if msg, _ := field(body, "detail").(string); code != 409 || msg != "The image runs on linux/amd64; the cell's machines are arm64. Nothing changed." {
		t.Errorf("arm64 cell: %d %v", code, body)
	}

	// Nothing runs yet that could go on as before.
	for want, err := range map[int]error{409: fmt.Errorf("%w: no such image", oci.ErrPermanent), 502: errors.New("429 Too Many Requests")} {
		arm.server.Resolve = func(context.Context, string) (*oci.Image, error) { return nil, err }
		code, body = arm.do("POST", "/v0/apps", "admin", map[string]any{"name": "legacy", "manifest": own})
		if code != want || !strings.Contains(fmt.Sprint(field(body, "detail")), "Nothing was installed.") {
			t.Errorf("%v: %d %v", err, code, body)
		}
	}
}
