package controller

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	corev1ac "k8s.io/client-go/applyconfigurations/core/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/s3"
)

const (
	checkJobName   = "backup-target-check"
	recheckJobName = "backup-target-recheck"
	backupGateway  = "backup-gateway"
	// checkSeconds bounds the check: a target that does not answer fails it.
	checkSeconds = 120
	// The target in use is checked again every recheckEvery, and
	// recheckAgain after a failed check, as one failure alone warns nobody,
	// or while a database waits for it (waitsForTarget).
	recheckEvery = time.Hour
	recheckAgain = 10 * time.Minute
	// besideKey in a request: the folder it names holds another cell's
	// backups, so this cell takes one of its own beside it (E-1784).
	besideKey = "beside"
	// folderTaken is what the check says of such a folder.
	folderTaken = "taken"
	// folderHeld is what it says, with the time since, when another cell took
	// the folder over (E-1785).
	folderHeld = "held"
	// folderTook is what it says when it took the folder from another cell.
	folderTook = "took"
)

// annotationTarget on the gateway's pod template restarts it with a new
// target: rclone reads its configuration only at start.
var annotationTarget = cellv1.GroupVersion.Group + "/backup-target"

// annotationFolder there restarts it when the folder changed hands: it keeps
// what it opened before. annotationTakes on the target's Secret asks the
// hourly check to take the folder, where the installer could not (E-1785).
var (
	annotationFolder = cellv1.GroupVersion.Group + "/backup-folder"
	annotationTakes  = cellv1.GroupVersion.Group + "/takes-folder"
)

// BackupTargetReconciler sets the target an admin asked for through the
// API (Secret cell.BackupTargetRequest) once a Job could write to it and
// delete again, and tells what the target is in ConfigMap
// cell.BackupTargetStatus, whoever set it (bootstrap too). A failed check
// leaves the target as it was; that is the rollback.
type BackupTargetReconciler struct {
	client.Client
	// Reader reads the request and the status past the cache: right after
	// a check ended, the cache may still show its request, and a stale
	// read would start the check again.
	Reader      client.Reader
	RcloneImage string
	Now         func() time.Time
	// ScanHostKeys reads an SFTP server's host keys; nil: scanHostKeys.
	ScanHostKeys func(ctx context.Context, host string, port int) ([]byte, error)
	// Rule reads what a rule of the bucket's own does to the backups
	// (BucketRule); nil: nobody asks.
	Rule func(ctx context.Context, conf, root string) *s3.Rule
}

// BucketRule asks the store of an S3 target for the bucket's own rules
// (E-1064). Many keys may not read them, and some stores have none: then
// nothing is said, and the weekly restore test finds out what is gone.
func BucketRule(ctx context.Context, conf, root string) *s3.Rule {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	d := net.Dialer{Timeout: 10 * time.Second, Control: refuseOwnAddresses}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.DialContext = d.DialContext
	defer tr.CloseIdleConnections()
	rule, err := cell.BucketRule(ctx, conf, root, &http.Client{Transport: tr})
	if err != nil {
		ctrl.LoggerFrom(ctx).V(1).Info("the bucket's own rules cannot be read", "error", err.Error())
	}
	return rule
}

func (r *BackupTargetReconciler) rule(ctx context.Context, conf, root string) string {
	if r.Rule == nil {
		return ""
	}
	if found := r.Rule(ctx, conf, root); found != nil {
		return found.String()
	}
	return ""
}

func (r *BackupTargetReconciler) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

func system(name string) client.ObjectKey {
	return client.ObjectKey{Namespace: cell.SystemNamespace, Name: name}
}

// named lets through the objects of cell-system with one of names.
func named(names ...string) builder.Predicates {
	return builder.WithPredicates(predicate.NewPredicateFuncs(func(o client.Object) bool {
		return o.GetNamespace() == cell.SystemNamespace && slices.Contains(names, o.GetName())
	}))
}

func (r *BackupTargetReconciler) SetupWithManager(mgr ctrl.Manager) error {
	one := handler.EnqueueRequestsFromMapFunc(func(context.Context, client.Object) []reconcile.Request {
		return []reconcile.Request{{NamespacedName: system(cell.BackupTargetStatus)}}
	})
	// A place's run (E-565): its Job, and the backups it waits for.
	jobs := builder.WithPredicates(predicate.NewPredicateFuncs(func(o client.Object) bool {
		return o.GetNamespace() == cell.SystemNamespace &&
			(slices.Contains([]string{checkJobName, recheckJobName}, o.GetName()) || o.GetLabels()["app.kubernetes.io/name"] == placeJobLabel)
	}))
	return ctrl.NewControllerManagedBy(mgr).
		Named("backup-target").
		Watches(&corev1.Secret{}, one, named(cell.BackupTargetSecret, cell.BackupTargetRequest, cell.BackupPlaces)).
		Watches(&batchv1.Job{}, one, jobs).
		Watches(&cellv1.Backup{}, one).
		Complete(r)
}

