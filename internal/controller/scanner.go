package controller

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// scanEngine names ClamAV's Deployment, ConfigMap, volume and Service
// (deploy/base/scan.yaml); scanUser is the image's own user.
const (
	scanEngine = "cell-scan-engine"
	scanUser   = int64(1000)
)

// Scanner runs the malware scanner for files and mail (E-470): every 30
// seconds it looks at who uses it, starts or stops its two parts and writes
// how it is to ConfigMap cell.ScanStateMap, which the front, the platform
// API and the health checks read.
//
// The front (internal/program/filescan) runs while anything uses the scanner; apps and
// the mail server talk only to it. The engine (ClamAV) runs when the cell
// has the room or an admin starts it anyway. From its first answer on,
// files and mail are checked or wait; before that, and while an admin
// switched it off, they pass unchecked.
type Scanner struct {
	Client client.Client
	// Reader lists pods uncached.
	Reader client.Reader
	// Image is ClamAV's, Front the platform's.
	Image, Front string
	HTTP         *http.Client
	Logs         Logs
	// Extras get the room the scanner leaves.
	Extras *Extras
	// Status is the front's status page; tests set it.
	Status string
}

func (s *Scanner) Start(ctx context.Context) error {
	return again(ctx, 30*time.Second, "running the malware scanner and the extras", func(ctx context.Context) error {
		return errors.Join(s.Sync(ctx), s.Extras.Sync(ctx))
	})
}

// Sync brings the scanner to what the cell uses and writes its state.
func (s *Scanner) Sync(ctx context.Context) error {
	was, err := cell.ReadScanState(ctx, s.Client)
	if err != nil {
		return err
	}
	var setting, boxes corev1.ConfigMap
	for name, cm := range map[string]*corev1.ConfigMap{cell.Scan: &setting, cell.MailboxOwners: &boxes} {
		if err := s.Client.Get(ctx, system(name), cm); err != nil && !apierrors.IsNotFound(err) {
			return err
		}
	}
	var apps cellv1.AppList
	if err := s.Client.List(ctx, &apps); err != nil {
		return err
	}
	st := cell.ScanState{
		// Once the mail server is set to ask the scanner it goes on asking,
		// also without a mailbox.
		Mail: was.Mail || len(boxes.Data) > 0,
	}
	for _, a := range apps.Items {
		if a.Spec.Needs.MalwareScan && a.DeletionTimestamp.IsZero() {
			st.Apps = append(st.Apps, a.Name)
		}
	}
	slices.Sort(st.Apps)
	mode := cmp.Or(setting.Data[cell.ScanKey], cell.ScanAuto)
	used := len(st.Apps) > 0 || st.Mail

	engine := scanEngineDeployment(s.Image)
	var pods corev1.PodList
	switch {
	case !used:
		st.Phase = cell.ScanPhaseIdle
	case mode == cell.ScanOff:
		st.Phase = cell.ScanPhaseOff
	default:
		// One that runs keeps running: its memory counts already.
		runs := slices.Contains([]string{cell.ScanPhaseStarting, cell.ScanPhaseOn, cell.ScanPhaseDown}, was.Phase)
		// Only the room asks for every pod; the engine's own say why it is down.
		var only []client.ListOption
		if runs {
			only = []client.ListOption{client.InNamespace(cell.SystemNamespace), client.MatchingLabels{"app.kubernetes.io/name": scanEngine}}
		}
		if err := s.Reader.List(ctx, &pods, only...); err != nil {
			return err
		}
		st.Need = cell.PodMemory(&corev1.Pod{Spec: engine.Spec.Template.Spec})
		fits := true
		if !runs {
			if fits, err = s.room(ctx, pods.Items, &st); err != nil {
				return err
			}
		}
		if fits || mode == cell.ScanOn {
			st.Phase, st.Armed = cell.ScanPhaseStarting, was.Armed
		} else {
			st.Phase = cell.ScanPhaseNoRoom
		}
	}
	running := st.Phase == cell.ScanPhaseStarting
	if err := s.run(ctx, used, running, engine); err != nil {
		return err
	}
	if running {
		s.ask(ctx, &st, pods.Items)
	}
	// Since is when people saw it change: on and down are told apart, a
	// restart of the engine within its start is not.
	if st.Since = was.Since; st.Phase != was.Phase || was.Since.IsZero() {
		st.Since = time.Now().UTC().Truncate(time.Second)
	}
	if reflect.DeepEqual(st, was) {
		return nil
	}
	raw, err := json.Marshal(st)
	if err != nil {
		return err
	}
	_, err = serverApply(ctx, s.Client, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ScanStateMap},
		Data: map[string]string{cell.ScanStateKey: string(raw)}})
	return err
}

