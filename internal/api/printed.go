package api

import (
	"io"
	"net/http"
	"slices"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// printedHead is how much of the start of each log printedValues reads.
const printedHead = 256 << 10

type printedView struct {
	cell.PrintedValue
	Pod       string `json:"pod"`
	Container string `json:"container"`
}

// printedValues are the values an app's containers printed for people when
// they started (E-413): a setup token, a first admin's password. Found by
// rule in the start of each log of the app's own pods, so no app has to
// change for it. For people only, an admin or the owner of a personal app:
// an agent, an assistant (no x-assistant) and support read these lines
// withheld. ponytail: a log the runtime rotated or a pod that went loses
// what it printed once; keep the values in a Secret when that bites.
func (s *Server) printedValues(w http.ResponseWriter, r *http.Request, c *Caller) error {
	app, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	admin := c.Role == RoleAdmin && !forViewer(c)
	if withholds(c) || agentOf(r.Context()) != nil || !admin && (app.Spec.Owner == "" || app.Spec.Owner != c.Username) {
		return errorf(http.StatusForbidden, "only an admin or the app's owner reads what app %s printed for people", app.Name)
	}
	pods, ns, err := s.pods(r)
	if err != nil {
		return err
	}
	out := []printedView{}
	seen := map[string]bool{}
	limit := int64(printedHead)
	for _, pod := range pods {
		if platformPod(&pod) {
			continue
		}
		statuses := append(slices.Clone(pod.Status.InitContainerStatuses), pod.Status.ContainerStatuses...)
		for _, st := range statuses {
			for _, previous := range []bool{false, true} {
				if previous && st.RestartCount == 0 {
					continue
				}
				opts := &corev1.PodLogOptions{Container: st.Name, Previous: previous, LimitBytes: &limit}
				stream, err := s.Pods.Pods(ns).GetLogs(pod.Name, opts).Stream(r.Context())
				if apierrors.IsBadRequest(err) { // not started yet, or no run before
					continue
				}
				if err != nil {
					return err
				}
				raw, err := io.ReadAll(stream)
				_ = stream.Close()
				if err != nil {
					return err
				}
				for _, v := range cell.PrintedValues(string(raw)) {
					if !seen[v.Value] {
						seen[v.Value] = true
						out = append(out, printedView{PrintedValue: v, Pod: pod.Name, Container: st.Name})
					}
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"values": out})
	return nil
}

// platformPod is a pod the platform runs in an app's namespace, not the
// app: its database, a backup, the login proxy.
func platformPod(p *corev1.Pod) bool {
	c := p.Labels["app.kubernetes.io/component"]
	return c == "cell-backup" || c == "login-proxy" || p.Labels["app.kubernetes.io/managed-by"] == "cloudnative-pg"
}
