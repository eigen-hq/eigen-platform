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

// recordPass is one look at a deploy whose manifest is there: what it takes to
// record the change that puts the app in place.
type recordPass struct {
	*DeployReconciler
	d         *cellv1.Deploy
	st        *cellv1.DeployStart
	rev       int32
	raw       []byte
	onlyImage bool // the source brings the image alone

	// spec is the manifest as it goes in, desired the same as JSON; left
	// names what an own app goes without.
	spec    *cellv1.AppSpec
	desired []byte
	left    []string

	// The change, and what the cluster's store holds of it in one object.
	cr   *cellv1.ChangeRequest
	held int

	// The app as it is, empty before an install; its ports before and after
	// the change; what of its data stays larger than the source asks.
	app                  cellv1.App
	oldAccess, newAccess cellv1.Access
	kept                 []string
	// An update: the app as it is, what the manifest is compared to and
	// what it changes. again: a person ran the deploy again.
	live, from, patch []byte
	again             bool
}

// record records revision rev of the deploy's manifest as a change: the
// install, or an update of the app an earlier revision installed. A
// personal deploy's start decided it (E-190); a company deploy's waits for
// an admin (E-194).
func (r *DeployReconciler) record(ctx context.Context, d *cellv1.Deploy, rev int32, raw []byte) (ctrl.Result, error) {
	p := &recordPass{DeployReconciler: r, d: d, st: d.Spec.Start, rev: rev, raw: raw, onlyImage: takesImage(d), spec: &cellv1.AppSpec{}}
	return steps(ctx, p.read, p.setUp, p.ownApp, p.port, p.valid, p.packages, p.asks, p.propose, p.requester, p.recordedBefore, p.compare, p.fits, p.approve, p.free, p.create)
}

// read takes the manifest as it came; an update of the image alone keeps the
// app's own.
func (p *recordPass) read(ctx context.Context) (ctrl.Result, error) {
	if err := json.Unmarshal(p.raw, p.spec); err != nil {
		return p.fail(p.d, "How the app is set up cannot be read. Details: "+err.Error())
	}
	// Only the API's copy makes a copy of an app (E-318).
	p.spec.CopyOf = nil
	if p.onlyImage {
		var app cellv1.App
		if err := p.Get(ctx, client.ObjectKey{Name: p.st.Name}, &app); err != nil {
			if apierrors.IsNotFound(err) {
				return p.fail(p.d, "App "+p.st.Name+" is gone.")
			}
			return ctrl.Result{}, err
		}
		*p.spec = imageOnly(app.Spec, *p.spec)
	}
	return ctrl.Result{}, errNext
}

// setUp puts into the manifest what the scan says for sure and what the person
// set up, and settles it for the one it is for.
func (p *recordPass) setUp(ctx context.Context) (ctrl.Result, error) {
	// The person's setup goes into the found manifest and the packer's,
	// not into one a person wrote by hand, and before the personal profile
	// (E-255).
	if by := p.d.Spec.ManifestBy; !p.onlyImage && (p.rev == 0 || by == nil || by.Kind != "Human") {
		var needs []string
		if p.d.Status.Detected != nil && p.d.Status.Detected.Scan != nil {
			needs = p.d.Status.Detected.Scan.Needs
		}
		// What the scan says for sure goes into the rules' manifest of a
		// build's install first, so the person sees and changes it (E-355).
		if p.rev == 0 && builds(p.d) && p.st.AppUID == "" {
			p.d.Status.Detected.Scan.Setup().Apply(p.spec)
		}
		// A server for calls among the source's services: the cell's TURN
		// serves the calls, by rule, so no manifest of the packer drops it
		// (E-409); the packer wires the app's variables.
		if slices.Contains(needs, "turn") {
			on, err := cellTurn(ctx, p.Reader)
			if err != nil {
				return ctrl.Result{}, err
			}
			p.spec.Needs.Turn = p.spec.Needs.Turn || on
		}
		// A malware scanner among them: the cell's checks the app's uploads
		// (E-470); the packer wires the app's variables.
		if slices.Contains(needs, "malwareScan") {
			p.spec.Needs.MalwareScan = true
		}
		// LiveKit among them: the cell runs a call server of the app's own
		// instead (E-448), for company apps, whose ports may open.
		if slices.Contains(needs, "sfu") && p.spec.Owner == "" && p.spec.Needs.SFU == nil {
			p.spec.Needs.SFU = &cellv1.SFU{}
		}
		p.st.Setup.Apply(p.spec)
	}
	if !p.onlyImage {
		p.left = p.st.Settle(p.spec)
	}
	return ctrl.Result{}, errNext
}

