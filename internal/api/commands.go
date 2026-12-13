package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/util/wait"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// An app's own admin commands (E-531): the manifest declares them, the
// operator runs them in the app's container as a change.

type appCommandView struct {
	Name        string                `json:"name"`
	Description string                `json:"description"`
	Effect      string                `json:"effect"`
	Params      []cellv1.CommandParam `json:"params"`
}

func (s *Server) listAppCommands(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	app, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	out := []appCommandView{}
	if app.Spec.Admin != nil {
		for _, c := range app.Spec.Admin.Commands {
			p := c.Params
			if p == nil {
				p = []cellv1.CommandParam{}
			}
			out = append(out, appCommandView{Name: c.Name, Description: c.Description, Effect: c.Effect, Params: p})
		}
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// appCommand is an admin command of an app with its arguments, checked.
type appCommand struct {
	app  string
	cmd  cellv1.AdminCommand
	args map[string]string
}

// appCommandOf finds the command and checks the arguments against it.
func appCommandOf(app *cellv1.App, name string, args map[string]string) (appCommand, error) {
	c, ok := app.Spec.AdminCommand(name)
	if !ok {
		names := []string{}
		if app.Spec.Admin != nil {
			for _, c := range app.Spec.Admin.Commands {
				names = append(names, c.Name)
			}
		}
		if len(names) == 0 {
			return appCommand{}, &Error{Status: http.StatusNotFound, Code: "no-admin-commands", Msg: fmt.Sprintf("App %s declares no admin commands", app.Name),
				Detail: "The platform runs only the commands an app's manifest declares, so nothing about an app is guessed.",
				Next:   []Step{{Text: "Use the app's tools (listAppTools), or ask an admin to do it in the app."}}}
		}
		return appCommand{}, errorf(http.StatusNotFound, "app %s has no command %s; it has %s", app.Name, name, strings.Join(names, ", "))
	}
	if _, err := c.Resolve(args); err != nil {
		return appCommand{}, errorf(http.StatusBadRequest, "%v", err)
	}
	return appCommand{app: app.Name, cmd: c, args: args}, nil
}

// says is the command in words: what it does and with what.
func (a appCommand) says() string {
	var args []string
	for _, p := range a.cmd.Params {
		args = append(args, p.Name+" "+a.args[p.Name])
	}
	s := "In " + a.app + ", run " + a.cmd.Name
	if len(args) > 0 {
		s += " with " + strings.Join(args, ", ")
	}
	if a.cmd.Effect == cellv1.EffectDelete {
		s += " (it deletes)"
	}
	return s
}

func (a appCommand) risk() string {
	switch a.cmd.Effect {
	case cellv1.EffectRead, cellv1.EffectAdd:
		return "low"
	case cellv1.EffectChange:
		return "medium"
	}
	return "high"
}

func (a appCommand) spec(reason string) cellv1.ChangeRequestSpec {
	if reason == "" {
		reason = a.says()
	}
	return cellv1.ChangeRequestSpec{App: a.app, Action: "command", Reason: reason, Risk: a.risk(),
		Command: &cellv1.ChangeCommand{Name: a.cmd.Name, Args: a.args, Effect: a.cmd.Effect}}
}

// commandWait bounds how long a call waits for a command that applies
// itself: below the agents' 60 s per call. One that runs longer answers
// with its change, still running.
var commandWait = 45 * time.Second

// runAppCommand records the command as a change. One that applies itself
// the call waits for, so the caller gets what it printed.
func (s *Server) runAppCommand(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		Args   map[string]string `json:"args"`
		Reason string            `json:"reason"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	app, err := s.app(ctx, r.PathValue("name"))
	if err != nil {
		return err
	}
	ac, err := appCommandOf(app, r.PathValue("command"), req.Args)
	if err != nil {
		return err
	}
	cr, err := s.newChange(ctx, c, ac.spec(req.Reason))
	if err != nil {
		return err
	}
	if cr.Spec.Approval.Decision != "Approved" {
		writeJSON(w, http.StatusAccepted, changeForAgent(c, viewChange(cr)))
		return nil
	}
	done, err := s.commandEnded(ctx, cr.Name, min(ac.cmd.Timeout()+5*time.Second, commandWait))
	if err != nil {
		return err
	}
	status := http.StatusOK
	if !done.Status.Phase.Ended() {
		status = http.StatusAccepted
	}
	writeJSON(w, status, changeForAgent(c, viewChange(done)))
	return nil
}

// commandEnded waits up to limit for the change to end and returns it as
// it is then.
func (s *Server) commandEnded(ctx context.Context, name string, limit time.Duration) (*cellv1.ChangeRequest, error) {
	var cr cellv1.ChangeRequest
	err := wait.PollUntilContextTimeout(ctx, time.Second, limit, true, func(ctx context.Context) (bool, error) {
		if err := s.Kube.Get(ctx, client.ObjectKey{Name: name}, &cr); err != nil {
			return false, client.IgnoreNotFound(err)
		}
		return cr.Status.Phase.Ended(), nil
	})
	if err != nil && !wait.Interrupted(err) {
		return nil, err
	}
	return &cr, nil
}

// runCommandStep runs a plan's command step as the admin who approved the
// plan: the change it records is approved with the plan.
func (s *Server) runCommandStep(ctx context.Context, c *Caller, st planStep, r *stepResult) error {
	cmd := st.Command
	app, err := s.app(ctx, cmd.App)
	if err != nil {
		return err
	}
	ac, err := appCommandOf(app, cmd.Command, cmd.Args)
	if err != nil {
		return err
	}
	if ac.cmd.Effect == cellv1.EffectRead {
		return errorf(http.StatusBadRequest, "%s only reads: it runs at once with runAppCommand, not in a plan", ac.cmd.Name)
	}
	cr, err := s.newChange(ctx, c, ac.spec(st.Why))
	if err != nil {
		return err
	}
	r.Outcome, r.Change = stepStarted, cr.Name
	return s.approveAs(ctx, c, cr.Name)
}
