package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/mail"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/huh/v2"
	"github.com/spf13/cobra"
)

type person struct {
	Username  string   `json:"username"`
	Name      string   `json:"name"`
	Email     string   `json:"email"`
	Groups    []string `json:"groups"`
	Active    bool     `json:"active"`
	LastLogin string   `json:"lastLogin"`
	Guest     bool     `json:"guest"`
	Machine   bool     `json:"machine"`
	DeleteAt  string   `json:"deleteAt"`
	Invite    *struct {
		State string `json:"state"`
	} `json:"invite"`
	NotInvited string `json:"notInvited"`
}

func (p *person) state() cell {
	switch {
	case p.DeleteAt != "":
		return cell{say("removed"), "removed", dim}
	case !p.Active:
		return cell{say("locked"), "locked", care}
	case p.Machine:
		return cell{say("program"), "program", dim}
	case p.Invite != nil && p.Invite.State != "accepted":
		return cell{say("invited"), "invited", hue}
	case p.Guest:
		return cell{say("guest"), "guest", plain}
	}
	return cell{say("active"), "active", good}
}

type groupView struct {
	Name     string   `json:"name"`
	Title    string   `json:"title"`
	Members  []string `json:"members"`
	Kind     string   `json:"kind"`
	Platform bool     `json:"platform"`
}

