package cli

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/huh/v2"
	"github.com/spf13/cobra"
)

type appView struct {
	Name       string   `json:"name"`
	Title      string   `json:"title"`
	UsedFor    string   `json:"usedFor"`
	Version    string   `json:"version"`
	Running    string   `json:"runningVersion"`
	Phase      string   `json:"phase"`
	URL        string   `json:"url"`
	Owner      string   `json:"owner"`
	Groups     []string `json:"groups"`
	Open       bool     `json:"open"`
	LastBackup *struct {
		At string `json:"at"`
	} `json:"lastBackup"`
	Trouble *struct {
		Error  string `json:"error"`
		Detail string `json:"detail"`
	} `json:"trouble"`
	Data *struct {
		Size string `json:"size"`
	} `json:"data"`
}

func (v *appView) title() string { return safe(cmp.Or(v.Title, v.Name)) }

func (v *appView) backup() string {
	if v.LastBackup == nil {
		return ""
	}
	return v.LastBackup.At
}

// openTo is who opens an app no group is named for.
func openTo(v *appView) string {
	switch {
	case v.Owner != "":
		return say("only %s", safe(v.Owner))
	case v.Open:
		return say("anyone, without signing in")
	}
	return say("everyone in the company")
}

func appState(p string) cell {
	switch p {
	case "Ready":
		return cell{"● " + say("running"), p, good}
	case "NeedsAttention":
		return cell{"● " + say("needs a look"), p, care}
	case "Paused":
		return cell{"○ " + say("paused"), p, dim}
	case "Installing", "":
		return cell{"◐ " + say("installing"), p, hue}
	case "Updating":
		return cell{"◐ " + say("updating"), p, hue}
	case "RollingBack":
		return cell{"◐ " + say("going back"), p, care}
	case "Restoring":
		return cell{"◐ " + say("restoring"), p, hue}
	case "Removing":
		return cell{"◐ " + say("removing"), p, dim}
	}
	return txt(p)
}

func bare(url string) string {
	return strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(url, "https://"), "http://"), "/")
}

func (a *app) appsCmd() *cobra.Command {
	var people bool
	list := &cobra.Command{Use: "list", Aliases: []string{"ls"}, Short: say("All apps and how they are"), Args: takes(0), RunE: func(cmd *cobra.Command, _ []string) error {
		c, err := a.connect(cmd.Context())
		if err != nil {
			return err
		}
		var all []appView
		raw, err := c.get(cmd.Context(), "/v0/apps", &all)
		if err != nil {
			return err
		}
		if raw, err = keepRaw(raw, func(v appView) bool { return people || v.Owner == "" }, &all); err != nil {
			return err
		}
		return a.answer(raw, func() error {
			if len(all) == 0 {
				a.tell("%s", say("No apps yet"))
				a.hint(Name + " apps install")
				return nil
			}
			slices.SortStableFunc(all, func(x, y appView) int { return cmp.Compare(x.Name, y.Name) })
			var rows [][]cell
			for _, v := range all {
				owner := cell{said: v.Owner, raw: v.Owner, style: dim}
				rows = append(rows, []cell{txt(v.Name), appState(v.Phase), txt(safe(cmp.Or(v.Running, v.Version))), a.when(v.backup()), both(bare(v.URL), v.URL), owner})
			}
			a.table([]string{say("APP"), say("STATE"), say("VERSION"), say("BACKUP"), say("ADDRESS"), say("OF")}, rows)
			return nil
		})
	}}
	list.Flags().BoolVar(&people, "all", false, say("Also the apps people have for themselves"))

	view := a.appCmd("view [app]", say("One app: state, address, version, who may open it"), func(ctx context.Context, c *client, v *appView, raw json.RawMessage) error {
		return a.answer(raw, func() error {
			s := appState(v.Phase)
			a.head(v.title(), a.paint(s.style, s.said))
			who := strings.Join(v.Groups, ", ")
			if who == "" {
				who = openTo(v)
			}
			disk := ""
			if v.Data != nil {
				disk = room(v.Data.Size)
			}
			if v.Trouble != nil {
				a.facts(say("Problem"), sty(care, safe(v.Trouble.Error)), "", safe(v.Trouble.Detail))
			}
			a.facts(say("Used for"), safe(v.UsedFor), say("Address"), v.URL, say("Version"), safe(cmp.Or(v.Running, v.Version)), say("Open to"), who, say("Of"), v.Owner, say("Storage"), disk, say("Last backup"), a.when(v.backup()))
			if v.Trouble != nil {
				a.hint(Name + " ask " + quote(say("What is wrong with %s?", v.title())))
			}
			return nil
		})
	})
	open := a.appCmd("open [app]", say("Open an app in the browser"), func(_ context.Context, _ *client, v *appView, _ json.RawMessage) error {
		if v.URL == "" {
			return &failure{Title: say("%s has no page to open", v.title())}
		}
		if a.json { // for a program the address is the answer
			return a.own(map[string]any{"url": v.URL}, nil)
		}
		if !strings.HasPrefix(v.URL, "https://") && !strings.HasPrefix(v.URL, "http://") || a.open(v.URL) != nil {
			_, _ = io.WriteString(a.out, safe(v.URL)+"\n")
		}
		return nil
	})
	return a.noun("apps", say("Install, update and look after apps"), []string{"app"},
		ops(list, "listApps"), ops(view, "getApp"), ops(open, "getApp"), a.installCmd(), a.updateAppCmd(), a.restartCmd(), a.logsCmd(), a.accessCmd(),
		a.pauseCmd(true), a.pauseCmd(false), a.removeCmd(), a.catalogCmd())
}

