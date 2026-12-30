package controller

import (
	"bytes"
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/dnszone"
	"github.com/eigen-hq/eigen-platform/internal/format"
	"github.com/eigen-hq/eigen-platform/internal/notify"
	"github.com/eigen-hq/eigen-platform/internal/s3"
)

// What people set in the cell and no database or app's backup holds (E-872):
// the model providers with their keys, the mail server, the warning
// channels, the agents and what each may do, the rules. The operator writes
// it into the backup target as one file each time it changed, through the
// gateway, which encrypts it like a database's archive. A cell that started
// with a lost one's accounts (E-871) takes the newest file back once,
// before anyone signs in; what its installation set stays.

const (
	// settingsKey is the gateway's key to apps/cell-settings/crypt, and
	// settingsBucket the bucket there that holds plain files.
	settingsKey    = "cell-settings.db"
	settingsBucket = "bucket"
	settingsFolder = "settings/"
	settingsStamp  = "20060102T150405Z"
	// settingsEvery is how often the operator looks for a change.
	settingsEvery = 5 * time.Minute
	settingsLimit = 32 << 20
)

// keptSetting is a ConfigMap or Secret with something people set.
type keptSetting struct {
	kind, name string
	// namespace is cell-system when empty.
	namespace string
	// keys are the ones people set, where the platform keeps its own beside
	// them; nil: all.
	keys []string
}

func (k keptSetting) in() string {
	if k.namespace == "" {
		return cell.SystemNamespace
	}
	return k.namespace
}

// keptSettings are all of them. TestSettingsKept holds them against what the
// API may write: a new setting is kept, or the test says why not.
var keptSettings = []keptSetting{
	{kind: "Secret", name: cell.ModelSettings},
	{kind: "Secret", name: cell.MailSettings},
	// How the own mail server signs: the record at the company's domain names
	// this key, so mail of the new cell is as good as the lost one's (E-1861).
	{kind: "Secret", name: cell.OwnMailKey, keys: []string{"key"}},
	{kind: "ConfigMap", name: cell.OwnMail, keys: []string{cell.OwnMailDomain}},
	{kind: "Secret", name: notify.Secret},
	{kind: "Secret", name: notify.PingSecret},
	{kind: "Secret", name: "cell-mcp-servers"},
	{kind: "Secret", name: "cell-remote-agents"},
	{kind: "Secret", name: "cell-app-keys"},
	{kind: "Secret", name: cell.ToolLogins},
	{kind: "Secret", name: "cell-notices"},
	{kind: "Secret", name: dnszone.ZonesSecret},
	{kind: "Secret", name: cell.ReputationKey},
	{kind: "Secret", name: cell.Devices},
	{kind: "Secret", name: cell.GitAccess, namespace: buildNamespace},
	{kind: "ConfigMap", name: cell.Assistants},
	{kind: "ConfigMap", name: cell.BackupSettings},
	{kind: "ConfigMap", name: cell.Budget},
	{kind: "ConfigMap", name: cell.Capabilities},
	{kind: "ConfigMap", name: cell.Company},
	{kind: "ConfigMap", name: cell.Devices},
	// The records the lost cell set at the company's DNS are this one's to
	// change: they point at the lost machine.
	{kind: "ConfigMap", name: dnszone.StatusConfigMap, keys: []string{"managed.json"}},
	{kind: "ConfigMap", name: cell.Extras},
	{kind: "ConfigMap", name: cell.FilesConfig, keys: []string{cell.FilesLimitKey}},
	{kind: "ConfigMap", name: "cell-inbox-later"},
	{kind: "ConfigMap", name: cell.KnowledgeSearch},
	{kind: "ConfigMap", name: cell.MailboxOwners},
	{kind: "ConfigMap", name: cell.ModelKeys},
	{kind: "ConfigMap", name: cell.OwnAppsPolicy},
	{kind: "ConfigMap", name: cell.PlacesConfig},
	{kind: "ConfigMap", name: cell.PlatformUpdates, keys: []string{"wish"}},
	{kind: "ConfigMap", name: cell.Processing},
	{kind: "ConfigMap", name: cell.ProtectionConfig},
	{kind: "ConfigMap", name: cell.Rounds},
	{kind: "ConfigMap", name: cell.Scan},
	{kind: "ConfigMap", name: cell.Sensor},
	{kind: "ConfigMap", name: "cell-setup"},
	{kind: "ConfigMap", name: cell.SharedMailboxes},
	{kind: "ConfigMap", name: cell.Updates},
	{kind: "ConfigMap", name: cell.WebAccess},
}

