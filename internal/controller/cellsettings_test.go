package controller

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/s3"
)

// memStore is a target in memory.
type memStore map[string][]byte

func (m memStore) List(_ context.Context, bucket, prefix string) ([]s3.Object, error) {
	var out []s3.Object
	for k, v := range m {
		if strings.HasPrefix(k, bucket+"/"+prefix) {
			out = append(out, s3.Object{Key: strings.TrimPrefix(k, bucket+"/"), Size: int64(len(v))})
		}
	}
	return out, nil
}

func (m memStore) ReadAll(_ context.Context, bucket, key string, _ int64) ([]byte, error) {
	if b, ok := m[bucket+"/"+key]; ok {
		return b, nil
	}
	return nil, s3.ErrNotFound
}

func (m memStore) PutBytes(_ context.Context, bucket, key string, b []byte) error {
	m[bucket+"/"+key] = b
	return nil
}

func (m memStore) Delete(_ context.Context, bucket, key string) error {
	delete(m, bucket+"/"+key)
	return nil
}

func secretOf(name string, data map[string]string) *corev1.Secret {
	s := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: name}, Data: map[string][]byte{}}
	for k, v := range data {
		s.Data[k] = []byte(v)
	}
	return s
}

func configOf(name string, data map[string]string) *corev1.ConfigMap {
	return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: name}, Data: data}
}

// settingsCell is a cell with a backup target whose accounts came from
// archive from.
func settingsCell(t *testing.T, from string, objs ...client.Object) client.Client {
	t.Helper()
	objs = append(objs, secretOf(cell.BackupTargetSecret, map[string]string{"rclone.conf": "[target]\ntype = s3\n", "password": "pw", "gatewayKey": "gk"}))
	return fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(objs...).WithObjects(platformCluster(identityDB, 1, "crypt-20261213t100000", from)).Build()
}

func keeper(c client.Client, st settingsStore, now *time.Time) *SettingsBackup {
	return &SettingsBackup{Client: c, Now: func() time.Time { return *now }, Store: func(*backupTarget) settingsStore { return st }}
}