// appCmd is a command about one app: named, or picked from a list.
func (a *app) appCmd(use, short string, run func(context.Context, *client, *appView, json.RawMessage) error) *cobra.Command {
	return &cobra.Command{Use: use, Short: short, Args: takes(1), ValidArgsFunction: a.completeApps, RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 && !a.talks {
			return missing(cmd, say("app"))
		}
		c, err := a.connect(cmd.Context())
		if err != nil {
			return err
		}
		v, raw, err := a.oneApp(cmd.Context(), c, strings.Join(args, ""))
		if err != nil {
			return err
		}
		return run(cmd.Context(), c, v, raw)
	}}
}

// oneApp finds an app by its name or by what people call it.
func (a *app) oneApp(ctx context.Context, c *client, name string) (*appView, json.RawMessage, error) {
	if name != "" {
		var v appView
		raw, err := c.get(ctx, at("/v0/apps/{name}", strings.ToLower(name)), &v)
		if f, ok := err.(*failure); !ok || f.status != http.StatusNotFound && f.status != http.StatusBadRequest {
			return &v, raw, err
		}
	}
	var all []appView
	if _, err := c.get(ctx, "/v0/apps", &all); err != nil {
		return nil, nil, err
	}
	if name == "" {
		var options []huh.Option[string]
		for _, v := range all {
			if v.Owner == "" {
				options = append(options, huh.NewOption(v.title()+"  "+appState(v.Phase).said, v.Name))
			}
		}
		if len(options) == 0 {
			return nil, nil, &failure{Title: say("No apps yet"), Next: []step{{Command: Name + " apps install"}}}
		}
		var err error
		if name, err = choose(a, say("Which app?"), options); err != nil {
			return nil, nil, err
		}
	} else {
		var names, called []string
		for _, v := range all {
			names = append(names, v.Name)
			if strings.EqualFold(v.Title, name) {
				called = append(called, v.Name)
			}
		}
		if len(called) != 1 || a.exact() {
			return nil, nil, noSuch(say("No app is called %s", quote(name)), name, names, Name+" apps list")
		}
		name = called[0]
	}
	var v appView
	raw, err := c.get(ctx, at("/v0/apps/{name}", name), &v)
	return &v, raw, err
}

// noSuch says that nothing has this name, and which one was likely meant.
func noSuch(title, name string, names []string, list string) *failure {
	f := &failure{code: exitFailed, Code: "not-found", Title: title, Next: []step{{Command: list}}}
	best, near := "", 3
	for _, n := range names {
		if d := distance(strings.ToLower(name), strings.ToLower(n)); d < near || best == "" && len(name) > 2 && strings.HasPrefix(n, strings.ToLower(name)) {
			best, near = n, min(d, near)
		}
	}
	if best != "" {
		f.Detail = say("Did you mean %s?", best)
	}
	return f
}