func (a *app) peopleCmd() *cobra.Command {
	list := &cobra.Command{Use: "list", Aliases: []string{"ls"}, Short: say("Everyone with an account"), Args: takes(0), RunE: func(cmd *cobra.Command, _ []string) error {
		c, err := a.connect(cmd.Context())
		if err != nil {
			return err
		}
		var all []person
		raw, err := c.get(cmd.Context(), "/v0/users", &all)
		if err != nil {
			return err
		}
		return a.answer(raw, func() error {
			var rows [][]cell
			for _, p := range all {
				rows = append(rows, []cell{txt(p.Username), txt(safe(p.Name)), p.state(), txt(strings.Join(p.Groups, ", ")), a.when(p.LastLogin)})
			}
			a.table([]string{say("ACCOUNT"), say("NAME"), say("STATE"), say("GROUPS"), say("LAST HERE")}, rows)
			return nil
		})
	}}
	view := a.personCmd("view [person]", say("One person: groups, mail, last sign-in"), func(_ context.Context, _ *client, p *person, raw json.RawMessage) error {
		return a.answer(raw, func() error {
			s := p.state()
			a.head(safe(cmp.Or(p.Name, p.Username)), a.paint(s.style, s.said))
			a.facts(say("Account"), p.Username, say("Mail"), safe(p.Email), say("Groups"), strings.Join(p.Groups, ", "), say("Last here"), a.when(p.LastLogin))
			return nil
		})
	})

	var full, account string
	var groups []string
	invite := &cobra.Command{Use: "invite [mail address]", Aliases: []string{"add"}, Short: say("Invite somebody who works with you"), Args: takes(1),
		Example: Name + " people invite lea@example.com --name \"Lea Sommer\" --group marketing",
		RunE: func(cmd *cobra.Command, args []string) error {
			to := strings.Join(args, "")
			if !a.talks {
				var lacks []string
				if to == "" {
					lacks = append(lacks, say("mail address"))
				}
				if full == "" {
					lacks = append(lacks, "--name")
				}
				if len(lacks) > 0 {
					return missing(cmd, lacks...)
				}
			}
			isMail := func(s string) error {
				if m, err := mail.ParseAddress(s); err != nil || m.Address != s {
					return &failure{code: exitUsage, Title: say("%s is no mail address", quote(s))}
				}
				return nil
			}
			c, err := a.connect(cmd.Context())
			if err != nil {
				return err
			}
			if to == "" {
				if err := a.ask(huh.NewInput().Title(say("Mail address")).Value(&to).Validate(isMail)); err != nil {
					return err
				}
			} else if err := isMail(to); err != nil {
				return err
			}
			if full == "" {
				if err := a.ask(huh.NewInput().Title(say("First and last name")).Value(&full).Validate(func(s string) error {
					if strings.TrimSpace(s) == "" {
						return &failure{Title: say("Missing: %s", say("name"))}
					}
					return nil
				})); err != nil {
					return err
				}
			}
			body := map[string]any{"name": strings.TrimSpace(full), "email": to, "invite": true}
			if account != "" {
				body["username"] = account
			}
			if len(groups) > 0 {
				body["groups"] = groups
			}
			var p person
			raw, err := c.do(cmd.Context(), http.MethodPost, "/v0/users", body, &p)
			if err != nil {
				return err
			}
			return a.answer(raw, func() error {
				if p.NotInvited == "" {
					a.done(say("%s is invited, the mail is on its way to %s", safe(p.Name), to))
					return nil
				}
				a.done(say("%s has an account: %s", safe(p.Name), p.Username))
				a.tell("  %s", safe(p.NotInvited))
				return a.handOver(cmd.Context(), c, p.Username)
			})
		}}
	invite.Flags().StringVar(&full, "name", "", say("First and last name"))
	invite.Flags().StringVar(&account, "account", "", say("The name they sign in with; without it, made from their name"))
	invite.Flags().StringSliceVar(&groups, "group", nil, say("Put them into this group; can be given more than once"))

	lock := a.personCmd("lock [person]", say("Lock somebody out at once, such as after a lost phone"), func(ctx context.Context, c *client, p *person, _ json.RawMessage) error {
		who := safe(cmp.Or(p.Name, p.Username))
		if a.talks {
			if err := a.sure(say("Lock %s out?", who+" ("+p.Username+")"), say("They are signed out everywhere at once.")); err != nil {
				return err
			}
		}
		raw, err := c.call(ctx, http.MethodPost, at("/v0/users/{name}/lock", p.Username), nil)
		if err != nil {
			return err
		}
		return a.answer(raw, func() error { a.done(say("%s is locked out", who)); return nil })
	})
	unlock := a.personCmd("unlock [person]", say("Let somebody in again, also one removed in the last 20 days"), func(ctx context.Context, c *client, p *person, _ json.RawMessage) error {
		raw, err := c.call(ctx, http.MethodPost, at("/v0/users/{name}/unlock", p.Username), nil)
		if err != nil {
			return err
		}
		return a.answer(raw, func() error { a.done(say("%s can sign in again", safe(cmp.Or(p.Name, p.Username)))); return nil })
	})
	remove := a.personCmd("remove [person]", say("Remove somebody who left"), func(ctx context.Context, c *client, p *person, _ json.RawMessage) error {
		who := safe(cmp.Or(p.Name, p.Username))
		if err := a.sure(say("Remove %s?", who+" ("+p.Username+")"), say("They are locked out at once. The account is deleted after 20 days; until then you can bring it back.")); err != nil {
			return err
		}
		raw, err := c.call(ctx, http.MethodDelete, at("/v0/users/{name}", p.Username), nil)
		if err != nil {
			return err
		}
		return a.answer(raw, func() error {
			a.done(say("%s is removed", who))
			a.hint(Name + " people unlock " + p.Username)
			return nil
		})
	})
	remove.Aliases = []string{"rm"}
	return a.noun("people", say("Invite, lock and remove people"), []string{"person", "users"},
		ops(list, "listUsers"), ops(view, "getUser", "listUsers"), ops(invite, "createUser", "inviteUser"), ops(lock, "lockUser"), ops(unlock, "unlockUser"), ops(remove, "removeUser"))
}

// handOver shows the one-time password of somebody no mail reaches.
func (a *app) handOver(ctx context.Context, c *client, username string) error {
	var in struct {
		Mailed   bool   `json:"mailed"`
		Link     string `json:"link"`
		Password string `json:"password"`
	}
	if _, err := c.do(ctx, http.MethodPost, at("/v0/users/{name}/invite", username), nil, &in); err != nil {
		return err
	}
	if !in.Mailed {
		a.tell("  %s\n", say("Hand this over. It works once."))
		a.facts(say("Account"), username, say("Password"), in.Password, say("Address"), in.Link)
	}
	return nil
}