// What people set comes back into a cell that starts with a lost one's
// accounts, and nothing the platform keeps for itself (E-872).
func TestSettingsComeBack(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	target := memStore{}
	old := settingsCell(t, "",
		secretOf(cell.ModelSettings, map[string]string{"order": "openai", "openai.apiKey": "sk-lost"}),
		secretOf(cell.MailSettings, map[string]string{"host": "smtp.example.com", "port": "587", "from": "cell@example.com", "password": "mail-lost"}),
		secretOf("cell-app-keys", map[string]string{"notes.uid-ada": "{}"}),
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: buildNamespace, Name: cell.GitAccess}, Data: map[string][]byte{"a.token": []byte("git-lost")}},
		configOf(cell.Company, map[string]string{"name": "Bakery Berg"}),
		configOf(cell.BackupSettings, map[string]string{cell.RetentionKey: "60"}),
		configOf(cell.FilesConfig, map[string]string{cell.FilesLimitKey: "2147483648", cell.FilesStatusKey: `{"diskSize": 1}`}),
		configOf(cell.PlatformUpdates, map[string]string{"state": `{"latest": "v9"}`}),
		&cellv1.Agent{ObjectMeta: metav1.ObjectMeta{Name: "ops"}, Spec: cellv1.AgentSpec{Kinds: []string{"ask"}, Apps: []string{"*"}, Tools: []string{"*"}, AskFirst: []string{"restart"}}},
		&cellv1.Agent{ObjectMeta: metav1.ObjectMeta{Name: "packer"}, Spec: cellv1.AgentSpec{Kinds: []string{"package"}, Apps: []string{"*"}, Tools: []string{"getApp"}}},
		&cellv1.MCPServer{ObjectMeta: metav1.ObjectMeta{Name: "crm"}, Spec: cellv1.MCPServerSpec{Endpoint: "https://crm.example.com/mcp"}},
	)
	b := keeper(old, target, &now)
	for range 3 { // decided, saved, unchanged
		if err := b.step(ctx); err != nil {
			t.Fatal(err)
		}
		now = now.Add(settingsEvery)
	}
	if len(target) != 1 {
		t.Fatalf("%d files for one state", len(target))
	}
	for key, raw := range target {
		if key != "bucket/settings/20261213T100500Z.json" {
			t.Errorf("file %s", key)
		}
		for _, no := range []string{"diskSize", "v9", "packer", "uid\""} {
			if strings.Contains(string(raw), no) {
				t.Errorf("the copy holds %s", no)
			}
		}
	}

	// A new backup target gets them at the next look, unchanged as they are.
	moved := memStore{}
	b.Store = func(*backupTarget) settingsStore { return moved }
	for range 2 {
		if err := b.step(ctx); err != nil {
			t.Fatal(err)
		}
		now = now.Add(settingsEvery)
	}
	if len(moved) != 1 || len(target) != 1 {
		t.Errorf("%d files in the new target, %d in the old one", len(moved), len(target))
	}

	// The new cell's installation named a company and a mail server; the
	// Secret for people's keys is there and empty, and so is one agent.
	next := settingsCell(t, "crypt-20261213t100000",
		configOf(cell.Company, map[string]string{"name": "Berg GmbH"}),
		secretOf(cell.MailSettings, map[string]string{"host": "smtp.new.example", "port": "465", "from": "cell@new.example"}),
		secretOf("cell-app-keys", nil),
		configOf(cell.FilesConfig, map[string]string{cell.FilesStatusKey: `{"diskSize": 2}`}),
	)
	n := keeper(next, target, &now)
	if err := n.step(ctx); err != nil {
		t.Fatal(err)
	}
	secret := func(ns, name string) map[string][]byte {
		var s corev1.Secret
		if err := next.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, &s); err != nil && !apierrors.IsNotFound(err) {
			t.Fatal(err)
		}
		return s.Data
	}
	config := func(name string) map[string]string {
		var cm corev1.ConfigMap
		if err := next.Get(ctx, system(name), &cm); err != nil && !apierrors.IsNotFound(err) {
			t.Fatal(err)
		}
		return cm.Data
	}
	for what, got := range map[string][2]string{
		"model key":        {string(secret(cell.SystemNamespace, cell.ModelSettings)["openai.apiKey"]), "sk-lost"},
		"mail server":      {string(secret(cell.SystemNamespace, cell.MailSettings)["host"]), "smtp.new.example"},
		"mail password":    {string(secret(cell.SystemNamespace, cell.MailSettings)["password"]), ""},
		"a person's key":   {string(secret(cell.SystemNamespace, "cell-app-keys")["notes.uid-ada"]), "{}"},
		"git token":        {string(secret(buildNamespace, cell.GitAccess)["a.token"]), "git-lost"},
		"company":          {config(cell.Company)["name"], "Berg GmbH"},
		"retention":        {config(cell.BackupSettings)[cell.RetentionKey], "60"},
		"room for files":   {config(cell.FilesConfig)[cell.FilesLimitKey], "2147483648"},
		"measured disk":    {config(cell.FilesConfig)[cell.FilesStatusKey], `{"diskSize": 2}`},
		"came from":        {config(cell.SettingsBackup)[cell.SettingsFrom], "20261213T100500Z"},
		"did not come":     {config(cell.SettingsBackup)[cell.SettingsMissing], ""},
		"platform updates": {config(cell.PlatformUpdates)["state"], ""},
	} {
		if got[0] != got[1] {
			t.Errorf("%s: %q, want %q", what, got[0], got[1])
		}
	}
	var agents cellv1.AgentList
	var servers cellv1.MCPServerList
	if err := next.List(ctx, &agents); err != nil || len(agents.Items) != 1 || agents.Items[0].Name != "ops" || !slices.Equal(agents.Items[0].Spec.AskFirst, []string{"restart"}) {
		t.Errorf("agents %+v %v", agents.Items, err)
	}
	if err := next.List(ctx, &servers); err != nil || len(servers.Items) != 1 || servers.Items[0].Spec.Endpoint != "https://crm.example.com/mcp" {
		t.Errorf("MCP servers %+v %v", servers.Items, err)
	}

	// Its own copies follow, and what an admin empties stays empty.
	if err := next.Delete(ctx, &cellv1.MCPServer{ObjectMeta: metav1.ObjectMeta{Name: "crm"}}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		now = now.Add(settingsEvery)
		if err := n.step(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if err := next.List(ctx, &servers); err != nil || len(servers.Items) != 0 {
		t.Errorf("a removed MCP server is back: %+v %v", servers.Items, err)
	}
	if len(target) != 2 {
		t.Errorf("%d files, want the lost cell's and this one's", len(target))
	}
	// The lost cell's goes after the days the cell keeps backups.
	now = now.Add(61 * 24 * time.Hour)
	if err := next.Patch(ctx, configOf(cell.Company, nil), client.RawPatch("application/merge-patch+json", []byte(`{"data": {"name": "Berg"}}`))); err != nil {
		t.Fatal(err)
	}
	if err := n.step(ctx); err != nil {
		t.Fatal(err)
	}
	if len(target) != 1 {
		t.Errorf("files %v", slices.Collect(maps.Keys(target)))
	}
}

// An agent that is there already gets what people set on the lost cell's;
// one people set here stays. The own mail server is chosen again, as a new
// machine may not send.
func TestSettingsOnAgentsAndOwnMail(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	agent := func(name string, spec cellv1.AgentSpec) *cellv1.Agent {
		spec.Kinds, spec.Apps, spec.Tools = []string{"ask"}, []string{"*"}, []string{"*"}
		return &cellv1.Agent{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: spec}
	}
	target := memStore{}
	b := keeper(settingsCell(t, "", agent("ops", cellv1.AgentSpec{Paused: true}), agent("packer", cellv1.AgentSpec{Instructions: "old"}),
		secretOf(cell.MailSettings, map[string]string{"host": cell.OwnMailHost, "port": "587", "from": "cell@example.com"})), target, &now)
	for range 2 {
		if err := b.step(ctx); err != nil {
			t.Fatal(err)
		}
	}
	next := settingsCell(t, "crypt-20261213t100000", agent("ops", cellv1.AgentSpec{}), agent("packer", cellv1.AgentSpec{Instructions: "new"}))
	if err := keeper(next, target, &now).step(ctx); err != nil {
		t.Fatal(err)
	}
	var ops, packer cellv1.Agent
	if err := next.Get(ctx, client.ObjectKey{Name: "ops"}, &ops); err != nil || !ops.Spec.Paused || ops.Spec.Tools[0] != "*" {
		t.Errorf("ops %+v %v", ops.Spec, err)
	}
	if err := next.Get(ctx, client.ObjectKey{Name: "packer"}, &packer); err != nil || packer.Spec.Instructions != "new" {
		t.Errorf("packer %+v %v", packer.Spec, err)
	}
	if err := next.Get(ctx, system(cell.MailSettings), &corev1.Secret{}); !apierrors.IsNotFound(err) {
		t.Errorf("the own mail server is set without a check: %v", err)
	}
	var state corev1.ConfigMap
	if err := next.Get(ctx, system(cell.SettingsBackup), &state); err != nil || state.Data[cell.SettingsSends] != cell.SettingsOwnMail {
		t.Errorf("the API does not hear that the lost cell sent its mail itself: %v %v", state.Data, err)
	}
}

// The lost cell's mail domain and the key its DNS record names come back, on
// a machine that may run a mail server alone (E-1861).
func TestSettingsMailDomain(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	key := func() (string, string) {
		k, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			t.Fatal(err)
		}
		raw := string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k)}))
		public, err := publicHalf([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		return raw, public
	}
	own := func(public, domain string) *corev1.ConfigMap {
		cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnMail},
			Data: map[string]string{"domain": "cell.example.com", "address": "192.0.2.7", cell.OwnMailPublic: public}}
		if domain != "" {
			cm.Data[cell.OwnMailDomain] = domain
		}
		return cm
	}
	lost, lostPublic := key()
	fresh, freshPublic := key()
	target := memStore{}
	b := keeper(settingsCell(t, "", secretOf(cell.OwnMailKey, map[string]string{"key": lost}), own(lostPublic, "example.com")), target, &now)
	for range 2 {
		if err := b.step(ctx); err != nil {
			t.Fatal(err)
		}
	}
	next := settingsCell(t, "crypt-20261213t100000", secretOf(cell.OwnMailKey, map[string]string{"key": fresh}), own(freshPublic, ""))
	if err := keeper(next, target, &now).step(ctx); err != nil {
		t.Fatal(err)
	}
	var cm corev1.ConfigMap
	var sec corev1.Secret
	if err := errors.Join(next.Get(ctx, system(cell.OwnMail), &cm), next.Get(ctx, system(cell.OwnMailKey), &sec)); err != nil {
		t.Fatal(err)
	}
	if cm.Data[cell.OwnMailDomain] != "example.com" || cm.Data[cell.OwnMailPublic] != lostPublic || cm.Data["address"] != "192.0.2.7" || string(sec.Data["key"]) != lost {
		t.Errorf("%v, the lost key: %v", cm.Data, string(sec.Data["key"]) == lost)
	}
	without := settingsCell(t, "crypt-20261213t100000")
	if err := keeper(without, target, &now).step(ctx); err != nil {
		t.Fatal(err)
	}
	if err := without.Get(ctx, system(cell.OwnMail), &cm); !apierrors.IsNotFound(err) {
		t.Errorf("a machine without a mail server gets half of one: %v", err)
	}
}