// distance counts the letters between two words (Levenshtein).
func distance(a, b string) int {
	x, y := []rune(a), []rune(b)
	row := make([]int, len(y)+1)
	for j := range row {
		row[j] = j
	}
	for i := range x {
		last := row[0]
		row[0] = i + 1
		for j := range y {
			cost := last
			if x[i] != y[j] {
				cost++
			}
			last, row[j+1] = row[j+1], min(cost, row[j]+1, row[j+1]+1)
		}
	}
	return row[len(y)]
}

type catalogEntry struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	UsedFor     string `json:"usedFor"`
	Description string `json:"description"`
	Version     string `json:"version"`
}

func (a *app) catalogCmd() *cobra.Command {
	return ops(&cobra.Command{Use: "catalog", Short: say("Apps you can install"), Args: takes(0), RunE: func(cmd *cobra.Command, _ []string) error {
		c, err := a.connect(cmd.Context())
		if err != nil {
			return err
		}
		var all []catalogEntry
		raw, err := c.get(cmd.Context(), "/v0/catalog", &all)
		if err != nil {
			return err
		}
		return a.answer(raw, func() error {
			var rows [][]cell
			for _, e := range all {
				rows = append(rows, []cell{txt(e.Name), txt(safe(e.UsedFor)), sty(dim, safe(e.Description))})
			}
			a.table([]string{say("APP"), say("FOR"), say("WHAT IT DOES")}, rows)
			return nil
		})
	}}, "listCatalog")
}

func (a *app) installCmd() *cobra.Command {
	var name, manifest string
	var groups []string
	c := a.waitFlag(&cobra.Command{Use: "install [app]", Aliases: []string{"add"}, Short: say("Install an app from the catalog"), Args: takes(1),
		Example: Name + " apps install nextcloud\n" + Name + " apps install nextcloud --group marketing --group sales\n" + Name + " apps install --manifest app.yaml",
		ValidArgsFunction: func(cmd *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
			return a.complete(cmd, args, "/v0/catalog")
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && manifest == "" && !a.talks {
				return missing(cmd, say("app"))
			}
			body := map[string]any{}
			if manifest != "" {
				b, err := a.read(manifest)
				if err != nil {
					return err
				}
				body["manifestYaml"] = string(b)
			}
			c, err := a.connect(cmd.Context())
			if err != nil {
				return err
			}
			if manifest == "" {
				var all []catalogEntry
				if _, err := c.get(cmd.Context(), "/v0/catalog", &all); err != nil {
					return err
				}
				var want string
				if len(args) > 0 {
					var names []string
					for _, e := range all {
						names = append(names, e.Name)
						if strings.EqualFold(e.Name, args[0]) || strings.EqualFold(e.Title, args[0]) {
							want = e.Name
						}
					}
					if want == "" {
						f := noSuch(say("The catalog has no %s", quote(args[0])), args[0], names, Name+" apps catalog")
						f.Next = append(f.Next, step{Text: say("From a repository or an image:"), Command: Name + " deploy <" + say("address") + ">"})
						return f
					}
				} else {
					var options []huh.Option[string]
					wide := 0
					for _, e := range all {
						wide = max(wide, width(e.Title))
					}
					for _, e := range all {
						options = append(options, huh.NewOption(cut(safe(e.Title+strings.Repeat(" ", wide-width(e.Title)+2)+cmp.Or(e.UsedFor, e.Description)), a.width-6), e.Name))
					}
					if want, err = choose(a, say("Which app?"), options); err != nil {
						return err
					}
				}
				body["catalog"] = want
			}
			if name != "" {
				body["name"] = name
			}
			if len(groups) > 0 {
				body["groups"] = groups
			}
			var ch change
			raw, err := c.do(cmd.Context(), http.MethodPost, "/v0/apps", body, &ch)
			if err != nil {
				return err
			}
			if err := a.follow(cmd.Context(), c, raw, &ch, ""); err != nil {
				return err
			}
			if !a.json && !a.noWait {
				var v appView
				if _, err := c.get(cmd.Context(), at("/v0/apps/{name}", ch.App), &v); err == nil && v.URL != "" {
					a.tell("  %s", a.paint(hue, v.URL))
				}
			}
			return nil
		}})
	f := c.Flags()
	f.StringVar(&name, "name", "", say("Call it this instead, for a second one of the same app"))
	f.StringSliceVar(&groups, "group", nil, say("Open it only to this group; can be given more than once"))
	f.StringVar(&manifest, "manifest", "", say("Install what this `file` describes; - reads the input"))
	return ops(c, "installApp", "listCatalog", "getChange", "getApp")
}

