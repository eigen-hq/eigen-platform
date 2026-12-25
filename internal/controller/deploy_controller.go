package controller

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/oci"
)

// DeployReconciler carries a deploy from what a person dropped in the box
// to a running app (E-186). It reads the input and says what it found;
// once a person starts it, it records the install as a change, decided by
// policy for a personal deploy (E-190, E-196). A change that fails goes to
// the packer (E-187), whose manifests become the next revisions; the
// deploy follows each change to Ready or Failed.
type DeployReconciler struct {
	client.Client
	// Reader reads tasks and the cell config, which the manager does not
	// cache.
	Reader client.Reader
	// Resolve asks a registry about an image; nil: oci.Resolver over
	// public addresses only.
	Resolve func(context.Context, string) (*oci.Image, error)
	// Answer asks a new app's health path at url as host; nil: answers.
	Answer func(ctx context.Context, url, host string) error
	// Builder fetches and builds sources; nil: deploys from Git and
	// uploads fail (E-188).
	Builder *Builder
	// Logs reads the log of a copy that does not run (E-497); nil: none.
	Logs Logs
	Now  func() time.Time
}

const (
	// maxDeployHistory is how many stage changes a deploy keeps.
	maxDeployHistory = 50
	// registryPatience is how long a registry may fail before the deploy
	// does.
	registryPatience = 5 * time.Minute
	// imagePatience is how long a run of a release waits for its image:
	// the tag comes first, and what it starts builds the image (E-637).
	imagePatience = time.Hour
	imageWait     = time.Minute
	// packerWait is how often a deploy looks at its packer's task, which
	// it does not watch.
	packerWait = 15 * time.Second
	// answerPatience is how long a new app may take to answer 2xx after
	// its change ended (E-186).
	answerPatience = 3 * time.Minute
)

func (r *DeployReconciler) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

func (r *DeployReconciler) resolve(ctx context.Context, ref string) (*oci.Image, error) {
	if r.Resolve != nil {
		return r.Resolve(ctx, ref)
	}
	res := &oci.Resolver{}
	if r.Builder != nil && r.Builder.Registry != nil {
		// An image the cell built is read where nodes pull it from.
		res.Mirrors = map[string]string{appRegistry: cmp.Or(r.Builder.Registry.URL, oci.RegistryURL)}
	}
	return res.Resolve(ctx, ref)
}

func (r *DeployReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var d cellv1.Deploy
	if err := r.Get(ctx, req.NamespacedName, &d); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	before := d.Status.DeepCopy()
	d.Status.NeedsMemory = 0
	res, err := r.step(ctx, &d)
	if errors.Is(err, errCutOff) {
		res, err = r.fail(&d, "It was stopped three times before it was done: this machine is short of memory, or it went off. Nothing is lost. Pause an app nobody needs right now or give the cell a larger machine, then deploy it again.")
	}
	if err == nil {
		res = r.waits(&d, res)
	}
	if err != nil || equality.Semantic.DeepEqual(before, &d.Status) {
		return res, err
	}
	if !ended(before.Stage) && ended(d.Status.Stage) {
		if err := r.dropCredentials(ctx, &d); err != nil {
			return ctrl.Result{}, err
		}
		if err := r.endTrial(ctx, &d); err != nil {
			return ctrl.Result{}, err
		}
	}
	err = r.Status().Update(ctx, &d)
	if apierrors.IsRequestEntityTooLargeError(err) {
		// What the deploy holds does not fit in one object, as with the
		// packer's manifest and the one to install both near the limit: it
		// fails instead of trying again forever.
		d.Status = *before
		r.to(&d, cellv1.DeployFailed, "This app describes itself in too many words. The cell cannot keep a description that long. Make it shorter.")
		err = r.Status().Update(ctx, &d)
	}
	return res, err
}

func ended(s string) bool {
	return s == cellv1.DeployFailed || s == cellv1.DeployCancelled
}