// ownApp keeps an own app to its own images, and to the company data it holds.
func (p *recordPass) ownApp(ctx context.Context) (ctrl.Result, error) {
	// An own app runs images from outside the cell or its own build, never
	// another app's from the cell's registry: those hold the company's code
	// (E-500).
	if p.st.Owner != "" {
		names, err := imageNames(p.st.Name, p.spec)
		if err != nil {
			return p.fail(p.d, "The names of the app's images cannot be read. Details: "+err.Error())
		}
		for i := 0; i < len(names); i += 2 {
			repo := names[i]
			// Nodes pull the registry only by this name, through their
			// mirror: another spelling of it is pulled from nowhere.
			if repo = strings.ToLower(repo); strings.HasPrefix(repo, cell.AppRegistry+"/") && repo != cell.AppRegistry+"/apps/"+p.st.Name {
				return p.fail(p.d, "An own app runs images from outside the cell or its own build: "+repo+" is another app's.")
			}
		}
	}
	// An own app's copy of company data stays with it over a deploy that
	// updates it (E-493): only an admin's yes puts one in.
	if db := p.spec.Needs.Database; p.st.Owner != "" && db != nil && db.CopyOf == nil {
		var app cellv1.App
		if err := p.Get(ctx, client.ObjectKey{Name: p.st.Name}, &app); client.IgnoreNotFound(err) != nil {
			return ctrl.Result{}, err
		} else if err == nil {
			p.spec.Owner = p.st.Owner
			p.spec.KeepCopy(&app.Spec)
		}
	}
	return ctrl.Result{}, errNext
}

// port settles which port the app answers on.
func (p *recordPass) port(ctx context.Context) (ctrl.Result, error) {
	// The port the start names goes into the first manifest: the found
	// one, or for a Compose file the packer's first.
	if !p.onlyImage && p.st.Port != 0 && (p.rev == 0 || p.rev == 1 && p.d.Status.Task != "") {
		p.spec.Access.Port = p.st.Port
	}
	if p.spec.Access.Port == 0 && p.st.AppUID != "" {
		// A new version that names no port, as an image without EXPOSE,
		// keeps the app's.
		var app cellv1.App
		if err := p.Get(ctx, client.ObjectKey{Name: p.st.Name}, &app); err != nil && !apierrors.IsNotFound(err) {
			return ctrl.Result{}, err
		} else if err == nil && string(app.UID) == p.st.AppUID {
			p.spec.Access.Port = app.Spec.Access.Port
		}
	}
	return ctrl.Result{}, errNext
}

// valid asks the cluster whether the manifest makes an app.
func (p *recordPass) valid(ctx context.Context) (ctrl.Result, error) {
	err := p.Create(ctx, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: p.st.Name}, Spec: *p.spec}, client.DryRunAll)
	switch {
	case apierrors.IsInvalid(err), apierrors.IsBadRequest(err):
		return p.fail(p.d, "What the app is set up with does not fit together. Details: "+err.Error())
	case err != nil && !apierrors.IsAlreadyExists(err):
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, errNext
}