// read is a file, or the input for "-".
func (a *app) read(path string) ([]byte, error) {
	if path == "-" {
		return io.ReadAll(a.in)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, &failure{code: exitUsage, Title: say("%s cannot be read", path), Raw: err.Error()}
	}
	return b, nil
}

type pendingUpdate struct {
	App   string `json:"app"`
	Title string `json:"title"`
	From  string `json:"from"`
	To    string `json:"to"`
	State string `json:"state"`
	Runs  string `json:"runsAt"`
}

func (a *app) updateAppCmd() *cobra.Command {
	var version string
	var all bool
	c := a.waitFlag(&cobra.Command{Use: "update [app]", Aliases: []string{"upgrade"}, Short: say("See and take new versions"), Args: takes(1), ValidArgsFunction: a.completeApps,
		Long:    say("Without an app: which new versions wait and when each comes by itself.\nWith one: take it now. A backup comes first, and if the app does not come up, it goes back."),
		Example: Name + " apps update\n" + Name + " apps update nextcloud\n" + Name + " apps update nextcloud --version 33.0.2\n" + Name + " apps update --all",
		RunE: func(cmd *cobra.Command, args []string) error {
			if version != "" && len(args) == 0 {
				return missing(cmd, say("app"))
			}
			if all && len(args) > 0 {
				return &failure{code: exitUsage, Title: say("One app or --all, not both")}
			}
			c, err := a.connect(cmd.Context())
			if err != nil {
				return err
			}
			var wait []pendingUpdate
			var raw json.RawMessage
			if version == "" {
				if raw, err = c.get(cmd.Context(), "/v0/updates", &wait); err != nil {
					return err
				}
			}
			if len(args) == 0 && !all {
				return a.answer(raw, func() error {
					if len(wait) == 0 {
						a.done(say("Every app is up to date"))
						return nil
					}
					var rows [][]cell
					for _, u := range wait {
						when := cell{said: say("held"), raw: u.State, style: care}
						if u.Runs != "" {
							when = cell{said: clockAt(u.Runs), raw: u.Runs, style: dim}
						}
						rows = append(rows, []cell{txt(u.App), txt(safe(u.From)), txt(safe(u.To)), when})
					}
					a.table([]string{say("APP"), say("NOW"), say("NEW"), say("COMES")}, rows)
					a.hint(Name + " apps update --all")
					return nil
				})
			}
			if all {
				if len(wait) == 0 {
					return a.own([]any{}, func() error { a.done(say("Every app is up to date")); return nil })
				}
				var first error
				all := []json.RawMessage{}
				if a.json {
					a.gather = &all
				}
				for _, u := range wait {
					if err := a.toVersion(cmd.Context(), c, u.App, cmp.Or(u.Title, u.App), u.To); err != nil {
						if err == errCanceled {
							return err
						}
						if first == nil {
							first = err
						} else if !a.json {
							a.fail(err)
						}
					}
				}
				a.gather = nil
				if !a.json {
					return first
				}
				raw, err := json.Marshal(all)
				if err != nil {
					return err
				}
				if f := (*failure)(nil); errors.As(first, &f) {
					f.Result = raw
					return f
				}
				return cmp.Or(first, a.answer(raw, nil))
			}
			v, _, err := a.oneApp(cmd.Context(), c, args[0])
			if err != nil {
				return err
			}
			to := version
			for _, u := range wait {
				if u.App == v.Name {
					to = u.To
				}
			}
			if to == "" {
				return a.nothing(say("%s is up to date", v.title()))
			}
			return a.toVersion(cmd.Context(), c, v.Name, v.title(), to)
		}})
	c.Flags().StringVar(&version, "version", "", say("Take exactly this version"))
	c.Flags().BoolVar(&all, "all", false, say("Take all that wait"))
	return ops(c, "listUpdates", "updateApp", "getApp", "getChange")
}

func (a *app) toVersion(ctx context.Context, c *client, app, title, to string) error {
	return a.changeOf(ctx, c, http.MethodPatch, at("/v0/apps/{name}", app), map[string]any{"patch": map[string]any{"version": to}}, say("%s runs in version %s", safe(title), to))
}

func clockAt(at string) string {
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return at
	}
	return t.Local().Format(dayForm() + " 15:04")
}