// room is whether a machine has the memory the engine asks for (pick). The
// extras make way for it.
func (s *Scanner) room(ctx context.Context, pods []corev1.Pod, st *cell.ScanState) (bool, error) {
	var nodes corev1.NodeList
	if err := s.Reader.List(ctx, &nodes); err != nil {
		return false, err
	}
	mode, err := extraModes(ctx, s.Client)
	if err != nil {
		return false, err
	}
	_, st.Machine, st.Free, st.Why = pick(machineRoom(nodes.Items, withoutExtras(pods, mode)), st.Need)
	return st.Why == "", nil
}

// run brings the two parts up or down. Scaled to nothing, not removed, as
// the operator may not delete in the system namespace.
func (s *Scanner) run(ctx context.Context, front, engine bool, dep *appsv1.Deployment) error {
	for _, d := range []struct {
		on    bool
		name  string
		image string
		dep   *appsv1.Deployment
	}{{front, cell.Scan, s.Front, scanFrontDeployment(s.Front)}, {engine, scanEngine, s.Image, dep}} {
		if !d.on {
			if err := patchService(ctx, s.Client, d.name, `{"spec":{"replicas":0}}`); err != nil {
				return err
			}
			continue
		}
		if d.image == "" {
			return fmt.Errorf("%s: its image is not set (CLAMAV_IMAGE, AGENT_IMAGE)", d.name)
		}
		if d.name == cell.Scan {
			// The front's key to the platform API, made once.
			key := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Scan}, StringData: map[string]string{"key": token()}}
			if err := s.Client.Get(ctx, system(cell.Scan), &corev1.Secret{}); apierrors.IsNotFound(err) {
				if err := s.Client.Create(ctx, key); err != nil && !apierrors.IsAlreadyExists(err) {
					return err
				}
			} else if err != nil {
				return err
			}
		}
		if _, err := serverApply(ctx, s.Client, d.dep); err != nil {
			return err
		}
	}
	return nil
}

// ask completes the state of a scanner that should run with what the front
// says, and with why when it does not check.
func (s *Scanner) ask(ctx context.Context, st *cell.ScanState, pods []corev1.Pod) {
	err := func() error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, cmp.Or(s.Status, "http://"+cell.Scan+"."+cell.SystemNamespace+".svc.cluster.local:"+strconv.Itoa(cell.ScanHTTP)+"/status"), nil)
		if err != nil {
			return err
		}
		resp, err := s.HTTP.Do(req)
		if err != nil {
			return err
		}
		defer func() { _ = resp.Body.Close() }()
		return json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&st.ScanStatus)
	}()
	if err == nil && st.Down == "" && st.Signatures != "" {
		st.Phase, st.Armed, st.Why = cell.ScanPhaseOn, true, ""
		if st.Old(time.Now()) {
			st.Error = s.updateError(ctx, pods)
		}
		return
	}
	// Dialing a pod that is not there says nothing people can use; the
	// cluster knows why it is not.
	st.Down = ""
	if st.Armed {
		st.Phase = cell.ScanPhaseDown
	}
	st.Why = s.why(ctx, pods, st)
}

