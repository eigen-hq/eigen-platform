package controller

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Time limits of the platform's one-off work (E-520): no Job and no wait
// of a backup, an export or a restore lasts for good, and one that reaches
// its limit ends with what happened.
const (
	// stallAfter ends a copy that made no progress: no CPU time and no
	// bytes on the network. The size of a copy varies too much for a
	// fixed limit to fit them all.
	stallAfter = 10 * time.Minute
	// startWithin fails a run whose pod did not start, or whose database
	// did not start its backup.
	startWithin = 15 * time.Minute
	// sayWhyAfter is when a backup that has not started says why.
	sayWhyAfter = time.Minute
	// brokenWithin is startWithin for the database of an app that does not
	// run, before the change that is to set it right (E-1243).
	brokenWithin = 3 * time.Minute
	// copyLimit is the ceiling of a backup, an export of an app and a
	// restore's copy, however big: two thirds of a day, so a daily backup
	// never runs into the next.
	copyLimit = 12 * time.Hour
	// shortLimit is the ceiling of a lookup in the target or a keep mark.
	shortLimit = 30 * time.Minute
	// stalledExit is the watchdog's exit code: the Job fails at once,
	// without its retry.
	stalledExit = 124
)

// watchdogScript runs a container's command ("$@", after the step) and
// ends it once the container made no progress for $STALL seconds: no CPU
// time in its cgroup and no bytes on the pod's network. It then puts
// "stalled <seconds> <step>" last in the termination message and exits
// 124. A script names its own steps into /tmp/step. A TERM (the pod's
// deadline, a stop) reaches the command. Without cgroup v2's cpu.stat
// nothing tells idle from busy: it does not watch.
const watchdogScript = `printf %s "$1" > /tmp/step
shift
child=
trap 'if [ -e /tmp/stalled ]; then cat /tmp/stalled >> /dev/termination-log; exit 124; fi' EXIT
trap '[ -z "$child" ] || { kill -TERM "$child" 2>/dev/null; wait "$child"; }; exit 143' TERM
net() {
  n=0
  { read -r _; read -r _; while IFS=': ' read -r _ rx _ _ _ _ _ _ _ tx _; do n=$((n + rx + tx)); done; } < /proc/net/dev
  echo "$n"
}
if [ -r /sys/fs/cgroup/cpu.stat ]; then (
  trap - EXIT TERM
  tick=${TICK:-30} idle=0 net=$(net)
  read -r _ cpu < /sys/fs/cgroup/cpu.stat
  while sleep "$tick"; do
    c=$cpu n=$net net=$(net)
    read -r _ cpu < /sys/fs/cgroup/cpu.stat
    if [ $((cpu - c)) -ge 500000 ] || [ $((net - n)) -ge 65536 ]; then idle=0; else idle=$((idle + tick)); fi
    [ "$idle" -ge "$STALL" ] || continue
    printf '\nstalled %s %s\n' "$idle" "$(cat /tmp/step)" > /tmp/stalled
    kill -TERM $$ 2>/dev/null
    kill -TERM -1 2>/dev/null
    sleep 30
    kill -KILL -1 2>/dev/null
    exit 0
  done
) & fi
"$@" &
child=$!
wait "$child"`

// copySteps say what each container of a copy does, for a backup or an
// export (false) and a restore (true), in the words of a failure. A
// database's load is left out: the server builds its indexes while the
// client waits, which looks like no progress; its ceiling still holds.
var copySteps = map[bool]map[string]string{
	false: {"restic": "reaching the backup target", "bucket-oldest": "reaching the backup target", exportMain: "the copy to the export", "database": "the dump of the database", "bucket": "the copy of the app's bucket"},
	true:  {"restic": "the copy back from the backup target", exportMain: "the copy back from the export", "bucket": "the copy back into the app's bucket"},
}

// limited gives job its ceiling. With watch, its containers named in
// copySteps run under the watchdog and the Job fails at once when the
// watchdog stopped one. Call it once the Job has all its containers.
func limited(job *batchv1.Job, limit time.Duration, watch, restore bool) {
	job.Spec.ActiveDeadlineSeconds = ptr(int64(limit / time.Second))
	if !watch {
		return
	}
	job.Spec.PodFailurePolicy = &batchv1.PodFailurePolicy{Rules: []batchv1.PodFailurePolicyRule{{
		Action:      batchv1.PodFailurePolicyActionFailJob,
		OnExitCodes: &batchv1.PodFailurePolicyOnExitCodesRequirement{Operator: batchv1.PodFailurePolicyOnExitCodesOpIn, Values: []int32{stalledExit}},
	}, madeRoom}}
	spec := &job.Spec.Template.Spec
	for _, cs := range [][]corev1.Container{spec.InitContainers, spec.Containers} {
		for i := range cs {
			c := &cs[i]
			step, ok := copySteps[restore][c.Name]
			if !ok {
				continue
			}
			c.Command = append([]string{"sh", "-c", literal(watchdogScript), "watchdog", step}, append(c.Command, c.Args...)...)
			c.Args = nil
			c.Env = append(c.Env, corev1.EnvVar{Name: "STALL", Value: strconv.Itoa(int(stallAfter / time.Second))})
		}
	}
}

