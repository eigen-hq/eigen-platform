package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	"charm.land/huh/v2"
	"github.com/spf13/cobra"
)

type change struct {
	Name      string `json:"name"`
	App       string `json:"app"`
	Called    string `json:"called"`
	Action    string `json:"action"`
	Reason    string `json:"reason"`
	WhyYou    string `json:"whyYou"`
	Phase     string `json:"phase"`
	Message   string `json:"message"`
	CreatedAt string `json:"createdAt"`
	Finished  string `json:"finishedAt"`
	Backup    string `json:"backup"`
	Revision  string `json:"revision"`
	MayDecide bool   `json:"mayDecide"`
	WaitsFor  string `json:"waitsFor"`
	Output    string `json:"output"`
	Requester struct {
		Name string `json:"name"`
	} `json:"requester"`
	Approval struct {
		By string `json:"by"`
	} `json:"approval"`
	Removal *struct {
		Says string `json:"says"`
	} `json:"removal"`
}

func (c *change) title() string { return safe(cmp.Or(c.Called, c.App)) }

func (c *change) over() bool {
	return slices.Contains([]string{"Succeeded", "RolledBack", "Failed", "Rejected"}, c.Phase)
}

// what a change does, while it does and once it did.
func (c *change) doing() string {
	t := c.title()
	switch c.Action {
	case "install":
		return say("Installing %s", t)
	case "update":
		return say("Changing %s", t)
	case "remove":
		return say("Removing %s", t)
	case "restore":
		return say("Restoring %s", t)
	case "restart":
		return say("Restarting %s", t)
	}
	return say("Working on %s", t)
}

func (c *change) did() string {
	t := c.title()
	switch c.Action {
	case "install":
		return say("%s is installed", t)
	case "update":
		return say("%s is changed", t)
	case "remove":
		return say("%s is removed", t)
	case "restore":
		return say("%s is restored", t)
	case "restart":
		return say("%s restarted", t)
	}
	return say("%s is done", t)
}

func (a *app) phase(p string) cell {
	switch p {
	case "Succeeded":
		return cell{say("done"), p, good}
	case "RolledBack":
		return cell{say("taken back"), p, care}
	case "Failed":
		return cell{say("failed"), p, bad}
	case "Rejected":
		return cell{say("declined"), p, dim}
	case "WaitingForApproval":
		return cell{say("waits for a yes"), p, care}
	case "Running", "Pending", "":
		return cell{say("under way"), p, hue}
	}
	return txt(p)
}

func (a *app) waitFlag(c *cobra.Command) *cobra.Command {
	c.Flags().BoolVar(&a.noWait, "no-wait", false, say("Do not wait until it is done"))
	return c
}

// changeOf makes a call that answers with a change, and follows it to its end.
// did says it better than the change's kind does, when given.
func (a *app) changeOf(ctx context.Context, c *client, method, path string, body any, did string) error {
	var ch change
	raw, err := c.do(ctx, method, path, body, &ch)
	if err != nil {
		return err
	}
	return a.follow(ctx, c, raw, &ch, did)
}

func (a *app) follow(ctx context.Context, c *client, raw json.RawMessage, ch *change, did string) error {
	look := Name + " changes view " + ch.Name
	if ch.Name != "" && !a.noWait {
		d := a.doing(ch.doing())
		for wait := time.Second; !ch.over() && ch.Phase != "WaitingForApproval"; wait = min(wait+wait/4, 5*time.Second) {
			if err := sleep(ctx, wait); err != nil {
				d.end()
				a.goesOn(look)
				return err
			}
			next := change{}
			r, err := c.get(ctx, at("/v0/changes/{name}", ch.Name), &next)
			if err != nil {
				d.end()
				return err
			}
			*ch, raw = next, r
			d.say(ch.doing())
		}
		d.end()
	}
	switch {
	case ch.Name == "" || ch.Phase == "Succeeded":
		return a.answer(raw, func() error { a.done(cmp.Or(did, ch.did())); return nil })
	case !ch.over() && ch.Phase != "WaitingForApproval":
		return a.answer(raw, func() error {
			a.done(say("%s, under way", ch.doing()))
			a.hint(look)
			return nil
		})
	}
	// The change as it stands goes along with why the command failed.
	if a.gather != nil {
		*a.gather = append(*a.gather, raw)
	}
	switch ch.Phase {
	case "WaitingForApproval":
		f := &failure{Result: raw, code: exitWaits, Title: say("It waits for a yes"), Detail: safe(cmp.Or(ch.WhyYou, ch.Message)), Next: []step{{Command: look}}}
		if ch.MayDecide {
			f.Next = []step{{Command: Name + " changes approve " + ch.Name + " --revision " + ch.Revision}}
		}
		return f
	case "RolledBack":
		return &failure{Result: raw, Title: say("%s did not work out and is as it was before", ch.title()), Detail: safe(ch.Message), Next: []step{{Command: Name + " ask " + quote(say("Why did the last change of %s not work?", ch.title()))}}}
	case "Rejected":
		return &failure{Result: raw, Title: say("The change was declined"), Detail: safe(ch.Message)}
	}
	return &failure{Result: raw, Title: say("%s: that did not work", ch.doing()), Detail: safe(ch.Message), Next: []step{{Command: Name + " ask " + quote(say("Why did the last change of %s not work?", ch.title()))}}}
}