func (r *BackupTargetReconciler) Reconcile(ctx context.Context, _ ctrl.Request) (ctrl.Result, error) {
	var target corev1.Secret
	if err := r.Get(ctx, system(cell.BackupTargetSecret), &target); err != nil {
		// Bootstrap writes it before the operator runs; the watch brings it.
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	var before cell.BackupTarget
	var cm corev1.ConfigMap
	answered := ""
	if err := r.Reader.Get(ctx, system(cell.BackupTargetStatus), &cm); err == nil {
		answered = cm.Data[cell.BackupTargetStatusRequestKey]
		if raw := cm.Data[cell.BackupTargetStatusKey]; raw != "" {
			if err := json.Unmarshal([]byte(raw), &before); err != nil {
				return ctrl.Result{}, err
			}
		}
	} else if !apierrors.IsNotFound(err) {
		return ctrl.Result{}, err
	}
	check, done, recheck, after := before.Check, false, before.Recheck, time.Duration(0)
	// A place's check has a field of its own: check stays the target's (E-565).
	placeCheck := before.PlaceCheck
	var req corev1.Secret
	err := r.Reader.Get(ctx, system(cell.BackupTargetRequest), &req)
	switch {
	case apierrors.IsNotFound(err):
		// A switch without its request would hold the gateway forever.
		if err := r.clearSwitching(ctx); err != nil {
			return ctrl.Result{}, err
		}
		// A check without its request can never end otherwise.
		for _, c := range []**cell.BackupCheck{&check, &placeCheck} {
			if *c != nil && (*c).State == cell.CheckRunning {
				ended := **c
				ended.State, ended.Message, ended.At = cell.CheckFailed, "This check was stopped halfway. Try again.", r.now().UTC().Truncate(time.Millisecond)
				*c = &ended
				if err := r.deleteJob(ctx, checkJobName); err != nil {
					return ctrl.Result{}, err
				}
			}
		}
		if recheck, after, err = r.recheck(ctx, &target, recheck); err != nil {
			return ctrl.Result{}, err
		}
	case err != nil:
		return ctrl.Result{}, err
	case string(req.Data[cell.PlaceRequestKey]) != "" && string(req.Data[cell.PlaceRemoveKey]) == "true":
		// Removing a place needs no check (E-565).
		if err := r.removePlace(ctx, string(req.Data[cell.PlaceRequestKey])); err != nil {
			return ctrl.Result{}, err
		}
		answered, done = string(req.UID), true
	default:
		var c *cell.BackupCheck
		if c, done, err = r.check(ctx, &target, &req); err != nil {
			return ctrl.Result{}, err
		}
		answered = string(req.UID)
		switch {
		case c.Place != "":
			placeCheck = c
		case done && c.State == cell.CheckPassed:
			// A target that just passed needs no recheck for an hour.
			check, recheck = c, c
		default:
			check = c
		}
	}
	status := cell.DescribeBackupTarget(target.Data)
	status.Check, status.Recheck, status.PlaceCheck = check, recheck, placeCheck
	places, placesAfter, err := r.places(ctx, &target, status, before.Places)
	if err != nil {
		return ctrl.Result{}, err
	}
	status.Places = places
	if placesAfter > 0 && (after == 0 || placesAfter < after) {
		after = placesAfter
	}
	raw, err := json.Marshal(status)
	if err != nil {
		return ctrl.Result{}, err
	}
	data := map[string]string{cell.BackupTargetStatusKey: string(raw)}
	if answered != "" {
		data[cell.BackupTargetStatusRequestKey] = answered
	}
	apply := corev1ac.ConfigMap(cell.BackupTargetStatus, cell.SystemNamespace).WithData(data)
	if err := r.Apply(ctx, apply, client.FieldOwner(fieldOwner), client.ForceOwnership); err != nil {
		return ctrl.Result{}, err
	}
	if recheck != nil && recheck.State == cell.CheckPassed && recheck.Target == status.Where {
		if err := r.bringBack(ctx, recheck.At); err != nil {
			return ctrl.Result{}, err
		}
	}
	if !done {
		if check != nil && check.State == cell.CheckRunning || placeCheck != nil && placeCheck.State == cell.CheckRunning {
			return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
		}
		return ctrl.Result{RequeueAfter: after}, nil
	}
	// The request goes last: until it is gone, a retry repeats the steps
	// above, each of which may run twice.
	if err := r.deleteJob(ctx, checkJobName); err != nil {
		return ctrl.Result{}, err
	}
	uid := req.UID
	return ctrl.Result{}, client.IgnoreNotFound(r.Delete(ctx, &req, client.Preconditions{UID: &uid}))
}

// switchWithin is how long a switch of the target holds off new runs while it
// waits for those that began before.
const switchWithin = time.Hour

// switchesAfter says what a switch waits for: the runs by their names.
func switchesAfter(live []string) string {
	names := make([]string, len(live))
	for i, u := range live {
		kind, name, _ := strings.Cut(u, "/")
		names[i] = kind + " " + name
	}
	return "switching once what runs is done: " + strings.Join(names, ", ")
}

func (r *BackupTargetReconciler) clearSwitching(ctx context.Context) error {
	l, err := readLock(ctx, r.Reader)
	if err != nil || l.switching == "" {
		return err
	}
	l.switching = ""
	return l.write(ctx, r)
}

func (r *BackupTargetReconciler) deleteJob(ctx context.Context, name string) error {
	job := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: name}}
	return client.IgnoreNotFound(r.Delete(ctx, job, client.PropagationPolicy(metav1.DeletePropagationBackground)))
}