// A cell that began on its own takes nothing from a target that holds
// another's; one whose target does not answer waits, and one setting the
// cell no longer takes keeps the others from nothing.
func TestSettingsStart(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	file := func(objs ...any) memStore {
		raw, err := json.Marshal(map[string]any{"format": 2, "objects": objs})
		if err != nil {
			t.Fatal(err)
		}
		return memStore{"bucket/settings/20261201T000000Z.json": raw}
	}
	company := map[string]any{"apiVersion": "v1", "kind": "ConfigMap", "metadata": map[string]any{"name": cell.Company}, "data": map[string]any{"name": "Lost"}}
	from := func(c client.Client) map[string]string {
		var cm corev1.ConfigMap
		if err := c.Get(ctx, system(cell.SettingsBackup), &cm); client.IgnoreNotFound(err) != nil {
			t.Fatal(err)
		}
		return cm.Data
	}
	c := settingsCell(t, "")
	if err := keeper(c, file(company), &now).step(ctx); err != nil || from(c)[cell.SettingsFrom] != cell.SettingsNone {
		t.Errorf("a cell of its own: %v %v", from(c), err)
	}
	if err := c.Get(ctx, system(cell.Company), &corev1.ConfigMap{}); !apierrors.IsNotFound(err) {
		t.Errorf("it took another cell's setting: %v", err)
	}

	// Not settled while the target or the API server does not answer.
	c = settingsCell(t, "crypt-1")
	if err := keeper(c, file("no object"), &now).step(ctx); err != nil || from(c)[cell.SettingsMissing] != "?" {
		t.Errorf("a file with a strange part: %v %v", from(c), err)
	}
	busy := interceptor.NewClient(settingsCell(t, "crypt-1").(client.WithWatch), interceptor.Funcs{Create: func(ctx context.Context, w client.WithWatch, o client.Object, opts ...client.CreateOption) error {
		if o.GetName() == cell.Company {
			return apierrors.NewTooManyRequests("later", 1)
		}
		return w.Create(ctx, o, opts...)
	}})
	if err := keeper(busy, file(company), &now).step(ctx); err == nil || len(from(busy)) != 0 {
		t.Errorf("a busy API server settles it: %v %v", from(busy), err)
	}

	places := map[string]any{"apiVersion": "v1", "kind": "ConfigMap", "metadata": map[string]any{"name": cell.PlacesConfig}, "data": map[string]any{"places.json": "[]"}}
	strict := interceptor.NewClient(settingsCell(t, "crypt-1").(client.WithWatch), interceptor.Funcs{Create: func(ctx context.Context, w client.WithWatch, o client.Object, opts ...client.CreateOption) error {
		if o.GetName() == cell.Company {
			return apierrors.NewInvalid(corev1.SchemeGroupVersion.WithKind("ConfigMap").GroupKind(), o.GetName(), nil)
		}
		return w.Create(ctx, o, opts...)
	}})
	if err := keeper(strict, file(company, places), &now).step(ctx); err != nil || from(strict)[cell.SettingsMissing] != "ConfigMap/cell-company" {
		t.Errorf("one that no longer fits: %v %v", from(strict), err)
	}
	if err := strict.Get(ctx, system(cell.PlacesConfig), &corev1.ConfigMap{}); err != nil {
		t.Errorf("the others did not come: %v", err)
	}
}

