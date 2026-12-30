package api

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/util/wait"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// Commands in an app's container (E-531). Apps need not adapt: an agent
// finds out from the app's docs and its CLI's help what to run, and the
// operator runs it as a change. A person decides each one, unless an admin
// let commands like it run by themselves in the app (a CommandRule).

// commandRequest is a command in an app as an agent or admin asks for it:
// one found out, as argv.
type commandRequest struct {
	Argv      []string `json:"argv"`
	Container string   `json:"container,omitempty"`
	User      string   `json:"user,omitempty"`
	Effect    string   `json:"effect"`
	Says      string   `json:"says,omitempty"`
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
		return errorf(http.StatusBadRequest, "%q is no user inside the app | It looks like www-data. | The app's documentation names it.", user)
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
		// What a person reads is what runs: no control, format or other
		// invisible character turns it into something else on screen.
		if i := strings.IndexFunc(a, func(r rune) bool { return !unicode.IsPrint(r) }); i >= 0 {
			return errorf(http.StatusBadRequest, "argument %q holds a character that does not show (%U)", a, []rune(a[i:])[0])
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

// commandOf checks a command for app and makes it the change's. One an
// admin's rule of the app covers runs by itself, with the rule's effect.
func commandOf(app *cellv1.App, req commandRequest) (*cellv1.ChangeCommand, error) {
	if !slices.Contains([]string{cellv1.EffectRead, cellv1.EffectAdd, cellv1.EffectChange, cellv1.EffectDelete}, req.Effect) {
		return nil, errorf(http.StatusBadRequest, "effect: what you expect it to do, read, add, change or delete; an admin reads it with the command")
	}
	if err := checkArgv(req.Argv); err != nil {
		return nil, err
	}
	if err := checkPlace(req.Container, req.User); err != nil {
		return nil, err
	}
	plain, err := plainWords(req.Says, req.Argv)
	if err != nil {
		return nil, err
	}
	cc := &cellv1.ChangeCommand{Argv: req.Argv, Container: req.Container, User: req.User, Effect: req.Effect, Plain: plain}
	if r, ok := app.Spec.CommandRule(cc); ok {
		cc.Trusted, cc.Effect = true, r.Effect
	}
	return cc, nil
}

// plainWords are says, what the command argv does for the person who decides
// on it. A card shows them in place of the command, so they may not be
// one (E-1289).
func plainWords(says string, argv []string) (string, error) {
	says = strings.TrimRight(strings.Join(strings.Fields(says), " "), ".")
	program, first := argv[0], ""
	if len(argv) > 1 {
		first = argv[1]
	}
	command := strings.ContainsAny(says, "`|{}") || strings.Contains(says, "--") || strings.Contains(program, "/") && strings.Contains(says, program) ||
		first != "" && (strings.Contains(says, path.Base(program)+" "+first) || strings.ContainsAny(first, ":/=_") && strings.Contains(says, first)) ||
		strings.ContainsFunc(says, func(r rune) bool { return !unicode.IsPrint(r) })
	switch {
	case len([]rune(says)) > 120:
		return "", errorf(http.StatusBadRequest, "What it says it does is too long to read at a glance | A card has room for 120 characters | Say it shorter, such as \"See who has an account\" (runAppCommand)")
	case command:
		return "", errorf(http.StatusBadRequest, "What it says it does reads like the command itself | The person who decides reads these words in place of the command | Write in says what it does for them, such as \"See who has an account\" (runAppCommand)")
	}
	return says, nil
}

// commandTitle is what a card calls a command in the app people know as
// title: what it does, never the command itself, which stands one click
// deeper. The words are the agent's; without them, what it expects.
func commandTitle(title string, c *cellv1.ChangeCommand) string {
	switch {
	case c == nil:
		return "Change something in " + title
	case len(c.Help) > 0:
		return "Look something up in the help of " + title
	case c.Plain != "" && c.Effect == cellv1.EffectDelete:
		// That it deletes is never left to the agent's words.
		return doesAs(c.Effect, title, c.Plain)
	case c.Plain != "":
		return title + ": " + c.Plain
	}
	return doesIn(c.Effect, title)
}

// doesIn is something with effect in the app people know as title.
func doesIn(effect, title string) string {
	switch effect {
	case cellv1.EffectRead:
		return "Look something up in " + title
	case cellv1.EffectAdd:
		return "Add something in " + title
	case cellv1.EffectDelete:
		return "Delete something in " + title
	}
	return "Change something in " + title
}

// doesAs is doesIn with what exactly behind it, one sentence each: German
// puts the verb between the two. The quote is the agent's or the call's own
// words and stays as it is.
func doesAs(effect, title, quote string) string {
	switch effect {
	case cellv1.EffectRead:
		return "Look something up in " + title + ": " + quote
	case cellv1.EffectAdd:
		return "Add something in " + title + ": " + quote
	case cellv1.EffectDelete:
		return "Delete something in " + title + ": " + quote
	}
	return "Change something in " + title + ": " + quote
}

// directTitle is what a card calls a direct access to the data of the app
// people know as title (E-536): the file or the query stands one click deeper.
func directTitle(title string, d *cellv1.ChangeDirect) string {
	switch {
	case d == nil:
		return "Reach " + title + "'s data directly"
	case d.Kind == cellv1.DirectList || d.Kind == cellv1.DirectRead:
		return "Look into the files of " + title
	case d.Kind == cellv1.DirectEdit:
		return "Change a file of " + title
	case d.Kind == cellv1.DirectQuery:
		return "Look into the database of " + title
	}
	return "Change the database of " + title
}

// commandSpec is the change that runs c in app. A command found out is
// high risk: nothing but the person who reads it knows what it does; one
// by an admin's rule as that admin said.
func commandSpec(app *cellv1.App, c *cellv1.ChangeCommand, reason string) cellv1.ChangeRequestSpec {
	risk := "high"
	switch {
	case c.Quiet():
		risk = "low"
	case c.Trusted:
		risk = "medium"
	}
	return cellv1.ChangeRequestSpec{App: app.Name, Action: "command", Reason: cmp.Or(reason, commandTitle(titleOf(app), c)), Risk: risk, Command: c}
}

// commandWait bounds how long a call waits for a command that applies
// itself: below the agents' 60 s per call. One that runs longer answers
// with its change, still running. commandLook is how often the call looks.
var commandWait, commandLook = 45 * time.Second, time.Second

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
	return s.runCommand(w, r, c, commandSpec(app, cc, req.Reason))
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
	return s.runCommand(w, r, c, commandSpec(app, cc, ""))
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
	err := wait.PollUntilContextTimeout(ctx, commandLook, limit, true, func(ctx context.Context) (bool, error) {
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

// planCommandOf checks a plan's command step: one that runs by itself
// and only reads runs at once instead.
func planCommandOf(app *cellv1.App, req commandRequest) (*cellv1.ChangeCommand, error) {
	cc, err := commandOf(app, req)
	if err != nil {
		return nil, err
	}
	if cc.Reads() {
		return nil, errorf(http.StatusBadRequest, "%s only reads, as an admin said: run it at once with runAppCommand, not in a plan", cc.Says())
	}
	// The plan's person approves it: it runs as a change, backed up, and
	// its task follows it to its end (E-109).
	cc.Trusted, cc.Effect = false, req.Effect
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
	cr, err := s.newChange(ctx, c, commandSpec(app, cc, st.Why))
	if err != nil {
		return err
	}
	r.Outcome, r.Change = stepStarted, cr.Name
	return s.approveAs(ctx, c, cr.Name)
}

// takeBackCommandRule takes one of the app's rules for commands back
// (E-531), numbered from 1 as getApp lists them: commands like it wait for
// a person again. A change, as setAccess makes one.
func (s *Server) takeBackCommandRule(w http.ResponseWriter, r *http.Request, c *Caller) error {
	app, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n < 1 || n > len(app.Spec.CommandRules) {
		return errorf(http.StatusNotFound, "This rule is not there any more | Someone took it back meanwhile. | Load the page again. | raw: app %s has %d rules, numbered from 1", app.Name, len(app.Spec.CommandRules))
	}
	gone := app.Spec.CommandRules[n-1]
	patch, err := json.Marshal(map[string]any{"commandRules": slices.Delete(slices.Clone(app.Spec.CommandRules), n-1, n)})
	if err != nil {
		return err
	}
	like := gone.Like()
	return s.record(r.Context(), c, w, cellv1.ChangeRequestSpec{App: app.Name, Action: "update", Risk: "low", Patch: &apiextensionsv1.JSON{Raw: patch},
		Reason: fmt.Sprintf("Commands like `%s` wait for a person again in %s", like, app.Name)})
}