// dropCredentials removes what people entered for a deploy that ends
// without its change (failed, rejected or cancelled): an install's whole
// store, so a later app of the name does not get it; for an update each
// value its app does not read, unless another deploy of the app is under way.
func (r *DeployReconciler) dropCredentials(ctx context.Context, d *cellv1.Deploy) error {
	st := d.Spec.Start
	if st == nil {
		return nil
	}
	store := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.CredentialsNamespace, Name: cell.CredentialStore(st.Name, st.Owner)}}
	// Another deploy of the app under way, as one adjusted (E-355), keeps
	// what was entered.
	var all cellv1.DeployList
	if err := r.List(ctx, &all); err != nil {
		return err
	}
	for _, e := range all.Items {
		if o := e.Spec.Start; o != nil && e.Name != d.Name && o.Name == st.Name && o.Owner == st.Owner && !e.Spec.Cancelled && e.Status.Stage != cellv1.DeployReady && !ended(e.Status.Stage) {
			return nil
		}
	}
	var app cellv1.App
	err := r.Get(ctx, client.ObjectKey{Name: st.Name}, &app)
	if apierrors.IsNotFound(err) && st.AppUID == "" {
		return client.IgnoreNotFound(r.Delete(ctx, store))
	}
	if err != nil || app.Spec.Owner != st.Owner {
		return client.IgnoreNotFound(err)
	}
	if err := r.Get(ctx, client.ObjectKeyFromObject(store), store); err != nil {
		return client.IgnoreNotFound(err)
	}
	n := len(store.Data)
	for k := range store.Data {
		if !slices.ContainsFunc(app.Spec.Needs.Credentials, func(c cellv1.Credential) bool { return c.Name == k }) {
			delete(store.Data, k)
		}
	}
	if len(store.Data) == n {
		return nil
	}
	return r.Update(ctx, store)
}