// dayForm is how people write a day in their language.
func dayForm() string {
	if language == "de" {
		return "02.01.2006"
	}
	return "2006-01-02"
}

func (a *app) restartCmd() *cobra.Command {
	return ops(a.waitFlag(a.appCmd("restart [app]", say("Restart an app"), func(ctx context.Context, c *client, v *appView, _ json.RawMessage) error {
		return a.changeOf(ctx, c, http.MethodPost, at("/v0/apps/{name}/restart", v.Name), map[string]any{}, say("%s restarted", v.title()))
	})), "restartApp", "getApp", "getChange")
}

func (a *app) pauseCmd(pause bool) *cobra.Command {
	use, short := "resume [app]", say("Start a paused app again")
	if pause {
		use, short = "pause [app]", say("Stop an app nobody needs right now; its data stays")
	}
	return ops(a.waitFlag(a.appCmd(use, short, func(ctx context.Context, c *client, v *appView, _ json.RawMessage) error {
		did := say("%s runs again", v.title())
		if pause {
			did = say("%s is paused", v.title())
		}
		return a.changeOf(ctx, c, http.MethodPatch, at("/v0/apps/{name}", v.Name), map[string]any{"patch": map[string]any{"paused": pause}}, did)
	})), "updateApp", "getApp", "getChange")
}

func (a *app) removeCmd() *cobra.Command {
	var data bool
	cmd := a.waitFlag(a.appCmd("remove [app]", say("Remove an app; it says first what happens to its data"), func(ctx context.Context, c *client, v *appView, _ json.RawMessage) error {
		// The platform says what goes: a person's own app goes with its data
		// whatever was asked, and not every app gets a backup first.
		var does struct {
			Says        string `json:"says"`
			DeletesData bool   `json:"deletesData"`
		}
		asked := ""
		if data {
			asked = "true"
		}
		if _, err := c.get(ctx, with(at("/v0/apps/{name}/removal", v.Name), "deleteData", asked), &does); err != nil {
			return err
		}
		question := say("Remove %s?", v.title())
		if does.DeletesData {
			question = say("Remove %s and delete its data for good?", v.title())
			// A script says so itself: --yes alone means a removal that can be undone.
			if !data && a.exact() {
				return &failure{code: exitUsage, Title: say("%s goes with its data, for good", v.title()), Detail: safe(does.Says), Next: []step{{Text: say("If you mean that:"), Command: Name + " apps remove " + v.Name + " --delete-data --yes"}}}
			}
			asked = "true"
		}
		if err := a.sure(question, safe(does.Says)); err != nil {
			return err
		}
		return a.changeOf(ctx, c, http.MethodDelete, with(at("/v0/apps/{name}", v.Name), "deleteData", asked), nil, "")
	}))
	cmd.Aliases = []string{"rm"}
	cmd.Flags().BoolVar(&data, "delete-data", false, say("Delete its data too; a person's own app always goes with its data"))
	return ops(cmd, "removeApp", "getAppRemoval", "getApp", "getChange")
}

func (a *app) logsCmd() *cobra.Command {
	var follow, previous bool
	var tail int
	var since, contains string
	cmd := a.appCmd("logs [app]", say("What an app writes into its log"), func(ctx context.Context, c *client, v *appView, _ json.RawMessage) error {
		q := []string{"tail", strconv.Itoa(tail), "contains", contains}
		if since != "" {
			d, err := time.ParseDuration(since)
			if err != nil || d <= 0 {
				return &failure{code: exitUsage, Title: say("%s is no length of time", quote(since)), Detail: say("Such as 30m or 2h.")}
			}
			q = append(q, "since", a.now().Add(-d).UTC().Format(time.RFC3339))
		}
		if follow {
			q = append(q, "follow", "true")
		}
		if previous {
			q = append(q, "previous", "true")
		}
		resp, err := c.send(ctx, http.MethodGet, with(at("/v0/apps/{name}/logs", v.Name), q...), nil, "")
		if err != nil {
			return err
		}
		defer func() { _ = resp.Body.Close() }()
		if a.json {
			// The course is the answer here: a line of JSON for each.
			lines := bufio.NewScanner(resp.Body)
			lines.Buffer(nil, 4<<20)
			for lines.Scan() {
				if err := a.own(map[string]string{"line": lines.Text()}, nil); err != nil {
					return err
				}
			}
			if err := lines.Err(); err != nil {
				return c.unreachable(err)
			}
			return nil
		}
		buf := make([]byte, 32<<10)
		some := false
		for {
			n, err := resp.Body.Read(buf)
			if n > 0 {
				some = true
				b := buf[:n]
				if a.pretty {
					b = []byte(safe(string(b)))
				}
				if _, err := a.out.Write(b); err != nil {
					return nil // the pipe's other end has enough
				}
			}
			if err == io.EOF {
				if !some {
					a.tell("%s", say("Nothing in the log"))
				}
				return nil
			}
			if err != nil {
				return c.unreachable(err)
			}
		}
	})
	cmd.Long = say("What an app writes into its log. With --json each line is a JSON document of its own.")
	cmd.Example = Name + " apps logs nextcloud -f\n" + Name + " apps logs nextcloud --since 2h --contains error"
	f := cmd.Flags()
	f.BoolVarP(&follow, "follow", "f", false, say("Go on with what comes"))
	f.IntVarP(&tail, "tail", "n", 200, say("How many lines from the end"))
	f.StringVar(&since, "since", "", say("Only the last while, such as 30m or 2h"))
	f.StringVar(&contains, "contains", "", say("Only lines with this text"))
	f.BoolVar(&previous, "previous", false, say("From before its last restart"))
	return ops(cmd, "appLogs", "getApp")
}

