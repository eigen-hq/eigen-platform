package controller

import (
	"context"
	"regexp"
	"slices"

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
					return "The app needs more memory than it may take, so it was stopped. Give it more room, or use a smaller setting in the app.", nil
				}
				if m := notInSandbox.FindString(t.Message); m != "" {
					return "The app asks the machine for something that apps in the sandbox do not get (\"" + m + "\"). Everyone's own apps run in the sandbox; an admin can run this one as a company app.", nil
				}
			}
		}
	}
	return "", nil
}
