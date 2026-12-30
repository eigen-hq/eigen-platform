package api

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/retry"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The start of a deploy, and what is said about it before.

type startRequest struct {
	Name  string              `json:"name"`
	Mode  string              `json:"mode"`
	Port  int32               `json:"port"`
	Setup *cellv1.DeploySetup `json:"setup"`
	// Note is what the person tells the packer (E-414), as on run again.
	Note string `json:"note"`
	// Groups are who opens the company app (E-496); none: what its manifest
	// says. An adjusted deploy that names no field keeps its own.
	Groups []string `json:"groups"`
}

// startDeploy is the person's go: the name, and "Just me" (personal, E-189)
// or "The company". For a personal deploy it is the decision on every change
// the deploy leads to (E-190): the operator records them decided by policy.
func (s *Server) startDeploy(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req startRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if err := checkStart(&req); err != nil {
		return err
	}
	if err := s.mayStartPersonal(r.Context(), c, req.Mode); err != nil {
		return err
	}
	var d *cellv1.Deploy
	err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var err error
		if d, err = s.deploy(r.Context(), r.PathValue("name")); err != nil {
			return err
		}
		switch {
		case d.Spec.Start != nil:
			return errorf(http.StatusConflict, "This is someone else's install | %[2]s started it. | Ask them, or an admin. | raw: deploy %[1]s", d.Name, d.Spec.Start.By)
		case d.Spec.Cancelled:
			return errorf(http.StatusConflict, "This install was stopped | So it does not go on. | Start it again from its page. | raw: deploy %s", d.Name)
		case d.Status.Stage == cellv1.DeployFailed:
			return errorf(http.StatusConflict, "This install did not work | %[2]s. | Start it again once the cause is fixed. | raw: deploy %[1]s", d.Name, d.Status.Summary)
		case d.Status.Stage != cellv1.DeployUnderstood:
			return errorf(http.StatusConflict, "I am still reading it | I do not know yet what it needs. | Start it once it says what I found. | raw: deploy %s", d.Name)
		case len(d.Status.Malware.Open(d.Accepts())) > 0:
			return errorf(http.StatusConflict, "I will not install this | It brings %[2]s, which is known to be malicious. | Let me replace it, or have an admin decide that it is a false alarm. | raw: deploy %[1]s",
				d.Name, d.Status.Malware.Open(d.Accepts())[0].Name)
		}
		if err := s.startFits(r.Context(), c, d, &req, d.Name); err != nil {
			return err
		}
		d.Spec.Start = newStart(c, &req, s.now())
		if err := s.keepTalk(r.Context(), d); err != nil {
			return err
		}
		if a := d.Spec.Adapts; a != nil {
			// Whoever started it looks after the changes, and the project's
			// new versions come by themselves.
			a.Keeper, a.KeeperID = c.Username, c.ID
			d.Spec.Updates = cmp.Or(d.Spec.Updates, &cellv1.DeployUpdates{Follow: cellv1.FollowReleases})
		}
		return s.Kube.Update(r.Context(), d)
	})
	if err != nil {
		if apierrors.IsInvalid(err) {
			return notTaken(err)
		}
		return err
	}
	affects(r.Context(), "app/"+req.Name)
	actionDetail(r.Context(), req.Mode)
	v, err := s.viewHere(r.Context(), c, d)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusAccepted, v)
	return nil
}

// checkStart checks a start on its own: mode, name, port, and no secret
// typed as a setting.
func checkStart(req *startRequest) error {
	if req.Mode != "personal" && req.Mode != "company" {
		return errorf(http.StatusBadRequest, "mode: personal (just me) or company")
	}
	if err := nameWorks(req.Name); err != nil {
		return err
	}
	if req.Port < 0 || req.Port > 65535 {
		return errorf(http.StatusBadRequest, "This is no port | It is a number between 1 and 65535. | The program's documentation names it.")
	}
	if len(req.Groups) > 0 && req.Mode != "company" {
		return errorf(http.StatusBadRequest, "A personal app is for one person | Groups cannot open it. | Make it a company app first.")
	}
	if req.Note = strings.TrimSpace(req.Note); len(req.Note) > 2000 {
		return errorf(http.StatusBadRequest, "This note is too long | About 2000 characters are the most. | Make it shorter.")
	}
	return secretSettings(req.Setup)
}

// secretSettings refuses a secret typed as a setting: it would stand in the
// manifest, the change and the app for everyone who reads them (E-257).
func secretSettings(set *cellv1.DeploySetup) error {
	if set == nil {
		return nil
	}
	for _, e := range set.Settings {
		if !e.Remove && e.Value != "" && cell.SecretName(e.Name) {
			return errorf(http.StatusBadRequest, "%s looks like a password | Settings can be read by others, secrets cannot. | Add it under secrets; its value comes after the start.", e.Name)
		}
	}
	return nil
}