// keptKind is a resource of the cell's API people make through the console.
// The cell's own agents come with it: fields are what people set on them.
type keptKind struct {
	kind   string
	fields []string
}

var keptKinds = []keptKind{
	{kind: "Agent", fields: []string{"instructions", "paused", "maxTasks", "model", "askFirst", "withoutKinds", "withoutTools", "rights"}},
	{kind: "MCPServer"},
	{kind: "Model"},
	{kind: "RemoteAgent"},
}

// settingsFile is a file in the target.
type settingsFile struct {
	Format  int                         `json:"format"`
	Objects []unstructured.Unstructured `json:"objects"`
}

// settingsStore is where the files lie; *s3.Client, or a test's.
type settingsStore interface {
	List(ctx context.Context, bucket, prefix string) ([]s3.Object, error)
	ReadAll(ctx context.Context, bucket, key string, limit int64) ([]byte, error)
	PutBytes(ctx context.Context, bucket, key string, b []byte) error
	Delete(ctx context.Context, bucket, key string) error
}

// SettingsBackup keeps the copy of the cell's settings and brings a lost
// cell's back.
type SettingsBackup struct {
	client.Client
	Reader client.Reader
	Now    func() time.Time
	// Store opens the target; nil: through the gateway. Tests set it.
	Store func(t *backupTarget) settingsStore

	// one holds step and SaveNow apart.
	one    sync.Mutex
	looked time.Time
	last   []byte
	file   string
}

// SaveNow writes the settings as they are now.
func (b *SettingsBackup) SaveNow(ctx context.Context) error {
	b.one.Lock()
	defer b.one.Unlock()
	rd := apiReader(b.Reader, b)
	t, err := loadTarget(ctx, rd)
	if err != nil {
		return err
	}
	if t == nil {
		return errors.New("the cell has no place for backups")
	}
	return b.save(ctx, rd, t, b.store(t))
}

func (b *SettingsBackup) now() time.Time {
	if b.Now != nil {
		return b.Now()
	}
	return time.Now()
}

func (b *SettingsBackup) store(t *backupTarget) settingsStore {
	if b.Store != nil {
		return b.Store(t)
	}
	return &s3.Client{URL: gatewayURL, Region: gatewayRegion, KeyID: settingsKey, Secret: t.appSecret(settingsKey), HTTP: &http.Client{Timeout: 5 * time.Minute}}
}

// Start looks every platformDBTick: a new cell takes a lost one's settings
// back before anyone signs in.
func (b *SettingsBackup) Start(ctx context.Context) error {
	return again(ctx, platformDBTick, "keeping a copy of the cell's settings", b.step)
}

// NeedLeaderElection: one operator keeps it.
func (b *SettingsBackup) NeedLeaderElection() bool { return true }

func (b *SettingsBackup) step(ctx context.Context) error {
	b.one.Lock()
	defer b.one.Unlock()
	rd := apiReader(b.Reader, b)
	t, err := loadTarget(ctx, rd)
	if err != nil || t == nil {
		return err
	}
	var state corev1.ConfigMap
	if err := rd.Get(ctx, system(cell.SettingsBackup), &state); client.IgnoreNotFound(err) != nil {
		return err
	}
	st := b.store(t)
	// First whether this cell takes a lost one's back; only then its own
	// are written, so they never pass for the lost cell's.
	if state.Data[cell.SettingsFrom] == "" {
		from, there, err := accountsFrom(ctx, rd)
		if err != nil || !there {
			return err
		}
		data := map[string]string{cell.SettingsFrom: cell.SettingsNone}
		if from != "" {
			if data, err = b.bringBack(ctx, rd, st); err != nil {
				return fmt.Errorf("the lost cell's settings: %w", err)
			}
		}
		return b.note(ctx, data)
	}
	if b.now().Sub(b.looked) < settingsEvery {
		return nil
	}
	b.looked = b.now()
	return b.save(ctx, rd, t, st)
}