// goesOn is said to who leaves while something is under way.
func (a *app) goesOn(look string) {
	if a.json {
		return
	}
	a.tell("%s", say("It goes on without this window."))
	if look != "" {
		a.tell("\n  %s", a.paint(dim, look))
	}
}

func (a *app) changesCmd() *cobra.Command {
	var of string
	var waiting bool
	list := &cobra.Command{Use: "list", Aliases: []string{"ls"}, Short: say("What changed, newest first"), Args: takes(0), RunE: func(cmd *cobra.Command, _ []string) error {
		c, err := a.connect(cmd.Context())
		if err != nil {
			return err
		}
		var all []change
		raw, err := c.get(cmd.Context(), with("/v0/changes", "app", of), &all)
		if err != nil {
			return err
		}
		if waiting {
			if raw, err = keepRaw(raw, func(c change) bool { return c.Phase == "WaitingForApproval" }, &all); err != nil {
				return err
			}
		}
		return a.answer(raw, func() error {
			if len(all) == 0 {
				a.tell("%s", say("No changes"))
				return nil
			}
			more := 0
			if a.pretty && len(all) > 30 {
				more, all = len(all)-30, all[:30]
			}
			var rows [][]cell
			for _, x := range all {
				// The change is named after its app: on a screen that room goes to the reason.
				rows = append(rows, []cell{txt(x.Name), a.phase(x.Phase), {raw: safe(x.title())}, {said: safe(cmp.Or(x.Reason, x.Action)), raw: safe(x.Reason)}, txt(cmp.Or(x.Requester.Name, "")), a.when(x.CreatedAt)})
			}
			a.table([]string{say("CHANGE"), say("STATE"), say("APP"), say("WHY"), say("BY"), say("WHEN")}, rows)
			if more > 0 {
				a.tell("%s", a.paint(dim, say("and %d more", more)))
			}
			return nil
		})
	}}
	list.Flags().StringVar(&of, "app", "", say("Only of this app"))
	list.Flags().BoolVar(&waiting, "waiting", false, say("Only what waits for a yes"))

	view := &cobra.Command{Use: "view <change>", Short: say("One change with its outcome"), Args: takes(1), RunE: func(cmd *cobra.Command, args []string) error {
		c, ch, raw, err := a.oneChange(cmd, args, nil)
		if err != nil {
			return err
		}
		_ = c
		return a.answer(raw, func() error {
			a.showChange(ch)
			return nil
		})
	}}
	var seen string
	approve := a.waitFlag(&cobra.Command{Use: "approve [change]", Short: say("Say yes to a change that waits"), Args: takes(1), RunE: func(cmd *cobra.Command, args []string) error {
		c, ch, _, err := a.oneChange(cmd, args, func(c change) bool { return c.Phase == "WaitingForApproval" && c.MayDecide })
		if err != nil {
			return err
		}
		// A yes counts for what somebody saw. The API refuses it when the app
		// has changed since, so what is sent is what was seen, never what is
		// there now.
		switch {
		case seen != "":
			ch.Revision = seen
		case a.talks && !a.yes:
			a.showChange(ch)
			if err := a.sure(say("Approve it?"), ""); err != nil {
				return err
			}
		default:
			return missing(cmd, "--revision")
		}
		return a.changeOf(cmd.Context(), c, http.MethodPost, at("/v0/changes/{name}/approve", ch.Name), map[string]any{"revision": ch.Revision}, "")
	}})
	approve.Flags().StringVar(&seen, "revision", "", say("What you looked at: the revision from changes view --json"))
	approve.Example = Name + " changes approve\n" + Name + " changes approve nextcloud-update-x7k2p --revision 5b1c9e"
	var why string
	reject := &cobra.Command{Use: "reject [change]", Aliases: []string{"decline"}, Short: say("Say no to a change that waits"), Args: takes(1), RunE: func(cmd *cobra.Command, args []string) error {
		c, ch, _, err := a.oneChange(cmd, args, func(c change) bool { return c.Phase == "WaitingForApproval" && c.MayDecide })
		if err != nil {
			return err
		}
		body := map[string]any{}
		if why != "" {
			body["reason"] = why
		}
		raw, err := c.call(cmd.Context(), http.MethodPost, at("/v0/changes/{name}/reject", ch.Name), body)
		if err != nil {
			return err
		}
		return a.answer(raw, func() error { a.done(say("Declined")); return nil })
	}}
	reject.Flags().StringVar(&why, "reason", "", say("Why, for whoever asked"))
	undo := a.waitFlag(&cobra.Command{Use: "undo [change]", Short: say("Take a change back"), Args: takes(1), RunE: func(cmd *cobra.Command, args []string) error {
		c, ch, _, err := a.oneChange(cmd, args, func(c change) bool {
			return c.Phase == "Succeeded" && (c.Action == "update" || c.Action == "restore")
		})
		if err != nil {
			return err
		}
		return a.changeOf(cmd.Context(), c, http.MethodPost, at("/v0/changes/{name}/undo", ch.Name), nil, say("%s is as it was before", ch.title()))
	}})
	return a.noun("changes", say("What changed, and what waits for a yes"), []string{"change"},
		ops(list, "listChanges"), ops(view, "getChange"), ops(approve, "approveChange", "getChange"), ops(reject, "rejectChange"), ops(undo, "undoChange", "getChange"))
}

