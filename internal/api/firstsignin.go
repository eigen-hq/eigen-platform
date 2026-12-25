package api

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// signInView is how a person gets into an app the first time (E-420).
type signInView struct {
	// Way is the manifest's; "" when it does not say.
	Way string `json:"way"`
	// Pending: only the cell's admins reach the app until an admin marks
	// its setup done.
	Pending bool               `json:"pending"`
	Values  []cell.SignInValue `json:"values"`
	Problem string             `json:"problem,omitempty" said:"platform"`
}

// holdsSignIn tells whether the caller may read how the app's admin signs
// in, and make a new password for it: people only, an admin or the owner of
// a personal app; never an agent, an assistant or support.
func holdsSignIn(ctx context.Context, c *Caller, app *cellv1.App) bool {
	if c.Role == RoleAgent || agentOf(ctx) != nil {
		return false
	}
	return c.Role == RoleAdmin && !forViewer(c) || app.Spec.Owner != "" && app.Spec.Owner == c.Username
}

// firstSignIn is what the operator took over of the app's first sign-in
// (E-420): a password, a token it printed, a file's or a chart's value.
// For people only, an admin or the owner of a personal app: an agent, an
// assistant (no x-assistant) and support never read it.
func (s *Server) firstSignIn(w http.ResponseWriter, r *http.Request, c *Caller) error {
	app, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	if !holdsSignIn(r.Context(), c, app) {
		return errorf(http.StatusForbidden, "This needs an admin | The first sign-in to %s opens everything in it. | Ask an admin, or whoever owns the app.", app.Name)
	}
	out := signInView{Pending: app.Spec.Guarded(), Values: []cell.SignInValue{}}
	if f := app.Spec.FirstSignIn; f != nil {
		out.Way = f.Way
	}
	var sec corev1.Secret
	switch err := s.Kube.Get(r.Context(), client.ObjectKey{Namespace: "app-" + app.Name, Name: cell.SignInSecret}, &sec); {
	case apierrors.IsNotFound(err):
	case err != nil:
		return err
	default:
		var st cell.SignIn
		if err := json.Unmarshal(sec.Data[cell.SignInKey], &st); err != nil {
			return fmt.Errorf("secret %s of app %s: %w", cell.SignInSecret, app.Name, err)
		}
		out.Values, out.Problem = append(out.Values, st.Values...), st.Problem
	}
	// A password: kept nowhere on its way and never compressed (compress).
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
	return nil
}

// finishSetup lifts the guard of an app that waited for its setup (E-420):
// its groups apply from then on. It widens who reaches the app, so it is
// an admin's change, recorded in the change log like any other.
func (s *Server) finishSetup(w http.ResponseWriter, r *http.Request, c *Caller) error {
	app, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	if !app.Spec.Guarded() {
		return errorf(http.StatusConflict, "The setup is done already | %s does not wait for anything. | Open it on its page.", app.Name)
	}
	patch := []byte(`{"firstSignIn":{"pending":null}}`)
	if _, err := checkPatch(app, patch); err != nil {
		return err
	}
	return s.record(r.Context(), c, w, cellv1.ChangeRequestSpec{App: app.Name, Action: "update", Risk: "low",
		Reason: "setup done: open the app to the people its access names", Patch: &apiextensionsv1.JSON{Raw: patch}})
}

// newPassword makes a new password for the app's admin (E-635), for whoever
// lost it: the operator runs the command the manifest names and keeps what it
// made where firstSignIn reads it. The change never carries the password.
func (s *Server) newPassword(w http.ResponseWriter, r *http.Request, c *Caller) error {
	app, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	if !holdsSignIn(r.Context(), c, app) {
		return errorf(http.StatusForbidden, "This needs an admin | A new password for %s opens everything in it. | Ask an admin, or whoever owns the app.", app.Name)
	}
	if f := app.Spec.FirstSignIn; f == nil || len(f.Reset) == 0 {
		title := cmp.Or(app.Spec.Title, app.Name)
		return &Error{Status: http.StatusConflict, Code: "no-password-command", Msg: "nobody told the platform yet how " + title + " sets a new admin password",
			Detail: "Every app has its own way, and the manifest of " + title + " names none.",
			Next:   []Step{{Text: "Ask an agent: it looks the way up in the app's own documentation and proposes it for the manifest.", Operation: "createTask"}}}
	}
	return s.record(r.Context(), c, w, cellv1.ChangeRequestSpec{App: app.Name, Action: "password", Risk: "low",
		Reason: "a new password for its admin"})
}