// note writes data into the state.
func (b *SettingsBackup) note(ctx context.Context, data map[string]string) error {
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.SettingsBackup}, Data: data}
	err := b.Create(ctx, cm)
	if !apierrors.IsAlreadyExists(err) {
		return err
	}
	return b.patch(ctx, cm, map[string]any{"data": data})
}

// save writes the settings when they changed since the last file or the
// target lacks it, and takes
// files older than the cell keeps backups out, never the newest.
func (b *SettingsBackup) save(ctx context.Context, rd client.Reader, t *backupTarget, st settingsStore) error {
	objs, err := readSettings(ctx, rd)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(settingsFile{Format: format.Current, Objects: objs})
	if err != nil {
		return err
	}
	names, err := settingsFiles(ctx, st)
	if err != nil {
		return err
	}
	// A target set since holds another file, or none.
	if bytes.Equal(raw, b.last) && slices.Contains(names, b.file) {
		return nil
	}
	now := b.now().UTC()
	file := settingsFolder + now.Format(settingsStamp) + ".json"
	if err := st.PutBytes(ctx, settingsBucket, file, raw); err != nil {
		return err
	}
	b.last, b.file = raw, file
	names = append([]string{file}, names...)
	for i, name := range names {
		at, err := time.Parse(settingsStamp, strings.TrimSuffix(strings.TrimPrefix(name, settingsFolder), ".json"))
		if i == 0 || err != nil || now.Sub(at) < time.Duration(t.KeepDays)*24*time.Hour {
			continue
		}
		if err := st.Delete(ctx, settingsBucket, name); err != nil {
			return err
		}
	}
	return b.note(ctx, map[string]string{cell.SettingsSaved: now.Format(time.RFC3339)})
}

// settingsFiles are the files in the target, the newest first.
func settingsFiles(ctx context.Context, st settingsStore) ([]string, error) {
	objs, err := st.List(ctx, settingsBucket, settingsFolder)
	if err != nil && !errors.Is(err, s3.ErrNotFound) {
		return nil, err
	}
	var names []string
	for _, o := range objs {
		names = append(names, o.Key)
	}
	slices.Sort(names)
	slices.Reverse(names)
	return names, nil
}

// readSettings gives what people set, each object with its name and what
// they set alone, in one order.
func readSettings(ctx context.Context, rd client.Reader) ([]unstructured.Unstructured, error) {
	var out []unstructured.Unstructured
	for _, k := range keptSettings {
		o, err := readSetting(ctx, rd, k)
		if err != nil {
			return nil, err
		}
		if o != nil {
			out = append(out, *o)
		}
	}
	for _, k := range keptKinds {
		var list unstructured.UnstructuredList
		list.SetGroupVersionKind(cellv1.GroupVersion.WithKind(k.kind + "List"))
		if err := rd.List(ctx, &list); err != nil {
			return nil, err
		}
		slices.SortFunc(list.Items, func(a, b unstructured.Unstructured) int { return strings.Compare(a.GetName(), b.GetName()) })
		for _, o := range list.Items {
			spec, _, _ := unstructured.NestedMap(o.Object, "spec")
			// An agent as it came needs no copy: every cell has it.
			if k.fields != nil && !holdsAny(spec, k.fields) {
				continue
			}
			kept := unstructured.Unstructured{Object: map[string]any{"spec": spec}}
			kept.SetGroupVersionKind(cellv1.GroupVersion.WithKind(k.kind))
			kept.SetName(o.GetName())
			out = append(out, kept)
		}
	}
	return out, nil
}

