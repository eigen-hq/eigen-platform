package controller

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/oci"
)

// start runs what the person started: the packer for a Compose file, the
// install of the found manifest otherwise.
func (r *DeployReconciler) start(ctx context.Context, d *cellv1.Deploy) (ctrl.Result, error) {
	if same, err := r.sameCommit(ctx, d); err != nil || same && d.Spec.Start.Switch != cellv1.SwitchNow {
		if err != nil {
			return ctrl.Result{}, err
		}
		return r.unchanged(ctx, d, "Commit "+d.Status.Source.Commit[:min(12, len(d.Status.Source.Commit))]+" runs already.", nil)
	}
	if builds(d) {
		return r.build(ctx, d)
	}
	if d.Spec.Adapts != nil {
		return r.fail(d, "The cell finds nothing to build in your copy, so your changes would not reach the app: it needs a Dockerfile, or the files of a language the cell builds. "+stays(d))
	}
	if d.Spec.Start.Switch != "" && takesImage(d) {
		return r.fail(d, "The cell finds nothing in this repository it can run "+d.Spec.Start.Name+" from: it needs a "+manifestFile+" or a Dockerfile, or the files of a language the cell builds. "+stays(d))
	}
	// The packer takes a Compose file, and a source rules could not place.
	unknown := d.Status.Detected != nil && d.Status.Detected.Kind == "unknown"
	if !compose(d) && !unknown {
		if d.Status.Manifest == nil {
			return r.fail(d, "Nothing to install.")
		}
		// A published image goes by the packer first when an agent runs
		// (E-355): it knows what the image needs that its config does not
		// say. Without one the rules' manifest installs, as before.
		if d.Spec.Input.Kind == "image" && d.Spec.Start.AppUID == "" {
			if ok, err := r.agentRuns(ctx); err != nil {
				return ctrl.Result{}, err
			} else if ok {
				return r.packImage(ctx, d)
			}
		}
		return r.recordFound(ctx, d)
	}
	if ok, err := r.agentRuns(ctx); err != nil || !ok {
		if err != nil {
			return ctrl.Result{}, err
		}
		// Nothing done so far is lost: it goes on from here (E-1870).
		d.Status.AwaitsAI = true
		r.to(d, d.Status.Stage, "An agent finds out how this runs, and it needs an AI for that. As soon as an admin connects one, this goes on by itself.")
		return ctrl.Result{RequeueAfter: 20 * time.Second}, nil
	}
	d.Status.AwaitsAI = false
	text, found := "", "the source of the scan below: rules found no "+manifestFile+", Compose file, Dockerfile or app the builder knows. Find how the app runs from its files, a published image its README or registry names for example, or answer why it cannot run"
	if compose(d) {
		var err error
		if text, err = r.detectedText(ctx, d); err != nil {
			r.to(d, d.Status.Stage, "Reading the Compose file again: "+err.Error())
			return ctrl.Result{RequeueAfter: 20 * time.Second}, nil
		}
		found = "the Compose file below"
		if d.Status.Source != nil {
			found = "the Compose file " + d.Status.Detected.Path + " below; images it builds need the platform's builder, so prefer published images"
		}
	}
	brief, err := packerBrief(d, found)
	if err != nil {
		return ctrl.Result{}, err
	}
	// The packer's model reads no secret's value in the file (E-103): it
	// declares one as a credential the person enters.
	text = cell.WithholdText(text)
	if err := r.openPacker(ctx, d, brief, text); err != nil {
		return ctrl.Result{}, err
	}
	r.to(d, cellv1.DeployBuild, "The packer turns the source into an app.")
	return ctrl.Result{RequeueAfter: packerWait}, nil
}

// recordFound records the manifest the rules found, named for the start.
func (r *DeployReconciler) recordFound(ctx context.Context, d *cellv1.Deploy) (ctrl.Result, error) {
	raw, why, err := r.named(ctx, d)
	switch {
	case why != "":
		return r.fail(d, why)
	case errors.Is(err, oci.ErrPermanent):
		return r.fail(d, "An image does not resolve under the name "+d.Spec.Start.Name+": "+err.Error())
	case err != nil:
		r.to(d, d.Status.Stage, "Asking the registry again for an image under the name "+d.Spec.Start.Name+": "+err.Error())
		return ctrl.Result{RequeueAfter: 20 * time.Second}, nil
	}
	return r.record(ctx, d, 0, raw)
}