// packages looks at what the app's images bring along.
func (p *recordPass) packages(ctx context.Context) (ctrl.Result, error) {
	// What its images bring along comes before anything of it runs (E-463).
	// The catalog's are pinned and looked at when they get in: the checker
	// reads them once they run, without holding up the install.
	if p.d.Spec.Input.Kind != "catalog" {
		if wait, err := p.checkPackages(ctx, p.d, p.rev, images(p.st.Name, p.spec)); err != nil || wait != "" {
			if err != nil {
				wait = "Checking the packages again: " + err.Error()
			}
			// The stage stays: from it the deploy comes back here.
			p.to(p.d, p.d.Status.Stage, wait)
			return ctrl.Result{RequeueAfter: 20 * time.Second}, nil
		}
		// Of these very images, also when a newer manifest came meanwhile.
		if open := p.d.Status.Malware.Open(p.d.Accepts()); len(open) > 0 {
			p.hold(p.d, open)
			return ctrl.Result{}, nil
		}
	}
	return ctrl.Result{}, errNext
}

// asks asks the owner of an own app for what it reaches outside.
func (p *recordPass) asks(ctx context.Context) (ctrl.Result, error) {
	// What an own app reaches outside its walls is its owner's to allow
	// (E-491): asked once, before anything runs.
	if p.st.Owner != "" {
		var cur *cellv1.AppSpec
		if p.st.AppUID != "" || p.d.Status.AppUID != "" {
			var app cellv1.App
			if err := p.Get(ctx, client.ObjectKey{Name: p.st.Name}, &app); client.IgnoreNotFound(err) != nil {
				return ctrl.Result{}, err
			} else if err == nil && app.Spec.Owner == p.st.Owner {
				cur = &app.Spec
			}
		}
		if p.d.Status.Asks = p.d.Spec.Asks(p.spec, cur); len(p.d.Status.Asks) > 0 {
			var texts []string
			for _, w := range p.d.Status.Asks {
				texts = append(texts, w.Text)
			}
			p.to(p.d, cellv1.DeployWaitingForYou, "App "+p.st.Name+" wants to reach "+cell.AndList(texts)+".")
			p.d.Status.Question = "It wants to reach " + cell.AndList(texts) + ". Allow it?"
			return ctrl.Result{}, nil
		}
	}
	return ctrl.Result{}, errNext
}

// propose drafts the change that puts the manifest in place, once the person
// entered the credentials it needs.
func (p *recordPass) propose(ctx context.Context) (ctrl.Result, error) {
	// Credentials only the person knows come before the change (E-199).
	p.d.Status.Credentials = asked(p.spec.Needs.Credentials)
	if wait, err := p.askCredentials(ctx, p.d); err != nil || wait {
		return ctrl.Result{RequeueAfter: credentialsWait}, err
	}
	var err error
	if p.desired, err = json.Marshal(p.spec); err != nil {
		return ctrl.Result{}, err
	}
	// What an update holds in one object of the cluster's store: the
	// manifest, its patch, the app's spec before it and the whole spec when
	// it writes one. Measured as the store writes it, where <, > and & take
	// six characters each.
	p.held = len(p.desired)
	p.cr = &cellv1.ChangeRequest{
		ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf("%s-r%d", p.d.Name, p.rev), Labels: map[string]string{cellv1.LabelDeploy: p.d.Name}},
		Spec: cellv1.ChangeRequestSpec{
			App: p.st.Name, Action: actionInstall, Patch: &apiextensionsv1.JSON{Raw: p.desired},
			Requester: cellv1.Requester{Kind: "Human", Name: p.st.By, ID: p.st.ByID},
			Reason:    cmp.Or(p.d.Status.Summary, "Asked for under Installs"),
			Risk:      "high",
			Approval:  cellv1.Approval{Required: true},
		},
	}
	if p.d.Spec.Input.Kind == "catalog" && p.st.Setup == nil {
		p.cr.Spec.Risk = "low"
	}
	return ctrl.Result{}, errNext
}