// readSetting reads what people set in k; nil for nothing.
func readSetting(ctx context.Context, rd client.Reader, k keptSetting) (*unstructured.Unstructured, error) {
	o := &unstructured.Unstructured{}
	o.SetGroupVersionKind(corev1.SchemeGroupVersion.WithKind(k.kind))
	if err := rd.Get(ctx, client.ObjectKey{Namespace: k.in(), Name: k.name}, o); err != nil {
		return nil, client.IgnoreNotFound(err)
	}
	data := k.of(o)
	if len(data) == 0 {
		return nil, nil
	}
	kept := &unstructured.Unstructured{Object: map[string]any{"data": data}}
	kept.SetGroupVersionKind(o.GroupVersionKind())
	kept.SetNamespace(k.in())
	kept.SetName(k.name)
	return kept, nil
}

// of is what o holds of k's keys.
func (k keptSetting) of(o *unstructured.Unstructured) map[string]any {
	data, _, _ := unstructured.NestedMap(o.Object, "data")
	if k.keys != nil {
		for key := range data {
			if !slices.Contains(k.keys, key) {
				delete(data, key)
			}
		}
	}
	return data
}

func holdsAny(m map[string]any, keys []string) bool {
	return slices.ContainsFunc(keys, func(k string) bool { _, ok := m[k]; return ok })
}

