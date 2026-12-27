package controller

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/oci"
)

// installedApp says whether one of d's changes installed app: an app
// under the same name from elsewhere is not the deploy's to update.
func (r *DeployReconciler) installedApp(ctx context.Context, d *cellv1.Deploy, app *cellv1.App) (bool, error) {
	changes, err := r.changes(ctx, d)
	if err != nil {
		return false, err
	}
	for _, cr := range changes {
		if cr.Spec.Action == actionInstall && cr.Status.AppUID == string(app.UID) {
			return true, nil
		}
	}
	return false, nil
}

// changes lists d's changes past the cache: one recorded before a failed
// status write may not be in the cache yet, and a cancel must see it.
func (r *DeployReconciler) changes(ctx context.Context, d *cellv1.Deploy) ([]cellv1.ChangeRequest, error) {
	var list cellv1.ChangeRequestList
	if err := r.Reader.List(ctx, &list, client.MatchingLabels{cellv1.LabelDeploy: d.Name}); err != nil {
		return nil, err
	}
	return list.Items, nil
}

// follow follows the deploy's latest change, records a new manifest once
// that change ended, and hands a failure to the packer.
func (r *DeployReconciler) follow(ctx context.Context, d *cellv1.Deploy) (ctrl.Result, error) {
	// What the copy showed decides whether the update goes on (E-497).
	if d.Status.Stage == cellv1.DeployTry && d.Status.Change == "" && d.Status.Manifest != nil {
		return r.record(ctx, d, 0, d.Status.Manifest.Raw)
	}
	// Built once: the packer's task holds the deploy after the build, and so
	// does a manifest someone gave since.
	given := d.Status.Image != "" && d.Spec.Revision > d.Status.Revision
	if d.Status.Change == "" && builds(d) && d.Status.Task == "" && !given {
		return r.build(ctx, d)
	}
	var cr *cellv1.ChangeRequest
	if d.Status.Change != "" {
		// Past the cache: a change just recorded may not be in it yet.
		cr = &cellv1.ChangeRequest{}
		if err := r.Reader.Get(ctx, client.ObjectKey{Name: d.Status.Change}, cr); err != nil {
			if apierrors.IsNotFound(err) {
				return r.fail(d, "Change "+d.Status.Change+" is gone.")
			}
			return ctrl.Result{}, err
		}
	}
	if d.Spec.Revision > d.Status.Revision && (cr == nil || finished(cr.Status.Phase)) {
		if d.Spec.Manifest == nil {
			return r.fail(d, "Manifest "+fmt.Sprint(d.Spec.Revision)+" is empty.")
		}
		var spec cellv1.AppSpec
		if err := json.Unmarshal(d.Spec.Manifest.Raw, &spec); err != nil {
			return r.fail(d, "Manifest "+fmt.Sprint(d.Spec.Revision)+" does not read: "+err.Error())
		}
		// Never an image by tag alone: a registry that refuses the image
		// fails the deploy, one that does not answer is asked again.
		// ponytail: asked forever while it does not answer; the person can
		// cancel the deploy.
		if why, err := r.builtImage(ctx, d, &spec); err != nil || why != "" {
			if err != nil {
				return ctrl.Result{}, err
			}
			return r.fail(d, why)
		}
		if err := r.digest(ctx, d.Spec.Start.Name, &spec); err != nil {
			var p cell.PlaceError
			if errors.As(err, &p) {
				return r.fail(d, fmt.Sprintf("Manifest %d: %s", d.Spec.Revision, p.Why))
			}
			if r.awaitsImage(d, err) {
				r.to(d, d.Status.Stage, awaitsText(d))
				return ctrl.Result{RequeueAfter: imageWait}, nil
			}
			if d.Status.AwaitsImage != "" && errors.Is(err, oci.ErrPermanent) {
				return r.fail(d, missesText(d))
			}
			if errors.Is(err, oci.ErrPermanent) {
				return r.fail(d, fmt.Sprintf("A part of the app is not where it should be downloaded from. Details: image of manifest %d: %v", d.Spec.Revision, err))
			}
			r.to(d, d.Status.Stage, fmt.Sprintf("The place the app is downloaded from did not answer, so the platform asks again. Details: image of manifest %d: %v", d.Spec.Revision, err))
			return ctrl.Result{RequeueAfter: 20 * time.Second}, nil
		}
		d.Status.AwaitsImage = ""
		raw, err := json.Marshal(spec)
		if err != nil {
			return ctrl.Result{}, err
		}
		return r.record(ctx, d, d.Spec.Revision, raw)
	}
	if cr == nil {
		return r.packer(ctx, d, nil)
	}
	// The app a change put in place is the deploy's from then on, also one
	// that fails its check and stays for diagnosis: its page links here. A
	// repair that installs it again puts a new one in place.
	if cr.Status.AppliedAt != nil && d.Status.AppUID != cr.Status.AppUID {
		var app cellv1.App
		if err := r.Get(ctx, client.ObjectKey{Name: cr.Spec.App}, &app); client.IgnoreNotFound(err) != nil {
			return ctrl.Result{}, err
		} else if err == nil && string(app.UID) == cr.Status.AppUID {
			d.Status.AppUID = string(app.UID)
		}
	}
	switch cr.Status.Phase {
	case "", cellv1.RunPending:
		r.to(d, cellv1.DeployStartStage, "Change "+cr.Name+" waits to run: "+cmp.Or(cr.Status.Message, "it starts soon")+".")
	case cellv1.RunWaitingForApproval:
		// The person's one look (E-355): what the app gets, then Install.
		r.to(d, cellv1.DeployWaitingForApproval, "App "+cr.Spec.App+" is ready to install: look at what it gets, then install it.")
	case cellv1.RunRunning:
		if cr.Status.AppliedAt == nil {
			r.to(d, cellv1.DeployStartStage, "Change "+cr.Name+" "+does(cr)+" the app.")
			break
		}
		why, err := r.certWait(ctx, cr)
		if err != nil {
			return ctrl.Result{}, err
		}
		if why != "" {
			r.to(d, cellv1.DeployCheck, "The app runs; its address waits for its certificate: "+why+".")
		} else {
			r.to(d, cellv1.DeployCheck, "The app starts; the platform checks that it answers.")
		}
		// The app's state comes without an event of the change.
		return ctrl.Result{RequeueAfter: 20 * time.Second}, nil
	case cellv1.RunSucceeded:
		return r.ready(ctx, d, cr)
	case cellv1.RunRejected:
		return r.fail(d, "An admin rejected change "+cr.Name+": "+cr.Status.Message+".")
	case cellv1.RunFailed, cellv1.RunRolledBack:
		failure := fmt.Sprintf("Change %s: %s", cr.Name, cr.Status.Message)
		// One that failed before it touched the app (the app moved on, a
		// backup failed) is nothing a new manifest fixes.
		if cr.Status.Phase == cellv1.RunFailed && cr.Status.PreviousSpec == nil && cr.Status.AppliedAt == nil {
			return r.fail(d, failure+" Run the deploy again.")
		}
		if why := cell.SandboxStops.FindString(cr.Status.Message); why != "" {
			return r.fail(d, why+".")
		}
		// An install that stays in place and waits for its certificate alone
		// is no packer's: no manifest helps (E-477). It is done once the
		// app is healthy, as the app is then (failedInstall).
		if cr.Status.Phase == cellv1.RunFailed && cr.Spec.Action == actionInstall && d.Status.Task == "" {
			app, err := r.changedApp(ctx, cr)
			if err != nil {
				return ctrl.Result{}, err
			}
			if app != nil && appReadyAt(app, app.Generation) {
				return r.ready(ctx, d, cr)
			}
			if why := certWaitOf(app); why != "" {
				r.to(d, cellv1.DeployCheck, "The app runs; its address waits for its certificate: "+why+". The deploy is done by itself once it is there.")
				return ctrl.Result{RequeueAfter: time.Minute}, nil
			}
		}
		// The app gone or no longer waiting: the change's own words end it.
		if strings.Contains(cr.Status.Message, cell.CertNotYet) || strings.Contains(cr.Status.Message, cell.CertNotIssued) {
			return r.fail(d, cr.Status.Message)
		}
		if d.Status.Revision >= cellv1.MaxDeployRevisions {
			return r.fail(d, failure+" That was the last of five tries.")
		}
		if d.Status.Task == "" {
			// The packer's model reads it: its secrets stay back (E-103), and
			// setDeployManifest puts them back from this manifest.
			manifest := ""
			if d.Status.Manifest != nil {
				manifest = string(cell.WithholdJSON(d.Status.Manifest.Raw))
			}
			brief := fmt.Sprintf("Deploy %s: the platform installed app %s (%s) from what it found, and it does not run. %s Find out why from the app's state and logs (and the source's files with listDeployFiles, if it has any), then write a manifest that runs with setDeployManifest, or answer why it cannot run.\n\nThe manifest it installed:\n",
				d.Name, d.Spec.Start.Name, mode(d), failure)
			if err := r.openPacker(ctx, d, brief, manifest); err != nil {
				return ctrl.Result{}, err
			}
			r.to(d, cellv1.DeployBuild, failure+" The packer looks into it.")
			return ctrl.Result{RequeueAfter: packerWait}, nil
		}
		return r.packer(ctx, d, cr)
	}
	return ctrl.Result{}, nil
}

