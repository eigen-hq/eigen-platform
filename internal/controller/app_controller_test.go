package controller

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"maps"
	"net"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/util/retry"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
	"github.com/eigen-hq/eigen-platform/test/apiserver"
)

// Controller tests against a real API server (envtest). Nothing runs pods:
// the tests play CloudNativePG, Flux and the kubelet by writing status.

var (
	k8s        client.Client
	agentIdent = &fakeAgentIdentity{accounts: map[string][]string{}}
	ident      = &fakeIdentity{oidc: map[string]keycloak.OIDC{}, access: map[string][]string{}}
	healthy    sync.Map // app name -> bool
	dns        sync.Map // own domain -> []string, what DNS answers
	// madeLogins: the outside logins each MariaDB or MySQL server was last
	// given (its address -> map[string]MySQLLogin).
	madeLogins sync.Map
	skew       atomic.Int64
)

type fakeIdentity struct {
	mu      sync.Mutex
	oidc    map[string]keycloak.OIDC
	access  map[string][]string
	deleted []string
	down    bool // Delete fails: the identity service is unreachable
	away    bool // it does not answer at all
}

var errAway = fmt.Errorf("identity: %w: connection refused", keycloak.ErrAway)

func (f *fakeIdentity) EnsureAccess(_ context.Context, slug string, groups []string, owner, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.away {
		return errAway
	}
	if _, ok := f.oidc[slug]; !ok {
		return fmt.Errorf("application %q: %w", slug, keycloak.ErrNotFound)
	}
	for _, g := range groups {
		if g == "missing" {
			return fmt.Errorf("group %q: %w", g, keycloak.ErrNotFound)
		}
	}
	if owner != "" {
		groups = []string{"user:" + owner}
	}
	f.access[slug] = groups
	return nil
}

func (f *fakeIdentity) ScopeAccess(context.Context, string) error { return nil }

func (f *fakeIdentity) EnsureOIDC(_ context.Context, o keycloak.OIDC) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.away {
		return errAway
	}
	f.oidc[o.Slug] = o
	return nil
}

func (f *fakeIdentity) Delete(_ context.Context, slug string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.away {
		return errAway
	}
	if f.down {
		return errors.New("identity service down")
	}
	f.deleted = append(f.deleted, slug)
	return nil
}

func TestMain(m *testing.M) {
	scheme := newScheme()
	LoginProxyImage = "oauth2-proxy:test"
	RelayImage, RelayDNSImage = "nginx:test", "coredns:test"
	BucketImage = "garage:test"
	MariaDBImage, MySQLImage = "mariadb:test", "mysql:test"
	if os.Getenv("KUBEBUILDER_ASSETS") == "" {
		// make check: what needs a test API server waits for make test and make test-pkg, which set the assets.
		k8s = fakeClient()
		skip, err := needServer()
		if err != nil {
			panic(err)
		}
		flag.Parse()
		if err := flag.Set("test.skip", "^("+strings.Join(skip, "|")+")$"); err != nil {
			panic(err)
		}
		os.Exit(m.Run())
	}
	env := &envtest.Environment{CRDDirectoryPaths: []string{"../../deploy/crd", "testdata"}, ErrorIfCRDPathMissing: true}
	cfg, err := apiserver.Start(env)
	if err != nil {
		panic(err)
	}
	restCfg = cfg
	if k8s, err = client.New(cfg, client.Options{Scheme: scheme}); err != nil {
		panic(err)
	}
	// The operator runs with the rights the installer gives it, nothing more.
	if err := setUpRights(env); err != nil {
		panic(err)
	}
	mgr, err := ctrl.NewManager(as(operatorAccount), ManagerOptions(scheme))
	if err != nil {
		panic(err)
	}
	mgr = hasty{mgr}
	r := &AppReconciler{
		Client:      mgr.GetClient(),
		Reader:      mgr.GetAPIReader(),
		Identity:    ident,
		Mail:        &fakeAppMail{boxes: []stalwart.Mailbox{{Name: "ada"}}},
		Buckets:     store,
		SystemCAs:   []byte("SYSTEM ROOTS"),
		BridgeImage: "bridge:test",
		MySQLLogins: func(_ context.Context, addr, _ string, _ []byte, _ string, want map[string]MySQLLogin) error {
			madeLogins.Store(addr, want)
			return nil
		},
		Probe: func(_ context.Context, url, host string) error {
			for name := range healthy.Range {
				if ok, _ := healthy.Load(name); ok == true && host == name.(string)+".cell.localhost" {
					return nil
				}
			}
			return errors.New("connection refused")
		},
		Gathered: gathered,
		LookupHost: func(_ context.Context, host string) ([]string, error) {
			if addrs, ok := dns.Load(host); ok {
				return addrs.([]string), nil
			}
			return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
		},
		Now: func() time.Time { return time.Now().Add(time.Duration(skew.Load())) },
	}
	if err := r.SetupWithManager(mgr); err != nil {
		panic(err)
	}
	now := func() time.Time { return time.Now().Add(time.Duration(skew.Load())) }
	if err := (&BackupReconciler{Client: mgr.GetClient(), ResticImage: "restic:test", RcloneImage: "rclone:test", Now: now}).SetupWithManager(mgr); err != nil {
		panic(err)
	}
	if err := (&RestoreReconciler{Client: mgr.GetClient(), Reader: mgr.GetAPIReader(), ResticImage: "restic:test", BarmanImage: "barman:test", RcloneImage: "rclone:test", Now: now, Restored: r.ForgetLogin, Buckets: store,
		Run: func(context.Context, string, string, string, []string, int64) ([]byte, error) { return nil, nil }}).SetupWithManager(mgr); err != nil {
		panic(err)
	}
	if err := (&ChangeReconciler{Client: mgr.GetClient(), Now: now, Buckets: store}).SetupWithManager(mgr); err != nil {
		panic(err)
	}
	if err := (&AgentReconciler{Client: mgr.GetClient(), Identity: agentIdent, Image: "agent:test"}).SetupWithManager(mgr); err != nil {
		panic(err)
	}
	if err := (&AgentTaskReconciler{Client: mgr.GetClient()}).SetupWithManager(mgr); err != nil {
		panic(err)
	}
	if err := (&MeshReconciler{Client: mgr.GetClient()}).SetupWithManager(mgr); err != nil {
		panic(err)
	}
	if err := (&DoorReconciler{Client: mgr.GetClient(), Now: now}).SetupWithManager(mgr); err != nil {
		panic(err)
	}
	answer := func(context.Context, string, string) error { return nil }
	if err := (&DeployReconciler{Client: mgr.GetClient(), Reader: mgr.GetAPIReader(), Resolve: fakeResolve, Answer: answer, Now: now}).SetupWithManager(mgr); err != nil {
		panic(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		if err := mgr.Start(ctx); err != nil {
			panic(err)
		}
	}()
	for _, o := range []client.Object{
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "cell-config", Namespace: "cell-system"},
			Data: map[string]string{"domain": "cell.localhost", "tls": "acme", "storage": "local-path", "address": "10.0.0.5", "publicAddress": "192.0.2.10"}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: cell.HostPortsConfigMap, Namespace: "cell-system"},
			Data: map[string]string{"address": "10.0.0.5", "ports": "tcp/2222 udp/5353"}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "backup-target", Namespace: "cell-system"},
			StringData: map[string]string{"password": "pw", "gatewayKey": "gk", "prefix": "cell.localhost",
				"rclone.conf": "[target]\ntype = local\n", "root": "/backup/cell.localhost"}},
	} {
		if err := k8s.Create(ctx, o); err != nil {
			panic(err)
		}
	}
	go runKeysPods(ctx)
	code := m.Run()
	misfilled.Range(func(what, app any) bool {
		fmt.Fprintf(os.Stderr, "fatal error: App.Values (api/v1alpha1/values.go) says otherwise than the operator: %s, app %s\n", what, app)
		code = 1
		return true
	})
	cancel()
	_ = env.Stop()
	os.Exit(code)
}

// passes is time enough for the controllers to look again, in their hasty
// way: what has not happened by then does not happen.
const passes = 600 * time.Millisecond

// hasty is a manager whose controllers look again after a twentieth of the time
// they ask for, where that is at most ten seconds: what they wait for a test
// puts there at once, and nobody has to wait with them. Ten seconds stay
// shorter than passes that way.
type hasty struct{ ctrl.Manager }