// requester names who wrote the manifest: the person or the packer.
func (p *recordPass) requester(ctx context.Context) (ctrl.Result, error) {
	if by := p.d.Spec.ManifestBy; p.rev > 0 && by != nil && by.Kind == "Human" {
		p.cr.Spec.Requester = *by
		p.cr.Spec.Reason = fmt.Sprintf("Set up the way %s wrote it, version %d", by.Name, p.rev)
	} else if p.rev > 0 {
		// The packer's manifest: the packer proposes it in its task, which
		// hears how it went (E-109).
		var t cellv1.Task
		if err := p.Reader.Get(ctx, client.ObjectKey{Name: p.d.Status.Task}, &t); err != nil {
			if apierrors.IsNotFound(err) {
				return p.fail(p.d, "The packer's task is gone.")
			}
			return ctrl.Result{}, err
		}
		agent, _, ok := cell.AgentOf(t.Status.Assignee)
		if !ok {
			return p.fail(p.d, "Manifest "+fmt.Sprint(p.rev)+" came from no agent's task.")
		}
		p.cr.Spec.Requester = cellv1.Requester{Kind: "Agent", Name: agent}
		p.cr.Spec.Task = t.Name
		p.cr.Spec.Reason = fmt.Sprintf("Set up the way the packer agent worked it out, version %d", p.rev)
	}
	if len(p.left) > 0 {
		p.cr.Spec.Reason += ". As an app of one person it goes without " + cell.AndList(p.left)
	}
	return ctrl.Result{}, errNext
}

// recordedBefore goes on with a change an earlier pass made.
func (p *recordPass) recordedBefore(ctx context.Context) (ctrl.Result, error) {
	// A change recorded before the deploy's status write failed stands: it
	// may have created the app already, so it comes before the app.
	var have cellv1.ChangeRequest
	err := p.Reader.Get(ctx, client.ObjectKeyFromObject(p.cr), &have)
	switch {
	case err == nil:
		if have.Labels[cellv1.LabelDeploy] != p.d.Name || have.Spec.App != p.st.Name {
			return p.fail(p.d, "Change "+have.Name+" belongs to another deploy.")
		}
		return p.recorded(p.d, &have, p.rev, p.spec, p.desired)
	case !apierrors.IsNotFound(err):
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, errNext
}

// compare drafts an install, or an update of the app as it is now.
func (p *recordPass) compare(ctx context.Context) (ctrl.Result, error) {
	p.newAccess = p.spec.Access
	err := p.Get(ctx, client.ObjectKey{Name: p.st.Name}, &p.app)
	switch {
	case apierrors.IsNotFound(err) && p.st.AppUID != "":
		return p.fail(p.d, "App "+p.st.Name+" is gone: run the deploy again to install it.")
	case apierrors.IsNotFound(err):
		// An install starts only where it fits (E-360).
		if why, err := p.room(ctx, p.st.Name, p.spec); err != nil || why != "" {
			if err != nil {
				return ctrl.Result{}, err
			}
			return p.fail(p.d, why)
		}
	case err != nil:
		return ctrl.Result{}, err
	default:
		return steps(ctx, p.installed, p.comparedTo, p.keepPorts, p.difference, p.merge, p.draftUpdate)
	}
	return ctrl.Result{}, errNext
}

// installed checks that the app there is the one this deploy may update.
func (p *recordPass) installed(ctx context.Context) (ctrl.Result, error) {
	ours, err := p.installedApp(ctx, p.d, &p.app)
	if err != nil {
		return ctrl.Result{}, err
	}
	if !ours && (p.st.AppUID == "" || p.st.AppUID != string(p.app.UID)) {
		return p.fail(p.d, "App "+p.st.Name+" exists already, and this deploy did not install it.")
	}
	if p.app.Spec.Owner != p.st.Owner {
		return p.fail(p.d, "App "+p.st.Name+" belongs to "+cmp.Or(p.app.Spec.Owner, "the company")+" now.")
	}
	if p.live, err = json.Marshal(p.app.Spec); err != nil {
		return ctrl.Result{}, err
	}
	p.oldAccess = p.app.Spec.Access
	return ctrl.Result{}, errNext
}

// comparedTo finds what the manifest is compared to: the app as it is, or on a
// second run the manifest last put in place.
func (p *recordPass) comparedTo(ctx context.Context) (ctrl.Result, error) {
	p.from, p.again = p.live, p.st.AppUID != ""
	var err error
	if p.again && !p.onlyImage {
		// Run again: only what changed since the manifest last put in
		// place, d's own or the app's last deploy's, so what people set
		// on the app since stays (E-195).
		base, err := p.base(ctx, p.d)
		if err == nil && p.st.Switch == cellv1.SwitchNow {
			base, err = p.switchBase(ctx, &p.app, base, p.desired)
		}
		if err != nil {
			return ctrl.Result{}, err
		}
		if base == nil {
			return p.fail(p.d, "No earlier deploy of app "+p.st.Name+" put it in place to compare with: change the app itself, or remove it and deploy again.")
		}
		// The app holds its schema's defaults, and a manifest seldom names
		// them: a port without its protocol is no other port than one with
		// TCP that someone set by hand (E-1249).
		if p.from, err = p.filled(ctx, base); err != nil {
			return ctrl.Result{}, err
		}
		if p.desired, err = p.filled(ctx, p.desired); err != nil {
			return ctrl.Result{}, err
		}
	} else if p.app.Spec.Guarded() {
		// The live app's setup guard is the operator's, never in a
		// manifest: a repair keeps it until an admin marks the setup
		// done (E-420).
		guardNew(p.spec)
		if p.desired, err = json.Marshal(p.spec); err != nil {
			return ctrl.Result{}, err
		}
	}
	return ctrl.Result{}, errNext
}

// filled is the manifest as the cluster would keep it, with the schema's
// defaults. One the cluster does not take stays as it is: whoever puts it in
// place hears why.
func (r *DeployReconciler) filled(ctx context.Context, manifest []byte) ([]byte, error) {
	app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{GenerateName: "as-kept-"}}
	if err := json.Unmarshal(manifest, &app.Spec); err != nil {
		return manifest, nil
	}
	if err := r.Create(ctx, app, client.DryRunAll); apierrors.IsInvalid(err) || apierrors.IsBadRequest(err) || apierrors.IsForbidden(err) {
		return manifest, nil
	} else if err != nil {
		return nil, err
	}
	return json.Marshal(app.Spec)
}

