package controller

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/s3"
)

// A move (E-508) installs each app of an export from its manifest with the
// annotation AnnotationMovedIn, and the operator fills it once from its
// part of the export: a Restore whose source is the export, not a backup.

// exportsStore reaches the exports folder through the gateway.
func exportsStore(t *backupTarget) *s3.Client {
	return &s3.Client{URL: gatewayURL, Region: gatewayRegion, KeyID: cell.ExportsKeyID, Secret: t.appSecret(cell.ExportsKeyID),
		HTTP: &http.Client{Timeout: time.Minute}}
}

// readExportIndex reads export.json of folder. done tells that the error
// is the export's, not a gateway that did not answer.
func readExportIndex(ctx context.Context, t *backupTarget, folder string) (*cell.ExportIndex, bool, error) {
	raw, err := exportsStore(t).ReadAll(ctx, folder, "export.json", 16<<20)
	if errors.Is(err, s3.ErrNotFound) {
		return nil, true, fmt.Errorf("the export %s was deleted from where the backups go, or never finished", folder)
	}
	if err != nil {
		return nil, false, err
	}
	x, err := cell.ReadExportIndex(raw)
	if err != nil {
		return nil, true, fmt.Errorf("the export %s cannot be used: %w", folder, err)
	}
	return x, true, nil
}

// fromExport resolves what the app's part of the export holds.
func (r *RestoreReconciler) fromExport(ctx context.Context, rs *cellv1.Restore, app *cellv1.App, t *backupTarget) (*cellv1.ResolvedBackup, bool, error) {
	x, done, err := readExportIndex(ctx, t, rs.Spec.Export)
	if err != nil {
		return nil, done, err
	}
	e := x.App(app.Name)
	switch {
	case e == nil:
		return nil, true, fmt.Errorf("export %s has no part of app %s", rs.Spec.Export, app.Name)
	case e.Phase != cellv1.RunCompleted:
		return nil, true, fmt.Errorf("the part of app %s in export %s did not complete: %s", app.Name, rs.Spec.Export, e.Message)
	case app.Spec.Needs.Database != nil && e.Database != app.Spec.Needs.Database.Engine:
		return nil, true, fmt.Errorf("export %s holds no %s database of app %s", rs.Spec.Export, app.Spec.Needs.Database.Engine, app.Name)
	}
	if app.Spec.IsAssistant() {
		seal, err := r.seal(ctx, rs.Spec.Export)
		if err != nil {
			return nil, false, err
		}
		if seal == nil || seal.Mark() != e.Seal {
			return nil, true, fmt.Errorf("the backup key of the cell it came from is missing, and what %s knows is locked with it", app.Called())
		}
	}
	// Every export of its format holds the app's keys (E-521).
	return &cellv1.ResolvedBackup{Backup: "export " + rs.Spec.Export, Claims: e.Volumes, ClaimsRecorded: true,
		Bucket: e.Bucket, Dump: e.Database, Keys: true}, true, nil
}

// seal is the key to the sealed parts of the export in folder, which the API
// keeps once an admin gave the old cell's backup key; nil: none.
func (r *RestoreReconciler) seal(ctx context.Context, folder string) (cell.Seal, error) {
	var s corev1.Secret
	if err := apiReader(r.Reader, r).Get(ctx, system(cell.SealSecret), &s); err != nil {
		return nil, client.IgnoreNotFound(err)
	}
	if string(s.Data[cell.SealFolderKey]) != folder {
		return nil, nil
	}
	return s.Data[cell.SealKeyKey], nil
}

// importKey gives the restore's Job the app's read key to its part.
func (r *RestoreReconciler) importKey(ctx context.Context, rs *cellv1.Restore, app *cellv1.App, t *backupTarget) error {
	id := app.Name + ".import." + rs.Spec.Export
	s := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: Namespace(app.Name), Name: exportSecret, Labels: map[string]string{labelRestore: rs.Name}},
		StringData: map[string]string{"id": id, "secret": t.appSecret(id)}}
	if app.Spec.IsAssistant() {
		seal, err := r.seal(ctx, rs.Spec.Export)
		if err != nil {
			return err
		}
		s.StringData[sealPassword] = cell.Obscure(seal.Password(app))
	}
	err := r.Create(ctx, s)
	if !apierrors.IsAlreadyExists(err) {
		return err
	}
	var have corev1.Secret
	if err := r.Get(ctx, client.ObjectKeyFromObject(s), &have); err != nil {
		return err
	}
	if string(have.Data["id"]) == id {
		return nil
	}
	have.Data = nil
	have.StringData = s.StringData
	return r.Update(ctx, &have)
}