// ready makes the deploy ready once its app answers 2xx at its health path
// through its service (E-186); the change's health check takes any answer
// below 400, as for running apps.
func (r *DeployReconciler) ready(ctx context.Context, d *cellv1.Deploy, cr *cellv1.ChangeRequest) (ctrl.Result, error) {
	var app cellv1.App
	if err := r.Get(ctx, client.ObjectKey{Name: cr.Spec.App}, &app); err != nil {
		if apierrors.IsNotFound(err) {
			return r.fail(d, "App "+cr.Spec.App+" is gone.")
		}
		return ctrl.Result{}, err
	}
	if cr.Status.AppUID != "" && string(app.UID) != cr.Status.AppUID {
		return r.fail(d, "App "+app.Name+" was removed and installed anew while the platform checked it.")
	}
	if path, err := r.probe(ctx, &app); err != nil {
		if cr.Status.FinishedAt != nil && r.now().Sub(cr.Status.FinishedAt.Time) > answerPatience {
			return r.fail(d, "App "+app.Name+" runs, but "+path+" does not answer 2xx: "+err.Error()+". The app stays installed for diagnosis; remove it or set its health path.")
		}
		r.to(d, cellv1.DeployCheck, "The app runs; the platform waits for "+path+" to answer 2xx ("+err.Error()+").")
		return ctrl.Result{RequeueAfter: 10 * time.Second}, nil
	}
	d.Status.AppUID, d.Status.URL = string(app.UID), app.Status.URL
	// Its page changes what the app reads now, also a credential an earlier
	// manifest added and the update kept (E-199); an optional one may be
	// unset (E-444).
	d.Status.Credentials = asked(app.Spec.Needs.Credentials)
	if _, err := r.markSet(ctx, d); err != nil {
		return ctrl.Result{}, err
	}
	r.to(d, cellv1.DeployReady, "App "+app.Name+" runs.")
	return ctrl.Result{}, nil
}