type access struct {
	Groups []string `json:"groups"`
	People []string `json:"people"`
}

func (a *app) accessCmd() *cobra.Command {
	var add, remove []string
	var everyone bool
	cmd := a.waitFlag(a.appCmd("access [app]", say("See and change who may open an app"), func(ctx context.Context, c *client, v *appView, _ json.RawMessage) error {
		path := at("/v0/apps/{name}/access", v.Name)
		var now access
		raw, err := c.get(ctx, path, &now)
		if err != nil {
			return err
		}
		if len(add)+len(remove) == 0 && !everyone {
			return a.answer(raw, func() error {
				who := strings.Join(now.Groups, ", ")
				if who == "" && len(now.People) == 0 {
					who = openTo(v)
				}
				a.facts(say("Groups"), who, say("People"), strings.Join(now.People, ", "))
				return nil
			})
		}
		if v.Owner != "" {
			return &failure{Title: say("Only %s opens %s", safe(v.Owner), v.title()), Detail: say("It is their own app. For others it has to become an app of the company.")}
		}
		var groups []groupView
		if _, err := c.get(ctx, "/v0/groups", &groups); err != nil {
			return err
		}
		body, set := map[string]any{}, slices.Clone(now.Groups)
		people := map[string][]string{}
		for _, n := range add {
			if g := groupNamed(groups, n); g != "" {
				if !slices.Contains(set, g) {
					set = append(set, g)
				}
			} else {
				people["add"] = append(people["add"], n)
			}
		}
		for _, n := range remove {
			if g := groupNamed(groups, n); g != "" {
				set = slices.DeleteFunc(set, func(x string) bool { return x == g })
			} else {
				people["remove"] = append(people["remove"], n)
			}
		}
		// No group at all means everyone: taking the last one away would open
		// the app to the whole company. Whoever is let in by name keeps it closed.
		if len(now.Groups) > 0 && len(set) == 0 && len(people["add"]) == 0 && !everyone {
			return &failure{code: exitUsage, Title: say("Then everyone in the company could open %s", v.title()), Detail: say("An app without a group is open to all. Add another group, or say that you mean it."), Next: []step{{Command: Name + " apps access " + v.Name + " --everyone"}}}
		}
		if everyone {
			set = []string{}
		}
		if !slices.Equal(set, now.Groups) {
			body["groups"] = set
		}
		if len(people) > 0 {
			body["people"] = people
		}
		if len(body) == 0 {
			return a.nothing(say("Nothing to change"))
		}
		return a.changeOf(ctx, c, http.MethodPut, path, body, say("Who may open %s is changed", v.title()))
	}))
	cmd.Example = Name + " apps access nextcloud\n" + Name + " apps access nextcloud --add marketing --remove anna"
	cmd.Flags().StringSliceVar(&add, "add", nil, say("Let this group or person in"))
	cmd.Flags().StringSliceVar(&remove, "remove", nil, say("Take it from this group or person"))
	cmd.Flags().BoolVar(&everyone, "everyone", false, say("Open it to everyone in the company"))
	cmd.MarkFlagsMutuallyExclusive("everyone", "remove")
	return ops(cmd, "getAccess", "setAccess", "listGroups", "getApp", "getChange")
}