// keepPorts leaves the ports people opened on the app by hand.
func (p *recordPass) keepPorts(ctx context.Context) (ctrl.Result, error) {
	// A port people opened on the app by hand stays theirs when the
	// source now brings one of its name or number: both would clash.
	// One the source had before is the source's to change.
	var was cellv1.AppSpec
	if err := json.Unmarshal(p.from, &was); err != nil {
		return ctrl.Result{}, err
	}
	clashes := func(ports []cellv1.Port, p cellv1.Port) bool {
		return slices.ContainsFunc(ports, func(h cellv1.Port) bool { return h.Name == p.Name || portKey(h) == portKey(p) })
	}
	opens := slices.DeleteFunc(slices.Clone(p.spec.Access.Ports), func(port cellv1.Port) bool {
		return clashes(p.oldAccess.Ports, port) && !clashes(was.Access.Ports, port)
	})
	if len(opens) != len(p.spec.Access.Ports) {
		p.spec.Access.Ports = opens
		p.newAccess = p.spec.Access
		var err error
		if p.desired, err = json.Marshal(p.spec); err != nil {
			return ctrl.Result{}, err
		}
	}
	return ctrl.Result{}, errNext
}

// difference is what the manifest changes.
func (p *recordPass) difference(ctx context.Context) (ctrl.Result, error) {
	var err error
	p.patch, err = jsonpatch.CreateMergePatch(p.from, p.desired)
	if err != nil {
		return ctrl.Result{}, err
	}
	if p.again && string(p.patch) == "{}" {
		return p.unchanged(ctx, p.d, "Nothing changed.", p.desired)
	}
	return ctrl.Result{}, errNext
}

