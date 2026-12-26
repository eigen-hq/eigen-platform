package deploy

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	admv1 "k8s.io/api/admissionregistration/v1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// loadNamed creates the objects of a manifest in base/ with the given names:
// the real policies and roles, not copies.
func loadNamed(t *testing.T, k client.Client, file string, names ...string) {
	t.Helper()
	raw, err := os.ReadFile("base/" + file)
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	// The placeholders render.sh fills in do not matter here.
	rendered := os.Expand(string(raw), func(string) string { return "x" })
	for doc := range strings.SplitSeq(rendered, "\n---\n") {
		var meta struct {
			Kind     string
			Metadata struct{ Name string }
		}
		if err := yaml.Unmarshal([]byte(doc), &meta); err != nil {
			t.Fatal(err)
		}
		var o client.Object
		switch meta.Kind {
		case "ValidatingAdmissionPolicy":
			o = &admv1.ValidatingAdmissionPolicy{}
		case "ValidatingAdmissionPolicyBinding":
			o = &admv1.ValidatingAdmissionPolicyBinding{}
		case "Role":
			o = &rbacv1.Role{}
		case "RoleBinding":
			o = &rbacv1.RoleBinding{}
		default:
			continue
		}
		for _, n := range names {
			if n == meta.Metadata.Name {
				if err := yaml.UnmarshalStrict([]byte(doc), o); err != nil {
					t.Fatal(err)
				}
				if err := k.Create(context.Background(), o); err != nil {
					t.Fatal(err)
				}
				found++
			}
		}
	}
	if found == 0 {
		t.Fatalf("%s: none of %v", file, names)
	}
}

// apiServer starts a test API server; as is a client of a service account
// in cell-system, or of another namespace's as "<namespace>:<name>".
func apiServer(t *testing.T) (admin client.Client, as func(sa string) client.Client) {
	t.Helper()
	if os.Getenv("KUBEBUILDER_ASSETS") == "" {
		t.Skip("KUBEBUILDER_ASSETS is not set (make test-pkg PKG=./deploy runs this)")
	}
	env := &envtest.Environment{}
	cfg, err := env.Start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = env.Stop() })
	admin, err = client.New(cfg, client.Options{Scheme: scheme.Scheme})
	if err != nil {
		t.Fatal(err)
	}
	return admin, func(sa string) client.Client {
		c := rest.CopyConfig(cfg)
		if !strings.Contains(sa, ":") {
			sa = "cell-system:" + sa
		}
		c.Impersonate = rest.ImpersonationConfig{UserName: "system:serviceaccount:" + sa,
			Groups: []string{"system:serviceaccounts", "system:authenticated"}}
		k, err := client.New(c, client.Options{Scheme: scheme.Scheme})
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
}

// The API creates and changes in cell-system only the Secrets it names,
// among them the mail passwords to revoke (E-215).
func TestAPISecretPolicy(t *testing.T) {
	admin, as := apiServer(t)
	ctx := context.Background()
	if err := admin.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "cell-system"}}); err != nil {
		t.Fatal(err)
	}
	loadNamed(t, admin, "api.yaml", "cell-api-backup-target", "cell-api-models")
	api := as("cell-api")
	secret := func(name string) *corev1.Secret {
		return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "cell-system"}, Type: corev1.SecretTypeOpaque,
			Data: map[string][]byte{cell.MailRevokeNames: []byte(`["bob"]`)}}
	}
	deadline := time.Now().Add(30 * time.Second)
	for err := api.Create(ctx, secret("cell-mail-other"), client.DryRunAll); err == nil || !strings.Contains(err.Error(), "cell-api-backup-target"); err = api.Create(ctx, secret("cell-mail-other"), client.DryRunAll) {
		if time.Now().After(deadline) {
			t.Fatalf("the API creates another secret in cell-system: %v", err)
		}
		time.Sleep(200 * time.Millisecond)
	}
	revoke := secret("cell-mail-revoke")
	if err := api.Create(ctx, revoke); err != nil {
		t.Fatalf("the API creates the mail passwords to revoke: %v", err)
	}
	revoke.Data = nil
	if err := api.Update(ctx, revoke); err != nil {
		t.Errorf("the API empties the mail passwords to revoke: %v", err)
	}
	// The first DNS zone and the first Wi-Fi password, saved without a type.
	for _, name := range []string{"cell-dns-zones", "cell-devices"} {
		first := secret(name)
		first.Type = ""
		if err := api.Create(ctx, first); err != nil {
			t.Errorf("the API creates %s: %v", name, err)
		}
	}
	// The company's name, in the empty ConfigMap the installation made (E-544).
	company := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: cell.Company, Namespace: "cell-system"}}
	if err := admin.Create(ctx, company.DeepCopy()); err != nil {
		t.Fatal(err)
	}
	if err := api.Patch(ctx, company, client.RawPatch(types.MergePatchType, []byte(`{"data":{"name":"Acme"}}`))); err != nil || company.Data["name"] != "Acme" {
		t.Errorf("the API names the company: %v %v", company.Data, err)
	}
	other := secret("cell-mail-admin")
	if err := admin.Create(ctx, other); err != nil {
		t.Fatal(err)
	}
	other.Data = nil
	if err := api.Update(ctx, other); err == nil {
		t.Error("the API changes the mail server's admin")
	}
}

