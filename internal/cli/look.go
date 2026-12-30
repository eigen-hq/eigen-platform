package cli

import (
	"bufio"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
	"github.com/itchyny/gojq"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// How the command looks: the installer's marks and blue (deploy/ui.sh), two
// spaces in front, color only for what it means. What somebody asked for goes
// to stdout, everything around it to stderr, so a pipe gets only the answer.

type style string

const (
	plain style = ""
	dim   style = "2"
	bold  style = "1"
	good  style = "32"
	bad   style = "31"
	care  style = "33"
	hue   style = "38;5;69"
)

func (a *app) paint(s style, text string) string {
	if s == plain || !a.color || text == "" {
		return text
	}
	return "\x1b[" + string(s) + "m" + text + "\x1b[0m"
}

// tell writes a line around the answer.
func (a *app) tell(format string, args ...any) {
	s := fmt.Sprintf(format, args...)
	if !a.errScreen {
		s = escapes.ReplaceAllString(s, "")
	}
	_, _ = fmt.Fprintln(a.err, s)
}

// done is the line for something that worked.
func (a *app) done(text string) { a.tell("%s %s", a.paint(good, "✓"), text) }

// hint names the command that likely comes next. Only a person reads it.
func (a *app) hint(command string) {
	if a.lively && a.pretty {
		a.tell("\n  %s", a.paint(dim, command))
	}
}

// failure is what did not work, in the API's form (E-519): what, why, what
// now. The JSON of it is the API's Error.
type failure struct {
	Title  string `json:"error"`
	Code   string `json:"code"`
	Detail string `json:"detail,omitempty"`
	Next   []step `json:"next,omitempty"`
	Raw    string `json:"raw,omitempty"`
	// Result is how far it came, such as the change that was rolled back.
	Result  json.RawMessage `json:"result,omitempty"`
	code    int
	status  int
	maxAge  string // the sign-in it wants, in seconds (RFC 9470)
	retryIn time.Duration
}

type step struct {
	Text      string `json:"text,omitempty"`
	Operation string `json:"operation,omitempty"`
	Link      string `json:"link,omitempty"`
	Command   string `json:"command,omitempty"`
}

func (f *failure) Error() string { return f.Title }

var errCanceled = errors.New("canceled")

// fail shows an error and returns what the command ends with.
func (a *app) fail(err error) int {
	var f *failure
	if !errors.As(err, &f) {
		f = &failure{Title: err.Error()}
	}
	if f.code == 0 {
		f.code = exitFailed
	}
	if f.Code == "" {
		f.Code = map[int]string{exitUsage: "usage", exitSignIn: "signed-out", exitWaits: "waits", exitCanceled: "canceled"}[f.code]
		if f.Code == "" {
			f.Code = "failed"
		}
	}
	if a.json {
		// One document either way; error in it says that it did not work. What
		// --jq or --fields give stays free of it.
		out := a.out
		if a.jq != "" || len(a.fields) > 0 {
			out = a.err
		}
		e := json.NewEncoder(out)
		e.SetEscapeHTML(false)
		_ = e.Encode(f)
		return f.code
	}
	mark := a.paint(bad, "✗")
	if f.code == exitWaits {
		mark = a.paint(care, "!")
	}
	a.tell("%s %s", mark, a.paint(bold, f.Title))
	if f.Detail != "" {
		a.tell("%s", indent(wrap(f.Detail, a.lineWidth()), "  "))
	}
	for i, n := range f.Next {
		if i == 0 {
			a.tell("")
		}
		text := n.Text
		if n.Command != "" {
			text = strings.TrimSpace(text + " " + a.paint(hue, n.Command))
		}
		if n.Link != "" {
			text = strings.TrimSpace(text + " " + n.Link)
		}
		a.tell("%s", strings.Replace(indent(wrap(text, a.lineWidth()-2), "    "), "    ", "  "+a.paint(dim, "→")+" ", 1))
	}
	if a.debug && f.Raw != "" {
		a.tell("\n%s", a.paint(dim, indent(f.Raw, "  ")))
	}
	return f.code
}

func (a *app) lineWidth() int { return min(a.width, 84) - 2 }

// answer gives what the API said: as JSON when asked, else as show puts it.
func (a *app) answer(raw json.RawMessage, show func() error) error {
	if !a.json {
		return show()
	}
	if a.gather != nil {
		*a.gather = append(*a.gather, raw)
		return nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return err
	}
	if len(a.fields) > 0 {
		v = pick(v, a.fields)
	}
	if a.jq == "" {
		return a.printJSON(v)
	}
	q, err := gojq.Parse(a.jq)
	if err != nil {
		return &failure{code: exitUsage, Title: say("%s is no jq expression", quote(a.jq)), Raw: err.Error()}
	}
	for it := q.Run(v); ; {
		x, ok := it.Next()
		if !ok {
			return nil
		}
		if err, bad := x.(error); bad {
			return &failure{code: exitUsage, Title: say("The jq expression does not fit this answer"), Detail: err.Error()}
		}
		// As jq -r: a text comes without its quotes.
		if s, text := x.(string); text {
			if a.pretty {
				s = safe(s)
			}
			_, _ = fmt.Fprintln(a.out, s)
		} else if err := a.printJSON(x); err != nil {
			return err
		}
	}
}

// exact: nobody is there who would notice that a near name was taken, so only
// the name itself counts.
func (a *app) exact() bool { return !a.talks || a.yes }

// pour gives a text on as it comes. On a screen nothing in it steers the
// terminal.
func (a *app) pour(r io.Reader) error {
	if !a.pretty {
		_, err := io.Copy(a.out, r)
		return err
	}
	lines := bufio.NewReader(r)
	for {
		l, err := lines.ReadString('\n')
		if l != "" {
			if _, err := io.WriteString(a.out, safe(l)); err != nil {
				return err
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// own is answer for what the API knows nothing of, such as which company the
// command works with.
func (a *app) own(v any, show func() error) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return a.answer(raw, show)
}

// nothing is the answer where there was nothing to do: null.
func (a *app) nothing(text string) error {
	return a.own(nil, func() error { a.done(text); return nil })
}

func (a *app) printJSON(v any) error {
	e := json.NewEncoder(a.out)
	e.SetEscapeHTML(false)
	if a.pretty {
		e.SetIndent("", "  ")
	}
	return e.Encode(v)
}

// pick keeps the named fields of an object, or of each in a list; "a.b"
// reaches into one.
func pick(v any, fields []string) any {
	switch v := v.(type) {
	case []any:
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = pick(x, fields)
		}
		return out
	case map[string]any:
		under := map[string][]string{}
		for _, f := range fields {
			head, rest, _ := strings.Cut(strings.TrimSpace(f), ".")
			under[head] = append(under[head], rest)
		}
		out := map[string]any{}
		for head, rest := range under {
			if x, ok := v[head]; !ok {
				continue
			} else if slices.Contains(rest, "") {
				out[head] = x
			} else {
				out[head] = pick(x, rest)
			}
		}
		return out
	}
	return v
}

// cell is one place in a table: said for people, raw for a pipe.
type cell struct {
	said, raw string
	style     style
}

func txt(s string) cell            { return cell{said: s, raw: s} }
func sty(st style, s string) cell  { return cell{said: s, raw: s, style: st} }
func both(said, raw string) cell   { return cell{said: said, raw: raw} }
func (a *app) when(at string) cell { return cell{said: ago(a.now(), at), raw: at, style: dim} }

// table writes rows: aligned with a head on a screen, tabs without a head,
// nothing cut and exact times in a pipe.
func (a *app) table(head []string, rows [][]cell) {
	if !a.pretty {
		for _, r := range rows {
			var out []string
			for _, c := range r {
				out = append(out, strings.NewReplacer("\t", " ", "\n", " ").Replace(c.raw))
			}
			_, _ = fmt.Fprintln(a.out, strings.Join(out, "\t"))
		}
		return
	}
	// A column nobody has anything in only takes room.
	for i := len(head) - 1; i > 0; i-- {
		if !slices.ContainsFunc(rows, func(r []cell) bool { return r[i].said != "" }) {
			head = slices.Delete(slices.Clone(head), i, i+1)
			for j, r := range rows {
				rows[j] = slices.Delete(slices.Clone(r), i, i+1)
			}
		}
	}
	wide := make([]int, len(head))
	measure := func() bool {
		for i, h := range head {
			wide[i] = width(h)
			for _, r := range rows {
				wide[i] = max(wide[i], width(r[i].said))
			}
		}
		return sum(wide)+2*(len(wide)-1) > a.width
	}
	if measure() { // no room to draw: the number alone says it too
		for _, r := range rows {
			for i, c := range r {
				if escapes.MatchString(c.said) {
					r[i].said = c.raw
				}
			}
		}
		measure()
	}
	// Too wide: the widest columns give way, never the first (what one types)
	// and never how something stands.
	holds := make([]bool, len(head))
	for i := range head {
		holds[i] = i == 0 || slices.ContainsFunc(rows, func(r []cell) bool { return slices.Contains([]style{good, bad, care, hue}, r[i].style) })
	}
	for sum(wide)+2*(len(wide)-1) > a.width {
		at := 0
		for i := 1; i < len(wide); i++ {
			if !holds[i] && wide[i] > 8 && (at == 0 || wide[i] > wide[at]) {
				at = i
			}
		}
		if at == 0 {
			break
		}
		wide[at]--
	}
	line := func(cells []cell) {
		var b strings.Builder
		for i, c := range cells {
			s := cut(c.said, wide[i])
			b.WriteString(a.paint(c.style, s))
			if i < len(cells)-1 {
				b.WriteString(strings.Repeat(" ", wide[i]-width(s)+2))
			}
		}
		_, _ = fmt.Fprintln(a.out, strings.TrimRight(b.String(), " "))
	}
	var top []cell
	for _, h := range head {
		top = append(top, sty(dim, h))
	}
	line(top)
	for _, r := range rows {
		line(r)
	}
}

// facts writes a thing's fields, one a line; an empty one is left out.
func (a *app) facts(pairs ...any) {
	wide := 0
	for i := 0; i < len(pairs); i += 2 {
		if c, ok := pairs[i+1].(cell); ok && c.said != "" || !ok && fmt.Sprint(pairs[i+1]) != "" {
			wide = max(wide, width(pairs[i].(string)))
		}
	}
	for i := 0; i < len(pairs); i += 2 {
		name := pairs[i].(string)
		c, ok := pairs[i+1].(cell)
		if !ok {
			c = txt(fmt.Sprint(pairs[i+1]))
		}
		switch {
		case c.said == "":
		case !a.pretty:
			_, _ = fmt.Fprintf(a.out, "%s\t%s\n", name, c.raw)
		default:
			lines := strings.Split(wrap(c.said, max(20, a.width-wide-4)), "\n")
			for j, l := range lines {
				label := ""
				if j == 0 {
					label = name
				}
				_, _ = fmt.Fprintf(a.out, "%s%s  %s\n", a.paint(dim, label), strings.Repeat(" ", wide-width(label)), a.paint(c.style, l))
			}
		}
	}
}

// head is the line a thing's page starts with.
func (a *app) head(title, beside string) {
	if a.pretty {
		_, _ = fmt.Fprintf(a.out, "%s  %s\n\n", a.paint(bold, title), beside)
	}
}

// doing shows that something is under way until the returned function ends
// it. Its text may change meanwhile.
type doing struct {
	a     *app
	mu    sync.Mutex
	text  string
	since time.Time
	stop  chan struct{}
	over  sync.WaitGroup
}

var frames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

func (a *app) doing(text string) *doing {
	d := &doing{a: a, text: text, since: time.Now(), stop: make(chan struct{})}
	if !a.lively {
		return d
	}
	d.over.Go(func() {
		tick := time.NewTicker(90 * time.Millisecond)
		defer tick.Stop()
		for i := 0; ; i++ {
			select {
			case <-d.stop:
				_, _ = io.WriteString(a.err, "\r\x1b[K")
				return
			case <-tick.C:
			}
			// Whoever gets an answer at once sees no flicker.
			if time.Since(d.since) < 250*time.Millisecond {
				continue
			}
			d.mu.Lock()
			text := d.text
			d.mu.Unlock()
			took := ""
			if s := time.Since(d.since); s >= 3*time.Second {
				took = "  " + clock(s)
			}
			_, _ = fmt.Fprintf(a.err, "\r\x1b[K%s %s%s", a.paint(hue, frames[i%len(frames)]), cut(text, a.width-12), a.paint(dim, took))
		}
	})
	return d
}

func (d *doing) say(text string) {
	d.mu.Lock()
	d.text = text
	d.mu.Unlock()
}

func (d *doing) end() {
	select {
	case <-d.stop:
	default:
		close(d.stop)
	}
	d.over.Wait()
}

func clock(d time.Duration) string {
	s := int(d.Seconds())
	if s < 60 {
		return fmt.Sprintf("%ds", s)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// ask runs one question. Ctrl+C and Esc leave without having done anything.
func (a *app) ask(f huh.Field) error {
	keys := huh.NewDefaultKeyMap()
	keys.Quit.SetKeys("ctrl+c", "esc")
	err := huh.NewForm(huh.NewGroup(f)).WithShowHelp(false).WithTheme(huh.ThemeFunc(theme)).
		WithKeyMap(keys).WithInput(a.in).WithOutput(a.err).Run()
	if errors.Is(err, huh.ErrUserAborted) {
		return errCanceled
	}
	return err
}

// theme is ours for questions: the blue where one is, and no frame.
func theme(dark bool) *huh.Styles {
	t := huh.ThemeBase(dark)
	blue, plain := lipgloss.NewStyle().Foreground(lipgloss.Color("69")), lipgloss.NewStyle()
	f := &t.Focused
	f.Base, f.Card = plain, plain
	f.Title, f.Description = plain.Bold(true), plain.Faint(true)
	f.SelectSelector, f.Option, f.SelectedOption = blue.SetString("❯ "), plain, blue
	f.ErrorIndicator, f.ErrorMessage = plain, plain.Foreground(lipgloss.Color("1"))
	f.TextInput.Prompt, f.TextInput.Cursor, f.TextInput.Placeholder = blue, blue, plain.Faint(true)
	f.FocusedButton = plain.Padding(0, 2).MarginRight(1).Foreground(lipgloss.Color("15")).Background(lipgloss.Color("69"))
	f.BlurredButton = plain.Padding(0, 2).MarginRight(1).Faint(true)
	f.Next = f.FocusedButton
	t.Blurred = t.Focused
	return t
}

// choose has the person pick one; typing narrows the list down.
func choose[T comparable](a *app, title string, options []huh.Option[T]) (T, error) {
	var v T
	if len(options) > 0 {
		v = options[0].Value // the first one is what we recommend
	}
	s := huh.NewSelect[T]().Options(options...).Value(&v)
	if len(options) > 8 {
		// What one types takes the title's place.
		a.tell("%s", a.paint(bold, title))
		s = s.Height(12).Filtering(true)
	} else {
		s = s.Title(title)
	}
	return v, a.ask(s)
}

// sure asks before something that is hard to take back. Without anybody to
// ask only --yes is a yes.
func (a *app) sure(question, means string) error {
	if a.yes {
		return nil
	}
	if !a.talks {
		return &failure{code: exitUsage, Title: say("This needs a yes"), Detail: strings.TrimSpace(question + " " + means), Next: []step{{Text: say("Add"), Command: "--yes"}}}
	}
	yes := false
	if err := a.ask(huh.NewConfirm().Title(question).Description(wrap(means, a.lineWidth())).Affirmative(say("Yes")).Negative(say("No")).WithButtonAlignment(lipgloss.Left).Value(&yes)); err != nil {
		return err
	}
	if !yes {
		return errCanceled
	}
	return nil
}

// help is every command's help: what it does, how it is typed, what it takes.
func (a *app) help(cmd *cobra.Command, _ []string) {
	if a.json {
		_ = a.own(described(cmd), nil)
		return
	}
	p := func(format string, args ...any) {
		a.tellOut("%s", strings.TrimSuffix(fmt.Sprintf(format, args...), "\n"))
	}
	if cmd.Long != "" {
		p("%s\n", cmd.Long)
	} else {
		p("%s\n", cmd.Short)
	}
	p("\n%s\n  %s\n", a.paint(bold, say("Usage")), usage(cmd))
	commands := func(title string, cs []*cobra.Command) {
		if len(cs) == 0 {
			return
		}
		p("\n%s\n", a.paint(bold, title))
		wide := 10
		for _, c := range cs {
			wide = max(wide, width(c.Name()))
		}
		for _, c := range cs {
			p("  %s%s  %s\n", a.paint(hue, c.Name()), strings.Repeat(" ", wide-width(c.Name())), c.Short)
		}
	}
	var shown []*cobra.Command
	for _, c := range cmd.Commands() {
		if c.IsAvailableCommand() {
			shown = append(shown, c)
		}
	}
	if groups := cmd.Groups(); len(groups) > 0 {
		for _, g := range groups {
			commands(g.Title, slices.DeleteFunc(slices.Clone(shown), func(c *cobra.Command) bool { return c.GroupID != g.ID }))
		}
	} else {
		commands(say("Commands"), shown)
	}
	flags := func(title string, fs *pflag.FlagSet) {
		if !fs.HasAvailableFlags() {
			return
		}
		p("\n%s\n", a.paint(bold, title))
		var names, says []string
		wide := 0
		fs.VisitAll(func(f *pflag.Flag) {
			if f.Hidden {
				return
			}
			kind, use := pflag.UnquoteUsage(f)
			switch {
			case kind == "int":
				kind = say("number")
			case kind != "string" && kind != "strings":
			case slices.Contains([]string{"answer", "contains", "method", "reason", "ref", "since", "text", "version"}, f.Name):
				kind = say("text")
			default:
				kind = say("name")
			}
			n := "    --" + f.Name
			if f.Shorthand != "" {
				n = "-" + f.Shorthand + ", --" + f.Name
			}
			if kind != "" {
				n += " " + kind
			}
			names, says = append(names, n), append(says, use)
			wide = max(wide, width(n))
		})
		for i, n := range names {
			p("  %s%s  %s\n", n, strings.Repeat(" ", wide-width(n)), says[i])
		}
	}
	flags(say("Options"), cmd.LocalNonPersistentFlags())
	if cmd.Example != "" {
		p("\n%s\n%s\n", a.paint(bold, say("Examples")), indent(cmd.Example, "  "))
	}
	if !cmd.HasParent() {
		flags(say("Everywhere"), cmd.PersistentFlags())
	}
	if used := cmd.Annotations["ops"]; used != "" {
		p("\n%s\n  %s\n", a.paint(bold, "API"), strings.Join(strings.Fields(used), ", "))
	}
}

// described is a command's help for programs, with all below it: an AI learns
// the whole command from one call.
func described(cmd *cobra.Command) map[string]any {
	out := map[string]any{"command": cmd.CommandPath(), "usage": usage(cmd), "does": cmp.Or(cmd.Long, cmd.Short)}
	if cmd.Example != "" {
		out["examples"] = strings.Split(cmd.Example, "\n")
	}
	if used := cmd.Annotations["ops"]; used != "" {
		out["operations"] = strings.Fields(used)
	}
	options := map[string]string{}
	all := cmd.LocalNonPersistentFlags()
	if !cmd.HasParent() {
		all = cmd.LocalFlags()
	}
	all.VisitAll(func(f *pflag.Flag) {
		if _, use := pflag.UnquoteUsage(f); !f.Hidden && f.Name != "help" {
			options["--"+f.Name] = use
		}
	})
	if len(options) > 0 {
		out["options"] = options
	}
	var below []any
	for _, c := range cmd.Commands() {
		if c.IsAvailableCommand() {
			below = append(below, described(c))
		}
	}
	if below != nil {
		out["commands"] = below
	}
	return out
}

func usage(cmd *cobra.Command) string {
	if cmd.HasAvailableSubCommands() {
		return cmd.CommandPath() + " <" + say("command") + ">"
	}
	line := cmd.CommandPath()
	if _, args, ok := strings.Cut(cmd.Use, " "); ok {
		line += " " + args
	}
	return line
}

var escapes = regexp.MustCompile("\x1b\\[[0-9;]*m")

func width(s string) int { return utf8.RuneCountInString(escapes.ReplaceAllString(s, "")) }

func sum(ns []int) (n int) {
	for _, x := range ns {
		n += x
	}
	return n
}

// cut shortens a text without colors to n characters.
func cut(s string, n int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if width(s) <= n || n < 2 {
		return s
	}
	return strings.TrimRight(string([]rune(s)[:n-1]), " ") + "…"
}

func wrap(s string, n int) string {
	var out []string
	for _, par := range strings.Split(s, "\n") {
		line := ""
		for _, w := range strings.Fields(par) {
			if line != "" && width(line)+1+width(w) > n {
				out, line = append(out, line), ""
			}
			line = strings.TrimPrefix(line+" "+w, " ")
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

func indent(s, by string) string { return by + strings.ReplaceAll(s, "\n", "\n"+by) }

// ago is how long something is past, as people say it.
func ago(now time.Time, at string) string {
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return ""
	}
	d := now.Sub(t)
	switch {
	case d < 0:
		return t.Local().Format(dayForm() + " 15:04")
	case d < time.Minute:
		return say("just now")
	case d < time.Hour:
		return say("%d min ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return say("%d h ago", int(d.Hours()))
	case d < 60*24*time.Hour:
		return say("%d days ago", int(d.Hours()/24))
	}
	return t.Local().Format(dayForm())
}

// room says a Kubernetes quantity as people do.
func room(q string) string {
	return strings.NewReplacer("Ti", " TB", "Gi", " GB", "Mi", " MB").Replace(q)
}

func size(n float64) string {
	for _, u := range []string{"B", "KB", "MB", "GB"} {
		if n < 1000 {
			return fmt.Sprintf("%.0f %s", n, u)
		}
		n /= 1000
	}
	return fmt.Sprintf("%.1f TB", n)
}

// safe takes out of a text from elsewhere (a log, an app's name) what would
// steer the terminal.
func safe(s string) string {
	return strings.Map(func(r rune) rune {
		if r < ' ' && r != '\n' && r != '\t' || r == 0x7f || r >= 0x80 && r < 0xa0 {
			return -1
		}
		return r
	}, s)
}

func openBrowser(url string) error {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		c = exec.Command("open", url)
	default:
		if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
			return errors.New("no display")
		}
		c = exec.Command("xdg-open", url)
	}
	return c.Start()
}
