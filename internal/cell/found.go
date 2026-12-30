package cell

import (
	"bytes"
	"strconv"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/format"
)

// A lost cell's backups (E-522): the operator looks into the cell's folder
// of the backup target for apps that do not run here and writes what it
// found into ConfigMap FoundBackupsMap; the API reads it and asks for a new
// look by writing FoundRequestedKey.
const (
	FoundBackupsMap   = "cell-found-backups"
	FoundKey          = "found"
	FoundRequestedKey = "requested"
	// FoundBackupsKeyID is the gateway's key that reads every app's
	// backups of the cell's folder and writes nothing.
	FoundBackupsKeyID = "cell-backups"
	// MovedInBackups is the value of LabelMovedIn on what a move from a
	// lost cell's backups made, which no export folder takes.
	MovedInBackups = "backups"
)

// FoundBackups is what the operator found.
type FoundBackups struct {
	// Checked is when the last look ended; zero before the first.
	Checked time.Time `json:"checked"`
	// Looking: a look runs now.
	Looking bool `json:"looking,omitempty"`
	// Error says why the last look found nothing it could read.
	Error string     `json:"error,omitempty" said:"platform"`
	Apps  []FoundApp `json:"apps"`
	// People: the accounts of the lost cell came back with the install, as
	// its target held them (E-871).
	People bool `json:"people,omitempty"`
}

// FoundApp is an app with backups in the target and none running here.
type FoundApp struct {
	Name  string `json:"name"`
	Title string `json:"title,omitempty"`
	// Manifest is the app as the newest backup holds it (app.yaml), empty
	// for a backup made before backups held it.
	Manifest string `json:"manifest,omitempty"`
	// Backups, newest first.
	Backups []FoundBackup `json:"backups"`
	// Error says why its backups could not be read.
	Error string `json:"error,omitempty" said:"platform"`
}

// FoundBackup is one backup of a FoundApp.
type FoundBackup struct {
	Name string    `json:"name"`
	At   time.Time `json:"at"`
	// Bytes is what the backup's files and dumps came to.
	Bytes int64 `json:"bytes"`
	// Keys: it holds the app's keys (E-501), so a new cell opens its data.
	Keys     bool `json:"keys"`
	Database bool `json:"database,omitempty"`
	Bucket   bool `json:"bucket,omitempty"`
}

// AppManifest is the app as any cell installs it: its name and spec, as an
// export's app.yaml and a backup's .cell/app.yaml hold it.
func AppManifest(a *cellv1.App) ([]byte, error) {
	doc := cellv1.App{TypeMeta: metav1.TypeMeta{APIVersion: cellv1.GroupVersion.String(), Kind: "App"},
		ObjectMeta: metav1.ObjectMeta{Name: a.Name, Annotations: map[string]string{format.Annotation: strconv.Itoa(format.Current)}}, Spec: a.Spec}
	raw, err := yaml.Marshal(doc)
	if err != nil {
		return nil, err
	}
	raw = bytes.Replace(raw, []byte("  creationTimestamp: null\n"), nil, 1)
	return bytes.Replace(raw, []byte("status: {}\n"), nil, 1), nil
}

// SettingsBackup is the ConfigMap in SystemNamespace with how the copy of
// what people set in the cell goes (E-872); only the operator writes it.
const (
	SettingsBackup = "cell-settings-backup"
	// SettingsFrom is the file of a lost cell this one took its settings
	// from (20261223T020000Z), SettingsNone for none; empty: not decided.
	SettingsFrom = "from"
	SettingsNone = "none"
	// SettingsMissing are the ones that could not come back, kind/name,
	// space separated.
	SettingsMissing = "missing"
	// SettingsSends is SettingsOwnMail when the lost cell sent its mail
	// itself: the API has this one do the same once it can (E-1861).
	SettingsSends   = "sends"
	SettingsOwnMail = "own"
	// SettingsSaved is when the newest file was written (RFC 3339).
	SettingsSaved = "saved"
)
