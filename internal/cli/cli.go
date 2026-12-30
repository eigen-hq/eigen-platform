// Package cli is the command for everyday work with a cell from the terminal
// (E-1890): the console's nouns, one set of verbs, and every answer also as
// JSON. It is a client of the platform API like the console and has no logic
// of its own that another client would miss.
package cli

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/eigen-hq/eigen-platform/internal/cli/name"
)

// Name is what people type.
const Name = name.Name

// buildOf tells one build from another by the checksum that update compares.
// A number would make every release a new file for each cell to load (E-1111).
func buildOf() string {
	self, err := os.Executable()
	if err != nil {
		return "dev"
	}
	b, err := os.ReadFile(self)
	if err != nil {
		return "dev"
	}
	return fmt.Sprintf("%x", sha256.Sum256(b))[:12]
}

// What the command ends with. A script branches on them.
const (
	exitFailed   = 1   // it was tried and did not work
	exitUsage    = 2   // the call is wrong or lacks something: the same call fails again
	exitSignIn   = 3   // somebody has to sign in first
	exitWaits    = 4   // it waits for a person's yes
	exitCanceled = 130 // Ctrl+C
)

// app is one run of the command.
type app struct {
	in       *os.File
	out, err io.Writer
	// talks: a person sits there, so it may ask. pretty: the answer goes to a
	// screen. lively: so does what happens meanwhile.
	talks, pretty, lively bool
	color, errScreen      bool
	width                 int

	json, yes, noInput, noWait, debug bool
	fields                            []string
	jq                                string
	// gather collects the answers of a command that does several things, so
	// its JSON is one list.
	gather  *[]json.RawMessage
	company string

	now     func() time.Time
	open    func(string) error
	secrets vault
	cfg     *config
	api     *client
}

// Main runs the command and returns what it ends with.
func Main(args []string) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	in, out, errs := term.IsTerminal(int(os.Stdin.Fd())), term.IsTerminal(int(os.Stdout.Fd())), term.IsTerminal(int(os.Stderr.Fd()))
	a := &app{in: os.Stdin, out: os.Stdout, err: os.Stderr, talks: in && errs, pretty: out, lively: errs, errScreen: errs,
		color: os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb", width: 100, now: time.Now, open: openBrowser, secrets: systemVault{}}
	if w, _, err := term.GetSize(int(os.Stdout.Fd())); err == nil && w > 0 {
		a.width = w
	}
	return a.run(ctx, args)
}

// run is Main without the process around it.
func (a *app) run(ctx context.Context, args []string) int {
	speak(os.Getenv)
	cobra.EnableCommandSorting = false // the most used comes first
	root := a.root()
	root.SetArgs(args)
	root.SetIn(a.in)
	root.SetOut(a.out)
	root.SetErr(a.err)
	// A mistake in the options is found before --json is read.
	for _, x := range args {
		if x == "--" {
			break
		}
		a.json = a.json || x == "--json"
	}
	err := root.ExecuteContext(ctx)
	if err == nil {
		return 0
	}
	if ctx.Err() != nil || errors.Is(err, errCanceled) {
		if a.json {
			return a.fail(&failure{code: exitCanceled, Title: say("Canceled"), Detail: say("What had begun goes on without this command.")})
		}
		return exitCanceled
	}
	return a.fail(err)
}