// The API restarts the detection and cannot make its pods run as another
// account or another image: that would hand it the operator's rights.
func TestAPIDetectionRestartPolicy(t *testing.T) {
	admin, as := apiServer(t)
	ctx := context.Background()
	if err := admin.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "cell-system"}}); err != nil {
		t.Fatal(err)
	}
	loadNamed(t, admin, "api.yaml", "cell-api-backup-target", "cell-api-detection-restart")
	labels := map[string]string{"app": "cell-crowdsec"}
	d := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: "cell-crowdsec", Namespace: "cell-system"},
		Spec: appsv1.DeploymentSpec{Selector: &metav1.LabelSelector{MatchLabels: labels},
			Template: corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: labels},
				Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "crowdsec", Image: "crowdsec"}}}}}}
	if err := admin.Create(ctx, d); err != nil {
		t.Fatal(err)
	}
	api := as("cell-api")
	patch := func(p string) error {
		return api.Patch(ctx, d.DeepCopy(), client.RawPatch(types.MergePatchType, []byte(p)), client.DryRunAll)
	}
	takeOver := `{"spec":{"template":{"spec":{"serviceAccountName":"cell-operator"}}}}`
	deadline := time.Now().Add(30 * time.Second)
	for err := patch(takeOver); err == nil || !strings.Contains(err.Error(), "cell-api-detection-restart"); err = patch(takeOver) {
		if time.Now().After(deadline) {
			t.Fatalf("the API runs the detection as the operator: %v", err)
		}
		time.Sleep(200 * time.Millisecond)
	}
	if err := patch(`{"spec":{"template":{"spec":{"containers":[{"name":"crowdsec","image":"other"}]}}}}`); err == nil {
		t.Error("the API swaps the detection's image")
	}
	if err := patch(`{"spec":{"template":{"metadata":{"annotations":{"cell.internal/restarted":"now"}}}}}`); err != nil {
		t.Errorf("the API restarts the detection: %v", err)
	}
}