// folderFor is the folder a request is for: the one it names, else the one
// the cell has, else one of its own. The one to use is another where a first
// look found another cell's backups in it (E-1784).
func (r *BackupTargetReconciler) folderFor(ctx context.Context, asked string, target, req *corev1.Secret) (named, use string, err error) {
	key := string(target.Data["password"])
	named = cmp.Or(asked, string(target.Data["prefix"]))
	if named == "" {
		cfg, err := cell.LoadConfig(ctx, r)
		if err != nil {
			return "", "", err
		}
		if named, err = cell.BackupFolder(cfg.Domain, key); err != nil {
			return "", "", err
		}
	}
	if string(req.Data[besideKey]) != "true" {
		return named, named, nil
	}
	use, err = cell.BackupFolder(named, key)
	return named, use, err
}

// check runs the check of a request and, once it passed, sets the target
// (target is updated in place). done: the request is answered.
func (r *BackupTargetReconciler) check(ctx context.Context, target, req *corev1.Secret) (*cell.BackupCheck, bool, error) {
	q := cell.RequestFrom(req.Data)
	// The API checked it too; the request is checked here again, whoever
	// wrote it (the installer does as well).
	invalid := q.Check()
	named, prefix, err := r.folderFor(ctx, q.Prefix, target, req)
	if err != nil {
		return nil, false, err
	}
	beside := prefix != named
	root := q.Root(prefix)
	place := string(req.Data[cell.PlaceRequestKey])
	running := &cell.BackupCheck{State: cell.CheckRunning, Target: q.Where(root), By: string(req.Data["requester"]), Place: place}
	ended := func(state, msg string) (*cell.BackupCheck, bool, error) {
		c := *running
		// After the time it was asked at, also when the API's clock is
		// ahead: the console tells checks apart by it.
		c.State, c.Message, c.At = state, msg, r.now().UTC().Truncate(time.Millisecond)
		if !c.At.After(running.At) {
			c.At = running.At.Add(time.Millisecond)
		}
		return &c, true, nil
	}
	at, err := time.Parse(time.RFC3339Nano, string(req.Data["requestedAt"]))
	if err != nil {
		return ended(cell.CheckFailed, "This check could not start. Try again.")
	}
	running.At = at
	if invalid == nil && place != "" {
		invalid = placeInvalid(q, place, string(req.Data[cell.PlaceTitleKey]), running.Target, target)
	}
	if invalid != nil {
		return ended(cell.CheckFailed, cell.Sentences(invalid))
	}
	conf, key := q.Conf(), []byte(q.PrivateKey)
	// An SFTP server's host keys, read once at the first check: from then
	// on the cell trusts only those (E-121).
	known := []byte(nil)
	if q.Type == cell.TargetSFTP {
		if known = req.Data["knownHosts"]; len(known) == 0 {
			scan := r.ScanHostKeys
			if scan == nil {
				scan = scanHostKeys
			}
			if known, err = scan(ctx, q.Host, q.Port); err != nil {
				return ended(cell.CheckFailed, err.Error())
			}
		}
	}
	// The check Job reads the conf and the host keys from the request.
	if string(req.Data["rclone.conf"]) != conf || !bytes.Equal(req.Data["knownHosts"], known) {
		req.Data["rclone.conf"] = []byte(conf)
		setKey(req.Data, "knownHosts", known)
		if err := r.Update(ctx, req); err != nil {
			return nil, false, err
		}
	}

	job := checkJob(checkJobName, cell.BackupTargetRequest, r.RcloneImage, root)
	if string(req.Data[cell.BucketMakeKey]) == "true" && q.Type == cell.TargetS3 {
		makeBucket(job, q)
	}
	lookForOthers(job, place != "")
	if place == "" {
		holdFolder(job, target, true)
	}
	uid := string(req.UID)
	run := uid
	if beside {
		run += "-beside" // the folder it names had a run of its own
	}
	if ok, err := ensureChild(ctx, r, job, run); err != nil || !ok {
		return running, false, err
	}
	finished, out, err := jobResult(ctx, r, job)
	if !finished {
		return running, false, err
	}
	if err != nil {
		return ended(cell.CheckFailed, checkMessage(job, out, q.AccessKey, q.SecretKey, q.Password, cell.Obscure(q.Password)))
	}
	passed := ""
	switch taken := strings.TrimSpace(out) == folderTaken; {
	case taken && beside:
		return ended(cell.CheckFailed, "This folder is in use already. Choose another one.")
	case taken:
		// The folder looked into is kept with it: the target's own is another
		// one as soon as the switch below wrote it.
		req.Data[besideKey], req.Data["prefix"] = []byte("true"), []byte(named)
		return running, false, r.Update(ctx, req)
	case beside:
		passed = fmt.Sprintf("The folder %s is in use already. What is in it stays as it is, and this cell uses %s.", named, prefix)
	}
	// Backups there would go by themselves, unseen until one is needed.
	if does := r.rule(ctx, conf, root); does != "" {
		return ended(cell.CheckFailed, "This bucket "+does+", by a rule of its own. A backup needs files older than that, so one day none could be restored. "+
			"Remove the rule at the provider, who may call it lifecycle or expiration, or choose another bucket. The cell removes old backups by itself.")
	}
	// A place passed: it is kept, and the target stays as it is (E-565).
	if place != "" {
		p := cell.BackupPlace{Name: place, Title: string(req.Data[cell.PlaceTitleKey]), Root: root, Added: running.At, By: running.By}
		if err := r.savePlace(ctx, p, conf); err != nil {
			return nil, false, err
		}
		return ended(cell.CheckPassed, passed)
	}

	waiting := func(msg string) (*cell.BackupCheck, bool, error) {
		w := *running
		w.Message = cell.CheckSwitching + msg
		return &w, false, nil
	}
	// Passed. The target switches only under the gateway's lock (see
	// gateway_lock.go), and each step below may run again after a crash.
	l, err := readLock(ctx, r.Reader)
	if err != nil {
		return nil, false, err
	}
	switched := string(target.Data["rclone.conf"]) == conf && string(target.Data["root"]) == root &&
		bytes.Equal(target.Data["knownHosts"], known) && bytes.Equal(target.Data["privateKey"], key)
	if switched && strings.TrimSpace(out) == folderTook {
		ok, err := r.fence(ctx, "", job)
		if err != nil {
			return nil, false, err
		}
		if !ok {
			return waiting("the backup gateway restarts with the new target")
		}
	}
	if l.switching != uid && (!switched || l.switching != "") {
		live, err := liveUsers(ctx, r.Reader, l)
		if err != nil {
			return nil, false, err
		}
		// Only one request exists: another request's switching is stale.
		// Taken first, so no new run starts: a steady stream of runs cannot
		// hold the switch off. One that lasts very long holds it off all the
		// same, and nothing else could be backed up, brought back or changed
		// for as long: then the switch waits for a moment without any (E-1243).
		if len(live) > 0 && r.now().Sub(running.At) >= switchWithin {
			return waiting(switchesAfter(live))
		}
		l.switching = uid
		if err := l.write(ctx, r); err != nil {
			return nil, false, err
		}
	}
	if l.switching == uid {
		// Runs that started before wait to the end.
		live, err := liveUsers(ctx, r.Reader, l)
		if err != nil {
			return nil, false, err
		}
		late := len(live) > 0 && r.now().Sub(running.At) >= switchWithin
		if late {
			l.switching = ""
		}
		if late || len(live) != len(l.users) {
			l.users = live
			if err := l.write(ctx, r); err != nil {
				return nil, false, err
			}
		}
		if len(live) > 0 {
			return waiting(switchesAfter(live))
		}
		// The target the gateway and bootstrap read, with the password and
		// gateway key kept (they derive the apps' keys and encrypt backups).
		if !switched {
			// The backups so far stay on the former target, which the cell
			// no longer reads or prunes; a keep there is out of its reach
			// (E-403). Marked first: once the target changed, nothing
			// repeats this.
			if len(target.Data["rclone.conf"]) > 0 {
				if err := r.markFormer(ctx); err != nil {
					return nil, false, err
				}
			}
			if target.Data == nil {
				target.Data = map[string][]byte{}
			}
			target.Data["rclone.conf"], target.Data["root"], target.Data["prefix"] = []byte(conf), []byte(root), []byte(prefix)
			setKey(target.Data, "knownHosts", known)
			setKey(target.Data, "privateKey", key)
			if err := r.Update(ctx, target); err != nil {
				return nil, false, err
			}
		}
		sum, err := r.restartGateway(ctx, gatewayFiles(target.Data))
		if err != nil {
			return nil, false, err
		}
		ok, err := r.gatewayRolledOut(ctx, sum)
		if err != nil {
			return nil, false, err
		}
		if !ok {
			return waiting("the backup gateway restarts with the new target")
		}
		// The first backups go in before the lock opens; they wait for it.
		if err := r.backUpAll(ctx, uid); err != nil {
			return nil, false, err
		}
		l.switching = ""
		if err := l.write(ctx, r); err != nil {
			return nil, false, err
		}
	} else if err := r.backUpAll(ctx, uid); err != nil {
		// Switched before a restart: the first backups and the request are left.
		return nil, false, err
	}
	return ended(cell.CheckPassed, passed)
}

