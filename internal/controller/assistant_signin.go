package controller

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/notify"
)

// signedIn tells whether the assistant app is signed in to the account of its
// person p. While the identity does not answer it is as it was.
func (r *AppReconciler) signedIn(ctx context.Context, app *cellv1.App, p person) (bool, error) {
	if r.SignIns == nil || p.id == "" {
		return true, nil
	}
	was := !rested(app)
	look := func(ctx context.Context) (bool, error) {
		in, err := r.SignIns.SignedInAssistant(ctx, p.id, keycloak.AssistantPrefix+app.Name, p.signedOut)
		if errors.Is(err, keycloak.ErrAway) {
			return was, nil
		}
		return in, err
	}
	in, err := look(ctx)
	if err != nil {
		return false, err
	}
	r.calm.tell(app.Name, "its sign-in", fmt.Sprint(in), func(ctx context.Context) (string, error) {
		now, err := look(ctx)
		return fmt.Sprint(now), err
	})
	if in {
		app.Status.SignedOutTold = nil
	}
	return in, nil
}

// rested tells whether the assistant ran nothing when it was last looked at.
func rested(app *cellv1.App) bool {
	c := apimeta.FindStatusCondition(app.Status.Conditions, condReady)
	return c != nil && c.Reason == cell.AssistantRests
}

// tellSignedOut writes the person of an assistant that rests because it is
// signed out, once, with the page that signs it in again (E-1600). One that
// rests for another reason is no news to them.
func (r *AppReconciler) tellSignedOut(ctx context.Context, app *cellv1.App) error {
	if app.Spec.AssistantPaused() || app.Status.SignedOutTold != nil {
		return nil
	}
	set, err := cell.LoadAssistants(ctx, r)
	if err != nil || set.Off {
		return err
	}
	domain, err := r.mailDomain(ctx)
	if err != nil {
		return err
	}
	p, err := r.personOf(ctx, app, domain)
	if err != nil || !p.reads || !p.active {
		return err
	}
	if in, err := r.signedIn(ctx, app, p); err != nil || in {
		return err
	}
	m, err := cell.LoadMail(ctx, apiReader(r.Reader, r.Client))
	if err != nil || m == nil {
		return err
	}
	cfg, err := cell.LoadConfig(ctx, r)
	if err != nil {
		return err
	}
	l := cell.Letter{Subject: fmt.Sprintf("%s is signed out", cmp.Or(app.Spec.Title, app.Name)), Feels: cell.Asks, App: cell.MarkOf(app),
		Say: []string{"It cannot work for you until you sign it in again. It still remembers everything."},
		See: "Sign in again", Link: "https://" + cfg.Host("console") + "/assistant", Domain: cfg.Domain}
	at := metav1.NewTime(r.now())
	if first, err := r.markSignedOutTold(ctx, app, &at); err != nil || !first {
		return err
	}
	if err := notify.Sender(r.Send).Mail(ctx, r.Client, *m, []cell.Reader{{Address: p.addrs[0], Language: p.language}}, l); err != nil {
		_, undone := r.markSignedOutTold(ctx, app, nil)
		return errors.Join(fmt.Errorf("telling %s that their assistant is signed out: %w", app.Spec.Owner, err), undone)
	}
	return nil
}

// markSignedOutTold keeps at once when the person was told, before the mail
// goes: the status saved at the end of the pass is lost when somebody else
// changed the app meanwhile, and the next pass would tell them again. It
// answers whether the mark was not there yet.
func (r *AppReconciler) markSignedOutTold(ctx context.Context, app *cellv1.App, at *metav1.Time) (bool, error) {
	var now cellv1.App
	if err := apiReader(r.Reader, r.Client).Get(ctx, client.ObjectKeyFromObject(app), &now); err != nil {
		return false, err
	}
	if at != nil && now.Status.SignedOutTold != nil {
		app.Status.SignedOutTold = now.Status.SignedOutTold
		return false, nil
	}
	fresh := now.ResourceVersion == app.ResourceVersion
	patch, err := json.Marshal(map[string]any{"status": map[string]any{"signedOutTold": at}})
	if err != nil {
		return false, err
	}
	if err := r.Status().Patch(ctx, &now, client.RawPatch(types.MergePatchType, patch)); err != nil {
		return false, err
	}
	if app.Status.SignedOutTold = at; fresh {
		app.ResourceVersion = now.ResourceVersion
	}
	return true, nil
}

// assistantKey keeps the key of the assistant's API, which the cell made as
// one of its secrets, where the platform's API reads it: that is how what its
// person says on their start page gets to it (E-1603).
func (p *installPass) assistantKey(ctx context.Context) error {
	var made corev1.Secret
	if err := p.Get(ctx, client.ObjectKey{Namespace: p.ns, Name: "secret-api"}, &made); err != nil {
		return client.IgnoreNotFound(err)
	}
	kept := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: p.ns, Name: cell.AssistantKeySecret}}
	// A restore may have brought another key.
	_, err := controllerutil.CreateOrUpdate(ctx, p.Client, kept, func() error {
		kept.Labels = map[string]string{cellv1.LabelApp: p.app.Name}
		kept.Data = map[string][]byte{cell.AssistantKey: made.Data["password"]}
		return nil
	})
	return err
}
