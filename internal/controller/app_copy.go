package controller

import (
	"context"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// fillName names the restore that brings a new app its data: a copy's
// (E-318), or that of an app a move or a lost cell's backups bring in
// (E-508, E-522). "" for an app that starts empty.
func fillName(app *cellv1.App) string {
	switch {
	case app.Spec.CopyOf != nil:
		return app.Name + "-" + string(app.UID)[:8]
	case movedInData(app):
		return app.Name + "-" + string(app.UID)[:8] + "-in"
	}
	return ""
}

// fillsUnder tells whether the app's data may come back while holder still
// holds the app: its own install, which ends once the data is in and the
// app runs with it (E-908). A chart's volumes exist only once it is
// installed, so its data waits for that.
func fillsUnder(ctx context.Context, c client.Client, app *cellv1.App, holder string) (bool, error) {
	name, install := strings.CutPrefix(holder, "ChangeRequest/")
	if !install || app.Spec.Source.Helm != nil && !apimeta.IsStatusConditionTrue(app.Status.Conditions, condWorkload) {
		return false, nil
	}
	var cr cellv1.ChangeRequest
	if err := c.Get(ctx, client.ObjectKey{Name: name}, &cr); err != nil {
		return false, client.IgnoreNotFound(err)
	}
	return cr.Spec.Action == actionInstall && cr.Status.Phase == cellv1.RunRunning && cr.Status.AppUID == string(app.UID), nil
}

// restoreCopy starts, once, the restore that fills a copy with the backup
// of its original it names (E-318). The restore waits until the copy is
// set up; it goes with the copy.
func (r *AppReconciler) restoreCopy(ctx context.Context, app *cellv1.App) error {
	if app.Spec.CopyOf == nil {
		return nil
	}
	name := fillName(app)
	var rs cellv1.Restore
	if err := r.Get(ctx, client.ObjectKey{Name: name}, &rs); !apierrors.IsNotFound(err) {
		return err
	}
	rs = cellv1.Restore{
		ObjectMeta: metav1.ObjectMeta{Name: name, Labels: map[string]string{cellv1.LabelApp: app.Name}},
		Spec:       cellv1.RestoreSpec{App: app.Name, Backup: app.Spec.CopyOf.Backup},
	}
	if err := controllerutil.SetOwnerReference(app, &rs, r.Scheme()); err != nil {
		return err
	}
	return client.IgnoreAlreadyExists(r.Create(ctx, &rs))
}

// copyWithout gives the templates of a copy empty values for what its
// original has and a copy goes without (E-318): its call server, people's
// mailboxes, extra hosts and clients on devices. The app then starts as one
// that goes without an optional need does (E-444).
func (r *AppReconciler) copyWithout(ctx context.Context, app *cellv1.App, data map[string]any) error {
	if app.Spec.CopyOf == nil {
		return nil
	}
	var orig cellv1.App
	if err := r.Get(ctx, client.ObjectKey{Name: app.Spec.CopyOf.App}, &orig); err != nil {
		return client.IgnoreNotFound(err)
	}
	empty := func(keys ...string) map[string]any {
		m := map[string]any{}
		for _, k := range keys {
			m[k] = ""
		}
		return m
	}
	if orig.Spec.Needs.Mailboxes {
		data["mailboxes"] = empty("imapHost", "imapPort", "smtpHost", "smtpPort", "domain", "scope")
	}
	if orig.Spec.Needs.SFU != nil {
		sfu := empty("url", "apiUrl", "tcpPort", "udpPort")
		sfu["secretName"] = sfuName
		data["sfu"] = sfu
		if _, err := r.ensureSecret(ctx, Namespace(app.Name), sfuName, corev1.SecretTypeOpaque, map[string]string{"apiKey": "", "apiSecret": ""}); err != nil {
			return err
		}
	}
	if hosts, ok := data["access"].(map[string]any)["hosts"].(map[string]any); ok {
		for _, h := range orig.Spec.Access.Hosts {
			hosts[h.Name] = ""
		}
	}
	if clients, ok := data["clients"].(map[string]any); ok {
		for _, c := range orig.Spec.Access.Clients {
			clients[c.Name] = empty("clientId")
		}
	}
	return nil
}