func (a *app) root() *cobra.Command {
	var version bool
	root := &cobra.Command{Use: Name, Short: say("Your company's IT, from the terminal."),
		SilenceErrors: true, SilenceUsage: true, Args: cobra.ArbitraryArgs,
		CompletionOptions: cobra.CompletionOptions{HiddenDefaultCmd: true},
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			if a.noInput {
				a.talks = false
			}
			if a.jq != "" || len(a.fields) > 0 {
				a.json = true
			}
			if a.json { // a program reads along: nothing asks, nothing moves
				a.talks, a.lively = false, false
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return a.unknown(cmd, args[0])
			}
			if version {
				return a.own(map[string]any{"version": buildOf()}, func() error { a.tellOut("%s", Name+" "+buildOf()); return nil })
			}
			return cmd.Help()
		}}
	root.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error { return flagError(cmd, err) })
	root.SetHelpFunc(a.help)
	root.SetHelpCommand(&cobra.Command{Use: "help [command]", Hidden: true, RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := root.Find(args)
		if err != nil || c == nil {
			return a.unknown(root, strings.Join(args, " "))
		}
		return c.Help()
	}})
	f := root.PersistentFlags()
	f.BoolVar(&a.json, "json", false, say("Answer as JSON, as the API gives it"))
	f.StringSliceVar(&a.fields, "fields", nil, say("Only these `fields` of the JSON, such as name,url"))
	f.StringVar(&a.jq, "jq", "", say("Filter the JSON with a jq `expression`"))
	f.BoolVarP(&a.yes, "yes", "y", false, say("Do not ask before it is done"))
	f.BoolVar(&a.noInput, "no-input", false, say("Never ask anything"))
	f.StringVar(&a.company, "company", "", say("Work with this `company` instead of the current one"))
	f.BoolVar(&a.debug, "debug", false, say("Show every call and the technical text of a failure"))
	f.BoolP("help", "h", false, say("Show help"))
	root.Flags().BoolVarP(&version, "version", "v", false, say("Show the version"))

	root.AddGroup(&cobra.Group{ID: groupDaily, Title: say("Every day")}, &cobra.Group{ID: groupCompany, Title: say("Your company")}, &cobra.Group{ID: groupMore, Title: say("More")})
	for id, cmds := range map[string][]*cobra.Command{
		groupDaily:   {a.statusCmd(), a.askCmd(), a.inboxCmd(), a.deployCmd()},
		groupCompany: {a.appsCmd(), a.backupsCmd(), a.changesCmd(), a.peopleCmd(), a.groupsCmd(), a.machinesCmd()},
		groupMore:    {a.loginCmd(), a.logoutCmd(), a.whoamiCmd(), a.switchCmd(), a.apiCmd(), a.updateCmd(), a.completionCmd(root)},
	} {
		for _, c := range cmds {
			c.GroupID = id
			root.AddCommand(c)
		}
	}
	return root
}

const (
	groupDaily   = "daily"
	groupCompany = "company"
	groupMore    = "more"
)

// noun is a command that only holds others: apps, backups, people.
func (a *app) noun(use, short string, aliases []string, verbs ...*cobra.Command) *cobra.Command {
	c := &cobra.Command{Use: use, Short: short, Aliases: aliases, Args: cobra.ArbitraryArgs, RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) > 0 {
			return a.unknown(cmd, args[0])
		}
		return cmd.Help()
	}}
	c.AddCommand(verbs...)
	return c
}

// ops notes which operations of the API a command calls: its help names
// them, and a test holds them against the contract.
func ops(c *cobra.Command, names ...string) *cobra.Command {
	c.Annotations = map[string]string{"ops": strings.Join(names, " ")}
	return c
}

// unknown answers a word that is no command with the ones that are close.
func (a *app) unknown(cmd *cobra.Command, word string) error {
	f := &failure{code: exitUsage, Title: say("%s is no command of %s", quote(word), cmd.CommandPath())}
	cmd.SuggestionsMinimumDistance = 2
	if near := cmd.SuggestionsFor(word); len(near) > 0 {
		f.Next = append(f.Next, step{Command: cmd.CommandPath() + " " + near[0]})
	}
	f.Next = append(f.Next, step{Command: cmd.CommandPath() + " --help"})
	return f
}

func flagError(cmd *cobra.Command, err error) error {
	raw := err.Error()
	title := raw
	if name, ok := strings.CutPrefix(raw, "unknown flag: "); ok {
		title = say("%s is no option of %s", name, cmd.CommandPath())
	} else if rest, ok := strings.CutPrefix(raw, "unknown shorthand flag: "); ok {
		title = say("%s is no option of %s", "-"+strings.Trim(strings.SplitN(rest, " ", 2)[0], "'"), cmd.CommandPath())
	} else if name, ok := strings.CutPrefix(raw, "flag needs an argument: "); ok {
		title = say("%s needs a value", name)
	}
	return &failure{code: exitUsage, Title: title, Next: []step{{Command: cmd.CommandPath() + " --help"}}}
}

// takes allows up to n arguments and says so in our words.
func takes(n int) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if len(args) <= n {
			return nil
		}
		return &failure{code: exitUsage, Title: say("%s is one too many", quote(args[n])), Next: []step{{Command: cmd.CommandPath() + " --help"}}}
	}
}

// missing says all that a call without anybody to ask lacks, at once.
func missing(cmd *cobra.Command, what ...string) error {
	return &failure{code: exitUsage, Title: say("Missing: %s", strings.Join(what, ", ")), Next: []step{{Command: cmd.CommandPath() + " --help"}}}
}

func quote(s string) string { return fmt.Sprintf("%q", s) }