// settingsNotKept are the ones the API writes and no copy holds, with why.
var settingsNotKept = map[string]string{
	"secrets/cell-my-tools-0":          "a sign-in is renewed once, so a copy holds none that works: its person signs in again",
	"secrets/cell-my-tools-1":          "a sign-in is renewed once, so a copy holds none that works: its person signs in again",
	"secrets/cell-my-tools-2":          "a sign-in is renewed once, so a copy holds none that works: its person signs in again",
	"secrets/cell-my-tools-3":          "a sign-in is renewed once, so a copy holds none that works: its person signs in again",
	"secrets/cell-my-tools-4":          "a sign-in is renewed once, so a copy holds none that works: its person signs in again",
	"secrets/cell-my-tools-5":          "a sign-in is renewed once, so a copy holds none that works: its person signs in again",
	"secrets/cell-my-tools-6":          "a sign-in is renewed once, so a copy holds none that works: its person signs in again",
	"secrets/cell-my-tools-7":          "a sign-in is renewed once, so a copy holds none that works: its person signs in again",
	"secrets/cell-my-tools-8":          "a sign-in is renewed once, so a copy holds none that works: its person signs in again",
	"secrets/cell-my-tools-9":          "a sign-in is renewed once, so a copy holds none that works: its person signs in again",
	"secrets/cell-my-tools-a":          "a sign-in is renewed once, so a copy holds none that works: its person signs in again",
	"secrets/cell-my-tools-b":          "a sign-in is renewed once, so a copy holds none that works: its person signs in again",
	"secrets/cell-my-tools-c":          "a sign-in is renewed once, so a copy holds none that works: its person signs in again",
	"secrets/cell-my-tools-d":          "a sign-in is renewed once, so a copy holds none that works: its person signs in again",
	"secrets/cell-my-tools-e":          "a sign-in is renewed once, so a copy holds none that works: its person signs in again",
	"secrets/cell-my-tools-f":          "a sign-in is renewed once, so a copy holds none that works: its person signs in again",
	"secrets/cell-move-in-key":         "it opens one export, which a cell brings in once",
	"configmaps/cell-mesh-use":         "a device that wants to come in asks again",
	"configmaps/cell-people":           "the operator looks every minute by itself",
	"configmaps/cell-behalf":           "each API process says its key again",
	"secrets/cell-switchover":          "of one move, and removed at the old provider with it",
	"configmaps/cell-switchover":       "of one move",
	"secrets/cell-mail-revoke":         "what the lost mail server still had to do",
	"configmaps/cell-duty":             "the next visit of the assistant says it again",
	"configmaps/cell-models-refused":   "the next call of an agent says it again",
	"secrets/cell-first-link":          "of one installation",
	"secrets/cell-warnings":            "whom the lost cell warned, and what did not get through",
	"configmaps/cell-found-backups":    "what the cell sees in the target",
	"configmaps/cell-under-attack":     "the state of a flood",
	"configmaps/cell-mail-guard":       "the state of the mail guard",
	"configmaps/cell-end":              "the order that ends this very cell",
	"configmaps/cell-hosting":          "the installation's: whose server this one is",
	"configmaps/cell-first-admin":      "of one installation",
	"configmaps/cell-move-in":          "of one installation",
	"configmaps/cell-bookings":         "the lost cell's machines at its host",
	"configmaps/cell-machines":         "says where the lost machines stood",
	"configmaps/cell-move-out":         "the order to move ends with the cell that moved",
	"configmaps/cell-machines-gone":    "about the lost machines",
	"configmaps/cell-database-clients": "their passwords never leave the cell; each points at the lost address",
	"cell.internal/tasks":              "the work of the day",
	"cell.internal/changerequests":     "the work of the day",
	"cell.internal/requests":           "the work of the day",
	"cell.internal/deploys":            "with the app's source",
	"cell.internal/alerts":             "what the sensor saw",
	"cell.internal/exports":            "lie in the target",
	"cell.internal/backups":            "lie in the target",
	"cell.internal/apps":               "in each app's backup; the API only tries them",
}

