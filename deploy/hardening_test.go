package deploy

import "testing"

// TestPlatformContainersHoldNoRights pins that the containers which still run
// as root, because their images do, can neither gain rights nor use the
// capabilities root gets by default: a parser bug in the S3 gateway or the
// mesh then stays inside one plain process.
func TestPlatformContainersHoldNoRights(t *testing.T) {
	for _, file := range []string{"backup-gateway.yaml", "mesh.yaml"} {
		for _, d := range deployments(t, file) {
			pod := d.Spec.Template.Spec
			if s := pod.SecurityContext; s == nil || s.SeccompProfile == nil || s.SeccompProfile.Type != "RuntimeDefault" {
				t.Errorf("%s/%s: no RuntimeDefault seccomp profile", file, d.Name)
			}
			for _, c := range append(pod.InitContainers, pod.Containers...) {
				s := c.SecurityContext
				if s == nil || s.AllowPrivilegeEscalation == nil || *s.AllowPrivilegeEscalation {
					t.Errorf("%s/%s/%s: privilege escalation allowed", file, d.Name, c.Name)
				}
				if s == nil || s.Capabilities == nil || len(s.Capabilities.Drop) != 1 || s.Capabilities.Drop[0] != "ALL" || len(s.Capabilities.Add) != 0 {
					t.Errorf("%s/%s/%s: capabilities not dropped", file, d.Name, c.Name)
				}
			}
		}
	}
}
