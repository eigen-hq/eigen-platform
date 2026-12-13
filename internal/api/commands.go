package api

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/util/wait"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// Commands in an app's container (E-531). Apps need not adapt: an agent
// finds out from the app's docs and its CLI's help what to run, and the
// operator runs it as a change. The manifest only keeps, as a cache a
// person approved, commands found before.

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

// commandRequest is a command in an app as an agent or admin asks for it:
// one the manifest keeps, by name, or one found out, as argv.
type commandRequest struct {
	Command   string            `json:"command,omitempty"`
	Args      map[string]string `json:"args,omitempty"`
	Argv      []string          `json:"argv,omitempty"`
	Container string            `json:"container,omitempty"`
	User      string            `json:"user,omitempty"`
	Effect    string            `json:"effect,omitempty"`
}

var (
	containerName = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)
	osUser        = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)
	helpProgram   = regexp.MustCompile(`^[A-Za-z0-9/][A-Za-z0-9/._+-]{0,199}$`)
	helpWord      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9:._@=+-]{0,199}$`)
)

// Programs that run what their arguments say, not one program a person
// reads: a shell, or one that starts another (E-531). A user is the user
// field, never runuser or sudo.
var wrappers = []string{"sh", "bash", "dash", "ash", "zsh", "ksh", "mksh", "fish", "csh", "tcsh", "busybox", "toybox",
	"env", "xargs", "nohup", "timeout", "nice", "ionice", "stdbuf", "chroot", "su", "sudo", "doas", "runuser", "setpriv",
	"nsenter", "unshare", "flock", "watch", "script", "time", "strace", "awk", "gawk", "mawk", "sed"}

// Interpreters run a script file of the app, never code given inline.
var interpreters = []string{"php", "python", "perl", "ruby", "node", "nodejs", "bun", "deno", "lua"}

// program is the name of argv's program without its path and version
// (python3.12 is python).
func program(argv0 string) string {
	return strings.TrimRight(path.Base(argv0), "0123456789.")
}

func checkPlace(container, user string) error {
	if container != "" && !containerName.MatchString(container) {
		return errorf(http.StatusBadRequest, "container %q: a container name of the app's pods", container)
	}
	if user != "" && !osUser.MatchString(user) {
		return errorf(http.StatusBadRequest, "user %q: a user of the container, such as www-data", user)
	}
	return nil
}

// checkArgv checks a command found out: one program and its arguments, run
// as given, which a person reads before it runs.
func checkArgv(argv []string) error {
	if len(argv) == 0 || len(argv) > 32 || strings.TrimSpace(argv[0]) == "" || strings.HasPrefix(argv[0], "-") {
		return errorf(http.StatusBadRequest, "argv is the program and its arguments, at most 32")
	}
	for _, a := range argv {
		if len(a) > 1000 {
			return errorf(http.StatusBadRequest, "an argument is at most 1000 characters")
		}
	}
	if n := len([]rune(cellv1.ArgvText(argv))); n > 2000 {
		return errorf(http.StatusBadRequest, "the command is %d characters: an admin reads it whole before it runs, so at most 2000", n)
	}
	p := program(argv[0])
	if slices.Contains(wrappers, p) {
		return &Error{Status: http.StatusBadRequest, Code: "no-shell", Msg: fmt.Sprintf("%s runs other commands", p),
			Detail: "A command in an app is one program with its arguments, which a person reads before it runs: no shell, and nothing that starts another program.",
			Next:   []Step{{Text: "Name the program itself in argv; run it as another user with user, not runuser or sudo."}}}
	}
	module := p == "python" && len(argv) > 1 && argv[1] == "-m" // a module of the app
	if slices.Contains(interpreters, p) && !module && (len(argv) < 2 || strings.HasPrefix(argv[1], "-")) {
		return &Error{Status: http.StatusBadRequest, Code: "no-inline-code", Msg: fmt.Sprintf("%s runs code given inline", p),
			Detail: "An interpreter runs a script file of the app here (php occ, python manage.py), never code in the command.",
			Next:   []Step{{Text: "Name the app's script after the interpreter, or the app's own CLI."}}}
	}
	return nil
}

// checkHelp checks the words of a help read, which runs with no person:
// the app's own program, called directly, and its subcommands, with --help
// right after the program. It may not run code it is given: no shell,
// wrapper or interpreter, and no path after the program. A program that
// reads no options at all is the one case left (E-531).
func checkHelp(words []string) error {
	if len(words) == 0 || len(words) > 6 {
		return errorf(http.StatusBadRequest, "words are the app's program and up to 5 subcommands, such as [\"/var/www/html/occ\", \"group:adduser\"]")
	}
	p := program(words[0])
	if !helpProgram.MatchString(words[0]) || slices.Contains(wrappers, p) || slices.Contains(interpreters, p) {
		return &Error{Status: http.StatusBadRequest, Code: "help-program", Msg: fmt.Sprintf("the help of %s is not read on its own", words[0]),
			Detail: "A help read runs with no person, so only a program that runs directly: no shell, wrapper or interpreter.",
			Next:   []Step{{Text: "Name the CLI's own file (it starts with #!), such as /var/www/html/occ."}, {Text: "Or run the interpreter with the script and its help as a command, which an admin approves.", Operation: "runAppCommand"}}}
	}
	for _, w := range words[1:] {
		if !helpWord.MatchString(w) {
			return errorf(http.StatusBadRequest, "word %q: a subcommand, without a path or a leading dash", w)
		}
	}
	return nil
}

// commandOf checks a command for app and makes it the change's.
func commandOf(app *cellv1.App, req commandRequest) (*cellv1.ChangeCommand, error) {
	if (req.Command == "") == (len(req.Argv) == 0) {
		return nil, errorf(http.StatusBadRequest, "name a command the app keeps (command, from listAppCommands) or one you found out (argv), not both")
	}
	if req.Command != "" {
		if req.Container != "" || req.User != "" || req.Effect != "" {
			return nil, errorf(http.StatusBadRequest, "a command the app keeps brings its own container, user and effect")
		}
		c, ok := app.Spec.AdminCommand(req.Command)
		if !ok {
			return nil, &Error{Status: http.StatusNotFound, Code: "no-such-command", Msg: fmt.Sprintf("App %s keeps no command %s", app.Name, req.Command),
				Detail: "listAppCommands has the commands found before; any other the app's docs and help name runs as argv.",
				Next:   []Step{{Text: "Read the app's commands.", Operation: "listAppCommands"}, {Text: "Read its CLI's help.", Operation: "readAppHelp"}}}
		}
		if _, err := c.Resolve(req.Args); err != nil {
			return nil, errorf(http.StatusBadRequest, "%v", err)
		}
		return &cellv1.ChangeCommand{Name: c.Name, Args: req.Args, Effect: c.Effect}, nil
	}
	if len(req.Args) > 0 {
		return nil, errorf(http.StatusBadRequest, "args are for a command the app keeps; put the arguments into argv")
	}
	if !slices.Contains([]string{cellv1.EffectRead, cellv1.EffectAdd, cellv1.EffectChange, cellv1.EffectDelete}, req.Effect) {
		return nil, errorf(http.StatusBadRequest, "effect: what you expect it to do, read, add, change or delete; an admin reads it with the command")
	}
	if err := checkArgv(req.Argv); err != nil {
		return nil, err
	}
	if err := checkPlace(req.Container, req.User); err != nil {
		return nil, err
	}
	return &cellv1.ChangeCommand{Argv: req.Argv, Container: req.Container, User: req.User, Effect: req.Effect}, nil
}

// commandSays is the command in words, as a person reads it before it
// runs: by name with its arguments, or exactly what runs.
func commandSays(app string, c *cellv1.ChangeCommand) string {
	if len(c.Help) > 0 {
		return "In " + app + ", read " + c.Says()
	}
	if len(c.Argv) > 0 {
		s := "In " + app + ", run `" + c.Says() + "`"
		if c.User != "" {
			s += " as " + c.User
		}
		return s + " (the agent expects it to " + c.Effect + ")"
	}
	keys := make([]string, 0, len(c.Args))
	for k := range c.Args {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var args []string
	for _, k := range keys {
		args = append(args, k+" "+c.Args[k])
	}
	s := "In " + app + ", run " + c.Name
	if len(args) > 0 {
		s += " with " + strings.Join(args, ", ")
	}
	if c.Effect == cellv1.EffectDelete {
		s += " (it deletes)"
	}
	return s
}

// commandSpec is the change that runs c in app. A command found out is
// high risk: nothing but the person who reads it knows what it does.
func commandSpec(app string, c *cellv1.ChangeCommand, reason string) cellv1.ChangeRequestSpec {
	risk := "high"
	switch {
	case c.Harmless():
		risk = "low"
	case c.Name != "" && c.Effect == cellv1.EffectChange:
		risk = "medium"
	}
	return cellv1.ChangeRequestSpec{App: app, Action: "command", Reason: cmp.Or(reason, commandSays(app, c)), Risk: risk, Command: c}
}

// commandWait bounds how long a call waits for a command that applies
// itself: below the agents' 60 s per call. One that runs longer answers
// with its change, still running.
var commandWait = 45 * time.Second

// runAppCommand records the command as a change. One that applies itself
// the call waits for, so the caller gets what it printed.
func (s *Server) runAppCommand(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		commandRequest
		Reason string `json:"reason"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	app, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	cc, err := commandOf(app, req.commandRequest)
	if err != nil {
		return err
	}
	return s.runCommand(w, r, c, commandSpec(app.Name, cc, req.Reason))
}