// why is why the scanner does not answer, in words for an admin.
func (s *Scanner) why(ctx context.Context, pods []corev1.Pod, st *cell.ScanState) string {
	p := podOf(pods, scanEngine)
	if p == nil {
		return "its engine is being set up"
	}
	for _, c := range p.Status.Conditions {
		if c.Type == corev1.PodScheduled && c.Status == corev1.ConditionFalse {
			if strings.Contains(c.Message, "memory") {
				return "no machine has the memory it needs"
			}
			return "no machine can run it: " + c.Message
		}
	}
	if why := podWhy(p); why != "" {
		return why
	}
	if st.Signatures == "" {
		if e := s.updateError(ctx, pods); e != "" {
			return "it cannot download its signatures: " + e
		}
		return "it downloads its signatures, which takes a few minutes the first time"
	}
	return "it starts"
}

// podWhy is why a pod on a machine does not run, "" when it says nothing.
func podWhy(p *corev1.Pod) string {
	for _, c := range p.Status.ContainerStatuses {
		if w := c.State.Waiting; w != nil && (w.Reason == "ErrImagePull" || w.Reason == "ImagePullBackOff") {
			return "its image cannot be downloaded"
		}
		for _, t := range []*corev1.ContainerStateTerminated{c.State.Terminated, c.LastTerminationState.Terminated} {
			if t != nil && t.Reason == "OOMKilled" {
				return "it ran out of memory and starts again"
			}
		}
	}
	return ""
}

// updateError is why the last update of the signatures failed, "" when it
// did not, from the updater's log.
func (s *Scanner) updateError(ctx context.Context, pods []corev1.Pod) string {
	p := podOf(pods, scanEngine)
	if p == nil || s.Logs == nil {
		return ""
	}
	raw, err := s.Logs(ctx, p.Namespace, p.Name, "signatures", false, 256<<10)
	if err != nil {
		return ""
	}
	return lastUpdateError(string(raw))
}

// lastUpdateError is the first error of the last round in freshclam's log;
// each round starts with "update process started".
func lastUpdateError(log string) string {
	if i := strings.LastIndex(log, "update process started"); i >= 0 {
		log = log[i:]
	}
	_, e, found := strings.Cut(log, "ERROR: ")
	if !found {
		return ""
	}
	e, _, _ = strings.Cut(e, "\n")
	return strings.TrimSpace(e)
}

// podOf is the newest pod of a platform service.
func podOf(pods []corev1.Pod, name string) *corev1.Pod {
	var out *corev1.Pod
	for i := range pods {
		if p := &pods[i]; p.Namespace == cell.SystemNamespace && p.Labels["app.kubernetes.io/name"] == name && p.DeletionTimestamp.IsZero() &&
			(out == nil || p.CreationTimestamp.After(out.CreationTimestamp.Time)) {
			out = p
		}
	}
	return out
}

// scanSecure is what every container of the scanner runs as.
func scanSecure() *corev1.SecurityContext {
	return &corev1.SecurityContext{AllowPrivilegeEscalation: ptr(false), ReadOnlyRootFilesystem: ptr(true),
		Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}}}
}

func scanPort(name string, port int32) corev1.ContainerPort {
	return corev1.ContainerPort{Name: name, ContainerPort: port}
}