// recheck checks the target in use as a new one is checked (E-262), so a
// target that stopped taking copies shows before a backup fails. last is
// the check before; it stays while the next runs. after: when to look again,
// at the latest after recheckAgain, as a database may pause meanwhile.
func (r *BackupTargetReconciler) recheck(ctx context.Context, target *corev1.Secret, last *cell.BackupCheck) (*cell.BackupCheck, time.Duration, error) {
	t := cell.DescribeBackupTarget(target.Data)
	if !t.Configured {
		return nil, 0, r.deleteJob(ctx, recheckJobName)
	}
	takes := target.Annotations[annotationTakes] != ""
	now := r.now().UTC().Truncate(time.Millisecond)
	every, run := recheckEvery, "first"
	if last != nil && last.Target == t.Where {
		waits, err := r.waitsForTarget(ctx, last.At)
		if err != nil {
			return last, 0, err
		}
		if last.State == cell.CheckFailed || waits {
			every = recheckAgain
		}
		if wait := every - now.Sub(last.At); wait > 0 && (!takes || last.State == cell.CheckFailed) {
			return last, min(wait, recheckAgain), nil
		}
		// One run per check before: a retry finds its Job.
		run = strconv.FormatInt(last.At.UnixMilli(), 10)
	}
	job := checkJob(recheckJobName, cell.BackupTargetSecret, r.RcloneImage, string(target.Data["root"]))
	holdFolder(job, target, takes)
	if ok, err := ensureChild(ctx, r, job, run); err != nil || !ok {
		return last, 5 * time.Second, err
	}
	finished, out, err := jobResult(ctx, r, job)
	if !finished {
		return last, 5 * time.Second, err
	}
	c := &cell.BackupCheck{State: cell.CheckPassed, Target: t.Where, At: now, By: "the cell"}
	says := strings.Fields(out)
	held := err == nil && len(says) > 1 && says[0] == folderHeld
	if err == nil {
		by := ""
		if held {
			by = says[1]
		}
		if held || r.fenced(ctx) || slices.Contains(says, folderTook) {
			if _, err := r.fence(ctx, by, job); err != nil {
				return last, 0, err
			}
		}
		if takes {
			delete(target.Annotations, annotationTakes)
			if err := r.Update(ctx, target); err != nil {
				return last, 0, err
			}
		}
	}
	if err != nil {
		c.State, c.Message = cell.CheckFailed, checkMessage(job, out, confSecrets(string(target.Data["rclone.conf"]))...)
	} else if held {
		c.State, c.Message = cell.CheckFailed, heldBy(says[1])
	} else {
		c.Deletes = r.rule(ctx, string(target.Data["rclone.conf"]), string(target.Data["root"]))
	}
	return c, recheckAgain, r.deleteJob(ctx, recheckJobName)
}