// cutStalled takes the watchdog's line out of a termination message: the
// rest, what the container did, and for how long it made no progress.
func cutStalled(message string) (rest, step string, idle time.Duration) {
	i := strings.LastIndex(message, "stalled ")
	if i < 0 || i > 0 && message[i-1] != '\n' {
		return message, "", 0
	}
	line, after, _ := strings.Cut(message[i+len("stalled "):], "\n")
	secs, step, _ := strings.Cut(line, " ")
	n, err := strconv.Atoi(secs)
	if err != nil {
		return message, "", 0
	}
	return strings.TrimRight(message[:i], "\n") + after, step, time.Duration(n) * time.Second
}

// limitHit is why a run's Job ended at a time limit, and the evidence.
type limitHit struct {
	// Why is the step and what it waited for: "the copy to the backup
	// target made no progress for 10 minutes".
	Why string
	// Evidence is the Job's last log lines and its pods' warnings.
	Evidence string
}

// TailLogs returns the last lines of the log of container in pod.
type TailLogs func(ctx context.Context, ns, pod, container string, lines int64) ([]byte, error)

// PodTail is TailLogs through the Kubernetes API (pods/log).
func PodTail(cfg *rest.Config) (TailLogs, error) {
	cs, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, ns, pod, container string, lines int64) ([]byte, error) {
		limit := int64(8 << 10)
		stream, err := cs.CoreV1().Pods(ns).GetLogs(pod, &corev1.PodLogOptions{Container: container, TailLines: &lines, LimitBytes: &limit}).Stream(ctx)
		if apierrors.IsBadRequest(err) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		defer func() { _ = stream.Close() }()
		return io.ReadAll(io.LimitReader(stream, limit))
	}, nil
}

// jobPods are the pods of job, by its UID.
func jobPods(ctx context.Context, rd client.Reader, job *batchv1.Job) ([]corev1.Pod, error) {
	var pods corev1.PodList
	err := rd.List(ctx, &pods, client.InNamespace(job.Namespace), client.MatchingLabels{"batch.kubernetes.io/controller-uid": string(job.UID)})
	return pods.Items, err
}

// timeLimit tells whether a Job ended at a time limit: the watchdog
// stopped a container (exit 124), or the Job ran past its ceiling. It
// reads only a Job that ended.
func timeLimit(ctx context.Context, rd client.Reader, tail TailLogs, job *batchv1.Job) (*limitHit, error) {
	failed := slices.ContainsFunc(job.Status.Conditions, func(c batchv1.JobCondition) bool {
		return c.Type == batchv1.JobFailed && c.Status == corev1.ConditionTrue
	})
	if !failed {
		return nil, nil
	}
	pods, err := jobPods(ctx, rd, job)
	if err != nil {
		return nil, err
	}
	var hit *limitHit
	for _, p := range pods {
		for _, st := range append(p.Status.InitContainerStatuses, p.Status.ContainerStatuses...) {
			if t := st.State.Terminated; t != nil && t.ExitCode == stalledExit {
				_, step, idle := cutStalled(t.Message)
				step = cmp.Or(step, "the copy")
				hit = &limitHit{Why: fmt.Sprintf("%s made no progress for %s", step, cell.Took(cmp.Or(idle, stallAfter)))}
			}
		}
	}
	if hit == nil && slices.ContainsFunc(job.Status.Conditions, func(c batchv1.JobCondition) bool {
		return c.Type == batchv1.JobFailed && c.Reason == batchv1.JobReasonDeadlineExceeded
	}) {
		limit := time.Duration(0)
		if job.Spec.ActiveDeadlineSeconds != nil {
			limit = time.Duration(*job.Spec.ActiveDeadlineSeconds) * time.Second
		}
		hit = &limitHit{Why: "it ran longer than its limit of " + cell.Took(limit)}
	}
	if hit == nil {
		return nil, nil
	}
	hit.Evidence, err = jobEvidence(ctx, rd, tail, job, pods)
	return hit, err
}

