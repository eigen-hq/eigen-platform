package cli

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"charm.land/huh/v2"
	"github.com/spf13/cobra"
)

type inbox struct {
	Count int         `json:"count"`
	Items []inboxItem `json:"items"`
}

type inboxItem struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Title string `json:"title"`
	Why   string `json:"why"`
	Means string `json:"means"`
	Does  []struct {
		Says string `json:"says"`
	} `json:"does"`
	Text string `json:"text"`
	App  string `json:"app"`
	By   struct {
		Name string `json:"name"`
	} `json:"by"`
	At      string        `json:"at"`
	Due     string        `json:"due"`
	URL     string        `json:"url"`
	Actions []inboxAnswer `json:"actions"`
}

type inboxAnswer struct {
	Answer    string            `json:"answer"`
	Label     string            `json:"label"`
	Operation string            `json:"operation"`
	Params    map[string]string `json:"params"`
	Body      map[string]any    `json:"body"`
	Input     []string          `json:"input"`
}

// inboxCmd lists what waits for the person and carries out their answer: the
// API gives each answer as a finished call, so a new kind of item works here
// without a new line of code.
func (a *app) inboxCmd() *cobra.Command {
	var answer, text, seen string
	c := &cobra.Command{Use: "inbox [item]", Short: say("What waits for you, and your answer to it"), Args: takes(1),
		Example: Name + " inbox\n" + Name + " inbox 1\n" + Name + " inbox change:nextcloud-update-x7k2p --answer approve --revision 5b1c9e",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			if answer != "" && len(args) == 0 {
				return missing(cmd, say("item"))
			}
			c, err := a.connect(ctx)
			if err != nil {
				return err
			}
			var box inbox
			raw, err := c.get(ctx, "/v0/inbox", &box)
			if err != nil {
				return err
			}
			if len(args) == 0 {
				return a.answer(raw, func() error {
					if len(box.Items) == 0 {
						a.done(say("Nothing waits for you"))
						return nil
					}
					var rows [][]cell
					for i, x := range box.Items {
						n := cell{said: strconv.Itoa(i + 1), raw: x.ID, style: dim}
						rows = append(rows, []cell{n, txt(unmarked(safe(x.Title))), {said: safe(x.By.Name), raw: x.By.Name, style: dim}, a.when(x.At)})
					}
					more := 0
					if a.pretty && len(rows) > 20 {
						more, rows = len(rows)-20, rows[:20]
					}
					a.table([]string{"", say("WAITS FOR YOU"), say("FROM"), say("SINCE")}, rows)
					if more > 0 {
						a.tell("%s", a.paint(dim, "    "+say("and %d more", more)))
					}
					a.hint(Name + " inbox 1")
					return nil
				})
			}
			i := slices.IndexFunc(box.Items, func(x inboxItem) bool { return x.ID == args[0] })
			// A number is for looking: the list may have moved since. An answer
			// in one go names the item itself.
			if n, err := strconv.Atoi(args[0]); err == nil && i < 0 && n > 0 && n <= len(box.Items) {
				if answer != "" {
					return &failure{code: exitUsage, Title: say("A number may mean another item by now"), Detail: say("Name the item itself:"), Next: []step{{Command: Name + " inbox " + box.Items[n-1].ID + " --answer " + answer}}}
				}
				i = n - 1
			}
			if i < 0 {
				return &failure{Code: "not-found", Title: say("This no longer waits for you"), Next: []step{{Command: Name + " inbox"}}}
			}
			x := box.Items[i]
			if answer == "" {
				one, err := a.withRevision(ctx, c, raw, i, &x)
				if err != nil {
					return err
				}
				if err := a.answer(one, func() error { a.showItem(&x); return nil }); err != nil || a.json {
					return err
				}
				if len(x.Actions) == 0 {
					return nil
				}
				if !a.talks || !a.pretty {
					return nil
				}
				var options []huh.Option[string]
				for _, y := range x.Actions {
					options = append(options, huh.NewOption(safe(y.Label), y.Answer))
				}
				options = append(options, huh.NewOption(say("Later"), ""))
				if answer, err = choose(a, say("Your answer"), options); err != nil || answer == "" {
					return err
				}
			}
			j := slices.IndexFunc(x.Actions, func(y inboxAnswer) bool { return y.Answer == answer })
			if j < 0 {
				var can []string
				for _, y := range x.Actions {
					can = append(can, y.Answer)
				}
				return &failure{code: exitUsage, Title: say("%s is no answer here", quote(answer)), Detail: strings.Join(can, ", ")}
			}
			do := x.Actions[j]
			if _, listed := do.Body["revision"]; listed || slices.Contains(do.Input, "revision") {
				// In one go the yes counts for what the caller says it saw.
				if cmd.Flags().Changed("answer") {
					if seen == "" {
						return missing(cmd, "--revision")
					}
					if do.Body == nil {
						do.Body = map[string]any{}
					}
					do.Body["revision"] = seen
				}
			}
			doc, err := c.contract(ctx)
			if err != nil {
				return err
			}
			op := doc.byID(do.Operation)
			if op == nil {
				return &failure{Title: say("This command is older than the platform"), Next: []step{{Command: Name + " update"}}}
			}
			body, err := a.answerBody(cmd, &do, text)
			if err != nil {
				return err
			}
			var send any
			if len(body) > 0 || op.takesBody {
				send = body
			}
			var out json.RawMessage
			err = a.asked(ctx, safe(do.Label), func(ctx context.Context) (err error) {
				out, err = c.call(ctx, op.method, fill(op.path, do.Params), send)
				return err
			})
			if err != nil {
				return err
			}
			return a.answer(out, func() error { a.done(safe(do.Label)); return nil })
		}}
	c.Flags().StringVar(&answer, "answer", "", say("Your answer, one of those the item names"))
	c.Flags().StringVar(&seen, "revision", "", say("What you looked at: the revision the item names"))
	c.Flags().StringVar(&text, "text", "", say("What you say to it, where it asks for words"))
	return ops(c, "listInbox")
}