func (m hasty) Add(r manager.Runnable) error {
	// The controller's type is internal to controller-runtime, its field is not.
	if do := reflect.ValueOf(r).Elem().FieldByName("Do"); do.IsValid() {
		pass := do.Interface().(reconcile.Reconciler)
		do.Set(reflect.ValueOf(reconcile.Reconciler(reconcile.Func(func(ctx context.Context, req reconcile.Request) (reconcile.Result, error) {
			gating.RLock()
			defer gating.RUnlock()
			res, err := pass.Reconcile(ctx, req)
			if res.RequeueAfter <= 10*time.Second {
				res.RequeueAfter /= 20
			}
			return res, err
		}))))
	}
	return m.Manager.Add(r)
}

// gating lets no controller of these tests look while a test changes GateImage,
// which they read.
var gating sync.RWMutex

// gate gives the operator a gate image for the length of a test.
func gate(t *testing.T) {
	set := func(image string) (was string) {
		gating.Lock()
		defer gating.Unlock()
		was, GateImage = GateImage, image
		return was
	}
	was := set("busybox:gate")
	t.Cleanup(func() { set(was) })
}

// misfilled is where the placeholders the operator had a value for were not
// those App.Unfilled goes by, over all tests: what differs -> an app.
var misfilled sync.Map

// gathered holds the two against each other (E-1171).
func gathered(app *cellv1.App, values map[string]any) {
	if app.Spec.CopyOf != nil {
		return // it has empty values for what its original has
	}
	has := map[string]any{} // as plain maps: the operator's are of several types
	if raw, err := json.Marshal(values); err != nil || json.Unmarshal(raw, &has) != nil {
		misfilled.Store("the operator's values do not read", app.Name)
	}
	var lacks func(at string, m, other map[string]any, who string)
	lacks = func(at string, m, other map[string]any, who string) {
		for k, v := range m {
			w, ok := other[k]
			if !ok {
				misfilled.Store(who+at+"."+k, app.Name)
			}
			sub, is := v.(map[string]any)
			if deeper, _ := w.(map[string]any); ok && is {
				lacks(at+"."+k, sub, deeper, who)
			}
		}
	}
	lacks("", has, app.Values(), "the operator alone has ")
	lacks("", app.Values(), has, "the operator does not have ")
}

// runKeysPods plays the Job controller and the kubelet for the pods a
// restore reads an app's keys from (E-501): they run until their Job goes.
func runKeysPods(ctx context.Context) {
	pods := map[string]*corev1.Pod{} // by their Job's UID
	for ; ctx.Err() == nil; time.Sleep(200 * time.Millisecond) {
		var jobs batchv1.JobList
		if err := k8s.List(ctx, &jobs); err != nil {
			continue
		}
		live := map[string]bool{}
		for _, j := range jobs.Items {
			uid := string(j.UID)
			if live[uid] = true; !strings.HasPrefix(j.Name, "keys-") || pods[uid] != nil {
				continue
			}
			pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: j.Name + "-" + uid[:8], Namespace: j.Namespace,
				Labels: map[string]string{"batch.kubernetes.io/controller-uid": uid, "job-name": j.Name}}, Spec: j.Spec.Template.Spec}
			if k8s.Create(ctx, pod) != nil {
				continue
			}
			pods[uid] = pod
			pod.Status.Phase = corev1.PodRunning
			_ = k8s.Status().Update(ctx, pod)
			// The Job says so, which wakes the restore.
			j.Status.Active, j.Status.Ready, j.Status.StartTime = 1, ptr(int32(1)), ptr(metav1.Now())
			_ = k8s.Status().Update(ctx, &j)
		}
		for uid, pod := range pods {
			if !live[uid] && client.IgnoreNotFound(k8s.Delete(ctx, pod, client.GracePeriodSeconds(0))) == nil {
				delete(pods, uid)
			}
		}
	}
}

func eventually(t *testing.T, f func() error) {
	t.Helper()
	// Long enough for two cores and the race detector: only a failure waits for it.
	deadline := time.Now().Add(time.Minute)
	for {
		err := f()
		if err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal(err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func get(ctx context.Context, gvk schema.GroupVersionKind, ns, name string) (*unstructured.Unstructured, error) {
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(gvk)
	return u, k8s.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, u)
}

func setReady(t *testing.T, u *unstructured.Unstructured) {
	t.Helper()
	setReadyObserved(t, u, u.GetGeneration())
}

// setReadyObserved writes Ready=True as a controller would that has seen
// the given generation of the object.
func setReadyObserved(t *testing.T, u *unstructured.Unstructured, generation int64) {
	t.Helper()
	_ = unstructured.SetNestedField(u.Object, generation, "status", "observedGeneration")
	_ = unstructured.SetNestedSlice(u.Object, []any{map[string]any{
		"type": "Ready", "status": "True", "reason": "Test", "message": "", "observedGeneration": generation,
		"lastTransitionTime": time.Now().UTC().Format(time.RFC3339),
	}}, "status", "conditions")
	if err := k8s.Status().Update(context.Background(), u); err != nil {
		t.Fatal(err)
	}
}

// issued plays cert-manager: the app's certificate is ready.
func issued(t *testing.T, app, host string) {
	t.Helper()
	var cert *unstructured.Unstructured
	eventually(t, func() (err error) {
		cert, err = certificateOf(app, host)
		return err
	})
	setReady(t, cert)
}

// certificateOf is the certificate the operator asked for, once it is for this
// host alone.
func certificateOf(app, host string) (*unstructured.Unstructured, error) {
	cert, err := get(context.Background(), gvkCertificate, "app-"+app, app+"-tls")
	if err != nil {
		return nil, err
	}
	if names, _, _ := unstructured.NestedStringSlice(cert.Object, "spec", "dnsNames"); len(names) != 1 || names[0] != host {
		return nil, fmt.Errorf("certificate for %v, want %s", names, host)
	}
	return cert, nil
}

// source returns the chart source the app's HelmRelease points to.
func source(t *testing.T, ns, name string) *unstructured.Unstructured {
	t.Helper()
	ctx := context.Background()
	hr, err := get(ctx, gvkHelmRelease, ns, name)
	if err != nil {
		t.Fatal(err)
	}
	if ref, ok, _ := unstructured.NestedString(hr.Object, "spec", "chartRef", "name"); ok {
		src, err := get(ctx, gvkOCIRepo, ns, ref)
		if err != nil {
			t.Fatal(err)
		}
		return src
	}
	ref, _, _ := unstructured.NestedString(hr.Object, "spec", "chart", "spec", "sourceRef", "name")
	src, err := get(ctx, gvkHelmRepo, ns, ref)
	if err != nil {
		t.Fatal(err)
	}
	return src
}

// deployed plays source- and helm-controller: the OCI source holds the chart
// with the given digest and the release deployed it.
func deployed(t *testing.T, ns, name, chartVersion, digest string) {
	t.Helper()
	ctx := context.Background()
	src := source(t, ns, name)
	if digest != "" {
		_ = unstructured.SetNestedField(src.Object, chartVersion+"@sha256:"+digest+"0000", "status", "artifact", "revision")
		chartVersion += "+" + digest
	}
	setReady(t, src)
	hr, err := get(ctx, gvkHelmRelease, ns, name)
	if err != nil {
		t.Fatal(err)
	}
	_ = unstructured.SetNestedSlice(hr.Object, []any{map[string]any{
		"chartName": "forgejo", "chartVersion": chartVersion, "status": "deployed",
		"name": name, "namespace": ns, "version": int64(1),
	}}, "status", "history")
	_ = unstructured.SetNestedField(hr.Object, ns, "status", "storageNamespace")
	helmRecord(t, ns, name, 1, "")
	setReady(t, hr)
}

// helmRecord writes the release record Helm keeps for each revision.
func helmRecord(t *testing.T, ns, release string, version int, manifest string) {
	t.Helper()
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	if err := json.NewEncoder(zw).Encode(map[string]any{"name": release, "manifest": manifest}); err != nil {
		t.Fatal(err)
	}
	_ = zw.Close()
	s := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: fmt.Sprintf("sh.helm.release.v1.%s.v%d", release, version)},
		Type: "helm.sh/release.v1", Data: map[string][]byte{"release": []byte(base64.StdEncoding.EncodeToString(gz.Bytes()))}}
	if err := k8s.Create(context.Background(), s); apierrors.IsAlreadyExists(err) {
		if err = k8s.Update(context.Background(), s); err != nil {
			t.Fatal(err)
		}
	} else if err != nil {
		t.Fatal(err)
	}
}

// kubelet plays the Deployment controller once: one available, updated pod.
// When the operator changes the Deployment again after it, nothing runs that:
// a test that cannot tell whether it has done so takes rollsOut.
func kubelet(t *testing.T, ns, name string) *appsv1.Deployment {
	t.Helper()
	var d appsv1.Deployment
	eventually(t, func() error {
		if err := k8s.Get(context.Background(), client.ObjectKey{Namespace: ns, Name: name}, &d); err != nil {
			return err
		}
		d.Status = appsv1.DeploymentStatus{ObservedGeneration: d.Generation, Replicas: 1, UpdatedReplicas: 1, ReadyReplicas: 1, AvailableReplicas: 1}
		return k8s.Status().Update(context.Background(), &d)
	})
	return &d
}