func (a *app) personCmd(use, short string, run func(context.Context, *client, *person, json.RawMessage) error) *cobra.Command {
	return &cobra.Command{Use: use, Short: short, Args: takes(1), ValidArgsFunction: func(cmd *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
		return a.complete(cmd, args, "/v0/users")
	}, RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 && !a.talks {
			return missing(cmd, say("person"))
		}
		c, err := a.connect(cmd.Context())
		if err != nil {
			return err
		}
		var all []person
		if _, err := c.get(cmd.Context(), "/v0/users", &all); err != nil {
			return err
		}
		want := strings.Join(args, "")
		if want == "" {
			var options []huh.Option[string]
			for _, p := range all {
				options = append(options, huh.NewOption(safe(cmp.Or(p.Name, p.Username))+"  "+p.Username, p.Username))
			}
			if want, err = choose(a, say("Who?"), options); err != nil {
				return err
			}
		}
		var hits, names []string
		for _, p := range all {
			names = append(names, p.Username)
			if p.Username == want {
				hits = []string{want}
				break
			}
			first, _, _ := strings.Cut(p.Name, " ")
			// A script means exactly whom it names: the next Anna is not her.
			if strings.EqualFold(p.Email, want) || !a.exact() && (strings.EqualFold(p.Name, want) || strings.EqualFold(first, want)) {
				hits = append(hits, p.Username)
			}
		}
		if len(hits) > 1 {
			return &failure{code: exitUsage, Title: say("%s could be several people", quote(want)), Detail: strings.Join(hits, ", ")}
		}
		if len(hits) == 0 {
			return noSuch(say("Nobody is called %s", quote(want)), want, names, Name+" people list")
		}
		var p person
		raw, err := c.get(cmd.Context(), at("/v0/users/{name}", hits[0]), &p)
		if err != nil {
			return err
		}
		return run(cmd.Context(), c, &p, raw)
	}}
}

func (a *app) groupsCmd() *cobra.Command {
	list := &cobra.Command{Use: "list", Aliases: []string{"ls"}, Short: say("All departments, teams and groups"), Args: takes(0), RunE: func(cmd *cobra.Command, _ []string) error {
		c, err := a.connect(cmd.Context())
		if err != nil {
			return err
		}
		var all []groupView
		raw, err := c.get(cmd.Context(), "/v0/groups", &all)
		if err != nil {
			return err
		}
		return a.answer(raw, func() error {
			var rows [][]cell
			for _, g := range all {
				kind := map[string]string{"department": say("department"), "team": say("team"), "group": say("group")}[g.Kind]
				if g.Platform {
					kind = say("role")
				}
				rows = append(rows, []cell{txt(g.Name), txt(safe(g.Title)), both(kind, g.Kind), txt(strings.Join(g.Members, ", "))})
			}
			a.table([]string{say("GROUP"), say("NAME"), say("KIND"), say("PEOPLE")}, rows)
			return nil
		})
	}}
	members := func(use, short, field, did string) *cobra.Command {
		return ops(&cobra.Command{Use: use, Short: short, Args: cobra.ArbitraryArgs, RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) < 2 {
				return missing(cmd, say("group"), say("person"))
			}
			c, err := a.connect(cmd.Context())
			if err != nil {
				return err
			}
			raw, err := c.call(cmd.Context(), http.MethodPatch, at("/v0/groups/{name}/members", args[0]), map[string]any{field: args[1:]})
			if err != nil {
				return err
			}
			return a.answer(raw, func() error { a.done(say(did, args[0], strings.Join(args[1:], ", "))); return nil })
		}}, "changeGroupMembers")
	}
	return a.noun("groups", say("Departments, teams and who is in them"), []string{"group"}, ops(list, "listGroups"),
		members("add <group> <person>...", say("Put people into a group"), "add", "%s: %s added"),
		members("remove <group> <person>...", say("Take people out of a group"), "remove", "%s: %s taken out"))
}

