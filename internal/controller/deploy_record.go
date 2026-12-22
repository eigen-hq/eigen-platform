package controller

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	jsonpatch "github.com/evanphx/json-patch/v5"
	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// record records revision rev of the deploy's manifest as a change: the
// install, or an update of the app an earlier revision installed. A
// personal deploy's start decided it (E-190); a company deploy's waits for
// an admin (E-194).
func (r *DeployReconciler) record(ctx context.Context, d *cellv1.Deploy, rev int32, raw []byte) (ctrl.Result, error) {
	st, onlyImage := d.Spec.Start, takesImage(d)
	var spec cellv1.AppSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		return r.fail(d, "The manifest does not read: "+err.Error())
	}
	// Only the API's copy makes a copy of an app (E-318).
	spec.CopyOf = nil
	if onlyImage {
		var app cellv1.App
		if err := r.Get(ctx, client.ObjectKey{Name: st.Name}, &app); err != nil {
			if apierrors.IsNotFound(err) {
				return r.fail(d, "App "+st.Name+" is gone.")
			}
			return ctrl.Result{}, err
		}
		spec = imageOnly(app.Spec, spec)
	}
	// The person's setup goes into the found manifest and the packer's,
	// not into one a person wrote by hand, and before the personal profile
	// (E-255).
	if by := d.Spec.ManifestBy; !onlyImage && (rev == 0 || by == nil || by.Kind != "Human") {
		// What the scan says for sure goes into the rules' manifest of a
		// build's install first, so the person sees and changes it (E-355).
		if rev == 0 && builds(d) && st.AppUID == "" {
			d.Status.Detected.Scan.Setup().Apply(&spec)
		}
		// A server for calls among the source's services: the cell's TURN
		// serves the calls, by rule, so no manifest of the packer drops it
		// (E-409); the packer wires the app's variables.
		if d.Status.Detected != nil && d.Status.Detected.Scan != nil && slices.Contains(d.Status.Detected.Scan.Needs, "turn") {
			on, err := cellTurn(ctx, r.Reader)
			if err != nil {
				return ctrl.Result{}, err
			}
			spec.Needs.Turn = spec.Needs.Turn || on
		}
		// A malware scanner among them: the cell's checks the app's uploads
		// (E-470); the packer wires the app's variables.
		if d.Status.Detected != nil && d.Status.Detected.Scan != nil && slices.Contains(d.Status.Detected.Scan.Needs, "malwareScan") {
			spec.Needs.MalwareScan = true
		}
		// LiveKit among them: the cell runs a call server of the app's own
		// instead (E-448), for company apps, whose ports may open.
		if d.Status.Detected != nil && d.Status.Detected.Scan != nil && slices.Contains(d.Status.Detected.Scan.Needs, "sfu") &&
			spec.Owner == "" && spec.Needs.SFU == nil {
			spec.Needs.SFU = &cellv1.SFU{}
		}
		st.Setup.Apply(&spec)
	}
	var left []string
	if !onlyImage {
		left = st.Settle(&spec)
	}
	// An own app runs images from outside the cell or its own build, never
	// another app's from the cell's registry: those hold the company's code
	// (E-500).
	if st.Owner != "" {
		names, err := imageNames(st.Name, &spec)
		if err != nil {
			return r.fail(d, "The manifest's image names do not render: "+err.Error())
		}
		for i := 0; i < len(names); i += 2 {
			repo := names[i]
			// Nodes pull the registry only by this name, through their
			// mirror: another spelling of it is pulled from nowhere.
			if repo = strings.ToLower(repo); strings.HasPrefix(repo, cell.AppRegistry+"/") && repo != cell.AppRegistry+"/apps/"+st.Name {
				return r.fail(d, "An own app runs images from outside the cell or its own build: "+repo+" is another app's.")
			}
		}
	}
	// An own app's copy of company data stays with it over a deploy that
	// updates it (E-493): only an admin's yes puts one in.
	if d := spec.Needs.Database; st.Owner != "" && d != nil && d.CopyOf == nil {
		var app cellv1.App
		if err := r.Get(ctx, client.ObjectKey{Name: st.Name}, &app); client.IgnoreNotFound(err) != nil {
			return ctrl.Result{}, err
		} else if err == nil {
			spec.Owner = st.Owner
			spec.KeepCopy(&app.Spec)
		}
	}
	// The port the start names goes into the first manifest: the found
	// one, or for a Compose file the packer's first.
	if !onlyImage && st.Port != 0 && (rev == 0 || rev == 1 && d.Status.Task != "") {
		spec.Access.Port = st.Port
	}
	if spec.Access.Port == 0 && st.AppUID != "" {
		// A new version that names no port, as an image without EXPOSE,
		// keeps the app's.
		var app cellv1.App
		if err := r.Get(ctx, client.ObjectKey{Name: st.Name}, &app); err != nil && !apierrors.IsNotFound(err) {
			return ctrl.Result{}, err
		} else if err == nil && string(app.UID) == st.AppUID {
			spec.Access.Port = app.Spec.Access.Port
		}
	}
	err := r.Create(ctx, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: st.Name}, Spec: spec}, client.DryRunAll)
	switch {
	case apierrors.IsInvalid(err), apierrors.IsBadRequest(err):
		return r.fail(d, "The manifest does not make an app: "+err.Error())
	case err != nil && !apierrors.IsAlreadyExists(err):
		return ctrl.Result{}, err
	}
	// What its images bring along comes before anything of it runs (E-463).
	// The catalog's are pinned and looked at when they get in: the checker
	// reads them once they run, without holding up the install.
	if d.Spec.Input.Kind != "catalog" {
		if wait, err := r.checkPackages(ctx, d, rev, images(st.Name, &spec)); err != nil || wait != "" {
			if err != nil {
				wait = "Checking the packages again: " + err.Error()
			}
			// The stage stays: from it the deploy comes back here.
			r.to(d, d.Status.Stage, wait)
			return ctrl.Result{RequeueAfter: 20 * time.Second}, nil
		}
		// Of these very images, also when a newer manifest came meanwhile.
		if open := d.Status.Malware.Open(d.Accepts()); len(open) > 0 {
			r.hold(d, open)
			return ctrl.Result{}, nil
		}
	}
	// What an own app reaches outside its walls is its owner's to allow
	// (E-491): asked once, before anything runs.
	if st.Owner != "" {
		var cur *cellv1.AppSpec
		if st.AppUID != "" || d.Status.AppUID != "" {
			var app cellv1.App
			if err := r.Get(ctx, client.ObjectKey{Name: st.Name}, &app); client.IgnoreNotFound(err) != nil {
				return ctrl.Result{}, err
			} else if err == nil && app.Spec.Owner == st.Owner {
				cur = &app.Spec
			}
		}
		if d.Status.Asks = d.Spec.Asks(&spec, cur); len(d.Status.Asks) > 0 {
			var texts []string
			for _, w := range d.Status.Asks {
				texts = append(texts, w.Text)
			}
			r.to(d, cellv1.DeployWaitingForYou, "App "+st.Name+" wants to reach "+cell.AndList(texts)+".")
			d.Status.Question = "It wants to reach " + cell.AndList(texts) + ". Allow it?"
			return ctrl.Result{}, nil
		}
	}
	// Credentials only the person knows come before the change (E-199).
	d.Status.Credentials = asked(spec.Needs.Credentials)
	if wait, err := r.askCredentials(ctx, d); err != nil || wait {
		return ctrl.Result{RequeueAfter: credentialsWait}, err
	}
	desired, err := json.Marshal(spec)
	if err != nil {
		return ctrl.Result{}, err
	}
	// What an update holds in one object of the cluster's store: the
	// manifest, its patch, the app's spec before it and the whole spec when
	// it writes one. Measured as the store writes it, where <, > and & take
	// six characters each.
	held := len(desired)
	cr := &cellv1.ChangeRequest{
		ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf("%s-r%d", d.Name, rev), Labels: map[string]string{cellv1.LabelDeploy: d.Name}},
		Spec: cellv1.ChangeRequestSpec{
			App: st.Name, Action: actionInstall, Patch: &apiextensionsv1.JSON{Raw: desired},
			Requester: cellv1.Requester{Kind: "Human", Name: st.By, ID: st.ByID},
			Reason:    fmt.Sprintf("Deploy %s (%s): %s", d.Name, d.Spec.Input.Kind, cmp.Or(d.Status.Summary, "install")),
			Risk:      "high",
			Approval:  cellv1.Approval{Required: true},
		},
	}
	if d.Spec.Input.Kind == "catalog" && st.Setup == nil {
		cr.Spec.Risk = "low"
	}
	if by := d.Spec.ManifestBy; rev > 0 && by != nil && by.Kind == "Human" {
		cr.Spec.Requester = *by
		cr.Spec.Reason = fmt.Sprintf("Deploy %s: manifest %d by %s", d.Name, rev, by.Name)
	} else if rev > 0 {
		// The packer's manifest: the packer proposes it in its task, which
		// hears how it went (E-109).
		var t cellv1.Task
		if err := r.Reader.Get(ctx, client.ObjectKey{Name: d.Status.Task}, &t); err != nil {
			if apierrors.IsNotFound(err) {
				return r.fail(d, "The packer's task is gone.")
			}
			return ctrl.Result{}, err
		}
		agent, _, ok := cell.AgentOf(t.Status.Assignee)
		if !ok {
			return r.fail(d, "Manifest "+fmt.Sprint(rev)+" came from no agent's task.")
		}
		cr.Spec.Requester = cellv1.Requester{Kind: "Agent", Name: agent}
		cr.Spec.Task = t.Name
		cr.Spec.Reason = fmt.Sprintf("Deploy %s: manifest %d by the packer", d.Name, rev)
	}
	if len(left) > 0 {
		cr.Spec.Reason += ". As an app of one person it goes without " + cell.AndList(left)
	}
	// A change recorded before the deploy's status write failed stands: it
	// may have created the app already, so it comes before the app.
	var have cellv1.ChangeRequest
	err = r.Reader.Get(ctx, client.ObjectKeyFromObject(cr), &have)
	switch {
	case err == nil:
		if have.Labels[cellv1.LabelDeploy] != d.Name || have.Spec.App != st.Name {
			return r.fail(d, "Change "+have.Name+" belongs to another deploy.")
		}
		return r.recorded(d, &have, rev, &spec, desired)
	case !apierrors.IsNotFound(err):
		return ctrl.Result{}, err
	}
	// The ports the app holds after the change, and before it.
	newAccess, oldAccess := spec.Access, cellv1.Access{}
	// What of the app's data stays larger than the source asks.
	var kept []string
	var app cellv1.App
	err = r.Get(ctx, client.ObjectKey{Name: st.Name}, &app)
	switch {
	case apierrors.IsNotFound(err) && st.AppUID != "":
		return r.fail(d, "App "+st.Name+" is gone: run the deploy again to install it.")
	case apierrors.IsNotFound(err):
		// An install starts only where it fits (E-360).
		if why, err := r.room(ctx, st.Name, &spec); err != nil || why != "" {
			if err != nil {
				return ctrl.Result{}, err
			}
			return r.fail(d, why)
		}
	case err != nil:
		return ctrl.Result{}, err
	default:
		ours, err := r.installedApp(ctx, d, &app)
		if err != nil {
			return ctrl.Result{}, err
		}
		if !ours && (st.AppUID == "" || st.AppUID != string(app.UID)) {
			return r.fail(d, "App "+st.Name+" exists already, and this deploy did not install it.")
		}
		if app.Spec.Owner != st.Owner {
			return r.fail(d, "App "+st.Name+" belongs to "+cmp.Or(app.Spec.Owner, "the company")+" now.")
		}
		live, err := json.Marshal(app.Spec)
		if err != nil {
			return ctrl.Result{}, err
		}
		oldAccess = app.Spec.Access
		from := live
		again := st.AppUID != ""
		if again && !onlyImage {
			// Run again: only what changed since the manifest last put in
			// place, d's own or the app's last deploy's, so what people set
			// on the app since stays (E-195).
			base, err := r.base(ctx, d)
			if err == nil && st.Switch == cellv1.SwitchNow {
				base, err = r.switchBase(ctx, &app, base, desired)
			}
			if err != nil {
				return ctrl.Result{}, err
			}
			if base == nil {
				return r.fail(d, "No earlier deploy of app "+st.Name+" put it in place to compare with: change the app itself, or remove it and deploy again.")
			}
			from = base
		} else if app.Spec.Guarded() {
			// The live app's setup guard is the operator's, never in a
			// manifest: a repair keeps it until an admin marks the setup
			// done (E-420).
			guardNew(&spec)
			if desired, err = json.Marshal(spec); err != nil {
				return ctrl.Result{}, err
			}
		}
		// A port people opened on the app by hand stays theirs when the
		// source now brings one of its name or number: both would clash.
		// One the source had before is the source's to change.
		var was cellv1.AppSpec
		if err := json.Unmarshal(from, &was); err != nil {
			return ctrl.Result{}, err
		}
		clashes := func(ports []cellv1.Port, p cellv1.Port) bool {
			return slices.ContainsFunc(ports, func(h cellv1.Port) bool { return h.Name == p.Name || portKey(h) == portKey(p) })
		}
		opens := slices.DeleteFunc(slices.Clone(spec.Access.Ports), func(p cellv1.Port) bool {
			return clashes(oldAccess.Ports, p) && !clashes(was.Access.Ports, p)
		})
		if len(opens) != len(spec.Access.Ports) {
			spec.Access.Ports = opens
			newAccess = spec.Access
			if desired, err = json.Marshal(spec); err != nil {
				return ctrl.Result{}, err
			}
		}
		patch, err := jsonpatch.CreateMergePatch(from, desired)
		if err != nil {
			return ctrl.Result{}, err
		}
		if again && string(patch) == "{}" {
			return r.unchanged(ctx, d, "Nothing changed.", desired)
		}
		if again {
			merge := keepEdits
			if st.Switch == cellv1.SwitchNow {
				merge = switchEdits
			}
			merged, why, err := merge(from, live, desired)
			if err != nil {
				return ctrl.Result{}, err
			}
			if why == "" {
				merged, kept, why, err = keepData(merged, &app.Spec, st.Switch)
				if err != nil {
					return ctrl.Result{}, err
				}
			}
			if why != "" {
				return r.fail(d, "App "+st.Name+": "+why+". Change the app itself, or remove it and deploy again.")
			}
			// The merge can make what neither side had, so the cluster
			// checks it before anyone approves.
			check := app.DeepCopy()
			check.Spec = cellv1.AppSpec{}
			if err := json.Unmarshal(merged, &check.Spec); err != nil {
				return ctrl.Result{}, err
			}
			if err := r.Update(ctx, check, client.DryRunAll); apierrors.IsInvalid(err) || apierrors.IsBadRequest(err) {
				return r.fail(d, "App "+st.Name+" with its changes and the new source does not make an app: "+err.Error())
			} else if err != nil {
				return ctrl.Result{}, err
			}
			newAccess = check.Spec.Access
			if patch, err = jsonpatch.CreateMergePatch(live, merged); err != nil {
				return ctrl.Result{}, err
			}
			// A merge patch removes what it sets to null: an update with a
			// null the source sets writes the whole spec.
			got, err := jsonpatch.MergePatch(live, patch)
			if err != nil {
				return ctrl.Result{}, err
			}
			if !sameJSON(got, merged) {
				cr.Spec.Replace = &apiextensionsv1.JSON{Raw: merged}
				held += len(merged)
			}
			if string(patch) == "{}" {
				return r.unchanged(ctx, d, "The app has these changes already.", desired)
			}
		}
		cr.Spec.Action, cr.Spec.Patch.Raw = actionUpdate, patch
		held += len(live) + len(patch)
		cr.Spec.Manifest = &apiextensionsv1.JSON{Raw: desired}
		cr.Spec.Approval.AppUID = string(app.UID)
		// The patch is against the app as it is now: the change fails when
		// the app changed before it runs, as while it waits for an admin.
		cr.Annotations = map[string]string{cellv1.AnnotationAppGeneration: strconv.FormatInt(app.Generation, 10), cellv1.AnnotationAppUID: string(app.UID)}
	}
	// An install holds the manifest once, which detection and the API read
	// at most 1 MiB of; an update holds it with the app as it is and more.
	const maxHeld = 1 << 20
	if held > maxHeld && cr.Spec.Action == actionUpdate {
		return r.fail(d, fmt.Sprintf("The update is larger than %d MiB as the cluster stores it, where each <, > and & takes six characters: the manifest, the app as it is and the patch, together.", maxHeld>>20))
	}
	// The deploy then holds the manifest too: one that would not fit fails
	// before its change exists, which could run without it.
	after := d.DeepCopy()
	after.Status.Manifest = &apiextensionsv1.JSON{Raw: desired}
	if b, err := json.Marshal(after); err != nil {
		return ctrl.Result{}, err
	} else if len(b) > maxHeld {
		return r.fail(d, fmt.Sprintf("The deploy with its manifest is larger than %d MiB: make the manifest smaller.", maxHeld>>20))
	}
	// Another person's manifest for a personal deploy (an admin's), and
	// outbound ports or a grown volume (E-381, E-383), wait for an admin.
	if st.Mode == "personal" && (cr.Spec.Requester.Kind != "Human" || cr.Spec.Requester.Name == st.By) && cr.Spec.ForAdmin(&app) == "" {
		cr.Spec.Approval = cellv1.Approval{Required: true, Decision: "Approved", By: cellv1.PolicyPersonal,
			At: ptr(metav1.NewTime(r.now())), AppUID: cr.Spec.Approval.AppUID}
	}
	// A company app's new build applies itself when a person ran it again,
	// or the app or the cell says so (sourceApplies); anything more waits
	// for an admin.
	if st.Mode == "company" && cr.Spec.Action == actionUpdate && cr.Spec.BuildOnly(&app) == "" {
		if ok, err := sourceApplies(ctx, r, d); err != nil {
			return ctrl.Result{}, err
		} else if ok {
			cr.Spec.Approval = cellv1.Approval{Required: true, Decision: "Approved", By: cellv1.PolicySource,
				At: ptr(metav1.NewTime(r.now())), AppUID: cr.Spec.Approval.AppUID}
		}
	}
	// A subdomain or own domain another app serves fails here rather than
	// after the approval, on the access the change writes, as the API
	// refuses it for an app's own change (E-228, E-330).
	var apps cellv1.AppList
	if err := r.List(ctx, &apps); err != nil {
		return ctrl.Result{}, err
	}
	domains := newAccess.Domains()
	for _, a := range apps.Items {
		if a.Name == st.Name {
			continue
		}
		for _, sub := range a.Spec.Access.Subdomains() {
			if slices.Contains(newAccess.Subdomains(), sub) {
				return r.fail(d, fmt.Sprintf("Subdomain %s is taken by app %s.", sub, a.Name))
			}
		}
		for _, dom := range a.Spec.Access.Domains() {
			if slices.Contains(domains, dom) {
				return r.fail(d, fmt.Sprintf("Domain %s is taken by app %s.", dom, a.Name))
			}
		}
	}
	if st.Switch == cellv1.SwitchNow && cr.Spec.Action == actionUpdate {
		cr.Spec.Reason = switchReason(d, onlyImage)
	}
	if len(kept) > 0 {
		cr.Spec.Reason += " Keeps " + cell.AndList(kept) + "."
	}
	cr.Spec.Reason += portsNote(st.Name, oldAccess, newAccess)
	if app.Spec.Needs.SFU == nil && spec.Needs.SFU != nil {
		cr.Spec.Reason += " Starts a call server for the app, with a TCP and a UDP port on the cell's address."
	}
	if d.Spec.Adapts != nil && cr.Spec.Action == actionUpdate {
		if res, wait, err := r.try(ctx, d, &app, cr, desired); err != nil || wait {
			return res, err
		}
		if rev == 0 && d.Status.Fit != nil {
			cr.Spec.Reason = adaptedReason(d)
		}
	}
	if err := r.Create(ctx, cr); err != nil && !apierrors.IsAlreadyExists(err) {
		if apierrors.IsInvalid(err) || apierrors.IsForbidden(err) || apierrors.IsRequestEntityTooLargeError(err) {
			return r.fail(d, "The platform refused the change: "+err.Error())
		}
		return ctrl.Result{}, err
	}
	return r.recorded(d, cr, rev, &spec, desired)
}

