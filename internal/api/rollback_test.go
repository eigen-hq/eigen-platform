package api

import (
	"slices"
	"testing"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// What a rollback brings back and loses follows the change controller's
// rules (E-314).
func TestRollbackOf(t *testing.T) {
	data := &cellv1.App{Spec: cellv1.AppSpec{Needs: cellv1.Needs{
		Database: &cellv1.Database{}, Bucket: true,
		Volumes: []cellv1.Volume{{Name: "files", Size: resource.MustParse("1Gi")}},
	}}}
	personal := data.DeepCopy()
	personal.Spec.Owner = "lea"
	update := func(by string) *cellv1.ChangeRequest {
		return &cellv1.ChangeRequest{Spec: cellv1.ChangeRequestSpec{Action: "update", Approval: cellv1.Approval{By: by}}}
	}
	for name, tc := range map[string]struct {
		cr   *cellv1.ChangeRequest
		app  *cellv1.App
		kind string
		lose []string
	}{
		"update of an app with data": {update(""), data, "restore", []string{"database", "volume:files", "bucket"}},
		"update without data":        {update(""), &cellv1.App{}, "spec", nil},
		"personal app":               {update(""), personal, "spec", nil},
		"applied itself":             {update(cellv1.PolicyAutonomy), data, "spec", nil},
		"restart":                    {&cellv1.ChangeRequest{Spec: cellv1.ChangeRequestSpec{Action: "restart"}}, data, "none", nil},
		"install":                    {&cellv1.ChangeRequest{Spec: cellv1.ChangeRequestSpec{Action: "install"}}, nil, "none", nil},
	} {
		got := rollbackOf(tc.cr, tc.app)
		if got.Kind != tc.kind || !slices.Equal(got.Loses, tc.lose) && len(tc.lose) > 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// A change of memory says from how much to how much, also once it ran.
func TestMemoryOf(t *testing.T) {
	raw := func(s string) *apiextensionsv1.JSON { return &apiextensionsv1.JSON{Raw: []byte(s)} }
	const patch = `{"source":{"image":{"resources":{"limits":{"memory":"1Gi"},"requests":{"memory":"640Mi"}}}}}`
	app := &cellv1.App{Spec: cellv1.AppSpec{Source: cellv1.Source{Image: &cellv1.ImageSource{Resources: corev1.ResourceRequirements{
		Limits: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("512Mi")},
	}}}}}
	end := metav1.Now()
	for name, tc := range map[string]struct {
		patch  string
		status cellv1.ChangeRequestStatus
		want   *memoryView
	}{
		"waits":              {patch, cellv1.ChangeRequestStatus{}, &memoryView{"512 MB", "1 GB"}},
		"ran":                {patch, cellv1.ChangeRequestStatus{FinishedAt: &end, PreviousSpec: raw(`{"source":{"image":{"resources":{"limits":{"memory":"256Mi"}}}}}`)}, &memoryView{"256 MB", "1 GB"}},
		"nothing was set":    {patch, cellv1.ChangeRequestStatus{PreviousSpec: raw(`{"source":{"image":{}}}`)}, &memoryView{"", "1 GB"}},
		"ended, never began": {patch, cellv1.ChangeRequestStatus{FinishedAt: &end}, &memoryView{"", "1 GB"}},
		"something else too": {`{"version":"2","source":{"image":{"resources":{"limits":{"memory":"1Gi"}}}}}`, cellv1.ChangeRequestStatus{}, nil},
		"another version":    {`{"version":"2"}`, cellv1.ChangeRequestStatus{}, nil},
	} {
		got := memoryOf(&cellv1.ChangeRequest{Spec: cellv1.ChangeRequestSpec{Action: "update", Patch: raw(tc.patch)}, Status: tc.status}, app)
		if (got == nil) != (tc.want == nil) || got != nil && *got != *tc.want {
			t.Errorf("%s: %+v, want %+v", name, got, tc.want)
		}
	}
}