type machine struct {
	Name       string   `json:"name"`
	Ready      bool     `json:"ready"`
	Address    string   `json:"address"`
	CPU        int      `json:"cpu"`
	Memory     float64  `json:"memory"`
	Disk       float64  `json:"disk"`
	CPUUsed    float64  `json:"cpuUsed"`
	MemoryUsed float64  `json:"memoryUsed"`
	DiskUsed   float64  `json:"diskUsed"`
	OS         string   `json:"os"`
	Site       string   `json:"site"`
	Apps       []string `json:"apps"`
	Gone       bool     `json:"gone"`
	Leaving    *struct {
		Stage string `json:"stage"`
	} `json:"leaving"`
	Planned *struct {
		Until string `json:"until"`
	} `json:"planned"`
}

func (m *machine) state() cell {
	switch {
	case m.Gone:
		return cell{"○ " + say("gone"), "gone", dim}
	case m.Leaving != nil:
		return cell{"◐ " + say("leaving"), "leaving", hue}
	case m.Planned != nil:
		return cell{"◐ " + say("being worked on"), "planned", hue}
	case !m.Ready:
		return cell{"● " + say("does not answer"), "down", bad}
	}
	return cell{"● " + say("running"), "ready", good}
}

// bar shows how full something is; over 85 percent it is worth a look.
func (a *app) bar(used, all float64) cell {
	if all <= 0 {
		return cell{}
	}
	p := int(used/all*100 + .5)
	n := min(max((p+5)/10, 0), 10)
	st := plain
	if p >= 85 {
		st = care
	}
	return cell{said: strings.Repeat("━", n) + a.paint(dim, strings.Repeat("─", 10-n)) + a.paint(st, " "+strconv.Itoa(p)+"%"), raw: strconv.Itoa(p) + "%", style: st}
}

