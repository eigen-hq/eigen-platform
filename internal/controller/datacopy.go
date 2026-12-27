package controller

import (
	"context"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// dataCopyAnnotation marks an own app's database cluster with the backup
// it was recovered from, <app>/<backup> (E-493).
var dataCopyAnnotation = cellv1.GroupVersion.Group + "/data-copy"

// ensureDataCopy fills an own app's database with the copy of company data
// an admin approved (E-493): a cluster recovered from the source's backup,
// never its live database. It replaces the database the app had. The key
// that reads the source's backups is in the app's namespace only while the
// copy is made: once it is ready the key goes, before the app's code runs
// on it. The database keeps the source's name and owner, which the
// recovered files hold, with a password of the app's own.
func (r *AppReconciler) ensureDataCopy(ctx context.Context, app *cellv1.App, target *backupTarget) (bool, string, error) {
	from := app.Spec.Needs.Database.CopyOf
	key := from.App + "/" + from.Backup
	ns := Namespace(app.Name)
	cluster := &unstructured.Unstructured{}
	cluster.SetGroupVersionKind(gvkCluster)
	err := r.Get(ctx, client.ObjectKey{Namespace: ns, Name: dbCluster}, cluster)
	switch {
	case err == nil && cluster.GetAnnotations()[dataCopyAnnotation] == key:
		ready, msg, err := readyCondition(cluster)
		if err != nil || !ready {
			if why := recoveryFailed(cluster, r.now()); why != "" {
				return false, why, nil
			}
			return false, "copying the data of " + from.App + ": " + msg, err
		}
		return true, "", r.dropReadKey(ctx, ns)
	case err == nil:
		// The database it had goes, with its login: the copy's owner has
		// the source's name.
		if cluster.GetDeletionTimestamp() == nil {
			if err := r.Delete(ctx, cluster); client.IgnoreNotFound(err) != nil {
				return false, "", err
			}
		}
		if err := r.Delete(ctx, &corev1.Secret{ObjectMeta: meta(app, dbCredentials)}); client.IgnoreNotFound(err) != nil {
			return false, "", err
		}
		return false, "replacing its database with the copy of " + from.App, nil
	case !apierrors.IsNotFound(err):
		return false, "", err
	}
	var pvcs corev1.PersistentVolumeClaimList
	if err := r.List(ctx, &pvcs, client.InNamespace(ns), client.MatchingLabels{"cnpg.io/cluster": dbCluster}); err != nil {
		return false, "", err
	}
	if len(pvcs.Items) > 0 {
		return false, "waiting for its old database volumes to go", nil
	}
	if target == nil {
		return false, "the cell has no backup target, so it has no copy of " + from.App, nil
	}
	var b cellv1.Backup
	if err := r.Get(ctx, client.ObjectKey{Name: from.Backup}, &b); client.IgnoreNotFound(err) != nil {
		return false, "", err
	} else if err != nil || b.Spec.App != from.App || b.Status.Phase != cellv1.RunCompleted || b.Status.Database == nil {
		return false, "backup " + from.Backup + " of " + from.App + " is gone: ask for the copy again on the app's page", nil
	}
	if _, err := imageForArchive(PostgresImage, b.Status.Database.ServerName); err != nil {
		return false, err.Error(), nil
	}
	if _, err := r.ensureSecret(ctx, ns, dbCredentials, corev1.SecretTypeBasicAuth, map[string]string{"username": dbName(app), "password": token()}); err != nil {
		return false, "", err
	}
	// The source's read key and store, as a copy of the source gets them
	// (E-318), without the key to the volumes and the repository password.
	src := app.DeepCopy()
	src.Spec.Owner, src.Spec.CopyOf = "", &cellv1.CopyOf{App: from.App, Backup: from.Backup}
	objs := backupResources(src, target)
	s := objs[0].(*corev1.Secret)
	for k := range s.StringData {
		if k != "REGION" && k != "CRYPT_ACCESS_KEY_ID" && k != "CRYPT_ACCESS_SECRET_KEY" {
			delete(s.StringData, k)
		}
	}
	if _, err := r.apply(ctx, objs...); err != nil {
		return false, "", err
	}
	u := recoveryDatabase(app, *b.Status.Database, "", "", nil)
	u.SetAnnotations(map[string]string{dataCopyAnnotation: key})
	if err := r.Create(ctx, u); client.IgnoreAlreadyExists(err) != nil {
		return false, "", err
	}
	return false, "copying the data of " + from.App, nil
}

// dropReadKey removes what reads backups from an own app's namespace: an
// own app keeps none and reads none of others' once its copy is made.
func (r *AppReconciler) dropReadKey(ctx context.Context, ns string) error {
	store := &unstructured.Unstructured{}
	store.SetAPIVersion("barmancloud.cnpg.io/v1")
	store.SetKind("ObjectStore")
	store.SetNamespace(ns)
	store.SetName(cryptStore)
	for _, o := range []client.Object{&corev1.Secret{}, store} {
		if s, ok := o.(*corev1.Secret); ok {
			s.Namespace, s.Name = ns, backupSecret
		}
		if err := r.Delete(ctx, o); client.IgnoreNotFound(err) != nil && !apimeta.IsNoMatchError(err) {
			return err
		}
	}
	return nil
}