// recorded notes change cr of revision rev in the deploy's status.
func (r *DeployReconciler) recorded(d *cellv1.Deploy, cr *cellv1.ChangeRequest, rev int32, spec *cellv1.AppSpec, desired []byte) (ctrl.Result, error) {
	d.Status.Change, d.Status.Revision, d.Status.App = cr.Name, rev, cr.Spec.App
	if cr.Spec.Action == actionInstall && cr.Spec.Patch != nil {
		d.Status.Manifest = &apiextensionsv1.JSON{Raw: cr.Spec.Patch.Raw}
	} else {
		d.Status.Manifest = &apiextensionsv1.JSON{Raw: desired}
	}
	d.Status.Image = imageOf(spec)
	r.to(d, cellv1.DeployStartStage, "Change "+cr.Name+" "+does(cr)+" the app.")
	return ctrl.Result{}, nil
}

func compose(d *cellv1.Deploy) bool {
	return d.Status.Detected != nil && d.Status.Detected.Kind == "compose"
}

// asked is the deploy status entry for each credential of cs, unset until
// markSet reads the store; nil for none.
func asked(cs []cellv1.Credential) []cellv1.DeployCredential {
	var out []cellv1.DeployCredential
	for _, c := range cs {
		out = append(out, cellv1.DeployCredential{Name: c.Name, Description: c.Description, Optional: c.Optional})
	}
	return out
}