func groupNamed(all []groupView, name string) string {
	var called []string
	for _, g := range all {
		if g.Name == name {
			return name
		}
		if strings.EqualFold(g.Title, name) {
			called = append(called, g.Name)
		}
	}
	if len(called) == 1 {
		return called[0]
	}
	return ""
}

type backup struct {
	Name      string `json:"name"`
	App       string `json:"app"`
	Reason    string `json:"reason"`
	Phase     string `json:"phase"`
	Message   string `json:"message"`
	Created   string `json:"createdAt"`
	Completed string `json:"completedAt"`
}

// backupsOf names one app's backups, so a restore can pick one, or the
// latest of all.
func backupsOf(ctx context.Context, c *client, app string) ([]backup, json.RawMessage, error) {
	var all []backup
	path := "/v0/backups"
	if app != "" {
		path = at("/v0/apps/{name}/backups", app)
	}
	raw, err := c.get(ctx, path, &all)
	return all, raw, err
}

// replaced is an answer with one field newly read.
func replaced(raw json.RawMessage, field string, now json.RawMessage) (json.RawMessage, error) {
	all := map[string]json.RawMessage{}
	if err := json.Unmarshal(raw, &all); err != nil {
		return nil, err
	}
	all[field] = now
	return json.Marshal(all)
}

func (a *app) backupsCmd() *cobra.Command {
	state := func(p string) cell {
		switch p {
		case "Completed":
			return cell{say("complete"), p, good}
		case "Failed":
			return cell{say("failed"), p, bad}
		}
		return cell{say("under way"), p, hue}
	}
	list := &cobra.Command{Use: "list [app]", Aliases: []string{"ls"}, Short: say("The latest backups"), Args: takes(1), ValidArgsFunction: a.completeApps, RunE: func(cmd *cobra.Command, args []string) error {
		c, err := a.connect(cmd.Context())
		if err != nil {
			return err
		}
		name := ""
		if len(args) > 0 {
			v, _, err := a.oneApp(cmd.Context(), c, args[0])
			if err != nil {
				return err
			}
			name = v.Name
		}
		all, raw, err := backupsOf(cmd.Context(), c, name)
		if err != nil {
			return err
		}
		return a.answer(raw, func() error {
			if len(all) == 0 {
				a.tell("%s", say("No backups yet"))
				a.hint(Name + " backups create")
				return nil
			}
			// On a screen the newest of each app says it all.
			if a.pretty && name == "" {
				seen := map[string]bool{}
				all = slices.DeleteFunc(all, func(b backup) bool { old := seen[b.App]; seen[b.App] = true; return old })
			}
			var rows [][]cell
			for _, b := range all {
				rows = append(rows, []cell{txt(b.App), state(b.Phase), a.when(cmp.Or(b.Completed, b.Created)), sty(dim, b.Name)})
			}
			a.table([]string{say("APP"), say("STATE"), say("WHEN"), say("BACKUP")}, rows)
			return nil
		})
	}}

	create := a.waitFlag(&cobra.Command{Use: "create [app]...", Aliases: []string{"now"}, Short: say("Back up now: these apps, or all"), ValidArgsFunction: a.completeApps, RunE: func(cmd *cobra.Command, args []string) error {
		c, err := a.connect(cmd.Context())
		if err != nil {
			return err
		}
		body := map[string]any{}
		var apps []string
		for _, n := range args {
			v, _, err := a.oneApp(cmd.Context(), c, n)
			if err != nil {
				return err
			}
			apps = append(apps, v.Name)
		}
		if len(apps) > 0 {
			body["apps"] = apps
		}
		var made struct {
			Batch   string   `json:"batch"`
			Backups []backup `json:"backups"`
			Skipped []struct {
				App    string `json:"app"`
				Reason string `json:"reason"`
			} `json:"skipped"`
		}
		raw, err := c.do(cmd.Context(), http.MethodPost, "/v0/backups", body, &made)
		if err != nil {
			return err
		}
		var skipped []string
		for _, s := range made.Skipped {
			skipped = append(skipped, s.App+": "+safe(s.Reason))
		}
		all := made.Backups
		over := func() (n int) {
			for _, b := range all {
				if b.Phase == "Completed" || b.Phase == "Failed" {
					n++
				}
			}
			return n
		}
		if !a.noWait && len(all) > 0 {
			d := a.doing(say("Backing up"))
			for wait := time.Second; over() < len(all); wait = min(wait+wait/4, 5*time.Second) {
				d.say(say("Backing up, %d of %d done", over(), len(all)))
				if err := sleep(cmd.Context(), wait); err != nil {
					d.end()
					a.goesOn("")
					return err
				}
				all = nil
				var now json.RawMessage
				if now, err = c.get(cmd.Context(), with("/v0/backups", "batch", made.Batch), &all); err != nil {
					d.end()
					return err
				}
				// The answer keeps its form: what was made, what was left out.
				if raw, err = replaced(raw, "backups", now); err != nil || len(all) == 0 {
					break
				}
			}
			d.end()
			if err != nil {
				return err
			}
		}
		var failed []string
		for _, b := range all {
			if b.Phase == "Failed" {
				failed = append(failed, b.App+": "+cmp.Or(safe(b.Message), say("failed")))
			}
		}
		if len(failed) > 0 {
			return &failure{Result: raw, Title: say("%d of %d backups failed", len(failed), len(all)), Detail: strings.Join(failed, "\n"), Next: []step{{Command: Name + " ask " + quote(say("Why did the backup fail?"))}}}
		}
		// Whoever named an app counts on its backup.
		if len(skipped) > 0 && (len(args) > 0 || len(all) == 0) {
			return &failure{Result: raw, Title: say("Not everything was backed up"), Detail: strings.Join(skipped, "\n")}
		}
		if a.json {
			return a.answer(raw, nil)
		}
		switch {
		case a.noWait:
			a.done(say("%d backups started", len(all)))
		case len(all) == 1:
			a.done(say("%s is backed up", all[0].App))
		default:
			a.done(say("%d apps are backed up", len(all)))
		}
		for _, s := range skipped {
			a.tell("  %s", a.paint(dim, s))
		}
		return nil
	}})

	return a.noun("backups", say("Back up and restore"), []string{"backup"},
		ops(list, "listAllBackups", "listBackups"), ops(create, "createBackups", "listAllBackups"), ops(a.restoreCmd(), "restoreApp", "listBackups", "getChange"))
}