// merge puts what the manifest changes into the app as people set it since.
func (p *recordPass) merge(ctx context.Context) (ctrl.Result, error) {
	if !p.again {
		return ctrl.Result{}, errNext
	}
	merge := keepEdits
	if p.st.Switch == cellv1.SwitchNow {
		merge = switchEdits
	}
	merged, why, err := merge(p.from, p.live, p.desired)
	if err != nil {
		return ctrl.Result{}, err
	}
	if why == "" {
		merged, p.kept, why, err = keepData(merged, &p.app.Spec, p.st.Switch)
		if err != nil {
			return ctrl.Result{}, err
		}
	}
	if why != "" {
		return p.fail(p.d, "App "+p.st.Name+": "+why+". Change the app itself, or remove it and deploy again.")
	}
	// The merge can make what neither side had, so the cluster
	// checks it before anyone approves.
	check := p.app.DeepCopy()
	check.Spec = cellv1.AppSpec{}
	if err := json.Unmarshal(merged, &check.Spec); err != nil {
		return ctrl.Result{}, err
	}
	if err := p.Update(ctx, check, client.DryRunAll); apierrors.IsInvalid(err) || apierrors.IsBadRequest(err) {
		return p.fail(p.d, "App "+p.st.Name+" with its changes and the new source does not make an app: "+err.Error())
	} else if err != nil {
		return ctrl.Result{}, err
	}
	p.newAccess = check.Spec.Access
	if p.patch, err = jsonpatch.CreateMergePatch(p.live, merged); err != nil {
		return ctrl.Result{}, err
	}
	// A merge patch removes what it sets to null: an update with a
	// null the source sets writes the whole spec.
	got, err := jsonpatch.MergePatch(p.live, p.patch)
	if err != nil {
		return ctrl.Result{}, err
	}
	if !sameJSON(got, merged) {
		p.cr.Spec.Replace = &apiextensionsv1.JSON{Raw: merged}
		p.held += len(merged)
	}
	if string(p.patch) == "{}" {
		return p.unchanged(ctx, p.d, "The app has these changes already.", p.desired)
	}
	return ctrl.Result{}, errNext
}

// draftUpdate makes the change an update of the app as it is now.
func (p *recordPass) draftUpdate(ctx context.Context) (ctrl.Result, error) {
	p.cr.Spec.Action, p.cr.Spec.Patch.Raw = actionUpdate, p.patch
	p.held += len(p.live) + len(p.patch)
	p.cr.Spec.Manifest = &apiextensionsv1.JSON{Raw: p.desired}
	p.cr.Spec.Approval.AppUID = string(p.app.UID)
	// The patch is against the app as it is now: the change fails when
	// the app changed before it runs, as while it waits for an admin.
	p.cr.Annotations = map[string]string{cellv1.AnnotationAppGeneration: strconv.FormatInt(p.app.Generation, 10), cellv1.AnnotationAppUID: string(p.app.UID)}
	return ctrl.Result{}, errNext
}

// fits holds the change and the deploy to what the cluster's store takes.
func (p *recordPass) fits(ctx context.Context) (ctrl.Result, error) {
	// An install holds the manifest once, which detection and the API read
	// at most 1 MiB of; an update holds it with the app as it is and more.
	const maxHeld = 1 << 20
	if p.held > maxHeld && p.cr.Spec.Action == actionUpdate {
		return p.fail(p.d, fmt.Sprintf("The update is too large to store: with the app as it is now it comes to more than %d MB. Details: manifest, app and patch together, each <, > and & counts six characters", maxHeld>>20))
	}
	// The deploy then holds the manifest too: one that would not fit fails
	// before its change exists, which could run without it.
	after := p.d.DeepCopy()
	after.Status.Manifest = &apiextensionsv1.JSON{Raw: p.desired}
	if b, err := json.Marshal(after); err != nil {
		return ctrl.Result{}, err
	} else if len(b) > maxHeld {
		return p.fail(p.d, fmt.Sprintf("What the app is set up with is too large to store: it has to stay below %d MB.", maxHeld>>20))
	}
	return ctrl.Result{}, errNext
}