// does is what change cr of a deploy does to its app.
func does(cr *cellv1.ChangeRequest) string {
	if cr.Spec.Action == actionUpdate {
		return "updates"
	}
	return "installs"
}

// sameCommit says whether d, run again, fetched the commit the deploy it
// follows made the app of: nothing to build, and the app stays. Only when
// that one ended with its first change (the rules', or the packer's first
// manifest of a build), the packer's for a Compose file, or none: a fix
// after the first change may have put an older manifest back, and the
// rules' change of the commit then still has to run.
func (r *DeployReconciler) sameCommit(ctx context.Context, d *cellv1.Deploy) (bool, error) {
	st, src := d.Spec.Start, d.Status.Source
	if st.Follows == "" || st.AppUID == "" || src == nil || src.Commit == "" {
		return false, nil
	}
	var f cellv1.Deploy
	if err := r.Get(ctx, client.ObjectKey{Name: st.Follows}, &f); err != nil {
		return false, client.IgnoreNotFound(err)
	}
	if f.Status.Stage != cellv1.DeployReady || f.Status.Source == nil || f.Status.Source.Commit != src.Commit || !sameFit(d, &f) {
		return false, nil
	}
	if f.Status.Change != "" {
		// Its last change must be the one in place: a packer's manifest that
		// changed nothing after a rolled-back change leaves Change on that one.
		cr, first, err := r.inPlace(ctx, &f, st.AppUID)
		if err != nil || cr == nil || cr.Name != f.Status.Change {
			return false, err
		}
		if !compose(&f) && (first == nil || cr.Name != first.Name) {
			return false, nil
		}
	}
	// The image the commit built must still be in the cell's registry: a
	// lost one, or a registry that does not answer, builds again. d carries
	// it on, so the next run checks it as well.
	if builds(d) {
		if f.Status.Image == "" {
			return false, nil
		}
		if _, err := r.resolve(ctx, f.Status.Image); err != nil {
			return false, nil
		}
	}
	d.Status.Image = f.Status.Image
	return true, nil
}