// packImage opens the packer for a published image (E-355): it adds what
// the image needs to the rules' manifest, or answers that it knows nothing
// to add, and the rules' manifest installs.
func (r *DeployReconciler) packImage(ctx context.Context, d *cellv1.Deploy) (ctrl.Result, error) {
	found := "image " + d.Status.Image + ". The rules made the manifest below from its config (version, port, platforms) and put it behind the cell's login. You cannot read the image's files: from what you know of this image and its documentation, add only what you are sure it needs to run, such as its database, cache or bucket wired into the variables it reads, its storage, the settings it must have, its secrets, and sign-in with cell accounts when it supports OpenID Connect. Keep source.image as it is. When you know nothing to add, answer so, and the platform installs the rules' manifest"
	if d.Spec.Start.Port == 0 && d.Status.Detected.Port == 0 {
		found += ". The image names no port: set access.port to the one its web interface listens on, from its documentation; without it the app does not install"
	}
	brief, err := packerBrief(d, found)
	if err != nil {
		return ctrl.Result{}, err
	}
	if err := r.openPacker(ctx, d, brief, "The rules' manifest:\n"+string(cell.WithholdJSON(d.Status.Manifest.Raw))); err != nil {
		return ctrl.Result{}, err
	}
	r.to(d, cellv1.DeployBuild, "The packer reads what the image needs.")
	return ctrl.Result{RequeueAfter: packerWait}, nil
}

// packerBrief tells the packer what it packages for d: what was found,
// the scan of the source (E-316) and the setup the person chose (E-255).
func packerBrief(d *cellv1.Deploy, found string) (string, error) {
	brief := fmt.Sprintf("Deploy %s: package app %s (%s) from %s. Write the manifest with setDeployManifest; the platform installs it and tells you how it went. Read the deploy with getDeploy.\n\n",
		d.Name, d.Spec.Start.Name, mode(d), found)
	if d.Spec.Start.AppUID != "" {
		brief += "The app runs already, from an earlier version of these files: read it with getApp, keep what it sets and change what the files change.\n\n"
	}
	if src := d.Status.Source; src != nil {
		brief += fmt.Sprintf("Read the files of source %s with listDeployFiles: its README, example settings and Compose files first.\n\n", src.Artifact)
	}
	if scan := d.Status.Detected.Scan; scan != nil {
		js, err := json.Marshal(scan)
		if err != nil {
			return "", err
		}
		brief += "The platform's scan of the source: files that say how the app runs, Compose services, the variables the source names with a class each, and what it needs. The classes are guesses by name: confirm them in the files. " + cell.WithholdText(string(js)) + "\n\n"
	}
	if set := d.Spec.Start.Setup; set != nil {
		chosen, err := json.Marshal(set)
		if err != nil {
			return "", err
		}
		brief += "The person chose this setup when they started it. The platform applies it to the manifest you write: a block switched on gets its need and its variable unless your manifest sets that variable, a block switched off loses both, and the ports, names, storage, settings and secrets are added or removed. Wire everything else the app reads as usual: " + cell.WithholdText(string(chosen)) + "\n\n"
	}
	return brief, nil
}

func mode(d *cellv1.Deploy) string {
	if d.Spec.Start.Mode == "personal" {
		return "a personal app of " + d.Spec.Start.Owner
	}
	return "a company app"
}

// openPacker opens the packer's task for d: brief, then what it works on
// if the task holds both. Only what the deploy holds (its text, its
// manifest) is ever too long, and getDeploy returns it; detection fails a
// longer fetched Compose file.
func (r *DeployReconciler) openPacker(ctx context.Context, d *cellv1.Deploy, brief, input string) error {
	// The person's words on a run again or a start come first, whatever the
	// packer is called for: a first manifest or the repair of a failed
	// install (E-411, E-414).
	if note := d.Spec.Start.Note; note != "" {
		said := "The person tells you what they want; it comes first: "
		if d.Spec.Start.Follows != "" {
			said = "The person ran deploy " + d.Spec.Start.Follows + " again and tells you what to do differently this time; it comes first: "
		}
		brief = said + cell.WithholdText(note) + "\n\n" + brief
	}
	if len(brief)+len(input) > maxPackerInput {
		input = "(Too long to quote here: read it with listDeployFiles, or with getDeploy for a pasted file.)"
	}
	t := &cellv1.Task{
		ObjectMeta: metav1.ObjectMeta{Name: packerTask(d), Labels: map[string]string{cellv1.LabelDeploy: d.Name}},
		Spec: cellv1.TaskSpec{Kind: "package", App: d.Spec.Start.Name, Input: brief + input,
			Requester: cellv1.Requester{Kind: "Human", Name: d.Spec.Start.By, ID: d.Spec.Start.ByID}},
	}
	if err := r.Create(ctx, t); err != nil && !apierrors.IsAlreadyExists(err) {
		return err
	}
	d.Status.Task = t.Name
	return nil
}