// approve decides what the person may decide themselves, and what the app's
// source applies.
func (p *recordPass) approve(ctx context.Context) (ctrl.Result, error) {
	// Another person's manifest for a personal deploy (an admin's), and
	// outbound ports or a grown volume (E-381, E-383), wait for an admin.
	if p.st.Mode == "personal" && (p.cr.Spec.Requester.Kind != "Human" || p.cr.Spec.Requester.Name == p.st.By) && p.cr.Spec.ForAdmin(&p.app) == "" {
		p.cr.Spec.Approval = cellv1.Approval{Required: true, Decision: "Approved", By: cellv1.PolicyPersonal,
			At: ptr(metav1.NewTime(p.now())), AppUID: p.cr.Spec.Approval.AppUID}
	}
	// A company app's new build applies itself when a person ran it again,
	// or the app or the cell says so (sourceApplies); anything more waits
	// for an admin.
	if p.st.Mode == "company" && p.cr.Spec.Action == actionUpdate && p.cr.Spec.BuildOnly(&p.app) == "" {
		if ok, err := sourceApplies(ctx, p, p.d); err != nil {
			return ctrl.Result{}, err
		} else if ok {
			p.cr.Spec.Approval = cellv1.Approval{Required: true, Decision: "Approved", By: cellv1.PolicySource,
				At: ptr(metav1.NewTime(p.now())), AppUID: p.cr.Spec.Approval.AppUID}
		}
	}
	return ctrl.Result{}, errNext
}

// free refuses a subdomain or domain another app serves.
func (p *recordPass) free(ctx context.Context) (ctrl.Result, error) {
	// A subdomain or own domain another app serves fails here rather than
	// after the approval, on the access the change writes, as the API
	// refuses it for an app's own change (E-228, E-330).
	var apps cellv1.AppList
	if err := p.List(ctx, &apps); err != nil {
		return ctrl.Result{}, err
	}
	subs, domains := p.newAccess.Subdomains(), p.newAccess.Domains()
	for _, a := range apps.Items {
		if a.Name == p.st.Name {
			continue
		}
		for _, sub := range a.Spec.Access.Subdomains() {
			if slices.Contains(subs, sub) {
				return p.fail(p.d, fmt.Sprintf("Subdomain %s is taken by app %s.", sub, a.Name))
			}
		}
		for _, dom := range a.Spec.Access.Domains() {
			if slices.Contains(domains, dom) {
				return p.fail(p.d, fmt.Sprintf("Domain %s is taken by app %s.", dom, a.Name))
			}
		}
	}
	return ctrl.Result{}, errNext
}

// create records the change, once an adapted app passed its try.
func (p *recordPass) create(ctx context.Context) (ctrl.Result, error) {
	if p.st.Switch == cellv1.SwitchNow && p.cr.Spec.Action == actionUpdate {
		p.cr.Spec.Reason = switchReason(p.d, p.onlyImage)
	}
	if len(p.kept) > 0 {
		p.cr.Spec.Reason += " Keeps " + cell.AndList(p.kept) + "."
	}
	p.cr.Spec.Reason += portsNote(p.st.Name, p.oldAccess, p.newAccess)
	if p.app.Spec.Needs.SFU == nil && p.spec.Needs.SFU != nil {
		p.cr.Spec.Reason += " Starts a call server for the app, with a TCP and a UDP port on the cell's address."
	}
	if p.d.Spec.Adapts != nil && p.cr.Spec.Action == actionUpdate {
		if res, wait, err := p.try(ctx, p.d, &p.app, p.cr, p.desired); err != nil || wait {
			return res, err
		}
		if p.rev == 0 && p.d.Status.Fit != nil {
			p.cr.Spec.Reason = adaptedReason(p.d)
		}
	}
	if err := p.Create(ctx, p.cr); err != nil && !apierrors.IsAlreadyExists(err) {
		if apierrors.IsInvalid(err) || apierrors.IsForbidden(err) || apierrors.IsRequestEntityTooLargeError(err) {
			return p.fail(p.d, "The platform refused the change: "+err.Error())
		}
		return ctrl.Result{}, err
	}
	return p.recorded(p.d, p.cr, p.rev, p.spec, p.desired)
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