// rollsOut plays the Deployment controller of an app until done: what the
// operator changes in the Deployment meanwhile runs too, however late it is.
func rollsOut(t *testing.T, app string, done func() error) {
	t.Helper()
	eventually(t, func() error {
		err := done()
		if err == nil {
			return nil
		}
		var d appsv1.Deployment
		if k8s.Get(context.Background(), client.ObjectKey{Namespace: Namespace(app), Name: app}, &d) == nil && d.Status.ObservedGeneration != d.Generation {
			d.Status = appsv1.DeploymentStatus{ObservedGeneration: d.Generation, Replicas: 1, UpdatedReplicas: 1, ReadyReplicas: 1, AvailableReplicas: 1}
			_ = k8s.Status().Update(context.Background(), &d) // changed meanwhile: again in a moment
		}
		return err
	})
}

// keepsRunning plays the Deployment controller for a service of the cell
// until the test ends: what the operator changes in it runs right away.
func keepsRunning(t *testing.T, name string) {
	t.Helper()
	stop, over := make(chan struct{}), make(chan struct{})
	t.Cleanup(func() { close(stop); <-over })
	go func() {
		defer close(over)
		for {
			var d appsv1.Deployment
			if err := k8s.Get(context.Background(), system(name), &d); err == nil && d.Status.ObservedGeneration != d.Generation {
				d.Status = appsv1.DeploymentStatus{ObservedGeneration: d.Generation, Replicas: 1, UpdatedReplicas: 1, ReadyReplicas: 1, AvailableReplicas: 1}
				_ = k8s.Status().Update(context.Background(), &d) // changed meanwhile: again in a moment
			}
			select {
			case <-stop:
				return
			case <-time.After(100 * time.Millisecond):
			}
		}
	}()
}

// proxyDown plays the kubelet losing an app's login proxy pod.
func proxyDown(t *testing.T, ns string) {
	t.Helper()
	d := kubelet(t, ns, loginProxy)
	d.Status.ReadyReplicas, d.Status.AvailableReplicas = 0, 0
	if err := k8s.Status().Update(context.Background(), d); err != nil {
		t.Fatal(err)
	}
}

func phase(t *testing.T, name string, want cellv1.Phase) *cellv1.App {
	t.Helper()
	var app cellv1.App
	eventually(t, func() error {
		if err := k8s.Get(context.Background(), client.ObjectKey{Name: name}, &app); err != nil {
			return err
		}
		if app.Status.Phase != want {
			return fmt.Errorf("phase %q, want %q (conditions %+v)", app.Status.Phase, want, app.Status.Conditions)
		}
		return nil
	})
	return &app
}

func gone(t *testing.T, objs ...client.Object) {
	t.Helper()
	for _, o := range objs {
		eventually(t, func() error {
			err := k8s.Get(context.Background(), client.ObjectKeyFromObject(o), o)
			if apierrors.IsNotFound(err) {
				return nil
			}
			return fmt.Errorf("%T %s still exists (%v)", o, o.GetName(), err)
		})
	}
}