func (r *DeployReconciler) step(ctx context.Context, d *cellv1.Deploy) (ctrl.Result, error) {
	switch d.Status.Stage {
	case cellv1.DeployReady, cellv1.DeployFailed, cellv1.DeployCancelled:
		return ctrl.Result{}, nil
	}
	// A deploy run again takes what to compare with from the one before
	// while that one's changes are as they ended, before its own run.
	if st := d.Spec.Start; st != nil && st.AppUID != "" && d.Status.From == nil {
		from, err := r.from(ctx, d)
		if err != nil {
			return ctrl.Result{}, err
		}
		d.Status.From = from
	}
	// A deploy runs for the account that started it (E-234): one that
	// names none ends as a cancelled one does.
	if st := d.Spec.Start; d.Spec.Cancelled || st != nil && st.ByID == "" {
		res, err := r.cancel(ctx, d)
		if err == nil && !d.Spec.Cancelled && d.Status.Stage == cellv1.DeployCancelled {
			r.to(d, cellv1.DeployCancelled, "Deploy "+d.Name+" names no account it runs for: start it again.")
		}
		return res, err
	}
	// Nothing is built or runs while the check has a find nobody accepted
	// (E-463); what the person started goes on from there after.
	if s := d.Status.Stage; s != "" && s != cellv1.DeployQueued && s != cellv1.DeployReading {
		if open := openFinds(d); len(open) > 0 {
			if d.Spec.Start != nil {
				r.hold(d, open)
			}
			res, _, err := r.replace(ctx, d)
			return res, err
		}
		if d.Status.Task == replaceTask(d) {
			d.Status.Task = "" // not the packer's
		}
		if at := d.Status.HeldAt; at != "" {
			why := "The packages it brings are fine now: it goes on."
			if m := d.Spec.Malware; m != nil {
				why = m.By + " let it go on: " + m.Reason
			}
			r.to(d, at, why)
		}
	}
	switch d.Status.Stage {
	case "", cellv1.DeployQueued, cellv1.DeployReading:
		return r.read(ctx, d)
	case cellv1.DeployUnderstood:
		if d.Spec.Start == nil {
			return ctrl.Result{}, nil
		}
		return r.start(ctx, d)
	}
	// A manifest given while it waits names what it waits for, so a name
	// corrected is no longer asked for; one that does not read fails later.
	if d.Status.Stage == cellv1.DeployWaitingForYou && d.Spec.Revision > d.Status.Revision && d.Spec.Manifest != nil {
		var spec cellv1.AppSpec
		if json.Unmarshal(d.Spec.Manifest.Raw, &spec) == nil {
			d.Status.Credentials = asked(spec.Needs.Credentials)
		}
	}
	if d.Status.Stage == cellv1.DeployWaitingForYou && len(d.Status.Asks) > 0 {
		if slices.ContainsFunc(d.Status.Asks, func(w cellv1.Wish) bool {
			return !slices.Contains(d.Spec.Answers.Allowed, w.Key) && !slices.Contains(d.Spec.Answers.Refused, w.Key)
		}) {
			return ctrl.Result{}, nil
		}
		// Decided: the step that asked goes on.
		d.Status.Asks = nil
		if d.Spec.Revision <= d.Status.Revision {
			r.to(d, cellv1.DeployUnderstood, "You decided what it reaches: the platform records the install.")
			return r.start(ctx, d)
		}
		r.to(d, cellv1.DeployStartStage, "You decided what it reaches: the platform records the manifest.")
	}
	if d.Status.Stage == cellv1.DeployWaitingForYou && slices.ContainsFunc(d.Status.Credentials, func(c cellv1.DeployCredential) bool { return !c.Set }) {
		// Waiting for credentials: their store alone, not the pipeline
		// again, until all are there; then the step that asked for them.
		// A run again whose app is removed or replaced meanwhile ends, so it
		// does not wait forever nor hold the name.
		if st := d.Spec.Start; st.AppUID != "" {
			var app cellv1.App
			if err := r.Get(ctx, client.ObjectKey{Name: st.Name}, &app); client.IgnoreNotFound(err) != nil {
				return ctrl.Result{}, err
			} else if err != nil || string(app.UID) != st.AppUID {
				return r.fail(d, "App "+st.Name+" is removed or replaced: deploy it again.")
			}
		}
		if wait, err := r.askCredentials(ctx, d); err != nil || wait {
			return ctrl.Result{RequeueAfter: credentialsWait}, err
		}
		if d.Spec.Revision <= d.Status.Revision {
			r.to(d, cellv1.DeployUnderstood, "Credentials entered: the platform records the install.")
			return r.start(ctx, d)
		}
		r.to(d, cellv1.DeployStartStage, "Credentials entered: the platform records the manifest.")
	}
	return r.follow(ctx, d)
}

// credentialsWait is how often a deploy looks for credentials it waits for.
const credentialsWait = 5 * time.Second

// askCredentials marks which of the deploy's credentials their store holds
// (E-199) and asks the person for the rest; it says whether one is missing.
// An optional one is never waited for (E-444).
func (r *DeployReconciler) askCredentials(ctx context.Context, d *cellv1.Deploy) (bool, error) {
	missing, err := r.markSet(ctx, d)
	if err != nil || len(missing) == 0 {
		return false, err
	}
	r.to(d, cellv1.DeployWaitingForYou, "App "+d.Spec.Start.Name+" needs credentials only you know.")
	d.Status.Question = "Enter the credentials app " + d.Spec.Start.Name + " needs: " + strings.Join(missing, ", ") + "."
	return true, nil
}

// markSet marks which of the deploy's credentials their store holds and
// returns the names of the required ones it lacks.
func (r *DeployReconciler) markSet(ctx context.Context, d *cellv1.Deploy) ([]string, error) {
	if len(d.Status.Credentials) == 0 {
		return nil, nil
	}
	var store corev1.Secret
	err := r.Get(ctx, client.ObjectKey{Namespace: cell.CredentialsNamespace, Name: cell.CredentialStore(d.Spec.Start.Name, d.Spec.Start.Owner)}, &store)
	if client.IgnoreNotFound(err) != nil {
		return nil, err
	}
	var missing []string
	for i := range d.Status.Credentials {
		c := &d.Status.Credentials[i]
		c.Set = len(store.Data[c.Name]) > 0
		if !c.Set && !c.Optional {
			missing = append(missing, c.Name)
		}
	}
	return missing, nil
}