// The own mail server's gate reads the mail passwords to revoke and no
// other Secret, and changes nothing (E-215). A Secret that is gone is
// NotFound, not forbidden: only that opens the server.
func TestMailGatePolicy(t *testing.T) {
	admin, as := apiServer(t)
	ctx := context.Background()
	if err := admin.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "cell-system"}}); err != nil {
		t.Fatal(err)
	}
	loadNamed(t, admin, "mail.yaml", "mail-gate")
	revoke := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: cell.MailRevoke, Namespace: "cell-system"},
		Data: map[string][]byte{cell.MailRevokeNames: []byte(`["bob"]`)}}
	other := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "cell-mail-admin", Namespace: "cell-system"},
		Data: map[string][]byte{"password": []byte("x")}}
	for _, s := range []client.Object{revoke, other} {
		if err := admin.Create(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	mail := as("mail")
	read := func(name string) (*corev1.Secret, error) {
		var s corev1.Secret
		return &s, mail.Get(ctx, client.ObjectKey{Namespace: "cell-system", Name: name}, &s)
	}
	deadline := time.Now().Add(30 * time.Second)
	for _, err := read(cell.MailRevoke); err != nil; _, err = read(cell.MailRevoke) {
		if time.Now().After(deadline) {
			t.Fatalf("the gate does not read the mail passwords to revoke: %v", err)
		}
		time.Sleep(200 * time.Millisecond)
	}
	if closed, err := cell.MailClosed(read(cell.MailRevoke)); !closed || err != nil {
		t.Errorf("held names: closed %v, %v", closed, err)
	}
	if _, err := read("cell-mail-admin"); !apierrors.IsForbidden(err) {
		t.Errorf("the gate reads the mail server's admin: %v", err)
	}
	if err := mail.List(ctx, &corev1.SecretList{}, client.InNamespace("cell-system")); !apierrors.IsForbidden(err) {
		t.Errorf("the gate lists Secrets: %v", err)
	}
	revoke.Data = nil
	if err := mail.Update(ctx, revoke); !apierrors.IsForbidden(err) {
		t.Errorf("the gate empties the mail passwords to revoke: %v", err)
	}
	if err := admin.Delete(ctx, revoke); err != nil {
		t.Fatal(err)
	}
	if closed, err := cell.MailClosed(read(cell.MailRevoke)); closed || err != nil {
		t.Errorf("no Secret: closed %v, %v", closed, err)
	}
}

// The policies on join keys (E-64): the API creates only join keys that
// expire within an hour, the operator deletes only join keys.
func TestJoinKeyPolicies(t *testing.T) {
	admin, as := apiServer(t)
	loadNamed(t, admin, "api.yaml", "cell-api-join-keys")
	loadNamed(t, admin, "operator.yaml", "cell-operator-join-keys")
	api, operator := as("cell-api"), as("cell-operator")
	ctx := context.Background()

	key := func(name, group, expiration string) *corev1.Secret {
		d := map[string]string{"token-id": "abc123", "token-secret": strings.Repeat("x", 16), "auth-extra-groups": group}
		if expiration != "" {
			d["expiration"] = expiration
		}
		return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "kube-system"},
			Type: corev1.SecretTypeBootstrapToken, StringData: d}
	}
	const group = "system:bootstrappers:k3s:default-node-token"
	at := func(d time.Duration) string {
		return time.Now().Add(d).UTC().Truncate(time.Second).Format(time.RFC3339)
	}
	create := func(s *corev1.Secret) error { return api.Create(ctx, s, client.DryRunAll) }
	// The policy takes a moment to apply.
	deadline := time.Now().Add(30 * time.Second)
	for err := create(key("bootstrap-token-abc123", group, at(2*time.Hour))); err == nil; err = create(key("bootstrap-token-abc123", group, at(2*time.Hour))) {
		if time.Now().After(deadline) {
			t.Fatal("a join key valid for two hours is accepted")
		}
		time.Sleep(200 * time.Millisecond)
	}
	for _, c := range []struct {
		name string
		key  *corev1.Secret
		deny string
	}{
		{"an hour", key("bootstrap-token-abc123", group, at(time.Hour)), ""},
		{"a minute", key("bootstrap-token-abc123", group, at(time.Minute)), ""},
		{"two hours", key("bootstrap-token-abc123", group, at(2*time.Hour)), "expires within an hour"},
		{"a year", key("bootstrap-token-abc123", group, at(365*24*time.Hour)), "expires within an hour"},
		{"no expiry", key("bootstrap-token-abc123", group, ""), "expires within an hour"},
		{"another zone", key("bootstrap-token-abc123", group, time.Now().Add(time.Hour).Format("2006-01-02T15:04:05-07:00")), "expires within an hour"},
		{"not a time", key("bootstrap-token-abc123", group, "tomorrow at noon, UTC"), "expires within an hour"},
		{"another group", key("bootstrap-token-abc123", "system:masters", at(time.Hour)), "only creates join keys"},
		{"another name", key("k3s-serving", group, at(time.Hour)), "only creates join keys"},
	} {
		err := create(c.key)
		if c.deny == "" && err != nil || c.deny != "" && (err == nil || !strings.Contains(err.Error(), "cell-api-join-keys") || !strings.Contains(err.Error(), c.deny)) {
			t.Errorf("%s: %v", c.name, err)
		}
	}

	join, other := key("bootstrap-token-def456", group, at(time.Hour)), &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "k3s-serving", Namespace: "kube-system"}, StringData: map[string]string{"tls.crt": "x"}}
	for _, s := range []client.Object{join, other} {
		if err := admin.Create(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	deadline = time.Now().Add(30 * time.Second)
	for err := operator.Delete(ctx, other, client.DryRunAll); err == nil || !strings.Contains(err.Error(), "cell-operator-join-keys"); err = operator.Delete(ctx, other, client.DryRunAll) {
		if time.Now().After(deadline) {
			t.Fatalf("the operator deletes another secret in kube-system: %v", err)
		}
		time.Sleep(200 * time.Millisecond)
	}
	var keys corev1.SecretList
	if err := operator.List(ctx, &keys, client.InNamespace("kube-system"), client.MatchingFields{"type": string(corev1.SecretTypeBootstrapToken)}); err != nil || len(keys.Items) != 1 {
		t.Errorf("the operator lists the join keys: %v %d", err, len(keys.Items))
	}
	if err := operator.Delete(ctx, join); err != nil {
		t.Errorf("the operator deletes a join key: %v", err)
	}
}

// The rules on decisions by policy (E-190, E-192) and on who writes a
// deploy (E-186): only the API and the operator record a change decided by
// policy:personal, only the operator one by policy:expiry and only to
// remove; only the API writes a deploy's spec.
func TestChangeAndDeployPolicies(t *testing.T) {
	if os.Getenv("KUBEBUILDER_ASSETS") == "" {
		t.Skip("KUBEBUILDER_ASSETS is not set (make test-pkg PKG=./deploy runs this)")
	}
	env := &envtest.Environment{CRDDirectoryPaths: []string{"crd"}, ErrorIfCRDPathMissing: true}
	cfg, err := env.Start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = env.Stop() })
	s := runtime.NewScheme()
	if err := scheme.AddToScheme(s); err != nil {
		t.Fatal(err)
	}
	if err := cellv1.AddToScheme(s); err != nil {
		t.Fatal(err)
	}
	admin, err := client.New(cfg, client.Options{Scheme: s})
	if err != nil {
		t.Fatal(err)
	}
	// Cluster admins as each account: RBAC lets them, only the policies decide.
	as := func(user string) client.Client {
		c := rest.CopyConfig(cfg)
		c.Impersonate = rest.ImpersonationConfig{UserName: user, Groups: []string{"system:masters", "system:authenticated"}}
		k, err := client.New(c, client.Options{Scheme: s})
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	loadNamed(t, admin, "change-approval.yaml", "cell-change-approval", "cell-deploy-spec", "cell-requests")
	api, operator, person := as("system:serviceaccount:cell-system:cell-api"), as("system:serviceaccount:cell-system:cell-operator"), as("ada")
	ctx := context.Background()

	change := func(action, by string) *cellv1.ChangeRequest {
		a := cellv1.Approval{Required: true}
		if by != "" {
			a.Decision, a.By = "Approved", by
		}
		return &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: "c"}, Spec: cellv1.ChangeRequestSpec{
			App: "notes", Action: action, Requester: cellv1.Requester{Kind: "Human", Name: "ada"}, Approval: a}}
	}
	// An agent's change, decided by policy:autonomy (E-205).
	auto := func(action string, edit func(*cellv1.ChangeRequestSpec)) *cellv1.ChangeRequest {
		cr := change(action, cellv1.PolicyAutonomy)
		cr.Spec.Requester = cellv1.Requester{Kind: "Agent", Name: "ops"}
		if action == "update" || action == "install" {
			cr.Spec.Patch = &apiextensionsv1.JSON{Raw: []byte(`{"version":"2"}`)}
		}
		if edit != nil {
			edit(&cr.Spec)
		}
		return cr
	}
	// A new build from what a deploy follows, decided policy:source (E-385).
	fromSource := func(action string, labelled bool) *cellv1.ChangeRequest {
		cr := change(action, cellv1.PolicySource)
		cr.Spec.Patch = &apiextensionsv1.JSON{Raw: []byte(`{"version":"2"}`)}
		if labelled {
			cr.Labels = map[string]string{cellv1.LabelDeploy: "deploy-x"}
		}
		return cr
	}
	// The malware check's, decided by policy:malware (E-463).
	check := func(action string, accepts ...string) *cellv1.ChangeRequest {
		cr := change(action, cellv1.PolicyMalware)
		cr.Spec.Requester, cr.Spec.Accepts = cellv1.Requester{Kind: "Operator", Name: "malware-check"}, accepts
		// As the check records them.
		at := metav1.Now()
		cr.Spec.Reason, cr.Spec.Risk, cr.Spec.Approval.At, cr.Spec.Approval.AppUID = "A false alarm.", "low", &at, "uid"
		if action == "isolate" {
			cr.Spec.Risk = "high"
		}
		return cr
	}
	// The sensor's, decided by policy:sensor (E-516).
	sensed := func(action string) *cellv1.ChangeRequest {
		cr := check(action)
		cr.Spec.Approval.By, cr.Spec.Requester.Name = cellv1.PolicySensor, "sensor"
		return cr
	}
	// More room before an app runs full, decided by policy:room (E-942).
	room := func(action string) *cellv1.ChangeRequest {
		cr := change(action, cellv1.PolicyRoom)
		cr.Spec.Requester = cellv1.Requester{Kind: "Operator", Name: "cell-operator"}
		if action == "update" {
			cr.Spec.Patch = &apiextensionsv1.JSON{Raw: []byte(`{"needs":{"database":{"size":"2Gi"}}}`)}
		}
		return cr
	}
	// A direct access to the app's files (E-536).
	direct := func(by string) *cellv1.ChangeRequest {
		cr := change("direct", by)
		cr.Spec.Reason = "The app does not start: config.php is broken."
		cr.Spec.Direct = &cellv1.ChangeDirect{Kind: cellv1.DirectRead, Path: "/var/www/html/config/config.php"}
		return cr
	}
	create := func(k client.Client, o client.Object) error { return k.Create(ctx, o, client.DryRunAll) }
	// The policy takes a moment to apply.
	deadline := time.Now().Add(30 * time.Second)
	for create(person, change("remove", "bob")) == nil {
		if time.Now().After(deadline) {
			t.Fatal("a change recorded with a person's decision is accepted")
		}
		time.Sleep(200 * time.Millisecond)
	}
	for _, c := range []struct {
		name string
		k    client.Client
		cr   *cellv1.ChangeRequest
		deny bool
	}{
		{"undecided by a person", person, change("remove", ""), false},
		{"decided by a person", person, change("remove", "bob"), true},
		{"personal by the API", api, change("restart", cellv1.PolicyPersonal), false},
		{"personal by the operator", operator, change("remove", cellv1.PolicyPersonal), false},
		{"personal by a person", person, change("remove", cellv1.PolicyPersonal), true},
		// Direct access to an app's data is an admin's to approve (E-536).
		{"direct access undecided", person, direct(""), false},
		{"direct access as personal", api, direct(cellv1.PolicyPersonal), true},
		{"direct access by autonomy", api, direct(cellv1.PolicyAutonomy), true},
		{"another decider by the operator", operator, change("remove", "bob"), true},
		{"expiry removes", operator, change("remove", cellv1.PolicyExpiry), false},
		{"expiry restarts", operator, change("restart", cellv1.PolicyExpiry), true},
		{"room by the operator", operator, room("update"), false},
		{"room by the API", api, room("update"), true},
		{"room by a person", person, room("update"), true},
		{"room restarts", operator, room("restart"), true},
		{"expiry by the API", api, change("remove", cellv1.PolicyExpiry), true},
		{"autonomy updates", api, auto("update", nil), false},
		{"autonomy restarts", api, auto("restart", nil), false},
		{"autonomy removes", api, auto("remove", nil), true},
		{"autonomy removes a copy", api, auto("remove", func(s *cellv1.ChangeRequestSpec) { s.App = "notes-copy" }), false},
		{"autonomy removes what a person asked for", api, auto("remove", func(s *cellv1.ChangeRequestSpec) { s.AskedFor = "remove notes" }), false},
		{"autonomy deletes data", api, auto("remove", func(s *cellv1.ChangeRequestSpec) { s.AskedFor, s.DeleteData = "remove notes", true }), true},
		{"autonomy restores", api, auto("restore", func(s *cellv1.ChangeRequestSpec) { s.Backup = "b" }), true},
		{"autonomy restores what a person asked for", api, auto("restore", func(s *cellv1.ChangeRequestSpec) { s.Backup, s.AskedFor = "b", "bring notes back" }), false},
		{"autonomy brings a file back", api, auto("restore", func(s *cellv1.ChangeRequestSpec) { s.Backup, s.Path = "b", "data/a.txt" }), false},
		{"autonomy installs", api, auto("install", nil), false},
		{"autonomy runs by an admin's rule", api, auto("command", func(s *cellv1.ChangeRequestSpec) {
			s.Command = &cellv1.ChangeCommand{Argv: []string{"/var/www/html/occ", "group:adduser", "x", "y"}, Trusted: true, Effect: cellv1.EffectChange}
		}), false},
		{"autonomy reads a help", api, auto("command", func(s *cellv1.ChangeRequestSpec) {
			s.Command = &cellv1.ChangeCommand{Help: []string{"/var/www/html/occ"}, Effect: cellv1.EffectRead}
		}), false},
		{"a command found out, undecided", person, func() *cellv1.ChangeRequest {
			cr := change("command", "")
			cr.Spec.Command = &cellv1.ChangeCommand{Argv: []string{"/var/www/html/occ", "user:disable", "anna"}, User: "www-data", Effect: cellv1.EffectChange}
			return cr
		}(), false},
		{"autonomy sends a call by an admin's rule", api, auto("call", func(s *cellv1.ChangeRequestSpec) {
			s.Call = &cellv1.AppCall{Method: "PUT", Path: "/ocs/v2.php/cloud/users/mia/enable"}
		}), false},
		{"a call by a person", api, func() *cellv1.ChangeRequest {
			cr := change("call", "admin-user")
			cr.Spec.Call = &cellv1.AppCall{Method: "PUT", Path: "/x"}
			return cr
		}(), true},
		{"autonomy runs what it found out", api, auto("command", func(s *cellv1.ChangeRequestSpec) {
			s.Command = &cellv1.ChangeCommand{Argv: []string{"/var/www/html/occ", "user:list"}, Effect: cellv1.EffectRead}
		}), true},
		{"autonomy for a person", api, auto("update", func(s *cellv1.ChangeRequestSpec) { s.Requester.Kind = "Human" }), true},
		{"autonomy replaces", api, auto("update", func(s *cellv1.ChangeRequestSpec) { s.Replace = s.Patch }), true},
		{"autonomy by the operator", operator, auto("update", nil), true},
		{"source by the operator", operator, fromSource("update", true), false},
		{"source without its deploy", operator, fromSource("update", false), true},
		{"source installs", operator, fromSource("install", true), true},
		{"source by the API", api, fromSource("update", true), true},
		{"the malware check cuts off", operator, check("isolate"), false},
		{"the malware check puts back", operator, check("reconnect"), false},
		{"the malware check accepts a find", operator, check("reconnect", "npm/x@1 MAL-1"), true},
		{"the malware check restarts", operator, check("restart"), true},
		{"the malware check by the API", api, check("reconnect"), true},
		{"the sensor cuts off", operator, sensed("isolate"), false},
		{"the sensor puts back", operator, sensed("reconnect"), true},
		{"the sensor by the API", api, sensed("isolate"), true},
	} {
		err := create(c.k, c.cr)
		if c.deny != (err != nil) || err != nil && !strings.Contains(err.Error(), "cell-change-approval") {
			t.Errorf("%s: %v", c.name, err)
		}
	}

	// The operator takes back what an agent proposed for a problem that is
	// gone (E-841), and decides nothing else.
	for _, c := range []struct {
		name, kind, decision, by string
		k                        client.Client
		deny                     bool
	}{
		{"approves", "Agent", "Approved", cellv1.PolicySettled, operator, true},
		{"rejects as a person", "Agent", "Rejected", "ada", operator, true},
		{"takes back a person's", "Human", "Rejected", cellv1.PolicySettled, operator, true},
		{"is a person", "Agent", "Rejected", cellv1.PolicySettled, person, true},
		{"takes back an agent's", "Agent", "Rejected", cellv1.PolicySettled, operator, false},
	} {
		cr := change("update", "")
		cr.Name, cr.Spec.Requester.Kind, cr.Spec.Patch = "settled", c.kind, &apiextensionsv1.JSON{Raw: []byte(`{"version":"2"}`)}
		if err := api.Create(ctx, cr); err != nil {
			t.Fatal(err)
		}
		cr.Spec.Approval.Decision, cr.Spec.Approval.By = c.decision, c.by
		if err := c.k.Update(ctx, cr); c.deny != (err != nil) {
			t.Errorf("settling, who %s: %v", c.name, err)
		}
		if err := admin.Delete(ctx, cr); err != nil {
			t.Fatal(err)
		}
	}

	// An approved install is called off only while it waits for room (E-791),
	// a further step of a request while it waits for the one before (E-1289).
	for _, c := range []struct {
		name, action, code, after string
		k                         client.Client
		deny                      bool
	}{
		{"waits for room", "install", cellv1.CodeNoRoom, "", api, false},
		{"waits for room, by a person", "install", cellv1.CodeNoRoom, "", person, true},
		{"starts any moment", "install", "", "", api, true},
		{"another action", "update", cellv1.CodeNoRoom, "", api, true},
		{"waits for the step before", "update", "", "first", api, false},
		{"waits for the step before, by a person", "update", "", "first", person, true},
	} {
		cr := change(c.action, "")
		cr.Name, cr.Spec.Patch = "off", &apiextensionsv1.JSON{Raw: []byte(`{"version":"2"}`)}
		if c.after != "" {
			cr.Annotations = map[string]string{cellv1.AnnotationAfter: c.after}
		}
		if err := api.Create(ctx, cr); err != nil {
			t.Fatal(err)
		}
		cr.Spec.Approval.Decision, cr.Spec.Approval.By = "Approved", "ada"
		if err := api.Update(ctx, cr); err != nil {
			t.Fatal(err)
		}
		cr.Status.Phase, cr.Status.Code = cellv1.RunPending, c.code
		if err := operator.Status().Update(ctx, cr); err != nil {
			t.Fatal(err)
		}
		cr.Spec.Approval.Decision = "Rejected"
		if err := c.k.Update(ctx, cr); c.deny != (err != nil) {
			t.Errorf("calling off an install that %s: %v", c.name, err)
		}
		if err := admin.Delete(ctx, cr); err != nil {
			t.Fatal(err)
		}
	}

	// The change's own rules: a direct access says why and what it reaches.
	for name, edit := range map[string]func(*cellv1.ChangeRequestSpec){
		"without a reason":          func(s *cellv1.ChangeRequestSpec) { s.Reason = "" },
		"without what it reaches":   func(s *cellv1.ChangeRequestSpec) { s.Direct = nil },
		"a read of a file with SQL": func(s *cellv1.ChangeRequestSpec) { s.Direct.SQL = "select 1" },
		"an edit without its edits": func(s *cellv1.ChangeRequestSpec) { s.Direct.Kind = cellv1.DirectEdit },
	} {
		cr := direct("")
		edit(&cr.Spec)
		if err := create(person, cr); err == nil {
			t.Errorf("a direct access %s is accepted", name)
		}
	}

	d := &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: "d"}, Spec: cellv1.DeploySpec{
		Input: cellv1.DeployInput{Kind: "image", URL: "ghcr.io/o/notes:1"}, Requester: cellv1.Requester{Kind: "Human", Name: "ada"}}}
	for _, k := range []client.Client{operator, person} {
		if err := create(k, d.DeepCopy()); err == nil || !strings.Contains(err.Error(), "cell-deploy-spec") {
			t.Errorf("a deploy written past the API: %v", err)
		}
	}
	if err := api.Create(ctx, d); err != nil {
		t.Fatal(err)
	}
	started := d.DeepCopy()
	started.Spec.Start = &cellv1.DeployStart{By: "ada", At: metav1.Now(), Name: "notes", Mode: "personal", Owner: "ada"}
	if err := operator.Update(ctx, started, client.DryRunAll); err == nil || !strings.Contains(err.Error(), "cell-deploy-spec") {
		t.Errorf("the operator starts a deploy: %v", err)
	}
	labelled := d.DeepCopy()
	labelled.Labels = map[string]string{"x": "y"}
	if err := operator.Update(ctx, labelled, client.DryRunAll); err != nil {
		t.Errorf("the operator labels a deploy: %v", err)
	}
	d.Status.Stage = cellv1.DeployReading
	if err := operator.Status().Update(ctx, d); err != nil {
		t.Errorf("the operator writes a deploy's status: %v", err)
	}

	// The API deletes a change or a task once it ended, never one that waits
	// or runs (E-1057); the operator may.
	loadNamed(t, admin, "api.yaml", "cell-api-history")
	task := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "t"}, Spec: cellv1.TaskSpec{Kind: "ask", Input: "x", Requester: cellv1.Requester{Kind: "Human", Name: "ada"}}}
	waits := change("remove", "")
	waits.Name = "waits"
	for _, c := range []struct {
		o      client.Object
		phase  *cellv1.RunPhase
		phases []cellv1.RunPhase
	}{
		{task, &task.Status.Phase, []cellv1.RunPhase{cellv1.RunRunning, cellv1.RunSucceeded, cellv1.RunFailed}},
		{waits, &waits.Status.Phase, []cellv1.RunPhase{cellv1.RunRunning, cellv1.RunSucceeded, cellv1.RunFailed, cellv1.RunRolledBack, cellv1.RunRejected}},
	} {
		o := c.o
		if err := api.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(30 * time.Second)
		for err := api.Delete(ctx, o, client.DryRunAll); err == nil || !strings.Contains(err.Error(), "cell-api-history"); err = api.Delete(ctx, o, client.DryRunAll) {
			if time.Now().After(deadline) {
				t.Fatalf("the API deletes a %T nobody decided on: %v", o, err)
			}
			time.Sleep(200 * time.Millisecond)
		}
		if err := operator.Delete(ctx, o, client.DryRunAll); err != nil {
			t.Errorf("the operator deletes a %T that waits: %v", o, err)
		}
		for _, p := range c.phases {
			*c.phase = p
			if err := admin.Status().Update(ctx, o); err != nil {
				t.Fatal(err)
			}
			if err := api.Delete(ctx, o, client.DryRunAll); p.Ended() != (err == nil) {
				t.Errorf("the API deletes a %T that is %s: %v", o, p, err)
			}
		}
	}

	// The API only checks an app's change (a dry run); the operator
	// applies it after approval.
	// Only the API writes what staff ask for, and nobody changes the words (E-494).
	request := func(name string) *cellv1.Request {
		return &cellv1.Request{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.RequestSpec{Kind: cellv1.RequestApp, What: "Plan the fair", For: "me",
			Person: cellv1.Requester{Kind: "Human", Name: "ada", ID: "1"}}}
	}
	for name, c := range map[string]client.Client{"operator": operator, "a person": person} {
		if err := c.Create(ctx, request("r")); err == nil || !strings.Contains(err.Error(), "cell-requests") {
			t.Errorf("%s writes a request: %v", name, err)
		}
	}
	q := request("r")
	if err := api.Create(ctx, q); err != nil {
		t.Fatalf("the API writes a request: %v", err)
	}
	q.Status.State, q.Status.ChangedAt = cellv1.RequestSent, metav1.NowMicro()
	if err := api.Status().Update(ctx, q); err != nil {
		t.Errorf("the API writes its state: %v", err)
	}
	q.Status.State = cellv1.RequestApproved
	if err := person.Status().Update(ctx, q); err == nil || !strings.Contains(err.Error(), "cell-requests") {
		t.Errorf("a person approves a request past the API: %v", err)
	}
	q.Spec.What = "Something else"
	if err := api.Update(ctx, q); err == nil || !strings.Contains(err.Error(), "immutable") {
		t.Errorf("the words of a request change: %v", err)
	}

	loadNamed(t, admin, "api.yaml", "cell-api-dry-run")
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "notes"}, Spec: cellv1.AppSpec{Version: "1",
		Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "example/notes"}},
		Access: cellv1.Access{Subdomain: "notes", Port: 80, Auth: cellv1.Auth{Mode: "none"}}}}
	if err := admin.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	// bump reads the app and changes its version, as the API would.
	bump := func(opts ...client.UpdateOption) error {
		if err := admin.Get(ctx, client.ObjectKeyFromObject(app), app); err != nil {
			return err
		}
		app.Spec.Version += "1"
		return api.Update(ctx, app, opts...)
	}
	deadline = time.Now().Add(30 * time.Second)
	for err := bump(); err == nil || !strings.Contains(err.Error(), "cell-api-dry-run"); err = bump() {
		if time.Now().After(deadline) {
			t.Fatalf("the API changes an app past approval: %v", err)
		}
		time.Sleep(200 * time.Millisecond)
	}
	if err := bump(client.DryRunAll); err != nil {
		t.Errorf("the API checks an app's change: %v", err)
	}
}