// An image app with database, volume, generated secret, OIDC login and
// files comes up from its manifest alone, and removal keeps its data.
func TestImageAppLifecycle(t *testing.T) {
	ctx := context.Background()
	app := &cellv1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "notes"},
		Spec: cellv1.AppSpec{
			Version: "1.0",
			Source: cellv1.Source{Image: &cellv1.ImageSource{
				Repository: "example/notes",
				Env: []corev1.EnvVar{
					{Name: "DB_HOST", Value: "{{ .database.host }}"},
					{Name: "ISSUER", Value: "{{ .auth.issuer }}"},
					// Read on every cell, empty without a grant (#606).
					{Name: "APP_TOOLS_URL", Value: "{{ .auth.appTools.url }}"},
					{Name: "COMPANY", Value: "{{ .cell.company }}"},
					{Name: "COMPANY_LANG", Value: "{{ .cell.language }}"},
					{Name: "ZONE", Value: "{{ .cell.timeZone }}"},
					{Name: "LLM_URL", Value: "{{ .models.openaiUrl }}"},
					{Name: "LLM_MODEL", Value: "{{ .models.names.default }}"},
					{Name: "INDEX_URL", Value: "{{ .context.url }}"},
					{Name: "INDEX_KEY", ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
						LocalObjectReference: corev1.LocalObjectReference{Name: "{{ .context.secretName }}"}, Key: "key"}}},
					{Name: "LLM_KEY", ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
						LocalObjectReference: corev1.LocalObjectReference{Name: "{{ .models.secretName }}"}, Key: "apiKey"}}},
					{Name: "ADMIN_PASSWORD", ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
						LocalObjectReference: corev1.LocalObjectReference{Name: "{{ .secrets.admin }}"}, Key: "password"}}},
				},
				Files: []cellv1.File{{Path: "/hooks/setup.sh", Content: "echo {{ .access.url }}", Executable: true}},
			}},
			Needs: cellv1.Needs{
				Database: &cellv1.Database{Engine: "postgres"},
				Volumes:  []cellv1.Volume{{Name: "data", Size: resource.MustParse("1Gi"), MountPath: "/data"}},
				Secrets:  []string{"admin"},
				Models:   []cellv1.AppModel{{Name: "default", Model: "cell-qwen"}},
				Context:  true,
			},
			Access: cellv1.Access{Subdomain: "notes", Port: 8080, Auth: cellv1.Auth{Mode: "oidc", RedirectPaths: []string{"/cb"}}},
			Health: cellv1.Health{Path: "/health", TimeoutSeconds: 300},
			Backup: cellv1.BackupPolicy{Schedule: "none"}, // a running backup would hold the removal
			MCP:    &cellv1.MCP{Path: "/mcp"},
		},
	}
	if err := k8s.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	ns := "app-notes"

	var cluster *unstructured.Unstructured
	eventually(t, func() (err error) { cluster, err = get(ctx, gvkCluster, ns, "db"); return err })
	if db, _, _ := unstructured.NestedString(cluster.Object, "spec", "bootstrap", "initdb", "database"); db != "notes" {
		t.Errorf("database name %q", db)
	}
	phase(t, "notes", cellv1.PhaseInstalling)
	var d appsv1.Deployment
	if err := k8s.Get(ctx, client.ObjectKey{Namespace: ns, Name: "notes"}, &d); !apierrors.IsNotFound(err) {
		t.Fatalf("workload created before the database was ready: %v", err)
	}

	setReady(t, cluster)
	dep := kubelet(t, ns, "notes")
	pod := dep.Spec.Template.Spec
	env := map[string]corev1.EnvVar{}
	for _, e := range pod.Containers[0].Env {
		env[e.Name] = e
	}
	if env["DB_HOST"].Value != "db-rw.app-notes.svc.cluster.local" ||
		env["ISSUER"].Value != "https://auth.cell.localhost/realms/cell" || env["APP_TOOLS_URL"].Value != "" || env["COMPANY"].Value != "" || env["COMPANY_LANG"].Value != "" || env["ZONE"].Value != "UTC" ||
		env["ADMIN_PASSWORD"].ValueFrom.SecretKeyRef.Name != "secret-admin" ||
		env["LLM_URL"].Value != "http://cell-models.cell-system.svc.cluster.local/v1" || env["LLM_MODEL"].Value != "notes/default" ||
		env["LLM_KEY"].ValueFrom.SecretKeyRef.Name != "cell-models" ||
		env["INDEX_URL"].Value != "http://cell-api.cell-system.svc.cluster.local/v0/apps/notes/documents" || env["INDEX_KEY"].ValueFrom.SecretKeyRef.Name != "cell-context" {
		t.Errorf("placeholders not filled: %+v", env)
	}
	var modelKey corev1.Secret
	if err := k8s.Get(ctx, client.ObjectKey{Namespace: ns, Name: "cell-models"}, &modelKey); err != nil || len(modelKey.Data["apiKey"]) < 32 {
		t.Errorf("model key: %v", err)
	}
	var indexKey corev1.Secret
	if err := k8s.Get(ctx, client.ObjectKey{Namespace: ns, Name: "cell-context"}, &indexKey); err != nil || len(indexKey.Data["key"]) < 32 {
		t.Errorf("context index key: %v", err)
	}
	if pod.Containers[0].Image != "example/notes:1.0" {
		t.Errorf("image %s", pod.Containers[0].Image)
	}
	if pod.EnableServiceLinks == nil || *pod.EnableServiceLinks {
		t.Error("service links would put NOTES_PORT=tcp://... into the app's env")
	}
	if len(pod.Containers) != 2 || pod.Containers[1].Image != "bridge:test" {
		t.Error("local cell app without loopback bridge")
	}
	var files corev1.ConfigMap
	if err := k8s.Get(ctx, client.ObjectKey{Namespace: ns, Name: "files"}, &files); err != nil || files.Data["f0"] != "echo https://notes.cell.localhost" {
		t.Errorf("files: %v %v", err, files.Data)
	}
	ident.mu.Lock()
	o := ident.oidc["notes"]
	ident.mu.Unlock()
	if !slices.Equal(o.RedirectURIs, []string{"https://notes.cell.localhost/cb"}) || o.ClientSecret == "" {
		t.Errorf("oidc client: %+v", o)
	}

	healthy.Store("notes", true)
	// Healthy, but the certificate is not issued yet: not ready.
	time.Sleep(passes)
	phase(t, "notes", cellv1.PhaseInstalling)
	issued(t, "notes", "notes.cell.localhost")
	ready := phase(t, "notes", cellv1.PhaseReady)
	if ready.Status.MCPEndpoint != "http://notes.app-notes.svc.cluster.local:8080/mcp" {
		t.Errorf("MCP endpoint %q", ready.Status.MCPEndpoint)
	}
	if ready.Status.URL != "https://notes.cell.localhost" || ready.Status.Version != "1.0" {
		t.Errorf("status %+v", ready.Status)
	}
	var ing networkingv1.Ingress
	if err := k8s.Get(ctx, client.ObjectKey{Namespace: ns, Name: "notes"}, &ing); err != nil || ing.Spec.TLS[0].Hosts[0] != "notes.cell.localhost" {
		t.Errorf("ingress: %v %+v", err, ing.Spec)
	}

	// New subdomain: the certificate must be reissued before the app is
	// ready again; its old Ready condition is for the old generation.
	set := func(f func(*cellv1.AppSpec)) {
		t.Helper()
		if err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
			if err := k8s.Get(ctx, client.ObjectKey{Name: "notes"}, ready); err != nil {
				return err
			}
			f(&ready.Spec)
			return k8s.Update(ctx, ready)
		}); err != nil {
			t.Fatal(err)
		}
	}
	set(func(s *cellv1.AppSpec) { s.Access.Subdomain = "notes2" })
	healthy.Store("notes2", true)
	eventually(t, func() error {
		var a cellv1.App
		_ = k8s.Get(ctx, client.ObjectKey{Name: "notes"}, &a)
		if a.Status.ObservedGeneration != a.Generation || apimeta.IsStatusConditionTrue(a.Status.Conditions, "Ready") {
			return fmt.Errorf("ready before reissue: %+v", a.Status.Conditions)
		}
		return nil
	})
	rollsOut(t, "notes", func() error { // rendered env changed: new rollout, and the certificate after it
		_, err := certificateOf("notes", "notes2.cell.localhost")
		return err
	})
	issued(t, "notes", "notes2.cell.localhost")
	rollsOut(t, "notes", func() error {
		_ = k8s.Get(ctx, client.ObjectKey{Name: "notes"}, ready)
		if !apimeta.IsStatusConditionTrue(ready.Status.Conditions, "Ready") || ready.Status.URL != "https://notes2.cell.localhost" {
			return fmt.Errorf("not ready after reissue: %+v", ready.Status)
		}
		return nil
	})

	// Update: the new version counts only once the Deployment has rolled out.
	set(func(s *cellv1.AppSpec) { s.Version = "1.1" })
	eventually(t, func() error {
		var a cellv1.App
		_ = k8s.Get(ctx, client.ObjectKey{Name: "notes"}, &a)
		if a.Status.ObservedGeneration != a.Generation || apimeta.IsStatusConditionTrue(a.Status.Conditions, "Ready") {
			return fmt.Errorf("update not yet seen as rollout: %+v", a.Status)
		}
		if a.Status.Version != "1.0" {
			return fmt.Errorf("version %s reported before rollout", a.Status.Version)
		}
		return nil
	})
	kubelet(t, ns, "notes")
	eventually(t, func() error {
		var a cellv1.App
		_ = k8s.Get(ctx, client.ObjectKey{Name: "notes"}, &a)
		if a.Status.Version != "1.1" || !apimeta.IsStatusConditionTrue(a.Status.Conditions, "Ready") {
			return fmt.Errorf("after rollout: %+v", a.Status)
		}
		return nil
	})
	// The company's name, language and time zone reach the app in the night after
	// somebody says them: people work in it now (E-1247).
	night := configOf(cell.Updates, map[string]string{"start": strconv.Itoa((time.Now().UTC().Hour() + 12) % 24), "hours": "1", "timeZone": "Europe/Lisbon"})
	about := configOf(cell.Company, map[string]string{"name": "Mueller Bau", "language": "de"})
	for _, cm := range []*corev1.ConfigMap{night, about} {
		if err := k8s.Create(ctx, cm); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = k8s.Delete(ctx, cm) })
	}
	var runs appsv1.Deployment
	for range 15 {
		time.Sleep(200 * time.Millisecond)
		if err := k8s.Get(ctx, client.ObjectKey{Namespace: ns, Name: "notes"}, &runs); err != nil {
			t.Fatal(err)
		}
		if now := fmt.Sprint(runs.Spec.Template); strings.Contains(now, "Mueller Bau") || strings.Contains(now, "Lisbon") {
			t.Fatal("the company's name or time zone restarts an app in the middle of the day")
		}
	}
	night.Data = map[string]string{"start": "0", "hours": "24", "timeZone": "Europe/Lisbon"}
	if err := k8s.Update(ctx, night); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() error {
		if err := k8s.Get(ctx, client.ObjectKey{Namespace: ns, Name: "notes"}, &runs); err != nil {
			return err
		}
		said := map[string]string{}
		for _, e := range runs.Spec.Template.Spec.Containers[0].Env {
			said[e.Name] = e.Value
		}
		if said["COMPANY"] != "Mueller Bau" || said["COMPANY_LANG"] != "de" || said["ZONE"] != "Europe/Lisbon" {
			return fmt.Errorf("the company as the app has it: %q, %q, %q", said["COMPANY"], said["COMPANY_LANG"], said["ZONE"])
		}
		return nil
	})
	kubelet(t, ns, "notes")
	if err := k8s.Get(ctx, client.ObjectKey{Name: "notes"}, app); err != nil {
		t.Fatal(err)
	}

	// cert-manager's Secret of the certificate (none runs here).
	if err := k8s.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "notes-tls"}}); err != nil {
		t.Fatal(err)
	}
	cert := &unstructured.Unstructured{}
	cert.SetGroupVersionKind(gvkCertificate)
	cert.SetNamespace(ns)
	cert.SetName("notes-tls")
	if err := k8s.Delete(ctx, app); err != nil {
		t.Fatal(err)
	}
	gone(t, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "notes"}},
		&appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "notes"}},
		&corev1.Service{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "notes"}},
		&networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "notes"}},
		cert, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "notes-tls"}})
	cluster, _ = get(ctx, gvkCluster, ns, "db")
	if cluster.GetAnnotations()[hibernateKey] != "on" {
		t.Error("database not hibernated")
	}
	var nsObj corev1.Namespace
	_ = k8s.Get(ctx, client.ObjectKey{Name: ns}, &nsObj)
	if nsObj.Labels[cellv1.LabelRetained] != "true" {
		t.Error("namespace not marked as retained")
	}
	for _, o := range []client.Object{
		&corev1.PersistentVolumeClaim{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "data"}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "db-credentials"}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "secret-admin"}},
	} {
		if err := k8s.Get(ctx, client.ObjectKeyFromObject(o), o); err != nil {
			t.Errorf("data removed: %v", err)
		}
	}
	ident.mu.Lock()
	if !slices.Contains(ident.deleted, "notes") {
		t.Error("login client not deleted")
	}
	ident.mu.Unlock()
}

