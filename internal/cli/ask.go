package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"charm.land/huh/v2"
	"github.com/spf13/cobra"
)

type task struct {
	Name   string `json:"name"`
	Phase  string `json:"phase"`
	Result string `json:"result"`
	Last   *struct {
		Call string `json:"call"`
	} `json:"lastStep"`
	Answer *struct {
		Summary  string `json:"summary"`
		Findings []struct {
			Claim  string `json:"claim"`
			Status string `json:"status"`
		} `json:"findings"`
		Options []struct {
			Title       string `json:"title"`
			Why         string `json:"why"`
			Recommended bool   `json:"recommended"`
		} `json:"options"`
		FollowUps []string `json:"followUps"`
	} `json:"answer"`
}

// askCmd hands something to the agents in plain words. What comes through
// the pipe goes along: a log, an error, a file.
func (a *app) askCmd() *cobra.Command {
	var app, goOn string
	c := &cobra.Command{Use: "ask [words]...", Short: say("Ask the agents, or tell them what to do"), Args: cobra.ArbitraryArgs,
		Example: Name + " ask \"" + say("Why is Nextcloud slow today?") + "\"\n" + Name + " ask \"" + say("Give Lea access to the wiki") + "\"\n" + Name + " apps logs nextcloud | " + Name + " ask \"" + say("What went wrong here?") + "\" -",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			// "-" stands for what comes through the pipe. Said, not guessed: a
			// program's input that never ends would keep it waiting for good.
			for i, w := range args {
				if w == "-" {
					along, err := a.piped()
					if err != nil {
						return err
					}
					args[i] = "\n\n" + along
				}
			}
			words := strings.TrimSpace(strings.Join(args, " "))
			if words == "" && !a.talks {
				return missing(cmd, say("your question"))
			}
			c, err := a.connect(ctx)
			if err != nil {
				return err
			}
			if words == "" {
				if err := a.ask(huh.NewText().Title(say("What can we do for you?")).Lines(3).Value(&words)); err != nil {
					return err
				}
				if words = strings.TrimSpace(words); words == "" {
					return errCanceled
				}
			}
			name := goOn
			if name == "" {
				body := map[string]any{"kind": "ask", "input": words}
				if app != "" {
					v, _, err := a.oneApp(ctx, c, app)
					if err != nil {
						return err
					}
					body["app"] = v.Name
				}
				var t task
				if _, err := c.do(ctx, http.MethodPost, "/v0/tasks", body, &t); err != nil {
					return err
				}
				name = t.Name
			} else if _, err := c.call(ctx, http.MethodPost, at("/v0/tasks/{name}/reply", name), map[string]any{"text": words}); err != nil {
				return err
			}
			for {
				t, raw, err := a.work(ctx, c, name)
				if err != nil {
					return err
				}
				if !a.json {
					a.showAnswer(t)
				}
				back := Name + " ask --task " + name + " \"…\""
				switch {
				case t.Phase == "Failed":
					return &failure{Result: raw, Title: say("The agent did not get there"), Next: []step{{Command: back}}}
				case t.Phase == "WaitingForInput" && (!a.talks || a.json):
					return &failure{Result: raw, code: exitWaits, Title: say("The agent asks you something"), Next: []step{{Command: back}}}
				case t.Phase != "WaitingForInput":
					return a.answer(raw, func() error { a.hint(back); return nil })
				}
				words = ""
				if err := a.ask(huh.NewText().Title(say("Your answer")).Lines(2).Value(&words)); err != nil {
					return err
				}
				if strings.TrimSpace(words) == "" {
					return nil
				}
				if _, err := c.call(ctx, http.MethodPost, at("/v0/tasks/{name}/reply", name), map[string]any{"text": words}); err != nil {
					return err
				}
			}
		}}
	c.Flags().StringVar(&app, "app", "", say("It is about this app"))
	c.Flags().StringVar(&goOn, "task", "", say("Go on with this conversation"))
	return ops(c, "createTask", "getTask", "replyTask", "getApp")
}

// piped is what another program sends along.
func (a *app) piped() (string, error) {
	const most = 60_000
	b, err := io.ReadAll(io.LimitReader(a.in, 4<<20))
	if err != nil {
		return "", err
	}
	s := strings.TrimSpace(strings.ToValidUTF8(string(b), "�"))
	// The end of a log says most.
	if r := []rune(s); len(r) > most {
		s = string(r[len(r)-most:])
	}
	return s, nil
}

