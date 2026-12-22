package deploy

import (
	"testing"

	networkingv1 "k8s.io/api/networking/v1"
	"sigs.k8s.io/yaml"
)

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

// TestBusyMachineRestartsNoSignIn pins E-622: the sign-in, the operator and
// the API have more than the default second to say that they live, on every
// machine. A busy one answers later, and a restart makes it busier.
func TestBusyMachineRestartsNoSignIn(t *testing.T) {
	for _, file := range []string{"identity.yaml", "operator.yaml", "api.yaml"} {
		found := false
		for _, d := range deployments(t, file) {
			for _, c := range d.Spec.Template.Spec.Containers {
				if p := c.LivenessProbe; p != nil {
					found = true
					if p.TimeoutSeconds < 10 {
						t.Errorf("%s/%s/%s: %d s to answer the liveness probe", file, d.Name, c.Name, p.TimeoutSeconds)
					}
				}
			}
		}
		if !found {
			t.Errorf("%s: no liveness probe", file)
		}
	}
}

// TestOnlyFetchReachesSSH pins E-499: Git over SSH is the fetch Jobs' alone.
// A build and its BuildKit run the source's own steps, which must not reach
// SSH anywhere, the cell's own machines included.
func TestOnlyFetchReachesSSH(t *testing.T) {
	for _, doc := range docs(t, "build.yaml", "NetworkPolicy") {
		var p networkingv1.NetworkPolicy
		if err := yaml.UnmarshalStrict([]byte(doc), &p); err != nil {
			t.Fatal(err)
		}
		ssh := false
		for _, e := range p.Spec.Egress {
			for _, port := range e.Ports {
				if port.Port != nil && port.Port.IntValue() == 22 {
					ssh = true
				}
			}
		}
		fetch := p.Spec.PodSelector.MatchLabels["cell.internal/fetch"] == "true"
		if ssh != fetch {
			t.Errorf("%s: reaches port 22: %v, selects fetch Jobs only: %v", p.Name, ssh, fetch)
		}
	}
}

// TestIdentityDatabaseReachedByKeycloakOnly pins least privilege for the
// identity database: Keycloak is its one client, beside the database's own
// instances and its operator, as for the platform's database.
func TestIdentityDatabaseReachedByKeycloakOnly(t *testing.T) {
	for _, doc := range docs(t, "identity.yaml", "NetworkPolicy") {
		var p networkingv1.NetworkPolicy
		if err := yaml.UnmarshalStrict([]byte(doc), &p); err != nil {
			t.Fatal(err)
		}
		if p.Name != "identity-db" {
			continue
		}
		for _, in := range p.Spec.Ingress {
			for _, from := range in.From {
				if ns := from.NamespaceSelector; ns != nil && ns.MatchLabels["kubernetes.io/metadata.name"] != "cnpg-system" {
					t.Errorf("identity-db admits the namespace %v", ns.MatchLabels)
				}
			}
		}
		return
	}
	t.Fatal("no identity-db policy")
}