// A Helm app becomes a Flux OCIRepository and HelmRelease with filled
// values, and its chart's volumes are kept on uninstall.
func TestHelmApp(t *testing.T) {
	ctx := context.Background()
	app := &cellv1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "git"},
		Spec: cellv1.AppSpec{
			Version: "15.0.11",
			Source: cellv1.Source{Helm: &cellv1.HelmSource{
				Repo: "oci://code.example/charts", Chart: "forgejo", Version: "17.3.2",
				Values: jsonValue(t, `{"image":{"tag":"{{ .app.version }}"},"url":"{{ .access.url }}"}`),
			}},
			Access: cellv1.Access{Subdomain: "git", Port: 3000, Service: "git-http", Auth: cellv1.Auth{Mode: "none"}},
			Backup: cellv1.BackupPolicy{Schedule: "none"},
		},
	}
	if err := k8s.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	var hr *unstructured.Unstructured
	eventually(t, func() (err error) { hr, err = get(ctx, gvkHelmRelease, "app-git", "git"); return err })
	repo := source(t, "app-git", "git")
	if url, _, _ := unstructured.NestedString(repo.Object, "spec", "url"); url != "oci://code.example/charts/forgejo" {
		t.Errorf("chart url %s", url)
	}
	values, _, _ := unstructured.NestedMap(hr.Object, "spec", "values")
	if values["url"] != "https://git.cell.localhost" || values["image"].(map[string]any)["tag"] != "15.0.11" {
		t.Errorf("values %v", values)
	}
	if prs, _, _ := unstructured.NestedSlice(hr.Object, "spec", "postRenderers"); len(prs) != 1 {
		t.Error("no post-renderer keeping volumes")
	} else if !strings.Contains(fmt.Sprint(prs), `"kubernetes.io/egress-bandwidth":"50M"`) {
		t.Errorf("chart pods without the cell's bandwidth cap: %v", prs)
	}
	// Flux deploys the chart as the namespace's admin, not as itself.
	if sa, _, _ := unstructured.NestedString(hr.Object, "spec", "serviceAccountName"); sa != helmDeployer {
		t.Errorf("release deploys as %q", sa)
	}
	var rb rbacv1.RoleBinding
	if err := k8s.Get(ctx, client.ObjectKey{Namespace: "app-git", Name: helmDeployer}, &rb); err != nil || rb.RoleRef.Kind != "ClusterRole" || rb.RoleRef.Name != "admin" ||
		len(rb.Subjects) != 1 || rb.Subjects[0].Name != helmDeployer || rb.Subjects[0].Namespace != "app-git" {
		t.Errorf("deployer binding %+v: %v", rb, err)
	}
	var sa corev1.ServiceAccount
	if err := k8s.Get(ctx, client.ObjectKey{Namespace: "app-git", Name: helmDeployer}, &sa); err != nil {
		t.Error(err)
	}
	// Its pods stay in their namespace, and only the ingress and the
	// platform reach them.
	var ns corev1.Namespace
	if err := k8s.Get(ctx, client.ObjectKey{Name: "app-git"}, &ns); err != nil || ns.Labels["pod-security.kubernetes.io/enforce"] != "baseline" {
		t.Errorf("namespace labels %v: %v", ns.Labels, err)
	}
	var np networkingv1.NetworkPolicy
	if err := k8s.Get(ctx, client.ObjectKey{Namespace: "app-git", Name: appNetwork}, &np); err != nil || len(np.Spec.Ingress) != 1 || len(np.Spec.Ingress[0].From) != 4 {
		t.Errorf("network policy %+v: %v", np.Spec, err)
	}
	// A Ready condition for an older generation of the release is stale.
	healthy.Store("git", true)
	setReadyObserved(t, hr, hr.GetGeneration()-1)
	time.Sleep(passes)
	if a := phase(t, "git", cellv1.PhaseInstalling); a.Status.Version != "" {
		t.Errorf("stale release counted as ready: %+v", a.Status)
	}
	deployed(t, "app-git", "git", "17.3.2", "aaaa11112222")
	issued(t, "git", "git.cell.localhost")
	phase(t, "git", cellv1.PhaseReady)

	// A new OCI chart version changes only the source: the old release's
	// Ready status must not count for it.
	var a cellv1.App
	if err := k8s.Get(ctx, client.ObjectKey{Name: "git"}, &a); err != nil {
		t.Fatal(err)
	}
	a.Spec.Source.Helm.Version = "17.3.3"
	if err := k8s.Update(ctx, &a); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() error {
		_ = k8s.Get(ctx, client.ObjectKey{Name: "git"}, &a)
		if apimeta.IsStatusConditionTrue(a.Status.Conditions, "Ready") || a.Status.ObservedGeneration != a.Generation {
			return fmt.Errorf("still ready after chart change: %+v", a.Status.Conditions)
		}
		return nil
	})
	deployed(t, "app-git", "git", "17.3.3", "bbbb11112222")
	readyAgain := func() {
		eventually(t, func() error {
			_ = k8s.Get(ctx, client.ObjectKey{Name: "git"}, &a)
			if !apimeta.IsStatusConditionTrue(a.Status.Conditions, "Ready") {
				return fmt.Errorf("not ready with new chart deployed: %+v", a.Status.Conditions)
			}
			return nil
		})
	}
	readyAgain()

	// Another repository with the same chart version: the source changes,
	// the release must come from its artifact again.
	_ = k8s.Get(ctx, client.ObjectKey{Name: "git"}, &a)
	a.Spec.Source.Helm.Repo = "oci://mirror.example/charts"
	if err := k8s.Update(ctx, &a); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() error {
		_ = k8s.Get(ctx, client.ObjectKey{Name: "git"}, &a)
		if apimeta.IsStatusConditionTrue(a.Status.Conditions, "Ready") || a.Status.ObservedGeneration != a.Generation {
			return fmt.Errorf("still ready after repository change: %+v", a.Status.Conditions)
		}
		return nil
	})
	deployed(t, "app-git", "git", "17.3.3", "cccc11112222")
	readyAgain()

	// Flux keeps a finalizer until the chart is uninstalled; the app must
	// not disappear before that.
	repo = source(t, "app-git", "git")
	var sources unstructured.UnstructuredList
	sources.SetGroupVersionKind(gvkOCIRepo.GroupVersion().WithKind("OCIRepositoryList"))
	if err := k8s.List(ctx, &sources, client.InNamespace("app-git")); err != nil || len(sources.Items) != 1 {
		t.Errorf("stale chart sources left: %d (%v)", len(sources.Items), err)
	}
	hr, _ = get(ctx, gvkHelmRelease, "app-git", "git")
	hr.SetFinalizers([]string{"finalizers.fluxcd.io"})
	if err := k8s.Update(ctx, hr); err != nil {
		t.Fatal(err)
	}
	if err := k8s.Delete(ctx, app); err != nil {
		t.Fatal(err)
	}
	phase(t, "git", cellv1.PhaseRemoving)
	time.Sleep(passes)
	if err := k8s.Get(ctx, client.ObjectKey{Name: "git"}, &cellv1.App{}); err != nil {
		t.Fatalf("app finalized while the chart was still installed: %v", err)
	}
	hr, _ = get(ctx, gvkHelmRelease, "app-git", "git")
	hr.SetFinalizers(nil)
	if err := k8s.Update(ctx, hr); err != nil {
		t.Fatal(err)
	}
	gone(t, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "git"}}, repo)
}

// Equal key names would put the client secret into the public client ID.
func TestSecretKeyNamesMustDiffer(t *testing.T) {
	app := &cellv1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "leak"},
		Spec: cellv1.AppSpec{
			Version: "1",
			Source:  cellv1.Source{Image: &cellv1.ImageSource{Repository: "x"}},
			Access: cellv1.Access{Subdomain: "leak", Port: 80, Auth: cellv1.Auth{
				Mode: "oidc", SecretKeys: cellv1.SecretKeys{ClientSecret: "clientId"},
			}},
		},
	}
	if err := k8s.Create(context.Background(), app); err == nil || !apierrors.IsInvalid(err) {
		t.Errorf("API accepted equal secret keys: %v", err)
	}
	if _, _, err := secretKeyNames(app); err == nil {
		t.Error("controller accepted equal secret keys")
	}
}