// to moves d to a stage with one sentence; a new stage goes in the history.
func (r *DeployReconciler) to(d *cellv1.Deploy, stage, summary string) {
	if d.Status.Stage != stage {
		d.Status.History = append(d.Status.History, cellv1.DeployEvent{Stage: stage, At: metav1.NewTime(r.now()), Note: summary})
		if n := len(d.Status.History); n > maxDeployHistory {
			d.Status.History = d.Status.History[n-maxDeployHistory:]
		}
	}
	if stage != cellv1.DeployWaitingForYou {
		d.Status.Question, d.Status.HeldAt = "", ""
	}
	d.Status.Stage, d.Status.Summary = stage, summary
}

func (r *DeployReconciler) fail(d *cellv1.Deploy, summary string) (ctrl.Result, error) {
	r.to(d, cellv1.DeployFailed, summary)
	return ctrl.Result{}, nil
}

// cancel takes back the deploy's changes that did not start; a running
// one ends first.
func (r *DeployReconciler) cancel(ctx context.Context, d *cellv1.Deploy) (ctrl.Result, error) {
	changes, err := r.changes(ctx, d)
	if err != nil {
		return ctrl.Result{}, err
	}
	for i := range changes {
		cr := &changes[i]
		switch cr.Status.Phase {
		case "", cellv1.RunPending, cellv1.RunWaitingForApproval:
			uid, rv := cr.UID, cr.ResourceVersion
			if err := r.Delete(ctx, cr, client.Preconditions{UID: &uid, ResourceVersion: &rv}); client.IgnoreNotFound(err) != nil {
				return ctrl.Result{}, err
			}
		case cellv1.RunRunning:
			r.to(d, d.Status.Stage, "Cancelling: change "+cr.Name+" ends first.")
			return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
		}
	}
	if err := r.stopPacker(ctx, d); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.stopJobs(ctx, d); err != nil {
		return ctrl.Result{}, err
	}
	for _, cr := range changes {
		if cr.Spec.Action == actionInstall && cr.Status.AppliedAt != nil && finished(cr.Status.Phase) {
			// The app it installed stays the deploy's, while it is that one.
			var app cellv1.App
			if err := r.Get(ctx, client.ObjectKey{Name: cr.Spec.App}, &app); client.IgnoreNotFound(err) != nil {
				return ctrl.Result{}, err
			} else if err == nil && cr.Status.AppUID != "" && string(app.UID) == cr.Status.AppUID {
				d.Status.AppUID = cr.Status.AppUID
			}
			r.to(d, cellv1.DeployCancelled, "Cancelled after change "+cr.Name+" installed app "+cr.Spec.App+": it stays installed; remove it if it is not wanted.")
			return ctrl.Result{}, nil
		}
	}
	for _, cr := range changes {
		if cr.Spec.Action == actionUpdate && cr.Status.Phase == cellv1.RunSucceeded {
			r.to(d, cellv1.DeployCancelled, "Cancelled after change "+cr.Name+" updated app "+cr.Spec.App+": the new version stays.")
			return ctrl.Result{}, nil
		}
	}
	r.to(d, cellv1.DeployCancelled, "Cancelled.")
	return ctrl.Result{}, nil
}

func (r *DeployReconciler) SetupWithManager(mgr ctrl.Manager) error {
	toDeploy := handler.EnqueueRequestsFromMapFunc(func(_ context.Context, o client.Object) []reconcile.Request {
		if name := o.GetLabels()[cellv1.LabelDeploy]; name != "" {
			return []reconcile.Request{{NamespacedName: client.ObjectKey{Name: name}}}
		}
		return nil
	})
	return ctrl.NewControllerManagedBy(mgr).
		Named("deploy").
		For(&cellv1.Deploy{}).
		Watches(&cellv1.ChangeRequest{}, toDeploy).
		Watches(&batchv1.Job{}, toDeploy).
		Complete(r)
}