// scanFrontDeployment is what apps and the mail server reach. Files on
// their way lie on its disk: as many at once and as large as it takes.
func scanFrontDeployment(image string) *appsv1.Deployment {
	labels := map[string]string{"app.kubernetes.io/name": cell.Scan}
	return &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Scan, Labels: labels},
		Spec: appsv1.DeploymentSpec{
			Replicas: ptr(int32(1)),
			Selector: &metav1.LabelSelector{MatchLabels: labels},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: labels},
				Spec: corev1.PodSpec{
					EnableServiceLinks: ptr(false), AutomountServiceAccountToken: ptr(false),
					// On the first machine, as everything from the platform
					// image (E-61).
					NodeSelector: map[string]string{"node-role.kubernetes.io/control-plane": "true"},
					SecurityContext: &corev1.PodSecurityContext{RunAsNonRoot: ptr(true), RunAsUser: ptr(scanUser), RunAsGroup: ptr(scanUser), FSGroup: ptr(scanUser),
						SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault}},
					Containers: []corev1.Container{{
						Name: "front", Image: image, ImagePullPolicy: corev1.PullIfNotPresent, Command: []string{"/filescan"},
						Env: []corev1.EnvVar{
							{Name: "CLAMD", Value: scanEngine + "." + cell.SystemNamespace + ".svc.cluster.local:" + strconv.Itoa(cell.ScanClamd)},
							{Name: "SPOOL", Value: "/spool"},
							{Name: "STATE", Value: "/state/" + cell.ScanStateKey},
							{Name: "CELL_API", Value: "http://cell-api." + cell.SystemNamespace + ".svc.cluster.local"},
							{Name: "CELL_API_KEY", ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
								LocalObjectReference: corev1.LocalObjectReference{Name: cell.Scan}, Key: "key"}}},
						},
						Ports:          []corev1.ContainerPort{scanPort("icap", cell.ScanICAP), scanPort("clamd", cell.ScanClamd), scanPort("milter", cell.ScanMilter), scanPort("status", cell.ScanHTTP)},
						ReadinessProbe: &corev1.Probe{ProbeHandler: corev1.ProbeHandler{TCPSocket: &corev1.TCPSocketAction{Port: intstr.FromString("icap")}}, PeriodSeconds: 5},
						VolumeMounts:   []corev1.VolumeMount{{Name: "spool", MountPath: "/spool"}, {Name: "state", MountPath: "/state", ReadOnly: true}},
						Resources: corev1.ResourceRequirements{
							Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("10m"), corev1.ResourceMemory: resource.MustParse("16Mi")},
							Limits:   corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("128Mi")},
						},
						SecurityContext: scanSecure(),
					}},
					Volumes: []corev1.Volume{
						{Name: "spool", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{SizeLimit: ptr(resource.MustParse("4Gi"))}}},
						// Without a state yet, nothing is checked.
						{Name: "state", VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{
							LocalObjectReference: corev1.LocalObjectReference{Name: cell.ScanStateMap}, Optional: ptr(true)}}},
					},
				},
			},
		},
	}
}

// scanStart waits for the first download before it starts clamd, which ends
// without signatures.
const scanStart = `until ls /signatures/main.c[lv]d /signatures/daily.c[lv]d >/dev/null 2>&1; do sleep 2; done
exec clamd --config-file=/settings/clamd.conf`

// scanAlive asks clamd whether it still answers. A clamd that hangs takes every
// connection, so its open port says nothing, and all mail from outside waits for
// it (E-1244). While it is not started it waits for signatures and is fine. The
// image's own clamdscan --ping fails on a machine without IPv6.
const scanAlive = `[ "$(cat /proc/1/comm)" != clamd ] || [ "$(echo PING | nc -w 20 127.0.0.1 3310)" = PONG ]`

// scanUpdate fetches new signatures every three hours, and every five
// minutes while that fails. freshclam itself waits when a mirror asks it to.
const scanUpdate = `while :; do
  if freshclam --config-file=/settings/freshclam.conf --stdout; then sleep 10800; else sleep 300; fi
done`