// An assistant is a person's (E-503): the field needs an owner, and an
// app neither becomes one nor stops being one.
func TestAssistantField(t *testing.T) {
	ctx := context.Background()
	spec := func(owner string, a *cellv1.AssistantSettings) cellv1.AppSpec {
		return cellv1.AppSpec{Version: "1", Owner: owner, Assistant: a, Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "x"}},
			Access: cellv1.Access{Subdomain: "helper-" + owner, Port: 80, Auth: cellv1.Auth{Mode: "proxy"}}}
	}
	if err := k8s.Create(ctx, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "helper-none"}, Spec: spec("", &cellv1.AssistantSettings{})}); !apierrors.IsInvalid(err) {
		t.Errorf("an assistant without a person: %v", err)
	}
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "helper-ada"}, Spec: spec("ada", &cellv1.AssistantSettings{Limit: "2.50", QuietFrom: "21:00", QuietTo: "06:30"})}
	if err := k8s.Create(ctx, app); err != nil {
		t.Fatalf("a person's assistant: %v", err)
	}
	t.Cleanup(func() { _ = k8s.Delete(ctx, app) })
	app.Spec.Assistant.Paused = true
	if err := k8s.Update(ctx, app); err != nil {
		t.Errorf("pause: %v", err)
	}
	app.Spec.Assistant = nil
	if err := k8s.Update(ctx, app); !apierrors.IsInvalid(err) {
		t.Errorf("an assistant becomes an app: %v", err)
	}
	other := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "helper-bob"}, Spec: spec("bob", nil)}
	if err := k8s.Create(ctx, other); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = k8s.Delete(ctx, other) })
	other.Spec.Assistant = &cellv1.AssistantSettings{}
	if err := k8s.Update(ctx, other); !apierrors.IsInvalid(err) {
		t.Errorf("an app becomes an assistant: %v", err)
	}
	bad := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "helper-cy"}, Spec: spec("cy", &cellv1.AssistantSettings{QuietTo: "25:00"})}
	if err := k8s.Create(ctx, bad); !apierrors.IsInvalid(err) {
		t.Errorf("quiet hours at 25:00: %v", err)
	}
	// A manifest that needs nothing leaves needs out; Go always writes it.
	raw, err := runtime.DefaultUnstructuredConverter.ToUnstructured(&cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "helper-dan"}, Spec: spec("dan", nil)})
	if err != nil {
		t.Fatal(err)
	}
	delete(raw["spec"].(map[string]any), "needs")
	delete(raw, "status")
	plain := &unstructured.Unstructured{Object: raw}
	plain.SetGroupVersionKind(cellv1.GroupVersion.WithKind("App"))
	if err := k8s.Create(ctx, plain); err != nil {
		t.Errorf("a personal app that needs nothing: %v", err)
	}
	t.Cleanup(func() { _ = k8s.Delete(ctx, plain) })
}

// An app checks who reads its documents only for the cell's accounts
// (E-241).
func TestContextCheckNeedsLogin(t *testing.T) {
	app := func(mode string, context bool) *cellv1.App {
		return &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "check-" + mode}, Spec: cellv1.AppSpec{
			Version: "1", Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "x"}},
			Access: cellv1.Access{Subdomain: "check-" + mode, Port: 80, Auth: cellv1.Auth{Mode: mode}},
			Needs:  cellv1.Needs{Context: context}, ContextCheck: &cellv1.ContextCheck{Path: "/check", Port: 8090},
		}}
	}
	ctx := context.Background()
	if err := k8s.Create(ctx, app("oidc", true), client.DryRunAll); err != nil {
		t.Errorf("API refused a check with a login: %v", err)
	}
	for _, a := range []*cellv1.App{app("none", true), app("proxy", false)} {
		if err := k8s.Create(ctx, a, client.DryRunAll); !apierrors.IsInvalid(err) {
			t.Errorf("API accepted %s: %v", a.Name, err)
		}
	}
}

// An app's connector runs beside it with the app's key and its own access
// to the app, and goes when it is switched off (E-479).
func TestConnector(t *testing.T) {
	ctx := context.Background()
	ConnectorImage = "platform:test"
	app := func(name, secret string, context bool, mode string) *cellv1.App {
		return &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.AppSpec{
			Version: "1", Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "x"}},
			Access:    cellv1.Access{Subdomain: name, Port: 8080, Auth: cellv1.Auth{Mode: mode, RedirectPaths: []string{"/cb"}}},
			Needs:     cellv1.Needs{Context: context, Secrets: []string{"reader"}},
			Connector: &cellv1.Connector{Name: "bookstack", Secret: secret},
		}}
	}
	for _, a := range []*cellv1.App{app("noctx", "reader", false, "oidc"), app("nosecret", "other", true, "oidc"), app("nologin", "reader", true, "none")} {
		if err := k8s.Create(ctx, a, client.DryRunAll); !apierrors.IsInvalid(err) {
			t.Errorf("API accepted %s: %v", a.Name, err)
		}
	}
	pages := app("pages", "reader", true, "oidc")
	if err := k8s.Create(ctx, pages); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = k8s.Delete(ctx, pages) })
	key := client.ObjectKey{Namespace: "app-pages", Name: cell.Connector}
	var d appsv1.Deployment
	eventually(t, func() error { return k8s.Get(ctx, key, &d) })
	eventually(t, func() error { return k8s.Get(ctx, key, &corev1.Service{}) })
	c := d.Spec.Template.Spec.Containers[0]
	got := map[string]string{}
	for _, e := range c.Env {
		if got[e.Name] = e.Value; e.ValueFrom != nil {
			got[e.Name] = e.ValueFrom.SecretKeyRef.Name + "/" + e.ValueFrom.SecretKeyRef.Key
		}
	}
	if want := map[string]string{
		"APP_ADDRESS": "http://pages.app-pages.svc.cluster.local:8080", "APP_URL": "https://pages.cell.localhost", "APP_SECRET": "secret-reader/password",
		"DOCUMENTS_URL": "http://cell-api.cell-system.svc.cluster.local/v0/apps/pages/documents", "CONTEXT_KEY": "cell-context/key",
	}; c.Image != "platform:test" || !slices.Equal(c.Command, []string{"/connector", "bookstack"}) || !maps.Equal(got, want) {
		t.Errorf("connector %s %v: %v", c.Image, c.Command, got)
	}
	eventually(t, func() error {
		if err := k8s.Get(ctx, client.ObjectKey{Name: "pages"}, pages); err != nil {
			return err
		}
		pages.Spec.Connector.Off = true
		return k8s.Update(ctx, pages)
	})
	eventually(t, func() error {
		if err := k8s.Get(ctx, key, &d); !apierrors.IsNotFound(err) {
			return fmt.Errorf("still there: %v", err)
		}
		return nil
	})
}

// An app without own login sits behind its own login proxy (oauth2-proxy).
func TestProxyApp(t *testing.T) {
	ctx := context.Background()
	app := &cellv1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "board"},
		Spec: cellv1.AppSpec{
			Version: "1.12.0",
			Source:  cellv1.Source{Image: &cellv1.ImageSource{Repository: "traefik/whoami", Tag: "v{{ .app.version }}"}},
			Access:  cellv1.Access{Subdomain: "board", Port: 80, Auth: cellv1.Auth{Mode: "proxy"}},
		},
	}
	if err := k8s.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	dep := kubelet(t, "app-board", "board")
	if img := dep.Spec.Template.Spec.Containers[0].Image; img != "traefik/whoami:v1.12.0" {
		t.Errorf("image %s", img)
	}
	healthy.Store("board", true)
	issued(t, "board", "board.cell.localhost")
	// Healthy app, but its login proxy does not run yet: not ready.
	time.Sleep(passes)
	phase(t, "board", cellv1.PhaseInstalling)
	kubelet(t, "app-board", loginProxy)
	phase(t, "board", cellv1.PhaseReady)
	var ing networkingv1.Ingress
	if err := k8s.Get(ctx, client.ObjectKey{Namespace: "app-board", Name: "board"}, &ing); err != nil ||
		ing.Annotations["traefik.ingress.kubernetes.io/router.middlewares"] != "app-board-no-login-headers@kubernetescrd,app-board-login@kubernetescrd" {
		t.Errorf("ingress without forward auth: %v %v", err, ing.Annotations)
	}
	// Who was shut out at the identity is out here within a minute, and the
	// browser keeps the renewed sign-in, or every request would renew it.
	gate, err := get(ctx, gvkMiddleware, "app-board", authMiddle)
	if err != nil {
		t.Fatal(err)
	}
	if cookies, _, _ := unstructured.NestedStringSlice(gate.Object, "spec", "forwardAuth", "addAuthCookiesToResponse"); !slices.Contains(cookies, "__Host-login") || !slices.Contains(cookies, "__Host-login_1") {
		t.Errorf("the renewed sign-in goes nowhere: %v", cookies)
	}
	var proxy appsv1.Deployment
	if err := k8s.Get(ctx, client.ObjectKey{Namespace: "app-board", Name: loginProxy}, &proxy); err != nil || !slices.Contains(proxy.Spec.Template.Spec.Containers[0].Args, "--cookie-refresh=1m") {
		t.Errorf("the login proxy asks the identity too seldom: %v %v", err, proxy.Spec.Template.Spec.Containers)
	}
	callback := &networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Namespace: "app-board", Name: loginProxy}}
	if err := k8s.Get(ctx, client.ObjectKeyFromObject(callback), callback); err != nil {
		t.Error(err)
	}
	// Sharing the app restarts its login proxy; the change is done only once
	// the pod with the rule before is gone.
	old := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "app-board", Name: "login-old", Labels: map[string]string{componentLabel: loginProxy}},
		Spec: corev1.PodSpec{NodeName: "gone", Containers: []corev1.Container{{Name: "proxy", Image: "proxy"}}}}
	if err := k8s.Create(ctx, old); err != nil {
		t.Fatal(err)
	}
	if err := k8s.Delete(ctx, old); err != nil {
		t.Fatal(err)
	}
	ready := func(want metav1.ConditionStatus, touch string) {
		t.Helper()
		eventually(t, func() error {
			var a cellv1.App
			if err := k8s.Get(ctx, client.ObjectKey{Name: "board"}, &a); err != nil {
				return err
			}
			if a.Annotations["touch"] != touch {
				metav1.SetMetaDataAnnotation(&a.ObjectMeta, "touch", touch)
				return cmp.Or(k8s.Update(ctx, &a), errors.New("touched"))
			}
			if c := apimeta.FindStatusCondition(a.Status.Conditions, condReady); c == nil || c.Status != want {
				return fmt.Errorf("ready condition %+v", c)
			}
			return nil
		})
	}
	ready(metav1.ConditionFalse, "leaving")
	if err := k8s.Delete(ctx, old, client.GracePeriodSeconds(0)); err != nil {
		t.Fatal(err)
	}
	ready(metav1.ConditionTrue, "left")
	// Switching the source kind would leave the old workload running.
	var b cellv1.App
	_ = k8s.Get(ctx, client.ObjectKey{Name: "board"}, &b)
	b.Spec.Source = cellv1.Source{Helm: &cellv1.HelmSource{Repo: "https://charts.example.org", Chart: "board", Version: "1"}}
	if err := k8s.Update(ctx, &b); !apierrors.IsInvalid(err) {
		t.Errorf("source kind change accepted: %v", err)
	}
	// Switching the login mode would collide with the old provider.
	_ = k8s.Get(ctx, client.ObjectKey{Name: "board"}, &b)
	b.Spec.Access.Auth.Mode = "oidc"
	if err := k8s.Update(ctx, &b); !apierrors.IsInvalid(err) {
		t.Errorf("login mode change accepted: %v", err)
	}
	ident.mu.Lock()
	o := ident.oidc["board"]
	ident.mu.Unlock()
	if o.LaunchURL != "https://board.cell.localhost" || !slices.Equal(o.RedirectURIs, []string{"https://board.cell.localhost/oauth2/callback"}) {
		t.Errorf("login client %+v", o)
	}
	if err := k8s.Delete(ctx, app); err != nil {
		t.Fatal(err)
	}
	// Removed, nothing of its login proxy stays in the kept namespace.
	gone(t, callback, &networkingv1.NetworkPolicy{ObjectMeta: metav1.ObjectMeta{Namespace: "app-board", Name: loginProxy}},
		&corev1.Service{ObjectMeta: metav1.ObjectMeta{Namespace: "app-board", Name: loginProxy}},
		&appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: "app-board", Name: loginProxy}})
}