// looksAt says in words what an agent reads right now.
func looksAt(call string) string {
	_, path, _ := strings.Cut(call, " ")
	parts := strings.Split(strings.TrimPrefix(path, "/v0/"), "/")
	switch {
	case strings.Contains(path, "/logs"):
		return say("Reads the log")
	case strings.Contains(path, "backup"):
		return say("Looks at the backups")
	}
	switch parts[0] {
	case "apps":
		return say("Looks at the apps")
	case "health", "metrics":
		return say("Checks how everything is")
	case "nodes":
		return say("Looks at the machines")
	case "changes":
		return say("Looks at the changes")
	case "users", "groups":
		return say("Looks at people and groups")
	case "guide":
		return say("Reads up on it")
	}
	return say("Works on it")
}

func (a *app) work(ctx context.Context, c *client, name string) (*task, json.RawMessage, error) {
	d := a.doing(say("Works on it"))
	defer d.end()
	for wait := time.Second; ; wait = min(wait+wait/5, 4*time.Second) {
		if err := sleep(ctx, wait); err != nil {
			d.end()
			a.tell("%s\n\n  %s", say("It goes on without this window."), a.paint(dim, Name+" ask --task "+name))
			return nil, nil, err
		}
		var t task
		raw, err := c.get(ctx, at("/v0/tasks/{name}", name), &t)
		if err != nil {
			return nil, nil, err
		}
		if slices.Contains([]string{"Succeeded", "Failed", "WaitingForInput"}, t.Phase) {
			return &t, raw, nil
		}
		if t.Last != nil {
			d.say(looksAt(t.Last.Call))
		}
	}
}

func (a *app) showAnswer(t *task) {
	text := t.Result
	if t.Answer != nil {
		text = cmp.Or(t.Answer.Summary, text)
	}
	a.tellOut("%s", a.rich(safe(text)))
	if t.Answer == nil {
		return
	}
	if len(t.Answer.Findings) > 0 {
		a.tellOut("")
	}
	for _, f := range t.Answer.Findings {
		mark, st := "·", dim
		switch f.Status {
		case "confirmed":
			mark, st = "✓", good
		case "ruledOut", "ruled-out", "refuted":
			mark, st = "✗", dim
		}
		if !a.pretty {
			a.tellOut("%s", safe(f.Claim))
			continue
		}
		a.tellOut("%s %s", a.paint(st, mark), strings.TrimPrefix(indent(wrap(safe(f.Claim), a.lineWidth()), "  "), "  "))
	}
	for i, o := range t.Answer.Options {
		if i == 0 {
			a.tellOut("")
		}
		title := a.paint(bold, safe(o.Title))
		if o.Recommended {
			title += "  " + a.paint(hue, say("recommended"))
		}
		a.tellOut("%d. %s", i+1, title)
		if o.Why != "" {
			a.tellOut("%s", indent(wrap(safe(o.Why), a.lineWidth()-1), "   "))
		}
	}
}

// tellOut writes a line of the answer; a pipe gets it without colors.
func (a *app) tellOut(format string, args ...any) {
	s := fmt.Sprintf(format, args...)
	if !a.pretty {
		s = escapes.ReplaceAllString(s, "")
	}
	_, _ = fmt.Fprintln(a.out, s)
}

var (
	mdBold = regexp.MustCompile(`\*\*([^*\n]+)\*\*`)
	mdCode = regexp.MustCompile("`([^`\n]+)`")
	mdHead = regexp.MustCompile(`(?m)^#{1,4} +(.+)$`)
)

// rich shows the little Markdown agents write; a pipe gets it as it is.
func (a *app) rich(s string) string {
	if !a.pretty {
		return s
	}
	var out []string
	for _, l := range strings.Split(s, "\n") {
		lead := l[:len(l)-len(strings.TrimLeft(l, " "))]
		rest, hang := l[len(lead):], lead
		if strings.HasPrefix(rest, "- ") || strings.HasPrefix(rest, "* ") {
			rest, hang = "• "+rest[2:], lead+"  "
		}
		out = append(out, lead+strings.TrimPrefix(indent(wrap(rest, a.lineWidth()-len(hang)), hang), hang))
	}
	s = strings.Join(out, "\n")
	s = mdHead.ReplaceAllString(s, a.paint(bold, "$1"))
	s = mdBold.ReplaceAllString(s, a.paint(bold, "$1"))
	return mdCode.ReplaceAllString(s, a.paint(hue, "$1"))
}

// unmarked is a text without the Markdown agents write.
func unmarked(s string) string {
	return mdCode.ReplaceAllString(mdBold.ReplaceAllString(s, "$1"), "$1")
}