// packer follows the packer's task while it writes the next manifest: a
// question goes to the person, an end without a manifest fails the
// deploy. The task's news of cr (E-109) comes first.
func (r *DeployReconciler) packer(ctx context.Context, d *cellv1.Deploy, cr *cellv1.ChangeRequest) (ctrl.Result, error) {
	var t cellv1.Task
	if err := r.Reader.Get(ctx, client.ObjectKey{Name: d.Status.Task}, &t); err != nil {
		if apierrors.IsNotFound(err) {
			return r.fail(d, "The packer's task is gone.")
		}
		return ctrl.Result{}, err
	}
	news := cr != nil && cr.Status.FollowedBy == followTask && cr.Status.Answered == ""
	// An image starts without the packer (E-355), so it does not wait with it
	// for an AI provider (E-1055), unless its person wrote to it or only the
	// packer may know its port.
	waits := t.Status.Phase == cellv1.RunPending && t.Status.Waits != nil
	if waits && cr == nil && d.Spec.Input.Kind == "image" && d.Spec.Revision == 0 && len(t.Status.Queued) == 0 && (d.Spec.Start.Port != 0 || d.Status.Detected.Port != 0) {
		now := metav1.NewTime(r.now())
		t.Status.Result = cell.Failure{What: "The app starts without me", Why: "I would have had to wait for " + cell.WaitsFor[t.Status.Waits.Reason], State: "It installs by what its image says of itself"}.String()
		t.Status.Phase, t.Status.FinishedAt, t.Status.Waits = cellv1.RunFailed, &now, nil
		if err := r.Status().Update(ctx, &t); err != nil {
			return ctrl.Result{}, err
		}
		return r.recordFound(ctx, d)
	}
	switch t.Status.Phase {
	case cellv1.RunWaitingForInput:
		r.to(d, cellv1.DeployWaitingForYou, "The packer asks you something.")
		d.Status.Question = t.Status.Result
		return ctrl.Result{RequeueAfter: packerWait}, nil
	case cellv1.RunSucceeded, cellv1.RunFailed, cellv1.RunCompleted:
		// An image the packer added nothing to installs as the rules
		// found it (E-355).
		if !news && cr == nil && d.Spec.Input.Kind == "image" && d.Spec.Revision == 0 {
			if d.Spec.Start.Port == 0 && d.Status.Detected.Port == 0 {
				return r.fail(d, "Nobody found the port image "+d.Status.Image+" listens on. Deploy it again and give the port: its documentation names it, often 80, 3000 or 8080.")
			}
			return r.recordFound(ctx, d)
		}
		if !news {
			// The change's own failure says what went wrong; the packer's
			// words only that it found no fix.
			if cr != nil && (cr.Status.Phase == cellv1.RunFailed || cr.Status.Phase == cellv1.RunRolledBack) {
				return r.fail(d, cr.Status.Message+" The packer found no way to fix it: "+firstLine(t.Status.Result))
			}
			return r.fail(d, "The packer found no way to make it run: "+firstLine(t.Status.Result))
		}
	}
	summary := "The packer works on it."
	if cr != nil {
		summary = "The last try did not work: the packer is on the next one."
	}
	if waits {
		summary = "The packer waits for " + cell.WaitsFor[t.Status.Waits.Reason] + ". It goes on by itself where it was."
	}
	r.to(d, cellv1.DeployBuild, summary)
	return ctrl.Result{RequeueAfter: packerWait}, nil
}

// packerTask names d's packer task; one per deploy.
func packerTask(d *cellv1.Deploy) string { return d.Name + "-package" }

// stopPacker stops the packer's task of a cancelled deploy, as stopTask
// stops a task, if it still waits or runs. It finds the task by its name,
// since one opened before a failed status write is not recorded.
func (r *DeployReconciler) stopPacker(ctx context.Context, d *cellv1.Deploy) error {
	var t cellv1.Task
	if err := r.Reader.Get(ctx, client.ObjectKey{Name: packerTask(d)}, &t); err != nil {
		return client.IgnoreNotFound(err)
	}
	if t.Labels[cellv1.LabelDeploy] != d.Name {
		return nil
	}
	switch t.Status.Phase {
	case "", cellv1.RunPending, cellv1.RunRunning, cellv1.RunWaitingForInput:
	default:
		return nil
	}
	by := cmp.Or(d.Spec.CancelledBy, "the operator")
	now := metav1.NewTime(r.now())
	t.Status.Phase, t.Status.FinishedAt, t.Status.Answer = cellv1.RunFailed, &now, nil
	t.Status.Result = "Stopped by " + by + ": deploy " + d.Name + " was cancelled."
	t.Status.Stopped = &cellv1.TaskStop{By: by, At: now}
	return r.Status().Update(ctx, &t)
}