// bringBack takes the newest file's settings into the cell and tells what to
// note. One the cell cannot take any more is named there; an error that may
// pass comes back, and the next tick goes through all of them again.
func (b *SettingsBackup) bringBack(ctx context.Context, rd client.Reader, st settingsStore) (map[string]string, error) {
	names, err := settingsFiles(ctx, st)
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return map[string]string{cell.SettingsFrom: cell.SettingsNone}, nil
	}
	raw, err := st.ReadAll(ctx, settingsBucket, names[0], settingsLimit)
	if err != nil {
		return nil, err
	}
	var f struct {
		Format  int               `json:"format"`
		Objects []json.RawMessage `json:"objects"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", names[0], err)
	}
	if f.Format > format.Current {
		return nil, format.Newer{Format: f.Format}
	}
	var missing []string
	sends := ""
	for _, js := range f.Objects {
		o, err := format.Stored(js)
		if err == nil && sendsItself(o) {
			// Whether a new server's own mail gets out has to be tried first
			// (E-84): the API does.
			sends = cell.SettingsOwnMail
			continue
		}
		if err == nil {
			err = b.take(ctx, rd, o)
		}
		var status apierrors.APIStatus
		switch {
		case err == nil:
		case errors.As(err, &status) && !apierrors.IsInvalid(err) && !apierrors.IsBadRequest(err):
			return nil, err
		case ctx.Err() != nil:
			return nil, ctx.Err()
		default:
			name := "?"
			if o != nil {
				name = o.GetKind() + "/" + o.GetName()
			}
			ctrl.Log.Error(err, "a setting of the lost cell does not come back", "setting", name)
			missing = append(missing, name)
		}
	}
	ctrl.Log.Info("the lost cell's settings are back", "file", names[0], "settings", len(f.Objects)-len(missing), "missing", missing)
	return map[string]string{cell.SettingsFrom: strings.TrimSuffix(strings.TrimPrefix(names[0], settingsFolder), ".json"), cell.SettingsMissing: strings.Join(missing, " "),
		cell.SettingsSends: sends}, nil
}

// sendsItself tells the settings of a cell that sends through its own mail
// server.
func sendsItself(o *unstructured.Unstructured) bool {
	host, _, _ := unstructured.NestedString(o.Object, "data", "host")
	return o.GetKind() == "Secret" && o.GetName() == cell.MailSettings && host == base64.StdEncoding.EncodeToString([]byte(cell.OwnMailHost))
}

// take puts one setting of the lost cell into this one, where nothing is
// set yet: what the installation set for this cell stays whole, so no key of
// the lost one ever goes to an address that is not its own. What today's
// cell has no such setting for is left out.
func (b *SettingsBackup) take(ctx context.Context, rd client.Reader, o *unstructured.Unstructured) error {
	if i := slices.IndexFunc(keptKinds, func(k keptKind) bool { return k.kind == o.GetKind() }); i >= 0 {
		return b.takeResource(ctx, rd, keptKinds[i], o)
	}
	i := slices.IndexFunc(keptSettings, func(k keptSetting) bool { return k.kind == o.GetKind() && k.name == o.GetName() })
	if i < 0 {
		return nil
	}
	k := keptSettings[i]
	data := k.of(o)
	if k.name == cell.OwnMailKey || k.name == cell.OwnMail {
		return b.takeOwnMail(ctx, rd, k.name, data)
	}
	have, err := readSetting(ctx, rd, k)
	if err != nil || have != nil {
		return err
	}
	o.SetNamespace(k.in())
	o.Object["data"] = data
	err = b.Create(ctx, o.DeepCopy())
	if !apierrors.IsAlreadyExists(err) {
		return err
	}
	return b.patch(ctx, o, map[string]any{"data": data}) // it ships empty
}

// takeOwnMail gives this cell's mail server the lost one's domain and key. The
// installer made it a key minutes ago that nobody knows yet, so the lost one's,
// which the company's DNS names, takes its place. A machine that may run no
// mail server takes neither.
func (b *SettingsBackup) takeOwnMail(ctx context.Context, rd client.Reader, name string, data map[string]any) error {
	var own corev1.ConfigMap
	if err := rd.Get(ctx, system(cell.OwnMail), &own); err != nil {
		return client.IgnoreNotFound(err)
	}
	if name == cell.OwnMail {
		if own.Data[cell.OwnMailDomain] != "" {
			return nil
		}
		return b.patch(ctx, &own, map[string]any{"data": data})
	}
	enc, _ := data["key"].(string)
	raw, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return err
	}
	public, err := publicHalf(raw)
	if err != nil {
		return err
	}
	if public == own.Data[cell.OwnMailPublic] {
		return nil
	}
	if err := b.patch(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.OwnMailKey}}, map[string]any{"data": data}); err != nil {
		return err
	}
	// Its server, should it run already, signs with the key it started with.
	restart := fmt.Sprintf(`{"spec":{"template":{"metadata":{"annotations":{"cell.internal/signs-with":%q}}}}}`, public[len(public)-16:])
	if err := patchService(ctx, b.Client, cell.OwnMailApp, restart); err != nil {
		return err
	}
	return b.patch(ctx, &own, map[string]any{"data": map[string]any{cell.OwnMailPublic: public}})
}

// publicHalf is the public half of an RSA key in PEM, as a DKIM record has it.
func publicHalf(raw []byte) (string, error) {
	block, _ := pem.Decode(raw)
	if block == nil {
		return "", errors.New("the mail server's key is no PEM")
	}
	var key any
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		if key, err = x509.ParsePKCS1PrivateKey(block.Bytes); err != nil {
			return "", err
		}
	}
	rsaKey, ok := key.(*rsa.PrivateKey)
	if !ok {
		return "", errors.New("the mail server's key is no RSA key")
	}
	der, err := x509.MarshalPKIXPublicKey(&rsaKey.PublicKey)
	return base64.StdEncoding.EncodeToString(der), err
}

// takeResource makes a resource of the lost cell. An agent is one every cell
// has: made here before the installation brings it, so it never runs without
// what people set on it, or changed where it is there already.
func (b *SettingsBackup) takeResource(ctx context.Context, rd client.Reader, k keptKind, o *unstructured.Unstructured) error {
	err := b.Create(ctx, o.DeepCopy())
	if !apierrors.IsAlreadyExists(err) || k.fields == nil {
		return client.IgnoreAlreadyExists(err)
	}
	cur := &unstructured.Unstructured{}
	cur.SetGroupVersionKind(o.GroupVersionKind())
	if err := rd.Get(ctx, client.ObjectKeyFromObject(o), cur); err != nil {
		return err
	}
	if spec, _, _ := unstructured.NestedMap(cur.Object, "spec"); holdsAny(spec, k.fields) {
		return nil
	}
	set, _, _ := unstructured.NestedMap(o.Object, "spec")
	maps.DeleteFunc(set, func(f string, _ any) bool { return !slices.Contains(k.fields, f) })
	return b.patch(ctx, o, map[string]any{"spec": set})
}

func (b *SettingsBackup) patch(ctx context.Context, o client.Object, change map[string]any) error {
	raw, err := json.Marshal(change)
	if err != nil {
		return err
	}
	return b.Patch(ctx, o, client.RawPatch(types.MergePatchType, raw))
}