// Whatever the API may write is in the copy, or says why not: a new setting
// is not forgotten until a machine dies. And the operator may bring each
// back.
func TestSettingsKept(t *testing.T) {
	rules := func(file string) []rbacv1.PolicyRule {
		raw, err := os.ReadFile("../../deploy/base/" + file)
		if err != nil {
			t.Fatal(err)
		}
		var out []rbacv1.PolicyRule
		for doc := range strings.SplitSeq(string(raw), "\n---\n") {
			var r struct {
				Kind     string
				Metadata metav1.ObjectMeta
				Rules    []rbacv1.PolicyRule
			}
			if !strings.Contains(doc, "\nrules:") {
				continue
			}
			if err := yaml.Unmarshal([]byte(doc), &r); err != nil {
				t.Fatal(err)
			}
			if r.Kind == "ClusterRole" || r.Metadata.Namespace == cell.SystemNamespace || r.Metadata.Namespace == buildNamespace {
				out = append(out, r.Rules...)
			}
		}
		return out
	}
	// writes are the things rules let someone change, resource/name.
	writes := func(rules []rbacv1.PolicyRule, verbs ...string) map[string]bool {
		out := map[string]bool{}
		for _, r := range rules {
			if !slices.ContainsFunc(verbs, func(v string) bool { return slices.Contains(r.Verbs, v) }) {
				continue
			}
			for _, res := range r.Resources {
				switch {
				case r.APIGroups[0] == cellv1.GroupVersion.Group && !strings.Contains(res, "/"):
					out[cellv1.GroupVersion.Group+"/"+res] = true
				case res == "configmaps" || res == "secrets":
					for _, n := range r.ResourceNames {
						out[res+"/"+n] = true
					}
				}
			}
		}
		return out
	}
	kept := map[string]bool{}
	for _, k := range keptSettings {
		kept[strings.ToLower(k.kind)+"s/"+k.name] = true
	}
	for _, k := range keptKinds {
		kept["cell.internal/"+strings.ToLower(k.kind)+"s"] = true
	}
	api := writes(append(rules("api.yaml"), rules("build.yaml")...), "patch", "update", "create")
	for _, what := range slices.Sorted(maps.Keys(api)) {
		if !kept[what] && settingsNotKept[what] == "" {
			t.Errorf("the API writes %s, and it is lost with the machine: add it to keptSettings, or say in settingsNotKept why not", what)
		}
	}
	for what := range settingsNotKept {
		if kept[what] || !api[what] {
			t.Errorf("settingsNotKept: %s is kept, or the API does not write it", what)
		}
	}
	operator := rules("operator.yaml")
	patch, create := writes(append(operator, rules("build.yaml")...), "patch"), writes(operator, "create")
	for what := range kept {
		if strings.HasPrefix(what, "secrets/") && !patch[what] {
			t.Errorf("the operator may not restore %s", what)
		}
		if strings.HasPrefix(what, "cell.internal/") && !create[what] {
			t.Errorf("the operator may not make %s", what)
		}
	}
}