// probe asks app's health path through its service for 2xx; the path it
// asked.
func (r *DeployReconciler) probe(ctx context.Context, app *cellv1.App) (string, error) {
	host := strings.TrimPrefix(app.Status.URL, "https://")
	path := cmp.Or(app.Spec.Health.Path, "/")
	url, err := serviceURL(app, map[string]any{
		"app":    map[string]any{"name": app.Name, "version": app.Spec.Version, "digest": versionDigest(app), "namespace": Namespace(app.Name)},
		"access": map[string]any{"host": host, "url": app.Status.URL},
	}, path)
	if err == nil && host == "" {
		err = errors.New("the app has no address yet")
	}
	if err == nil {
		if r.Answer != nil {
			err = r.Answer(ctx, url, host)
		} else {
			err = answers(ctx, url, host)
		}
	}
	return path, err
}

// answers asks url as host, following the app's redirects on its own host
// (at most 10). A 2xx answer counts, and so does a redirect to another
// host, such as the sign-in.
// ponytail: no cookies across redirects; an app that loops on a cookie
// check needs a health path.
func answers(ctx context.Context, url, host string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Host = host
	req.Header.Set("X-Forwarded-Proto", "https")
	req.Close = true // asked anew, as the health check of an install
	svc, elsewhere := req.URL.Host, false
	hc := &http.Client{CheckRedirect: func(next *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("more than 10 redirects")
		}
		if next.URL.Hostname() != host && next.URL.Host != svc {
			elsewhere = true
			return http.ErrUseLastResponse
		}
		next.URL.Scheme, next.URL.Host, next.Host = "http", svc, host
		return nil
	}}
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	if resp.StatusCode/100 == 2 || resp.StatusCode/100 == 3 && elsewhere {
		return nil
	}
	return fmt.Errorf("HTTP %d", resp.StatusCode)
}

// changedApp is the app cr put in place, nil when it is gone or another
// took its name.
func (r *DeployReconciler) changedApp(ctx context.Context, cr *cellv1.ChangeRequest) (*cellv1.App, error) {
	var app cellv1.App
	if err := r.Get(ctx, client.ObjectKey{Name: cr.Spec.App}, &app); err != nil {
		return nil, client.IgnoreNotFound(err)
	}
	if cr.Status.AppUID != "" && string(app.UID) != cr.Status.AppUID {
		return nil, nil
	}
	return &app, nil
}

// certWait is certWaitOf for the app cr put in place.
func (r *DeployReconciler) certWait(ctx context.Context, cr *cellv1.ChangeRequest) (string, error) {
	app, err := r.changedApp(ctx, cr)
	return certWaitOf(app), err
}

// certWaitOf says in plain words why app runs without a
// certificate for its address yet (E-477); "" when it waits for none.
func certWaitOf(app *cellv1.App) string {
	if app == nil {
		return ""
	}
	c := apimeta.FindStatusCondition(app.Status.Conditions, condReady)
	if c == nil || c.Status != metav1.ConditionFalse || c.Reason != reasonCertWaits && c.Reason != reasonCertPending {
		return ""
	}
	return strings.TrimPrefix(c.Message, certPrefix)
}