// notStarted says why a Job's pod did not start within startWithin of the
// Job's start, or "" while it may still, and what Kubernetes said to it.
func notStarted(ctx context.Context, rd client.Reader, job *batchv1.Job, now time.Time) (why, raw string, err error) {
	if job.Status.StartTime == nil || now.Sub(job.Status.StartTime.Time) < startWithin {
		return "", "", nil
	}
	if why, raw, err = unstarted(ctx, rd, job); why != "" {
		why = "its job did not start within " + cell.Took(startWithin) + ": " + why
	}
	return why, raw, err
}

// unstarted says why no pod of a Job has started, for people and as
// Kubernetes puts it, or "" once one has. A pod whose init containers run
// has started.
func unstarted(ctx context.Context, rd client.Reader, job *batchv1.Job) (why, raw string, err error) {
	pods, err := jobPods(ctx, rd, job)
	if err != nil || ran(pods) {
		return "", "", err
	}
	for _, p := range pods {
		for _, c := range p.Status.Conditions {
			if c.Type == corev1.PodScheduled && c.Status == corev1.ConditionFalse {
				raw = c.Message
			}
		}
	}
	if raw == "" {
		if raw, err = podWarning(ctx, rd, job.Namespace, job.Name); err != nil {
			return "", "", err
		}
	}
	has := func(words ...string) bool {
		return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(strings.ToLower(raw), w) })
	}
	switch {
	case has("insufficient ", "too many pods"):
		return "there is no room for it on the machine", raw, nil
	case has("nodes are available"):
		return "the machine it needs takes no work right now", raw, nil
	case has("volume"):
		return "the app's storage is not connected to the machine yet", raw, nil
	case has("pull"):
		return "the program for it could not be downloaded", raw, nil
	}
	return "it takes longer than usual", raw, nil
}

// ran tells whether a container of one of pods has started.
func ran(pods []corev1.Pod) bool {
	return slices.ContainsFunc(pods, func(p corev1.Pod) bool {
		return p.Status.Phase != corev1.PodPending || slices.ContainsFunc(append(p.Status.InitContainerStatuses, p.Status.ContainerStatuses...), func(st corev1.ContainerStatus) bool {
			return st.State.Running != nil || st.State.Terminated != nil
		})
	})
}

// jobEvidence is what the Job left to show why: the last lines of each
// container that ran, and its pods' warnings, newest last.
func jobEvidence(ctx context.Context, rd client.Reader, tail TailLogs, job *batchv1.Job, pods []corev1.Pod) (string, error) {
	var parts []string
	for _, p := range pods {
		for _, st := range append(p.Status.InitContainerStatuses, p.Status.ContainerStatuses...) {
			if tail == nil || st.State.Running == nil && st.State.Terminated == nil {
				continue
			}
			out, err := tail(ctx, p.Namespace, p.Name, st.Name, 8)
			if err != nil {
				return "", err
			}
			if s := strings.TrimSpace(string(out)); s != "" {
				parts = append(parts, "Last lines of "+st.Name+": "+strings.Join(strings.Fields(s), " "))
			}
		}
	}
	warnings, err := podWarnings(ctx, rd, job.Namespace, job.Name, 3)
	if err != nil {
		return "", err
	}
	if len(warnings) > 0 {
		parts = append(parts, "Warnings: "+strings.Join(warnings, "; "))
	}
	s := strings.Join(parts, ". ")
	if len(s) > 1500 {
		s = s[len(s)-1500:]
	}
	return s, nil
}

// podWarnings are the last n warnings Kubernetes gave about the pods of
// job, oldest first.
func podWarnings(ctx context.Context, rd client.Reader, ns, job string, n int) ([]string, error) {
	var events corev1.EventList
	if err := rd.List(ctx, &events, client.InNamespace(ns)); err != nil {
		return nil, err
	}
	type warning struct {
		at  time.Time
		msg string
	}
	var ws []warning
	for _, e := range events.Items {
		if e.Type != corev1.EventTypeWarning || e.InvolvedObject.Kind != "Pod" || !strings.HasPrefix(e.InvolvedObject.Name, job+"-") {
			continue
		}
		at := e.LastTimestamp.Time
		if e.Series != nil {
			at = e.Series.LastObservedTime.Time
		}
		ws = append(ws, warning{cmp.Or(at, e.EventTime.Time, e.CreationTimestamp.Time), e.Message})
	}
	slices.SortFunc(ws, func(a, b warning) int { return a.at.Compare(b.at) })
	var out []string
	for _, w := range ws[max(0, len(ws)-n):] {
		out = append(out, w.msg)
	}
	return out, nil
}