func (a *app) machinesCmd() *cobra.Command {
	list := &cobra.Command{Use: "list", Aliases: []string{"ls"}, Short: say("All machines and how full they are"), Args: takes(0), RunE: func(cmd *cobra.Command, _ []string) error {
		c, err := a.connect(cmd.Context())
		if err != nil {
			return err
		}
		var all []machine
		raw, err := c.get(cmd.Context(), "/v0/nodes", &all)
		if err != nil {
			return err
		}
		return a.answer(raw, func() error {
			var rows [][]cell
			for _, m := range all {
				if !m.Ready { // how full it was says nothing about now
					m.CPU, m.Memory, m.Disk = 0, 0, 0
				}
				rows = append(rows, []cell{txt(m.Name), m.state(), a.bar(m.CPUUsed, float64(m.CPU)), a.bar(m.MemoryUsed, m.Memory), a.bar(m.DiskUsed, m.Disk), txt(m.Address)})
			}
			a.table([]string{say("MACHINE"), say("STATE"), say("PROCESSOR"), say("MEMORY"), say("DISK"), say("ADDRESS")}, rows)
			return nil
		})
	}}
	named := func(use, short string, run func(*cobra.Command, *client, *machine, json.RawMessage) error) *cobra.Command {
		return &cobra.Command{Use: use, Short: short, Args: takes(1), ValidArgsFunction: func(cmd *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
			return a.complete(cmd, args, "/v0/nodes")
		}, RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && !a.talks {
				return missing(cmd, say("machine"))
			}
			c, err := a.connect(cmd.Context())
			if err != nil {
				return err
			}
			var all []machine
			var each []json.RawMessage
			raw, err := c.get(cmd.Context(), "/v0/nodes", &all)
			if err != nil {
				return err
			}
			_ = json.Unmarshal(raw, &each)
			name := strings.Join(args, "")
			var names []string
			var options []huh.Option[string]
			for _, m := range all {
				names, options = append(names, m.Name), append(options, huh.NewOption(m.Name+"  "+m.state().said, m.Name))
			}
			if name == "" {
				if name, err = choose(a, say("Which machine?"), options); err != nil {
					return err
				}
			}
			if i := slices.Index(names, name); i >= 0 {
				return run(cmd, c, &all[i], each[i])
			}
			return noSuch(say("No machine is called %s", quote(name)), name, names, Name+" machines list")
		}}
	}
	view := named("view [machine]", say("One machine: load, disk, what runs on it"), func(_ *cobra.Command, _ *client, m *machine, raw json.RawMessage) error {
		return a.answer(raw, func() error {
			s := m.state()
			a.head(m.Name, a.paint(s.style, s.said))
			of := func(used, all float64) cell {
				b := a.bar(used, all)
				if b.said != "" {
					b.said += say("  %s of %s", size(used), size(all))
				}
				return b
			}
			until := ""
			if m.Planned != nil {
				until = clockAt(m.Planned.Until)
			}
			a.facts(say("Processor"), a.bar(m.CPUUsed, float64(m.CPU)), say("Memory"), of(m.MemoryUsed, m.Memory), say("Disk"), of(m.DiskUsed, m.Disk),
				say("Address"), m.Address, say("System"), safe(m.OS), say("Place"), safe(m.Site), say("Work until"), until, say("Apps"), strings.Join(m.Apps, ", "))
			return nil
		})
	})
	var length time.Duration
	var end bool
	plan := named("plan [machine]", say("Say that you work on a machine, so nothing raises an alarm"), nil)
	run := named("", "", func(cmd *cobra.Command, c *client, m *machine, _ json.RawMessage) error {
		path := at("/v0/nodes/{name}/planned", m.Name)
		var raw json.RawMessage
		var err error
		did := say("The alarms watch %s again", m.Name)
		if end {
			raw, err = c.call(cmd.Context(), http.MethodDelete, path, nil)
		} else {
			if length <= 0 || length > 24*time.Hour {
				return &failure{code: exitUsage, Title: say("Planned work lasts up to 24 hours")}
			}
			until := a.now().Add(length)
			did = say("You can work on %s until %s", m.Name, until.Local().Format("15:04"))
			raw, err = c.call(cmd.Context(), http.MethodPut, path, map[string]any{"until": until.UTC().Format(time.RFC3339)})
		}
		if err != nil {
			return err
		}
		return a.answer(raw, func() error { a.done(did); return nil })
	})
	plan.RunE = run.RunE
	plan.Example = Name + " machines plan m1 --for 2h\n" + Name + " machines plan m1 --end"
	plan.Flags().DurationVar(&length, "for", 2*time.Hour, say("How `long`, such as 90m or 2h"))
	plan.Flags().BoolVar(&end, "end", false, say("The work is over"))
	return a.noun("machines", say("The servers it all runs on"), []string{"machine"}, ops(list, "listNodes"), ops(view, "listNodes"), ops(plan, "planMachine", "endPlanned", "listNodes"))
}

// The names a shell completes come from the platform, so they are always
// those of now. Without a sign-in there are none.
func (a *app) complete(cmd *cobra.Command, args []string, path string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 && !strings.Contains(cmd.Use, "...") {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	a.talks, a.lively, a.err = false, false, io.Discard
	ctx, cancel := context.WithTimeout(cmd.Context(), 3*time.Second)
	defer cancel()
	c, err := a.connect(ctx)
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var all []struct {
		Name     string `json:"name"`
		Username string `json:"username"`
		Title    string `json:"title"`
	}
	if _, err := c.get(ctx, path, &all); err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var out []string
	for _, x := range all {
		if x.Username != "" {
			out = append(out, x.Username+"\t"+safe(x.Name))
		} else {
			out = append(out, x.Name+"\t"+safe(x.Title))
		}
	}
	return out, cobra.ShellCompDirectiveNoFileComp
}

func (a *app) completeApps(cmd *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
	return a.complete(cmd, args, "/v0/apps")
}

func (a *app) completeCompanies(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	cfg, err := loadConfig()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	return cfg.domains(), cobra.ShellCompDirectiveNoFileComp
}