// heldBy says that another cell writes to the folder since then (E-1785).
func heldBy(since string) string {
	when := since
	if at, err := time.Parse(time.RFC3339, since); err == nil {
		when = at.UTC().Format(cell.Stamp)
	}
	return fmt.Sprintf("Another cell goes on with these backups (since %s). This one only reads them now, so the two never mix. "+
		"End this cell if nobody needs it any more. To go on here instead, switch the other one off and enter this storage here again.", when)
}

// folderOthers is how annotationFolder begins while another cell holds it.
const folderOthers = "another cell's since "

// fence starts the gateway anew once the folder changed hands: until then it
// writes, or only reads, as it found the folder when it opened it. since is
// when another cell took it, empty for this one's own. done: it runs so.
func (r *BackupTargetReconciler) fence(ctx context.Context, since string, look *batchv1.Job) (done bool, err error) {
	var gw appsv1.Deployment
	if err := r.Reader.Get(ctx, system(backupGateway), &gw); err != nil {
		return false, err
	}
	// The look's own time: the same one asks once.
	says := "ours since " + look.CreationTimestamp.UTC().Format(time.RFC3339)
	if since != "" {
		says = folderOthers + since
	}
	if gw.Spec.Template.Annotations[annotationFolder] == says {
		return rolledOut(&gw), nil
	}
	patch := client.MergeFrom(gw.DeepCopy())
	if gw.Spec.Template.Annotations == nil {
		gw.Spec.Template.Annotations = map[string]string{}
	}
	gw.Spec.Template.Annotations[annotationFolder] = says
	return false, r.Patch(ctx, &gw, patch)
}

// fenced tells whether the gateway started with another cell's folder.
func (r *BackupTargetReconciler) fenced(ctx context.Context) bool {
	var gw appsv1.Deployment
	return r.Get(ctx, system(backupGateway), &gw) == nil && strings.HasPrefix(gw.Spec.Template.Annotations[annotationFolder], folderOthers)
}

// waitsForTarget tells whether a database paused its archive after the last
// check: the next one that passes takes it up again (E-1050), so that one
// comes sooner.
func (r *BackupTargetReconciler) waitsForTarget(ctx context.Context, last time.Time) (bool, error) {
	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(gvkCluster.GroupVersion().WithKind("ClusterList"))
	err := r.Reader.List(ctx, list)
	return slices.ContainsFunc(list.Items, func(db unstructured.Unstructured) bool { return cell.PausedAt(&db).After(last) }), err
}

// bringBack tries again to bring back each app that a failed restore left
// stopped, once the target answered after it at passed (E-1051): with the
// target away for an evening, the restore and the way back had both failed,
// and the app stayed down although its backup was there.
func (r *BackupTargetReconciler) bringBack(ctx context.Context, passed time.Time) error {
	var apps cellv1.AppList
	var restores cellv1.RestoreList
	if err := errors.Join(r.List(ctx, &apps), r.List(ctx, &restores)); err != nil {
		return err
	}
	for i := range apps.Items {
		app := &apps.Items[i]
		// A change that still runs decides itself; a copy is made anew.
		if !app.DeletionTimestamp.IsZero() || app.Spec.CopyOf != nil || app.Annotations[lockKey] != "" {
			continue
		}
		last, tries := wayBack(restores.Items, app)
		if last == nil || !passed.After(last.Status.CompletedAt.Time) {
			continue
		}
		name, _, _ := strings.Cut(last.Name, "-again-")
		n := strconv.Itoa(tries + 1)
		if err := client.IgnoreAlreadyExists(r.Create(ctx, &cellv1.Restore{
			ObjectMeta: metav1.ObjectMeta{Name: name + "-again-" + n, Labels: map[string]string{cellv1.LabelApp: app.Name, labelAgain: n}},
			Spec:       cellv1.RestoreSpec{App: app.Name, Backup: last.Spec.Backup, At: last.Spec.At},
		})); err != nil {
			return err
		}
	}
	return nil
}

// confSecrets are the keys in an rclone.conf the target holds, a password
// also as it was entered.
func confSecrets(conf string) []string {
	var out []string
	for _, l := range strings.Split(conf, "\n") {
		k, v, ok := strings.Cut(l, " = ")
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if ok && slices.Contains([]string{"access_key_id", "secret_access_key", "pass"}, k) {
			out = append(out, v)
		}
		if ok && k == "pass" {
			out = append(out, cell.Reveal(v))
		}
	}
	return out
}