// readAppHelp reads the help of the app's CLI, which applies itself.
func (s *Server) readAppHelp(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		Words     []string `json:"words"`
		Container string   `json:"container"`
		User      string   `json:"user"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	app, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	if err := checkHelp(req.Words); err != nil {
		return err
	}
	if err := checkPlace(req.Container, req.User); err != nil {
		return err
	}
	cc := &cellv1.ChangeCommand{Help: req.Words, Container: req.Container, User: req.User, Effect: cellv1.EffectRead}
	return s.runCommand(w, r, c, commandSpec(app.Name, cc, ""))
}

func (s *Server) runCommand(w http.ResponseWriter, r *http.Request, c *Caller, spec cellv1.ChangeRequestSpec) error {
	ctx := r.Context()
	cr, err := s.newChange(ctx, c, spec)
	if err != nil {
		return err
	}
	if cr.Spec.Approval.Decision != "Approved" {
		writeJSON(w, http.StatusAccepted, changeForAgent(c, viewChange(cr)))
		return nil
	}
	done, err := s.commandEnded(ctx, cr.Name, commandWait)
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

// planCommandOf checks a plan's command step: one that only reads, as the
// manifest marks it, runs at once instead.
func planCommandOf(app *cellv1.App, req commandRequest) (*cellv1.ChangeCommand, error) {
	cc, err := commandOf(app, req)
	if err != nil {
		return nil, err
	}
	if cc.Reads() {
		return nil, errorf(http.StatusBadRequest, "%s only reads: run it at once with runAppCommand, not in a plan", cc.Name)
	}
	return cc, nil
}

// runCommandStep runs a plan's command step as the admin who approved the
// plan: the change it records is approved with the plan.
func (s *Server) runCommandStep(ctx context.Context, c *Caller, st planStep, r *stepResult) error {
	app, err := s.app(ctx, st.Command.App)
	if err != nil {
		return err
	}
	cc, err := planCommandOf(app, st.Command.commandRequest)
	if err != nil {
		return err
	}
	cr, err := s.newChange(ctx, c, commandSpec(app.Name, cc, st.Why))
	if err != nil {
		return err
	}
	r.Outcome, r.Change = stepStarted, cr.Name
	return s.approveAs(ctx, c, cr.Name)
}