func (a *app) restoreCmd() *cobra.Command {
	var which, file string
	var restore *cobra.Command
	restore = a.waitFlag(a.appCmd("restore [app]", say("Bring an app's data back from a backup"), func(ctx context.Context, c *client, v *appView, _ json.RawMessage) error {
		all, _, err := backupsOf(ctx, c, v.Name)
		if err != nil {
			return err
		}
		all = slices.DeleteFunc(all, func(b backup) bool { return b.Phase != "Completed" })
		if len(all) == 0 {
			return &failure{Title: say("%s has no backup yet", v.title()), Next: []step{{Command: Name + " backups create " + v.Name}}}
		}
		switch {
		case which == "latest":
			which = all[0].Name
		case which == "" && !a.talks:
			return missing(restore, "--backup")
		case which == "":
			var options []huh.Option[string]
			for _, b := range all {
				at := cmp.Or(b.Completed, b.Created)
				options = append(options, huh.NewOption(clockAt(at)+"  "+ago(a.now(), at), b.Name))
			}
			if which, err = choose(a, say("Back to when?"), options); err != nil {
				return err
			}
		}
		from := which
		for _, b := range all {
			if b.Name == which {
				from = clockAt(cmp.Or(b.Completed, b.Created))
			}
		}
		body := map[string]any{"backup": which}
		if file != "" {
			body["path"] = file
		} else if err := a.sure(say("Take %s back to %s?", v.title(), from), say("What was added since then is gone from the app. A backup of now comes first, so this can be taken back too.")); err != nil {
			return err
		}
		return a.changeOf(ctx, c, http.MethodPost, at("/v0/apps/{name}/restore", v.Name), body, "")
	}))
	restore.Example = Name + " backups restore nextcloud\n" + Name + " backups restore nextcloud --backup latest --yes\n" + Name + " backups restore nextcloud --file data/anna/files/plan.odt"
	restore.Flags().StringVar(&which, "backup", "", say("The `name` of the backup, or latest"))
	restore.Flags().StringVar(&file, "file", "", say("Bring back only this file or folder"))
	return restore
}