// backUpAll starts a backup of every app with data at once: the database
// archive of the new target starts with a base backup, and until one is
// there the new target restores nothing. They wait for the gateway's
// lock to open. Named after the request, so a retry adds none.
func (r *BackupTargetReconciler) backUpAll(ctx context.Context, request string) error {
	if len(request) > 8 {
		request = request[:8]
	}
	var apps cellv1.AppList
	if err := r.List(ctx, &apps); err != nil {
		return err
	}
	for i := range apps.Items {
		app := &apps.Items[i]
		if !app.Backed() || !app.DeletionTimestamp.IsZero() {
			continue // nothing to keep, going, personal (E-189) or a copy (E-318)
		}
		if app.Spec.Paused {
			continue // its database sleeps: its first backup there comes once it starts (E-569)
		}
		if err := createOnce(ctx, r, &cellv1.Backup{
			ObjectMeta: metav1.ObjectMeta{
				Name:   app.Name + "-target-" + request,
				Labels: map[string]string{cellv1.LabelApp: app.Name},
			},
			Spec: cellv1.BackupSpec{App: app.Name, Reason: "first backup to the new backup target"},
		}); err != nil {
			return err
		}
	}
	return nil
}

// gatewayFiles is what the gateway reads of the target. The SSH files only
// where there are any: an S3 target keeps its hash.
func gatewayFiles(target map[string][]byte) string {
	files := string(target["rclone.conf"]) + "\n" + string(target["root"])
	if known, key := target["knownHosts"], target["privateKey"]; len(known)+len(key) > 0 {
		files += "\n" + string(known) + "\n" + string(key)
	}
	return files
}

// restartGateway rolls the gateway when its target changed and returns
// the target's hash, which the new pods carry.
func (r *BackupTargetReconciler) restartGateway(ctx context.Context, target string) (string, error) {
	var gw appsv1.Deployment
	if err := r.Get(ctx, system(backupGateway), &gw); err != nil {
		return "", err
	}
	h := sha256.Sum256([]byte(target))
	sum := hex.EncodeToString(h[:])[:16]
	if gw.Spec.Template.Annotations[annotationTarget] == sum {
		return sum, nil
	}
	patch := client.MergeFrom(gw.DeepCopy())
	if gw.Spec.Template.Annotations == nil {
		gw.Spec.Template.Annotations = map[string]string{}
	}
	gw.Spec.Template.Annotations[annotationTarget] = sum
	return sum, r.Patch(ctx, &gw, patch)
}

// gatewayRolledOut tells, past the cache, whether every gateway pod runs
// the target with this hash: no pod of the old one serves any more.
func (r *BackupTargetReconciler) gatewayRolledOut(ctx context.Context, sum string) (bool, error) {
	var gw appsv1.Deployment
	if err := r.Reader.Get(ctx, system(backupGateway), &gw); err != nil {
		return false, err
	}
	return gw.Spec.Template.Annotations[annotationTarget] == sum && rolledOut(&gw), nil
}

// checkScript writes a small object under the target's root, reads it
// back, finds it in a listing and deletes it, as backups and restores do:
// that fails on a wrong key, a missing bucket and a key that may only read
// or may not list. With MAKE it makes that bucket first, unless it is there.
// ROOT, OBJECT and MAKE are env values, never part of the script.
//
// With the cell's backup key (lookForOthers) it also says when another cell
// keeps its backups there (E-1784): the archive of its accounts or its records
// then holds a folder that this cell's key does not open, named as in the
// gateway's proxy. A COPY takes over its folder whole, what the target does not
// hold goes from there: anything but backups in it counts as another's too.
const checkScript = `set -eu
want="written by the cell to check its backup target; safe to delete"
[ -z "${MAKE:-}" ] || RCLONE_CONFIG_TARGET_NO_CHECK_BUCKET=false rclone mkdir "target:$MAKE"
echo "$want" | rclone rcat "target:$ROOT/$OBJECT"
got=$(rclone cat "target:$ROOT/$OBJECT") || exit 1
[ "$got" = "$want" ] || { echo "reading the test object back gave other content" >&2; exit 1; }
list=$(rclone lsf "target:$ROOT") || exit 1
printf '%s\n' "$list" | grep -qxF "$OBJECT" || { echo "the test object is missing from the listing: the key may not list the bucket" >&2; exit 1; }
rclone deletefile "target:$ROOT/$OBJECT"
# One cell writes to a folder (E-1785): the file "apps/.holder" names it.
hold() {
  [ -n "${MARK:-}" ] || return 0
  held=$(rclone cat "target:$ROOT/apps/.holder") || case $? in 3 | 4) held="" ;; *) exit 1 ;; esac
  if [ "${held%% *}" = "$MARK" ]; then return 0; fi
  if [ -n "$held" ] && [ -z "${TAKE:-}" ]; then echo "` + folderHeld + ` ${held#* }" > /dev/termination-log; exit 0; fi
  echo "$MARK $(date -u +%Y-%m-%dT%H:%M:%SZ)" | rclone rcat "target:$ROOT/apps/.holder"
  if [ -n "$held" ]; then echo ` + folderTook + ` > /dev/termination-log; fi
}
[ -f /own/password ] || { hold; exit 0; }
taken() { echo ` + folderTaken + ` > /dev/termination-log; exit 0; }
[ -z "${COPY:-}" ] || ! printf '%s\n' "$list" | grep -qvxF -e "$OBJECT" -e apps/ || taken
folders() { rclone lsf --dirs-only "$1" || [ $? -eq 3 ]; } # 3: it is not there
sum() { printf '%s:%s:%s' "$1" "$app" "$(cat /own/password)" | sha256sum | cut -c1-64; }
for app in cell-identity cell-db; do
  all=$(folders "target:$ROOT/apps/$app/crypt") || exit 1
  [ -n "$all" ] || continue
  at=$(printf %s "$ROOT/apps/$app/crypt" | sed "s/'/''/g")
  pass=$(rclone obscure "$(sum crypt)")
  salt=$(rclone obscure "$(sum crypt-salt)")
  ours=$(folders ":crypt,remote='target:$at',password='$pass',password2='$salt':") || exit 1
  [ "$(printf '%s\n' "$all" | wc -l)" = "$(printf '%s\n' "$ours" | grep -cxE 'postgres/|bucket/')" ] || taken
done
hold`