// An app that stays unhealthy past its timeout needs attention.
func TestNeedsAttention(t *testing.T) {
	ctx := context.Background()
	app := &cellv1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "broken"},
		Spec: cellv1.AppSpec{
			Version: "1",
			Source:  cellv1.Source{Image: &cellv1.ImageSource{Repository: "example/broken"}},
			Access:  cellv1.Access{Subdomain: "broken", Port: 80, Auth: cellv1.Auth{Mode: "none"}},
			Health:  cellv1.Health{TimeoutSeconds: 60},
		},
	}
	if err := k8s.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	kubelet(t, "app-broken", "broken")
	phase(t, "broken", cellv1.PhaseInstalling)
	skew.Store(int64(2 * time.Minute))
	defer skew.Store(0)
	// Touch the app to reconcile now instead of after the requeue delay.
	eventually(t, func() error {
		var a cellv1.App
		if err := k8s.Get(ctx, client.ObjectKey{Name: "broken"}, &a); err != nil {
			return err
		}
		a.Annotations = map[string]string{"touch": time.Now().String()}
		return k8s.Update(ctx, &a)
	})
	phase(t, "broken", cellv1.PhaseNeedsAttention)
}

// An install that ran out of time, its app never healthy, needs attention;
// once the app is healthy with that spec, it no longer does.
func TestFailedInstallHealed(t *testing.T) {
	ctx := context.Background()
	defer skew.Store(0)
	approvedChange(t, "install-late", cellv1.ChangeRequestSpec{App: "late", Action: actionInstall, Patch: rawJSON(t, plainSpec("late"))})
	kubelet(t, "app-late", "late")
	issued(t, "late", "late.cell.localhost")
	// Its time starts once the certificate is there (E-908).
	eventually(t, func() error {
		var a cellv1.App
		if err := k8s.Get(ctx, client.ObjectKey{Name: "late"}, &a); err != nil {
			return err
		}
		if c := apimeta.FindStatusCondition(a.Status.Conditions, condReady); c == nil || !strings.HasPrefix(c.Message, "health check: ") {
			return fmt.Errorf("ready condition %+v", c)
		}
		return nil
	})
	healthStarted(t, "install-late")
	skew.Store(int64(2 * time.Minute))
	changePhase(t, "install-late", cellv1.RunFailed)
	app := phase(t, "late", cellv1.PhaseNeedsAttention)
	healthy.Store("late", true)
	eventually(t, func() error {
		var a cellv1.App
		if err := k8s.Get(ctx, client.ObjectKey{Name: "late"}, &a); err != nil {
			return err
		}
		metav1.SetMetaDataAnnotation(&a.ObjectMeta, "touch", time.Now().String())
		return k8s.Update(ctx, &a)
	})
	phase(t, "late", cellv1.PhaseReady)
	removeApp(t, app)
}

// The wait for the login proxy does not count against the app's deadline
// (E-75): an app that passes its own health check gets more time for the
// login proxy, as an install change and as a running app, but not forever.
func TestLoginProxyWait(t *testing.T) {
	ctx := context.Background()
	defer skew.Store(0)
	readyFor := func(prefix string) func() error {
		var touched time.Time
		every := passes
		return func() error {
			var a cellv1.App
			if err := k8s.Get(ctx, client.ObjectKey{Name: "slow"}, &a); err != nil {
				return err
			}
			// Touch the app to reconcile now instead of after the requeue
			// delay, but not on every look: an app changed while its pass
			// runs fails that pass's status write. Each time it gets twice
			// as long, so that a pass on a slow machine ends too.
			if time.Since(touched) > every {
				every *= 2
				metav1.SetMetaDataAnnotation(&a.ObjectMeta, "touch", time.Now().String())
				if err := k8s.Update(ctx, &a); err != nil {
					return err
				}
				touched = time.Now()
			}
			if c := apimeta.FindStatusCondition(a.Status.Conditions, condReady); c == nil || !strings.HasPrefix(c.Message, prefix) {
				return fmt.Errorf("ready condition %+v", c)
			}
			return nil
		}
	}
	spec := plainSpec("slow")
	spec.Access.Auth.Mode = "proxy"
	approvedChange(t, "install-slow", cellv1.ChangeRequestSpec{App: "slow", Action: "install", Patch: rawJSON(t, spec)})
	kubelet(t, "app-slow", "slow")
	healthy.Store("slow", true)
	issued(t, "slow", "slow.cell.localhost")
	eventually(t, readyFor("login proxy: "))

	// Past the timeout of 60 s, the install keeps waiting for the login proxy.
	skew.Store(int64(2 * time.Minute))
	eventually(t, readyFor("login proxy: "))
	time.Sleep(passes)
	var cr cellv1.ChangeRequest
	if err := k8s.Get(ctx, client.ObjectKey{Name: "install-slow"}, &cr); err != nil || cr.Status.Phase != cellv1.RunRunning {
		t.Fatalf("install while the login proxy is not ready: %v %s (%s)", err, cr.Status.Phase, cr.Status.Message)
	}
	kubelet(t, "app-slow", loginProxy)
	changePhase(t, "install-slow", cellv1.RunSucceeded)
	app := phase(t, "slow", cellv1.PhaseReady)

	// A ready app whose login proxy drops out does not need attention at
	// once, but it does once the extra time is over too.
	proxyDown(t, "app-slow")
	eventually(t, readyFor("login proxy: "))
	skew.Store(int64(2*time.Minute + 5*time.Minute))
	eventually(t, readyFor("login proxy: "))
	time.Sleep(passes)
	phase(t, "slow", cellv1.PhaseReady)
	skew.Store(int64(2*time.Minute + 12*time.Minute))
	eventually(t, readyFor("login proxy: "))
	phase(t, "slow", cellv1.PhaseNeedsAttention)
	removeApp(t, app)
}