// startFits checks a start against deploy d and the cell: the port, and a
// name no app, no other deploy than self and no subdomain holds.
func (s *Server) startFits(ctx context.Context, c *Caller, d *cellv1.Deploy, req *startRequest, self string) error {
	if d.Spec.Input.Kind == "app" && req.Mode != "company" {
		return errorf(http.StatusBadRequest, "Sharing makes %s an app for the company | It cannot stay personal then. | Choose company. | raw: mode company", d.Spec.Input.App)
	}
	if req.Mode != "personal" && c.Role != RoleAdmin {
		return errorf(http.StatusForbidden, "Only an admin adds apps for everyone | You can try it for yourself first. | Start it as your own app. | raw: mode personal")
	}
	if req.Mode == "personal" {
		if err := s.ownAppsLeft(ctx, c.Username, req.Name); err != nil {
			return err
		}
	}
	if set := req.Setup; req.Mode == "personal" && set != nil && set.Models != nil && set.Models.Use {
		if err := s.ownModelsOpen(ctx, c.Username); err != nil {
			return err
		}
	}
	if det := d.Status.Detected; det != nil && det.Port == 0 && req.Port == 0 && det.Kind != "compose" && det.Kind != "unknown" {
		// The packer looks up the port of an image that names none when an
		// agent runs (E-355).
		agent := false
		if det.Kind == "image" {
			v, _, err := s.models(ctx)
			if err != nil {
				return err
			}
			agent = len(v.Providers) > 0
		}
		if !agent {
			return errorf(http.StatusBadRequest, "The number of the app's port is missing | The app does not say it itself. | Its documentation names it, often 80, 3000 or 8080.")
		}
	}
	if _, err := s.app(ctx, req.Name); err == nil {
		return nameTaken(req.Name)
	}
	// ponytail: two starts at once may both pass; the second install's
	// change then fails on the first one's app.
	other, err := s.deployHolding(ctx, req.Name, self)
	if err != nil {
		return err
	}
	if other != "" {
		return nameInUse(other, req.Name)
	}
	return s.subdomainFree(ctx, req.Name, req.Name)
}

func newStart(c *Caller, req *startRequest, now time.Time) *cellv1.DeployStart {
	st := &cellv1.DeployStart{By: c.Username, ByID: c.ID, At: metav1.NewTime(now), Name: req.Name, Mode: req.Mode, Port: req.Port, Setup: req.Setup, Note: req.Note, Groups: req.Groups, Assistant: c.Via == ViaApp}
	if req.Mode == "personal" {
		st.Owner = c.Username
	}
	return st
}