// oneChange is the change named, or the one the person picks among those that
// fit.
func (a *app) oneChange(cmd *cobra.Command, args []string, fits func(change) bool) (*client, *change, json.RawMessage, error) {
	if len(args) == 0 && !a.talks {
		return nil, nil, nil, missing(cmd, say("change"))
	}
	c, err := a.connect(cmd.Context())
	if err != nil {
		return nil, nil, nil, err
	}
	name := strings.Join(args, "")
	if name == "" {
		var all []change
		if _, err := c.get(cmd.Context(), "/v0/changes", &all); err != nil {
			return nil, nil, nil, err
		}
		var options []huh.Option[string]
		for _, x := range all {
			if (fits == nil || fits(x)) && len(options) < 50 {
				options = append(options, huh.NewOption(cut(x.title()+"  "+safe(cmp.Or(x.Reason, x.Action)), a.width-6)+"  "+ago(a.now(), x.CreatedAt), x.Name))
			}
		}
		if len(options) == 0 {
			return nil, nil, nil, &failure{Title: say("There is no such change right now")}
		}
		if name, err = choose(a, say("Which change?"), options); err != nil {
			return nil, nil, nil, err
		}
	}
	var ch change
	raw, err := c.get(cmd.Context(), at("/v0/changes/{name}", name), &ch)
	return c, &ch, raw, err
}

// keepRaw keeps the entries of a list that fit, in the answer as it came and
// in what was read of it.
func keepRaw[T any](raw json.RawMessage, fits func(T) bool, into *[]T) (json.RawMessage, error) {
	var each []json.RawMessage
	if err := json.Unmarshal(raw, &each); err != nil {
		return nil, err
	}
	kept, read := []json.RawMessage{}, []T{}
	for i, x := range *into {
		if fits(x) {
			kept, read = append(kept, each[i]), append(read, x)
		}
	}
	*into = read
	return json.Marshal(kept)
}

func (a *app) showChange(ch *change) {
	a.head(ch.title(), a.paint(a.phase(ch.Phase).style, a.phase(ch.Phase).said))
	a.facts(say("Change"), ch.Name, say("What"), ch.Action, say("Why"), safe(ch.Reason), say("Outcome"), safe(ch.Message), say("By"), ch.Requester.Name, say("Approved by"), ch.Approval.By,
		say("Backup before"), ch.Backup, say("Asked"), a.when(ch.CreatedAt), say("Finished"), a.when(ch.Finished))
	if ch.Output != "" {
		_, _ = a.out.Write([]byte("\n" + safe(ch.Output) + "\n"))
	}
	if ch.Phase == "WaitingForApproval" && ch.MayDecide {
		a.hint(Name + " changes approve " + ch.Name)
	}
}
