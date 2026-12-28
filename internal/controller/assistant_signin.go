package controller

import (
	"cmp"
	"context"
	"errors"
	"fmt"

	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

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
	c := apimeta.FindStatusCondition(app.Status.Conditions, condReady)
	was := c == nil || c.Reason != cell.AssistantRests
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
	if err := notify.Sender(r.Send).Mail(ctx, r.Client, *m, []cell.Reader{{Address: p.addrs[0], Language: p.language}}, l); err != nil {
		return fmt.Errorf("telling %s that their assistant is signed out: %w", app.Spec.Owner, err)
	}
	app.Status.SignedOutTold = &metav1.Time{Time: r.now()}
	return nil
}