// adjustDeploy starts what deploy name prepared again with another name,
// mode or setup (E-355): the person looked at what it would install and
// changed it. A new deploy of the same input runs with the new start, and
// this one ends, its waiting change with it. An install only: an update
// runs again from the app's page.
func (s *Server) adjustDeploy(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req startRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if err := checkStart(&req); err != nil {
		return err
	}
	if err := s.mayStartPersonal(r.Context(), c, req.Mode); err != nil {
		return err
	}
	old, err := s.deploy(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	switch st := old.Spec.Start; {
	case st == nil:
		return errorf(http.StatusConflict, "This has not started yet | There is nothing to run again. | Start it with this setup. | raw: %s", old.Name)
	case st.Mode == "personal" && c.Username != st.Owner:
		return errorf(http.StatusForbidden, "This is someone's own app | %s belongs to %s, and only they change it. | Ask them.", st.Name, st.Owner)
	case st.AppUID != "" || st.Follows != "":
		return errorf(http.StatusConflict, "This belongs to an app that runs | It is an update of %[2]s. | Start it again on the app's page. | raw: deploy %[1]s", old.Name, st.Name)
	case old.Spec.Cancelled || old.Status.AppUID != "" || old.Status.Stage == cellv1.DeployFailed || old.Status.Stage == cellv1.DeployCancelled || old.Status.Stage == cellv1.DeployReady ||
		old.Status.Stage == cellv1.DeployStartStage || old.Status.Stage == cellv1.DeployCheck:
		return errorf(http.StatusConflict, "It is too late to change this | The install is through: %[2]s. | Change the app on its page. | raw: deploy %[1]s", old.Name, old.Status.Summary)
	}
	if req.Groups == nil && req.Mode == "company" {
		req.Groups = old.Spec.Start.Groups
	}
	// Nothing changed: what it prepared stays, ready to install.
	if st := old.Spec.Start; req.Note == "" && slices.Equal(req.Groups, st.Groups) && req.Name == st.Name && req.Mode == st.Mode && req.Port == st.Port && equality.Semantic.DeepEqual(st.Setup.Merged(req.Setup), st.Setup) {
		writeJSON(w, http.StatusOK, s.viewDeployFor(r.Context(), c, old))
		return nil
	}
	if err := s.startFits(r.Context(), c, old, &req, old.Name); err != nil {
		return err
	}
	in := old.Spec.Input
	if in.Kind == "upload" {
		in.From = cmp.Or(in.From, old.Name)
	}
	in.SignIn = in.Kind == "git" && usesAccess(c)
	// The console sends what differs from what this deploy prepared, which
	// holds what the person chose before.
	req.Setup = old.Spec.Start.Setup.Merged(req.Setup)
	start := newStart(c, &req, s.now())
	start.Assistant = start.Assistant || old.Spec.Start.Assistant
	// The new deploy first: one the cluster refuses leaves this one as it was.
	d := &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{GenerateName: "deploy-"},
		Spec: cellv1.DeploySpec{Input: in, Requester: cellv1.Requester{Kind: "Human", Name: c.Username, ID: c.ID}, Start: start, Updates: old.Spec.Updates, Adapts: old.Spec.Adapts}}
	if err := s.Kube.Create(r.Context(), d); err != nil {
		if apierrors.IsInvalid(err) {
			return notTaken(err)
		}
		return err
	}
	if err := s.movedTo(r.Context(), old.Name, d.Name); err != nil {
		return err
	}
	err = retry.RetryOnConflict(retry.DefaultRetry, func() error {
		cur, err := s.deploy(r.Context(), old.Name)
		if err != nil || cur.Spec.Cancelled {
			return err
		}
		cur.Spec.Cancelled = true
		return s.Kube.Update(r.Context(), cur)
	})
	if err != nil {
		return fmt.Errorf("deploy %s runs with the new setup, and deploy %s does not end: cancel it: %w", d.Name, old.Name, err)
	}
	affects(r.Context(), "deploy/"+d.Name)
	affects(r.Context(), "app/"+req.Name)
	actionDetail(r.Context(), req.Mode)
	writeJSON(w, http.StatusCreated, s.viewDeployFor(r.Context(), c, d))
	return nil
}

// nameTaken refuses a name an app of the cell has.
func nameTaken(name string) *Error {
	return &Error{Status: http.StatusConflict, Code: "name-taken", Msg: fmt.Sprintf("App %q is already installed", name),
		Detail:   "The name is the app's address, so each app needs its own.",
		Next:     []Step{{Text: "Give this one another name, such as " + name + "-2."}},
		Evidence: "/v0/apps/" + name}
}

// nameInUse refuses a name another install is setting up right now.
func nameInUse(deploy, name string) *Error {
	return &Error{Status: http.StatusConflict, Code: "name-taken", Msg: fmt.Sprintf("Another install is setting up %s right now", name),
		Detail:   "The name is the app's address, so two apps cannot share it.",
		Next:     []Step{{Text: "Look at the other install and wait until it ends, or stop it."}, {Text: "Or give this one another name."}},
		Evidence: "/v0/deploys/" + deploy}
}

// deployHolding is a deploy other than self that is installing app name.
// One that is ready no longer holds it: the app does, while it exists. A
// cancelled one holds it until the operator cleaned up its credentials.
func (s *Server) deployHolding(ctx context.Context, name, self string) (string, error) {
	var list cellv1.DeployList
	if err := s.Kube.List(ctx, &list); err != nil {
		return "", err
	}
	for _, d := range list.Items {
		st := d.Status.Stage
		if d.Name != self && d.Spec.Start != nil && d.Spec.Start.Name == name &&
			st != cellv1.DeployReady && st != cellv1.DeployFailed && st != cellv1.DeployCancelled {
			return d.Name, nil
		}
	}
	return "", nil
}

// mayStartPersonal is gate 1 of E-191: personal apps are for admins until
// an admin opens them to everyone (E-500).
func (s *Server) mayStartPersonal(ctx context.Context, c *Caller, mode string) error {
	if c.Role == RoleAdmin {
		return nil
	}
	if mode == "company" {
		return errorf(http.StatusForbidden, "Only an admin adds apps for everyone | You can try it for yourself first. | Start it as your own app, or ask an admin.")
	}
	if p, err := s.ownPolicy(ctx); err != nil || p.Who != "everyone" {
		return cmp.Or(err, error(errorf(http.StatusForbidden, "Only an admin adds apps here | %s", onlyAdminsStart)))
	}
	return nil
}
