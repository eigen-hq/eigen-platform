package controller

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// What keeps a person's own app from starting, in words they can act on
// (E-490). Rules read it from the end of the log the kubelet keeps of a
// container that ended with an error; no model.

// notInSandbox is how programs say that the kernel lacks what they ask for:
// gVisor answers ENOSYS to a system call it does not have.
var notInSandbox = regexp.MustCompile(`(?i)function not implemented|\bENOSYS\b|os error 38\b|/dev/(kvm|fuse|net/tun|nvidia\w*)\b.*(no such|not found|denied|not permitted)`)

// reasonOwnApp is the reason of the workload's condition when ownAppWhy
// knows why: its message is a whole sentence.
const reasonOwnApp = "OwnApp"

// cannotRun is what people read of an app the sandbox cannot run, with the
// program's words in it, and the way out. No other manifest helps, so a
// deploy ends with it: sandboxStops finds it in a change's message.
const cannotRun = `The app needs something of the machine that own apps do not get, as they run in a sandbox ("%s"). An admin can run this one as a company app`

var sandboxStops = regexp.MustCompile(strings.Replace(regexp.QuoteMeta(cannotRun), "%s", ".*", 1))

// ownAppWhy says why the pods of a person's own app do not stay up, ""
// when the logs show none of the causes it knows.
func (r *AppReconciler) ownAppWhy(ctx context.Context, app *cellv1.App) (string, error) {
	var pods corev1.PodList
	if err := r.List(ctx, &pods, client.InNamespace(Namespace(app.Name)), client.MatchingLabels{cellv1.LabelApp: app.Name}); err != nil {
		return "", err
	}
	for _, p := range pods.Items {
		for _, c := range slices.Concat(p.Status.InitContainerStatuses, p.Status.ContainerStatuses) {
			for _, t := range []*corev1.ContainerStateTerminated{c.State.Terminated, c.LastTerminationState.Terminated} {
				if t == nil || t.ExitCode == 0 {
					continue
				}
				if t.Reason == "OOMKilled" {
					return "The app needs more memory than it may take, so it was stopped. Ask an agent to give it more, or choose a smaller setting in the app.", nil
				}
				if m := notInSandbox.FindString(t.Message); m != "" {
					return fmt.Sprintf(cannotRun, m) + ".", nil
				}
			}
		}
	}
	return "", nil
}
