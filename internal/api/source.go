package api

import (
	"cmp"
	"net/http"
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

type sourceRequest struct {
	URL    string `json:"url"`
	Ref    string `json:"ref"`
	Path   string `json:"path"`
	Follow string `json:"follow"`
	Apply  string `json:"apply"`
}

// switchSource takes an installed app from a repository from now on (E-641):
// one update, which keeps what the app has.
func (s *Server) switchSource(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req sourceRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	app, deploys, err := s.appDeploys(ctx, r.PathValue("name"))
	if err != nil {
		return err
	}
	switch {
	case app.Spec.Owner != "" && app.Spec.Owner != c.Username:
		return errorf(http.StatusForbidden, "This is someone's own app | %s belongs to %s, and only they change where it comes from. | Ask them.", app.Name, app.Spec.Owner)
	case app.Spec.CopyOf != nil:
		return errorf(http.StatusConflict, "This is only a copy | %s is there to try things on. | Change the original instead.", app.Name)
	case app.Spec.Source.Image == nil || app.Spec.IsAssistant():
		return errorf(http.StatusConflict, "This one cannot follow a repository | %s is a package of several parts, a database or someone's assistant. | It gets its updates from where it came from.", app.Name)
	case adaptedOf(app, deploys) != nil:
		return errorf(http.StatusConflict, "%s runs with your changes | An update from its makers would undo them. | Go back to the original first, on its page.", app.Name)
	case req.Apply != "" && req.Apply != cell.SourceApply && req.Apply != cell.SourceWait:
		return errorf(http.StatusBadRequest, "apply: apply or wait")
	}
	follow := cmp.Or(req.Follow, cellv1.FollowReleases)
	if follow != "hold" && follow != cellv1.FollowReleases && follow != cellv1.FollowCommits {
		return errorf(http.StatusBadRequest, "follow: releases, commits or hold")
	}
	in, err := gitInput(req.URL, req.Ref, req.Path)
	if err != nil {
		return err
	}
	last := cell.LastDeploy(app, deploys)
	if last != nil && last.Status.Stage == cellv1.DeployReady && last.Spec.Input.Kind == "git" && last.Spec.Input.Path == in.Path &&
		cell.GitRepo(last.Spec.Input.URL) == cell.GitRepo(in.URL) {
		return errorf(http.StatusConflict, "%[1]s comes from this repository already | So there is nothing to switch. | Choose on its page what it follows: releases or every change. | raw: setDeployUpdates on %[2]s", app.Name, last.Name)
	}
	refs, err := s.refs(ctx, in.URL)
	if err != nil {
		return unreadable("url", err)
	}
	if usesAccess(c) {
		if a := s.adaptsFound(ctx, in.URL); a != nil {
			return errorf(http.StatusConflict, "This is a changed copy of %s | Added as it is, it would miss the updates of the original. | Choose Your own changes on the app's page, so both stay together. | raw: setAdaptation", a.Project)
		}
	}
	var updates *cellv1.DeployUpdates
	switch follow {
	case cellv1.FollowReleases:
		tag, _ := newestRelease(refs)
		if tag == "" {
			return errorf(http.StatusBadRequest, "This project publishes no releases | There are no versions like v1.4.0. | Follow every change instead.")
		}
		in.Ref = cmp.Or(in.Ref, tag)
		updates = &cellv1.DeployUpdates{Follow: follow, Apply: req.Apply, Since: tag}
		if release(in.Ref) != "" {
			updates.Since = in.Ref
		}
	case cellv1.FollowCommits:
		if !isBranch(refs, in.Ref) {
			return errorf(http.StatusBadRequest, "%s never changes | It is one fixed version, so there is nothing to follow. | Name a branch, or follow the releases.", in.Ref)
		}
		updates = &cellv1.DeployUpdates{Follow: follow, Apply: req.Apply}
	}
	if resolveRef(refs, in.Ref) == "" && !commitID.MatchString(in.Ref) {
		return errorf(http.StatusBadRequest, "The repository has no version %s | It was renamed, or there is a typo. | Look at the repository for its name.", cmp.Or(in.Ref, "of its own yet"))
	}
	// The app's data is from the version it runs: an older one may not read
	// it, and the way back would be a restore.
	if v := release(in.Ref); v != "" && cell.NewerVersion(app.Spec.Version, strings.TrimPrefix(in.Ref, "v")) {
		return errorf(http.StatusConflict, "This version is older than the one that runs | %s runs %s, the repository offers %s. Its data may not open in an older version. | Take a newer release, or a branch.", app.Name, app.Spec.Version, in.Ref)
	}
	meta, start := metav1.ObjectMeta{GenerateName: "deploy-"}, &cellv1.DeployStart{By: c.Username, ByID: c.ID, At: metav1.NewTime(s.now()),
		Name: app.Name, Mode: "company", AppUID: string(app.UID)}
	if app.Spec.Owner != "" {
		start.Mode, start.Owner = "personal", app.Spec.Owner
	}
	if last != nil {
		if start, err = s.followUp(ctx, last, c.Username, c.ID); err != nil {
			return err
		}
		meta = metav1.ObjectMeta{Name: followName(last)}
	} else if other, err := s.deployHolding(ctx, app.Name, ""); err != nil {
		return err
	} else if other != "" {
		return nameInUse(other, app.Name)
	}
	start.Switch, start.ImageOnly, start.Port = cellv1.SwitchNow, false, 0
	return s.newDeploy(w, r, c, meta, cellv1.DeploySpec{Input: in, Start: start, Updates: updates})
}