// importScript fills the app from its part: each volume made the same as
// the export's (what the app wrote at its first start goes), owners and
// modes set back from the list beside it, then the bucket, straight from the
// export, and the database's dump, which the container after it loads.
const importScript = `set -eu
fail() { printf '%s: %s\n' "$1" "$(tail -c 600 /tmp/err)" > /dev/termination-log; exit 1; }
for c in $CLAIMS; do
  # An empty volume leaves no folder in the export, which rclone may say with
  # exit 3. Any other failure says nothing about the volume: it stays (E-1116).
  rclone sync --links --stats 0 "gw:files/$c" "/data/$c" 2>/tmp/err || { [ $? = 3 ] && find "/data/$c" -mindepth 1 -delete; } || fail "volume $c"
  rclone copyto --stats 0 "gw:files/$c.owners" /tmp/owners 2>/tmp/err || fail "owners of volume $c"
  # ponytail: one chown and chmod a file whose owner or mode differs from
  # the volume's and rclone's; a volume of many owners takes a while.
  read -r ru rg rm _ < /tmp/owners || continue
  chown -R "$ru:$rg" "/data/$c"
  chmod "$rm" "/data/$c"
  grep -v "^$ru $rg " /tmp/owners | while read -r u g m n; do chown -h "$u:$g" "/data/$c/$n" 2>/dev/null || :; done
  grep -vE '^[0-9]+ [0-9]+ (644|755) ' /tmp/owners | while read -r u g m n; do [ -L "/data/$c/$n" ] || chmod "$m" "/data/$c/$n" 2>/dev/null || :; done
done
[ -z "${DUMP:-}" ] || rclone copyto --stats 0 "gw:database/$APP.sql" "$STAGE/dump.sql" 2>/tmp/err || fail database
# An empty bucket left no folder in the export: rclone says so with exit 3.
if [ -n "${BUCKET:-}" ]; then
  rclone sync --stats 0 gw:bucket "bucket:$BUCKET" 2>/tmp/err || { [ $? = 3 ] && rclone delete --stats 0 "bucket:$BUCKET" 2>/tmp/err; } || fail bucket
fi
echo '[]' > /dev/termination-log`

// movedInData tells whether a move brings the app its data, or at least the
// keys and settings a backup of an app without data holds.
func movedInData(app *cellv1.App) bool {
	folder, backup := app.Annotations[cellv1.AnnotationMovedIn], app.Annotations[cellv1.AnnotationMovedInBackup]
	return folder != "" && (backup != "" || app.HasData() && folder != cell.MovedInBackups && cell.ValidExportFolder(folder))
}

// restoreMovedIn starts, once, the restore that fills an app a move
// installed from its part of the export (E-508), as restoreCopy does for a
// copy. It waits until the app is set up and goes with the app.
// A move from a lost cell's backups (E-522) restores the backup it names
// instead.
func (r *AppReconciler) restoreMovedIn(ctx context.Context, app *cellv1.App) error {
	if !movedInData(app) {
		return nil
	}
	folder, backup := app.Annotations[cellv1.AnnotationMovedIn], app.Annotations[cellv1.AnnotationMovedInBackup]
	name := fillName(app)
	var rs cellv1.Restore
	if err := r.Get(ctx, client.ObjectKey{Name: name}, &rs); !apierrors.IsNotFound(err) {
		return err
	}
	rs = cellv1.Restore{
		ObjectMeta: metav1.ObjectMeta{Name: name, Labels: map[string]string{cellv1.LabelApp: app.Name, cellv1.LabelMovedIn: folder}},
		Spec:       cellv1.RestoreSpec{App: app.Name, Export: folder},
	}
	if backup != "" {
		rs.Spec = cellv1.RestoreSpec{App: app.Name, Backup: backup}
	}
	if err := controllerutil.SetOwnerReference(app, &rs, r.Scheme()); err != nil {
		return err
	}
	return client.IgnoreAlreadyExists(r.Create(ctx, &rs))
}