// checkJob checks a target with rclone: the request's (with the
// rclone.conf the operator wrote into it) or the one in use. It mounts the
// SSH files as the gateway does, so the Job itself holds no secret. Each
// Job writes a test object of its own name: a check and a recheck may run
// at once.
func checkJob(name, secret, image, root string) *batchv1.Job {
	fromRequest := func(volume string, optional bool, items ...corev1.KeyToPath) corev1.Volume {
		return corev1.Volume{Name: volume, VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{
			SecretName: secret, DefaultMode: ptr(int32(0o400)), Optional: ptr(optional), Items: items}}}
	}
	l := map[string]string{"app.kubernetes.io/name": name}
	return &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: cell.SystemNamespace, Labels: l},
		Spec: batchv1.JobSpec{
			BackoffLimit:          ptr(int32(0)),
			ActiveDeadlineSeconds: ptr(int64(checkSeconds)),
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: l},
				Spec: corev1.PodSpec{RestartPolicy: corev1.RestartPolicyNever, Volumes: []corev1.Volume{
					fromRequest("target", false, corev1.KeyToPath{Key: "rclone.conf", Path: "rclone.conf"}),
					// Only for SFTP; a key that is missing is left out.
					fromRequest("ssh", true, corev1.KeyToPath{Key: "knownHosts", Path: "known_hosts"}, corev1.KeyToPath{Key: "privateKey", Path: "key"}),
				}, Containers: []corev1.Container{{
					Name:    "rclone",
					Image:   image,
					Command: []string{"sh", "-c", checkScript},
					Env: []corev1.EnvVar{
						{Name: "ROOT", Value: root},
						{Name: "OBJECT", Value: "." + name},
						{Name: "RCLONE_CONFIG", Value: "/target/rclone.conf"},
						// S3: a key that may not create buckets must pass; a missing
						// bucket then fails the write. Other backends ignore it.
						{Name: "RCLONE_CONFIG_TARGET_NO_CHECK_BUCKET", Value: "true"},
						{Name: "RCLONE_RETRIES", Value: "1"},
						{Name: "RCLONE_LOW_LEVEL_RETRIES", Value: "1"},
						{Name: "RCLONE_CONTIMEOUT", Value: "15s"},
						{Name: "RCLONE_TIMEOUT", Value: "30s"},
					},
					// The failure is in the logs; the operator reads it from the
					// pod's status, without access to logs.
					TerminationMessagePolicy: corev1.TerminationMessageFallbackToLogsOnError,
					VolumeMounts:             []corev1.VolumeMount{{Name: "target", MountPath: "/target", ReadOnly: true}, {Name: "ssh", MountPath: "/ssh", ReadOnly: true}},
				}}},
			},
		},
	}
}

// lookForOthers gives a check the cell's backup key, so it says whether
// another cell keeps its backups in the folder, and for a copy whether
// anything else is there.
func lookForOthers(job *batchv1.Job, isCopy bool) {
	spec := &job.Spec.Template.Spec
	spec.Volumes = append(spec.Volumes, corev1.Volume{Name: "own", VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{
		SecretName: cell.BackupTargetSecret, DefaultMode: ptr(int32(0o400)), Items: []corev1.KeyToPath{{Key: "password", Path: "password"}}}}})
	spec.Containers[0].VolumeMounts = append(spec.Containers[0].VolumeMounts, corev1.VolumeMount{Name: "own", MountPath: "/own", ReadOnly: true})
	if isCopy {
		spec.Containers[0].Env = append(spec.Containers[0].Env, corev1.EnvVar{Name: "COPY", Value: "true"})
	}
}

// holdFolder has a check see that this cell holds its folder (E-1785), by the
// same mark as the gateway's script "hold". take: it takes the folder over, as
// a person asked for it.
func holdFolder(job *batchv1.Job, target *corev1.Secret, take bool) {
	mark := folderMark(target)
	c := &job.Spec.Template.Spec.Containers[0]
	for i := range c.Env {
		// Two cells may look at the same time: each with an object of its own.
		if c.Env[i].Name == "OBJECT" {
			c.Env[i].Value += "-" + mark
		}
	}
	c.Env = append(c.Env, corev1.EnvVar{Name: "MARK", Value: mark})
	if take {
		c.Env = append(c.Env, corev1.EnvVar{Name: "TAKE", Value: "true"})
	}
}