// withRevision is an item as somebody sees it now, with the revision of it
// that a yes counts for (E-247). Some answers name it only at their thing.
func (a *app) withRevision(ctx context.Context, c *client, raw json.RawMessage, i int, x *inboxItem) (json.RawMessage, error) {
	var whole struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(raw, &whole); err != nil {
		return nil, err
	}
	one := whole.Items[i]
	acts, _ := one["actions"].([]any)
	for j := range x.Actions {
		do := &x.Actions[j]
		if do.Body == nil {
			do.Body = map[string]any{}
		}
		if _, listed := do.Body["revision"]; listed || !slices.Contains(do.Input, "revision") {
			continue
		}
		doc, err := c.contract(ctx)
		if err != nil {
			return nil, err
		}
		op := doc.byID(do.Operation)
		if op == nil {
			continue
		}
		var r struct {
			Revision string `json:"revision"`
		}
		if _, err := c.get(ctx, fill(op.path[:strings.LastIndex(op.path, "/")], do.Params), &r); err != nil {
			return nil, err
		}
		do.Body["revision"] = r.Revision
		if act, ok := acts[j].(map[string]any); ok {
			act["body"] = do.Body
		}
	}
	return json.Marshal(one)
}

// answerBody is what an answer sends along: as the API gave it, and what only
// the person can add.
func (a *app) answerBody(cmd *cobra.Command, do *inboxAnswer, text string) (map[string]any, error) {
	body := do.Body
	if body == nil {
		body = map[string]any{}
	}
	for _, in := range do.Input {
		if _, given := body[in]; given {
			continue
		}
		value := text
		if in != "text" || value == "" {
			if !a.talks {
				if in == "text" {
					return nil, missing(cmd, "--text")
				}
				return nil, &failure{code: exitUsage, Title: say("This answer needs somebody at the terminal"), Detail: in}
			}
			q := huh.NewInput().Title(map[string]string{"text": say("Your words")}[in]).Value(&value)
			if in != "text" {
				q = q.Title(in).EchoMode(huh.EchoModePassword)
			}
			if err := a.ask(q); err != nil {
				return nil, err
			}
		}
		body[in] = value
	}
	return body, nil
}

func (a *app) showItem(x *inboxItem) {
	a.head(unmarked(safe(x.Title)), a.paint(dim, ago(a.now(), x.At)))
	var does []string
	for _, d := range x.Does {
		does = append(does, safe(d.Says))
	}
	due := cell{}
	if x.Due != "" {
		due = cell{said: clockAt(x.Due), raw: x.Due}
	}
	var can []string
	for _, y := range x.Actions {
		can = append(can, y.Answer)
	}
	if !a.pretty { // for who answers in one go
		revision := ""
		for _, y := range x.Actions {
			if r, ok := y.Body["revision"].(string); ok {
				revision = r
			}
		}
		a.facts(say("Item"), x.ID, say("Answers"), strings.Join(can, ", "), say("Revision"), revision)
	}
	a.facts(say("From"), safe(x.By.Name), say("Why"), unmarked(safe(x.Why)), say("Means"), unmarked(safe(x.Means)), say("A yes does"), strings.Join(does, "\n"), say("Text"), unmarked(safe(x.Text)), say("Until"), due, say("Address"), safe(x.URL))
	if a.pretty {
		a.tellOut("")
	}
}

func fill(path string, params map[string]string) string {
	for k, v := range params {
		if strings.Contains(path, "{"+k+"}") {
			path = strings.ReplaceAll(path, "{"+k+"}", at("{x}", v))
		}
	}
	return path
}