// unchanged ends d run again with nothing to change: its app runs what it
// would install.
// Given desired, the manifest the app has, d holds it for the next run to
// compare with; else d names on what it compared with.
func (r *DeployReconciler) unchanged(ctx context.Context, d *cellv1.Deploy, why string, desired []byte) (ctrl.Result, error) {
	st := d.Spec.Start
	name := st.Name
	var app cellv1.App
	if err := r.Get(ctx, client.ObjectKey{Name: name}, &app); err != nil {
		if apierrors.IsNotFound(err) {
			return r.fail(d, "App "+name+" is gone: run the deploy again to install it.")
		}
		return ctrl.Result{}, err
	}
	if st.AppUID != "" && string(app.UID) != st.AppUID {
		return r.fail(d, "App "+name+" is not the one deploy "+st.Follows+" made.")
	}
	// As an install would, it ends with the app healthy: one that failed
	// its check fails it, one that starts or changes still is waited for.
	if !appReadyAt(&app, app.Generation) {
		if app.Status.Phase == cellv1.PhaseNeedsAttention {
			return r.fail(d, "App "+name+" runs what this deploy installs, but it is not healthy: fix the app, or remove it and deploy again.")
		}
		return ctrl.Result{RequeueAfter: 10 * time.Second}, nil
	}
	// It has run healthy already: one that does not answer 2xx now, as a
	// deploy's check asks, fails it at once.
	if path, err := r.probe(ctx, &app); err != nil {
		return r.fail(d, "App "+name+" runs what this deploy installs, but "+path+" does not answer 2xx: "+err.Error()+". Fix the app or set its health path, then run the deploy again.")
	}
	// It takes the app's credentials as an install would, so its page can
	// enter them anew.
	d.Status.Credentials = asked(app.Spec.Needs.Credentials)
	if wait, err := r.askCredentials(ctx, d); err != nil || wait {
		return ctrl.Result{RequeueAfter: credentialsWait}, err
	}
	if desired != nil {
		d.Status.Manifest, d.Status.From = &apiextensionsv1.JSON{Raw: desired}, &cellv1.DeployBase{Deploy: d.Name}
	}
	d.Status.App, d.Status.AppUID, d.Status.URL = name, string(app.UID), app.Status.URL
	r.to(d, cellv1.DeployReady, why+" App "+name+" stays as it is.")
	return ctrl.Result{}, nil
}

// cellTurn says whether the cell runs the TURN server apps share (E-252):
// only a cell with an address of its own does.
func cellTurn(ctx context.Context, c client.Reader) (bool, error) {
	cfg, err := cell.LoadConfig(ctx, c)
	if err != nil || cfg.PublicAddress == "" {
		return false, err
	}
	err = c.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.TurnSecret}, &corev1.Secret{})
	if apierrors.IsNotFound(err) {
		return false, nil
	}
	return err == nil, err
}