// folderMark is how a cell names itself in a folder it holds: a mark of its
// gateway key, as the gateway's script "hold" makes it.
func folderMark(target *corev1.Secret) string {
	h := sha256.Sum256([]byte("holder:" + string(target.Data["gatewayKey"])))
	return hex.EncodeToString(h[:])[:16]
}

// makeBucket has the check make the bucket the cell named itself (E-1327), in
// the region it is asked for: a store with several takes no bucket without one.
func makeBucket(job *batchv1.Job, q cell.TargetRequest) {
	c := &job.Spec.Template.Spec.Containers[0]
	c.Env = append(c.Env, corev1.EnvVar{Name: "MAKE", Value: q.Bucket})
	if q.Region != cell.DefaultRegion {
		c.Env = append(c.Env, corev1.EnvVar{Name: "RCLONE_CONFIG_TARGET_LOCATION_CONSTRAINT", Value: q.Region})
	}
}

var logPrefix = regexp.MustCompile(`^\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2} (?:[A-Z]+ *: *)?`)

// checkMessage is why a check failed, in plain words (cell.StorageCause) and
// after them the last line rclone logged, without its time, the keys blanked
// out.
func checkMessage(job *batchv1.Job, out string, secrets ...string) string {
	line := ""
	for _, l := range strings.Split(out, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			line = l
		}
	}
	line = logPrefix.ReplaceAllString(line, "")
	for _, s := range secrets {
		if s != "" {
			line = strings.ReplaceAll(line, s, "***")
		}
	}
	if line == "" {
		for _, c := range job.Status.Conditions {
			if c.Type == batchv1.JobFailed && c.Reason == batchv1.JobReasonDeadlineExceeded {
				return cell.StorageCause("no answer within 2 minutes")
			}
		}
		return "It failed without saying why. Try again in a few minutes."
	}
	return cell.StorageCause(line)
}

// setKey sets a key of a Secret's data, or deletes it when v is empty.
func setKey(data map[string][]byte, k string, v []byte) {
	if len(v) == 0 {
		delete(data, k)
	} else {
		data[k] = v
	}
}

var errHostKey = errors.New("host key read")

// refuseOwnAddresses keeps the host-key scan, which runs in the operator,
// off what listens only on the operator's loopback and off the cloud
// metadata service (link-local). It sees the address after DNS, so a name
// that resolves there is refused too. Private networks stay open, the cell's
// pod and service network included: a NAS lives there. An admin can thus
// learn whether such an address answers as an SSH server; the scan never
// logs in or sends a credential.
func refuseOwnAddresses(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return err
	}
	if ip = ip.Unmap(); ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() || ip.IsMulticast() {
		return fmt.Errorf("%s is an address of the cell itself or link-local", ip)
	}
	return nil
}

// scanControl guards every dial of scanHostKeys; a test swaps it.
var scanControl = refuseOwnAddresses

// scanHostKeys reads the SSH host keys of host:port in known_hosts form,
// one connection per kind of key. It ends each after the server's key: it
// never logs in.
func scanHostKeys(ctx context.Context, host string, port int) ([]byte, error) {
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	var lines []string
	for _, algo := range []string{ssh.KeyAlgoED25519, ssh.KeyAlgoECDSA256, ssh.KeyAlgoECDSA384, ssh.KeyAlgoECDSA521, ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256, ssh.KeyAlgoRSA} {
		d := net.Dialer{Timeout: 10 * time.Second, Control: scanControl}
		conn, err := d.DialContext(ctx, "tcp", addr)
		if err != nil {
			return nil, fmt.Errorf("reading the SSH host keys: %w", err)
		}
		var key ssh.PublicKey
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		_, _, _, err = ssh.NewClientConn(conn, addr, &ssh.ClientConfig{HostKeyAlgorithms: []string{algo},
			HostKeyCallback: func(_ string, _ net.Addr, k ssh.PublicKey) error { key = k; return errHostKey }})
		_ = conn.Close()
		switch {
		case key != nil:
			if line := knownhosts.Line([]string{addr}, key); !slices.Contains(lines, line) {
				lines = append(lines, line)
			}
		case errors.Is(err, os.ErrDeadlineExceeded):
			return nil, fmt.Errorf("reading the SSH host keys: %s did not answer as an SSH server", addr)
		}
		// Otherwise the server has no key of this kind.
	}
	if len(lines) == 0 {
		return nil, fmt.Errorf("reading the SSH host keys: %s offered none the cell takes", addr)
	}
	return []byte(strings.Join(lines, "\n") + "\n"), nil
}

// markFormer marks every backup that ended as one on the former target.
func (r *BackupTargetReconciler) markFormer(ctx context.Context) error {
	var list cellv1.BackupList
	if err := r.List(ctx, &list); err != nil {
		return err
	}
	for i := range list.Items {
		b := &list.Items[i]
		if !finished(b.Status.Phase) || b.Labels[cellv1.LabelFormerTarget] == "true" {
			continue
		}
		patch := client.MergeFrom(b.DeepCopy())
		if b.Labels == nil {
			b.Labels = map[string]string{}
		}
		b.Labels[cellv1.LabelFormerTarget] = "true"
		if err := r.Patch(ctx, b, patch); client.IgnoreNotFound(err) != nil {
			return err
		}
	}
	return nil
}
