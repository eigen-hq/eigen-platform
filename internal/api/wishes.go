package api

import (
	"io"
	"net/http"
	"slices"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/util/retry"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// What a person's own app reaches outside its walls is its owner's to
// allow (E-491): asked by its deploy, or read from the log of the app that
// runs and fails without it. Their assistant answers when they told it to
// (E-710); an agent and an app acting for them decide neither.

type allowRequest struct {
	Allow  []string `json:"allow"`
	Refuse []string `json:"refuse"`
}

// allowDeploy records which of a deploy's asks the person allows. What
// they refuse goes out of the manifest; the app is installed without it.
func (s *Server) allowDeploy(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req allowRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	var d *cellv1.Deploy
	err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var err error
		if d, err = s.deploy(r.Context(), r.PathValue("name")); err != nil {
			return err
		}
		st := d.Spec.Start
		switch {
		case st == nil || len(d.Status.Asks) == 0 || d.Spec.Cancelled:
			return errorf(http.StatusConflict, "Nothing is asked here any more | Someone answered already, or it went on by itself. | Look at the install again. | raw: deploy %s", d.Name)
		case st.Owner != c.Username:
			return errorf(http.StatusForbidden, "This is someone's own app | %s belongs to %s, and only they say what it may reach. | Ask them.", st.Name, st.Owner)
		}
		asked := func(k string) bool {
			return slices.ContainsFunc(d.Status.Asks, func(a cellv1.Wish) bool { return a.Key == k })
		}
		for _, k := range slices.Concat(req.Allow, req.Refuse) {
			if !asked(k) {
				return errorf(http.StatusBadRequest, "The app does not ask for this any more | Its new version wants something else. | Load the page again. | raw: deploy %s, %q", d.Name, k)
			}
		}
		if slices.Contains(req.Allow, cellv1.WishModels) {
			if err := s.ownModelsOpen(r.Context(), d.Spec.Start.Owner); err != nil {
				return err
			}
		}
		for _, a := range d.Status.Asks {
			yes, no := slices.Contains(req.Allow, a.Key), slices.Contains(req.Refuse, a.Key)
			if yes == no {
				return errorf(http.StatusBadRequest, "Your decision is missing | The question is: %s | Choose one.", a.Key)
			}
		}
		d.Spec.Answers.Allowed = append(d.Spec.Answers.Allowed, req.Allow...)
		d.Spec.Answers.Refused = append(d.Spec.Answers.Refused, req.Refuse...)
		return s.Kube.Update(r.Context(), d)
	})
	if err != nil {
		return err
	}
	affects(r.Context(), "deploy/"+d.Name)
	writeJSON(w, http.StatusOK, s.viewDeployFor(r.Context(), c, d))
	return nil
}

type wishView struct {
	Key string `json:"key"`
	// Hosts are the servers the app did not find, the last first.
	Hosts []string `json:"hosts"`
	// Line is the newest line of its log that says so.
	Line string `json:"line"`
}

// listWishes reads from an own app's log what it tries to reach and may
// not: the owner sees one sentence and allows it (PUT .../setup).
func (s *Server) listWishes(w http.ResponseWriter, r *http.Request, c *Caller) error {
	app, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	if app.Spec.Owner != c.Username && c.Role != RoleAdmin {
		return errorf(http.StatusForbidden, "This is not your app | %s belongs to someone else or to everyone. | See yours under Your own apps.", app.Name)
	}
	out := []wishView{}
	// An assistant's log can hold what its person told it (E-505).
	if app.Spec.Owner == "" || app.Spec.Internet() || app.Spec.IsAssistant() {
		writeJSON(w, http.StatusOK, out)
		return nil
	}
	pods, ns, err := s.pods(r)
	if err != nil {
		return err
	}
	var wish wishView
	for i := range pods {
		for _, ct := range pods[i].Spec.Containers {
			for _, previous := range []bool{false, true} {
				// ponytail: the last 500 lines; a busy app's older wish
				// shows again when it tries again.
				stream, err := s.Pods.Pods(ns).GetLogs(pods[i].Name, &corev1.PodLogOptions{Container: ct.Name, Previous: previous, TailLines: new(int64(500)), LimitBytes: new(int64(512 << 10))}).Stream(r.Context())
				if err != nil {
					continue // it has not started, or ran once only
				}
				raw, err := io.ReadAll(stream)
				_ = stream.Close()
				if err != nil {
					return err
				}
				lines := strings.Split(string(raw), "\n")
				slices.Reverse(lines)
				for _, l := range lines {
					host := cell.OutsideName(l)
					if host == "" || slices.Contains(wish.Hosts, host) || len(wish.Hosts) == 5 {
						continue
					}
					if wish.Line == "" {
						wish.Line = cell.WithholdText(l[:min(len(l), 500)])
					}
					wish.Hosts = append(wish.Hosts, host)
				}
			}
		}
	}
	if len(wish.Hosts) > 0 {
		wish.Key = cellv1.WishInternet
		out = append(out, wish)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}