// Only the operator gives a Service in an app's namespace an outside
// address (E-214): an app's own chart could take any port of the machine.
func TestExternalIPPolicy(t *testing.T) {
	if os.Getenv("KUBEBUILDER_ASSETS") == "" {
		t.Skip("KUBEBUILDER_ASSETS is not set (make test-pkg PKG=./deploy runs this)")
	}
	env := &envtest.Environment{}
	cfg, err := env.Start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = env.Stop() })
	admin, err := client.New(cfg, client.Options{Scheme: scheme.Scheme})
	if err != nil {
		t.Fatal(err)
	}
	as := func(user string) client.Client {
		c := rest.CopyConfig(cfg)
		c.Impersonate = rest.ImpersonationConfig{UserName: user, Groups: []string{"system:masters"}}
		k, err := client.New(c, client.Options{Scheme: scheme.Scheme})
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	loadNamed(t, admin, "operator.yaml", "cell-external-ips")
	ctx := context.Background()
	if err := admin.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "app-x"}}); err != nil {
		t.Fatal(err)
	}
	svc := func(ns string) *corev1.Service {
		return &corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: "ssh", Namespace: ns}, Spec: corev1.ServiceSpec{
			ExternalIPs: []string{"10.0.0.5"}, Ports: []corev1.ServicePort{{Port: 22}}}}
	}
	chart := as("system:serviceaccount:app-x:helm-deployer")
	deadline := time.Now().Add(30 * time.Second)
	for err := chart.Create(ctx, svc("app-x"), client.DryRunAll); err == nil || !strings.Contains(err.Error(), "cell-external-ips"); err = chart.Create(ctx, svc("app-x"), client.DryRunAll) {
		if time.Now().After(deadline) {
			t.Fatalf("an app's chart takes a port of the machine: %v", err)
		}
		time.Sleep(200 * time.Millisecond)
	}
	if err := as("system:serviceaccount:cell-system:cell-operator").Create(ctx, svc("app-x"), client.DryRunAll); err != nil {
		t.Errorf("the operator opens a port: %v", err)
	}
	if err := chart.Create(ctx, &corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "app-x"},
		Spec: corev1.ServiceSpec{Ports: []corev1.ServicePort{{Port: 80}}}}, client.DryRunAll); err != nil {
		t.Errorf("an app's chart makes a plain service: %v", err)
	}
	if err := chart.Create(ctx, svc("kube-system"), client.DryRunAll); err != nil {
		t.Errorf("the cell's own services outside the apps: %v", err)
	}
}