// scanEngineDeployment is ClamAV: clamd and the updater of its signatures.
//
// Its memory is measured (clamd 1.5.5 with the 3.6 million signatures of
// December 2026): 950 MiB, also after it loaded new ones, as it hands back
// what the old ones took (E-1473); with four archives of 100 MB at once while
// it loads, it is killed at a limit of 1.5 GiB and runs through at 2 GiB. The
// updater peaks at 190 MiB.
func scanEngineDeployment(image string) *appsv1.Deployment {
	labels := map[string]string{"app.kubernetes.io/name": scanEngine}
	shell := func(name, script string, mounts []corev1.VolumeMount, request, limit string) corev1.Container {
		return corev1.Container{Name: name, Image: image, Command: []string{"/bin/sh", "-c", script}, VolumeMounts: mounts,
			Resources: corev1.ResourceRequirements{
				Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("20m"), corev1.ResourceMemory: resource.MustParse(request)},
				Limits:   corev1.ResourceList{corev1.ResourceMemory: resource.MustParse(limit)},
			},
			SecurityContext: scanSecure()}
	}
	settings := corev1.VolumeMount{Name: "settings", MountPath: "/settings", ReadOnly: true}
	clamd := shell("clamd", scanStart, []corev1.VolumeMount{settings, {Name: "signatures", MountPath: "/signatures", ReadOnly: true}, {Name: "tmp", MountPath: "/tmp"}}, "1100Mi", "2Gi")
	// glibc keeps the room of the old signatures otherwise, 100 MiB of it.
	clamd.Env = []corev1.EnvVar{{Name: "MALLOC_TRIM_THRESHOLD_", Value: "131072"}}
	clamd.Ports = []corev1.ContainerPort{scanPort("clamd", cell.ScanClamd)}
	clamd.ReadinessProbe = &corev1.Probe{ProbeHandler: corev1.ProbeHandler{TCPSocket: &corev1.TCPSocketAction{Port: intstr.FromString("clamd")}}, PeriodSeconds: 5}
	// clamd says nothing while it loads new signatures, as those before go first
	// (ConcurrentDatabaseReload), and it lets running checks end before, up to
	// four minutes each: ten minutes of silence are none of that.
	clamd.LivenessProbe = &corev1.Probe{ProbeHandler: corev1.ProbeHandler{Exec: &corev1.ExecAction{Command: []string{"/bin/sh", "-c", scanAlive}}},
		PeriodSeconds: 60, TimeoutSeconds: 30, FailureThreshold: 10}
	update := shell("signatures", scanUpdate, []corev1.VolumeMount{settings, {Name: "signatures", MountPath: "/signatures"}, {Name: "tmp", MountPath: "/tmp", SubPath: "update"}}, "32Mi", "512Mi")
	return &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: scanEngine, Labels: labels},
		Spec: appsv1.DeploymentSpec{
			Replicas: ptr(int32(1)),
			Selector: &metav1.LabelSelector{MatchLabels: labels},
			// The volume mounts on one pod at a time.
			Strategy: appsv1.DeploymentStrategy{Type: appsv1.RecreateDeploymentStrategyType},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: labels},
				Spec: corev1.PodSpec{
					EnableServiceLinks: ptr(false), AutomountServiceAccountToken: ptr(false), TerminationGracePeriodSeconds: ptr(int64(10)),
					// Better on a joined machine: the first one carries the
					// platform.
					Affinity: &corev1.Affinity{NodeAffinity: &corev1.NodeAffinity{PreferredDuringSchedulingIgnoredDuringExecution: []corev1.PreferredSchedulingTerm{{
						Weight: 100, Preference: corev1.NodeSelectorTerm{MatchExpressions: []corev1.NodeSelectorRequirement{
							{Key: "node-role.kubernetes.io/control-plane", Operator: corev1.NodeSelectorOpDoesNotExist}}}}}}},
					SecurityContext: &corev1.PodSecurityContext{RunAsNonRoot: ptr(true), RunAsUser: ptr(scanUser), RunAsGroup: ptr(scanUser), FSGroup: ptr(scanUser),
						SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault}},
					Containers: []corev1.Container{clamd, update},
					Volumes: []corev1.Volume{
						{Name: "settings", VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{LocalObjectReference: corev1.LocalObjectReference{Name: scanEngine}}}},
						{Name: "signatures", VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: scanEngine}}},
						{Name: "tmp", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{SizeLimit: ptr(resource.MustParse("4Gi"))}}},
					},
				},
			},
		},
	}
}