// The extra time for the login proxy counts only for the generation that
// passed its own health check, so a new spec that breaks the app does not
// inherit it. The status still holds the old generation while setPhase asks.
func TestHealthDeadline(t *testing.T) {
	app := &cellv1.App{Spec: cellv1.AppSpec{Health: cellv1.Health{TimeoutSeconds: 60}}}
	app.Status.ObservedGeneration = 1
	app.Status.Conditions = []metav1.Condition{{Type: condReady, Status: metav1.ConditionFalse, Reason: reasonLoginProxy, ObservedGeneration: 2}}
	for gen, want := range map[int64]time.Duration{2: time.Minute + loginProxyGrace, 3: time.Minute} {
		if got := healthDeadline(app, gen); got != want {
			t.Errorf("generation %d: %s, want %s", gen, got, want)
		}
	}
	app.Status.Conditions[0].Reason = "Unhealthy"
	if got := healthDeadline(app, 2); got != time.Minute {
		t.Errorf("unhealthy app: %s", got)
	}
}

// HTTP chart repositories: a different repository with the same chart
// version must be deployed again before the app counts as ready.
func TestHelmRepositoryChange(t *testing.T) {
	ctx := context.Background()
	app := &cellv1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "wiki"},
		Spec: cellv1.AppSpec{
			Version: "1",
			Source:  cellv1.Source{Helm: &cellv1.HelmSource{Repo: "https://charts.example.org", Chart: "wiki", Version: "2.0.0"}},
			Access:  cellv1.Access{Subdomain: "wiki", Port: 80, Auth: cellv1.Auth{Mode: "none"}},
			Backup:  cellv1.BackupPolicy{Schedule: "none"},
		},
	}
	if err := k8s.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	healthy.Store("wiki", true)
	eventually(t, func() error { _, err := get(ctx, gvkHelmRelease, "app-wiki", "wiki"); return err })
	deployed(t, "app-wiki", "wiki", "2.0.0", "")
	issued(t, "wiki", "wiki.cell.localhost")
	phase(t, "wiki", cellv1.PhaseReady)

	var a cellv1.App
	if err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		if err := k8s.Get(ctx, client.ObjectKey{Name: "wiki"}, &a); err != nil {
			return err
		}
		a.Spec.Source.Helm.Repo = "https://mirror.example.org"
		return k8s.Update(ctx, &a)
	}); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() error {
		_ = k8s.Get(ctx, client.ObjectKey{Name: "wiki"}, &a)
		if apimeta.IsStatusConditionTrue(a.Status.Conditions, "Ready") || a.Status.ObservedGeneration != a.Generation {
			return fmt.Errorf("still ready after repository change: %+v", a.Status.Conditions)
		}
		return nil
	})
	if url, _, _ := unstructured.NestedString(source(t, "app-wiki", "wiki").Object, "spec", "url"); url != "https://mirror.example.org" {
		t.Fatalf("release points to %s", url)
	}
	deployed(t, "app-wiki", "wiki", "2.0.0", "")
	eventually(t, func() error {
		_ = k8s.Get(ctx, client.ObjectKey{Name: "wiki"}, &a)
		if !apimeta.IsStatusConditionTrue(a.Status.Conditions, "Ready") {
			return fmt.Errorf("not ready after redeploy: %+v", a.Status.Conditions)
		}
		return nil
	})
	if err := k8s.Delete(ctx, &a); err != nil {
		t.Fatal(err)
	}
	gone(t, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "wiki"}})
}

// An app is never granted its own tools: it calls itself directly (#608).
func TestAppToolsNotItself(t *testing.T) {
	app := &cellv1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "selfish"},
		Spec: cellv1.AppSpec{
			Version: "1",
			Source:  cellv1.Source{Image: &cellv1.ImageSource{Repository: "x"}},
			Access: cellv1.Access{Subdomain: "selfish", Port: 80, Auth: cellv1.Auth{Mode: "oidc"},
				AppTools: []cellv1.AppTools{{App: "selfish"}}},
		},
	}
	if err := k8s.Create(context.Background(), app); err == nil || !strings.Contains(err.Error(), "calls its own tools directly") {
		t.Errorf("API accepted a self-grant: %v", err)
	}
}

// An app whose data a person brought into Knowledge (E-920) gets the
// connector with its login and its volumes, to read only and where they are;
// it alone reaches the API, and turned off it goes.
func TestReader(t *testing.T) {
	ctx := context.Background()
	ConnectorImage = "platform:test"
	app := func(name string, f func(*cellv1.AppSpec)) *cellv1.App {
		a := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.AppSpec{
			Version: "1", Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "x"}},
			Access:    cellv1.Access{Subdomain: name, Port: 8080, Auth: cellv1.Auth{Mode: "none"}},
			Needs:     cellv1.Needs{Volumes: []cellv1.Volume{{Name: "files", MountPath: "/files", Size: resource.MustParse("1Gi")}}},
			Knowledge: &cellv1.Knowledge{Read: true, LeaveOut: []string{"files:files/hr", "salaries"}, Shared: []cellv1.SharedData{{Table: "notes", Where: "private = false"}}},
		}}
		if f != nil {
			f(&a.Spec)
		}
		return a
	}
	if err := k8s.Create(ctx, app("mine", func(s *cellv1.AppSpec) { s.Owner = "anna" }), client.DryRunAll); !apierrors.IsInvalid(err) {
		t.Errorf("a personal app is read: %v", err)
	}
	shelf := app("shelf", nil)
	if err := k8s.Create(ctx, shelf); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = k8s.Delete(ctx, shelf) })
	key := client.ObjectKey{Namespace: "app-shelf", Name: cell.Connector}
	own := kubelet(t, "app-shelf", "shelf")
	var d appsv1.Deployment
	// The app's pod runs there, with the volume, and the connector follows.
	runs := func(on string) *corev1.Pod {
		t.Helper()
		pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "app-shelf", Name: "shelf-" + on, Labels: own.Spec.Template.Labels},
			Spec: corev1.PodSpec{NodeName: on, Containers: []corev1.Container{{Name: "app", Image: "x"}},
				Volumes: []corev1.Volume{{Name: "files", VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: "files"}}}}}}
		if err := k8s.Create(ctx, pod); err != nil {
			t.Fatal(err)
		}
		eventually(t, func() error {
			if err := k8s.Get(ctx, key, &d); err != nil {
				return err
			}
			if n := pinnedNode(&d.Spec.Template.Spec); n != on {
				return fmt.Errorf("it runs on %q", n)
			}
			return nil
		})
		return pod
	}
	if err := k8s.Delete(ctx, runs("third"), client.GracePeriodSeconds(0)); err != nil {
		t.Fatal(err)
	}
	runs("second")
	c := d.Spec.Template.Spec.Containers[0]
	env := map[string]string{}
	for _, e := range c.Env {
		if env[e.Name] = e.Value; e.ValueFrom != nil {
			env[e.Name] = e.ValueFrom.SecretKeyRef.Name + "/" + e.ValueFrom.SecretKeyRef.Key
		}
	}
	if want := map[string]string{"APP_URL": "https://shelf.cell.localhost", "DOCUMENTS_URL": "http://cell-api.cell-system.svc.cluster.local/v0/apps/shelf/documents",
		"CONTEXT_KEY": "cell-context/key", "LEAVE_OUT": "files:files/hr\nsalaries", "SHARED": `[{"table":"notes","where":"private = false"}]`, "VOLUMES": "/volumes"}; !maps.Equal(env, want) || !slices.Equal(c.Command, []string{"/connector", "data"}) {
		t.Errorf("%v with %v", c.Command, env)
	}
	if i := slices.IndexFunc(c.VolumeMounts, func(m corev1.VolumeMount) bool { return m.MountPath == "/volumes/files" }); i < 0 || !c.VolumeMounts[i].ReadOnly {
		t.Errorf("its volumes: %+v", c.VolumeMounts)
	}
	var np networkingv1.NetworkPolicy
	if err := k8s.Get(ctx, key, &np); err != nil || np.Spec.PodSelector.MatchLabels[componentLabel] != cell.Connector || np.Spec.Egress[0].To[0].PodSelector.MatchLabels["app.kubernetes.io/name"] != "cell-api" {
		t.Errorf("its way to the API: %v %+v", err, np.Spec)
	}
	eventually(t, func() error {
		if err := k8s.Get(ctx, client.ObjectKey{Name: "shelf"}, shelf); err != nil {
			return err
		}
		shelf.Spec.Knowledge = nil
		return k8s.Update(ctx, shelf)
	})
	eventually(t, func() error {
		for _, o := range []client.Object{&appsv1.Deployment{}, &corev1.Service{}, &networkingv1.NetworkPolicy{}} {
			if err := k8s.Get(ctx, key, o); !apierrors.IsNotFound(err) {
				return fmt.Errorf("%T is still there: %v", o, err)
			}
		}
		return nil
	})
}
