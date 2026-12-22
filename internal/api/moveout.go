package api

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Moving the whole cell, or leaving for good (E-616): one plan, said up
// front and worked out from the cell, that walks the admin from the final
// export to the receipt. A move to a new server (yours, a host's, or ours
// to yours) is export, install, bring in, end the old cell; leaving is
// export, keep it, end the cell on every machine. The cell does what it can
// itself (the export, the proof at the end); the steps outside it (a DNS
// record, the new server, the command on each machine) the plan names
// with what to type.

// moveOutPlan is GET /v0/move-out.
type moveOutPlan struct {
	// For is move or leave.
	For    string `json:"for"`
	Domain string `json:"domain"`
	// Named: the address is a name from the naming service (E-55), held by
	// the cell's server, not a domain of the company's own.
	Named bool `json:"named"`
	// Plan is where a host manages the cell's plan, absent on a cell that
	// runs on the company's own servers (E-450).
	Plan *planView `json:"plan,omitempty"`
	// Takes is what goes along, from the newest complete export when
	// there is one, else from the cell as it is.
	Takes moveOutTakes `json:"takes"`
	// Quiet is about how many minutes people cannot work: from the final
	// export until the new cell runs, or, leaving, the final export. 0
	// until an export measured how long one takes.
	Quiet int `json:"quiet"`
	// MailPaused is since when mail from outside waits at its senders
	// (E-630), absent while this cell takes it.
	MailPaused *time.Time `json:"mailPaused,omitempty"`
	// Notice is what people notice, Risks what is at risk, each a sentence.
	Notice []string            `json:"notice"`
	Risks  []string            `json:"risks"`
	Left   []cellv1.ExportLeft `json:"left"`
	Steps  []moveOutStep       `json:"steps"`
}

type moveOutTakes struct {
	Apps      int   `json:"apps"`
	People    int   `json:"people"`
	Mailboxes int64 `json:"mailboxes"`
	Bytes     int64 `json:"bytes"`
	// Export is the newest complete export, the one a move brings in.
	Export *moveOutExport `json:"export,omitempty"`
}

type moveOutExport struct {
	Folder    string    `json:"folder"`
	Completed time.Time `json:"completed"`
	Minutes   int       `json:"minutes"`
}

// moveOutStep is one step of the plan. Where says who does it: here (this
// cell), dns (the company's DNS provider), new (the new server or cell),
// machines (each machine of this cell, in Machines' order) or host (where
// the plan is managed).
type moveOutStep struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Says  string `json:"says"`
	Where string `json:"where"`
	// State is done, next or later.
	State   string `json:"state"`
	Minutes int    `json:"minutes,omitempty"`
	// Command is what to type on a machine, as root.
	Command string `json:"command,omitempty"`
	// Machines are this cell's machines in the order the command runs on
	// them: the joined ones first, the server last.
	Machines []string `json:"machines,omitempty"`
}

const (
	// installMinutes is how long the installer takes on a new server
	// (installation.md: about 20 minutes of waiting).
	installMinutes = 20
	// freshExport is how old the final export may be: what changed since
	// stays behind.
	freshExport = 24 * time.Hour
)

// outFacts is what the plan is worked out from.
type outFacts struct {
	leave     bool
	domain    string
	named     bool
	mail      string    // the own mail server's domain, "" without one
	paused    time.Time // since when it puts mail off, zero while it takes it
	plan      *planView
	export    *cellv1.Export // the newest complete one
	failed    []string       // apps the newest export holds no complete copy of
	apps      int
	people    int
	machines  []string // joined first, the server last
	left      []cellv1.ExportLeft
	installer string
	now       time.Time
}

func (s *Server) moveOutPlan(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	f, err := s.outFacts(r.Context(), r.URL.Query().Get("for"))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, outPlan(f))
	return nil
}

func (s *Server) outFacts(ctx context.Context, what string) (outFacts, error) {
	f := outFacts{installer: cell.InstallerURL, now: s.now()}
	switch what {
	case "", "move":
	case "leave":
		f.leave = true
	default:
		return f, errorf(http.StatusBadRequest, "for is move or leave, not %q", what)
	}
	cfg, err := cell.LoadConfig(ctx, s.Kube)
	if err != nil {
		return f, err
	}
	f.domain, f.named = cfg.Domain, cfg.Wildcard
	if o, err := s.ownMail(ctx); err != nil {
		return f, err
	} else if o != nil {
		f.mail, f.paused = o.domain, o.paused
	}
	if cm, err := s.systemConfig(ctx, cell.HostingProfile); err != nil {
		return f, err
	} else if cm != nil {
		h, err := cell.ReadHosting(cm.Data)
		if err != nil {
			return f, err
		}
		if h.PlanURL != "" {
			f.plan = &planView{Name: h.PlanName, URL: h.PlanURL}
		}
	}
	var exports cellv1.ExportList
	if err := s.Kube.List(ctx, &exports); err != nil {
		return f, err
	}
	slices.SortFunc(exports.Items, func(a, b cellv1.Export) int { return b.CreationTimestamp.Compare(a.CreationTimestamp.Time) })
	for i, x := range exports.Items {
		if x.Status.CompletedAt == nil || (x.Status.Phase != cellv1.RunCompleted && x.Status.Phase != cellv1.RunFailed) {
			continue
		}
		if x.Status.Phase == cellv1.RunCompleted {
			f.export = &exports.Items[i]
			break
		}
		// A newer export that failed: the complete one is older, and
		// some apps are missing from the newest.
		for _, a := range x.Status.Apps {
			if a.Phase == cellv1.RunFailed {
				f.failed = append(f.failed, cmp.Or(a.Title, a.Name))
			}
		}
	}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return f, err
	}
	for _, a := range apps.Items {
		if a.Spec.Owner == "" && a.Spec.CopyOf == nil && a.DeletionTimestamp.IsZero() {
			f.apps++
		}
	}
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return f, identityError(err)
	}
	for _, u := range users {
		if u.Removed == nil && !u.Machine && !slices.Contains(u.Groups, GroupSupport) && u.Username != "admin" {
			f.people++
		}
	}
	var nodes corev1.NodeList
	if err := s.Kube.List(ctx, &nodes); err != nil {
		return f, err
	}
	var server []string
	for i := range nodes.Items {
		if v := viewNode(&nodes.Items[i]); v.Role == "server" {
			server = append(server, v.Name)
		} else {
			f.machines = append(f.machines, v.Name)
		}
	}
	slices.Sort(f.machines)
	f.machines = append(f.machines, server...)
	if f.left, err = s.exportLeft(ctx, nil); err != nil {
		return f, err
	}
	return f, nil
}

// outPlan works the plan out; it reads nothing, so it is tested alone.
func outPlan(f outFacts) moveOutPlan {
	p := moveOutPlan{For: "move", Domain: f.domain, Named: f.named, Plan: f.plan, Left: f.left, Notice: []string{}, Risks: []string{}}
	if f.leave {
		p.For = "leave"
	}
	p.Takes = moveOutTakes{Apps: f.apps, People: f.people}
	exportMin, bringMin := 0, 0
	fresh := false
	if x := f.export; x != nil {
		p.Takes.Apps = len(x.Status.Apps)
		for _, a := range x.Status.Apps {
			p.Takes.Bytes += a.Bytes + a.DatabaseBytes + a.BucketBytes
		}
		for _, part := range x.Status.Parts {
			p.Takes.Bytes += part.Bytes
			switch part.Name {
			case "people":
				p.Takes.People = int(part.Count)
			case "mail":
				p.Takes.Mailboxes = part.Count
			}
		}
		if x.Status.StartedAt != nil {
			exportMin = minutesUp(x.Status.CompletedAt.Sub(x.Status.StartedAt.Time))
		}
		p.Takes.Export = &moveOutExport{Folder: x.Spec.Folder, Completed: x.Status.CompletedAt.UTC(), Minutes: exportMin}
		// Mail that came after an export without the pause is not in it.
		fresh = f.now.Sub(x.Status.CompletedAt.Time) < freshExport &&
			(f.mail == "" || !f.paused.IsZero() && !x.CreationTimestamp.Time.Before(f.paused))
		bringMin = 2 + int(p.Takes.Bytes/copyRate/60)
	}
	if exportMin > 0 {
		p.Quiet = exportMin
		if !f.leave {
			p.Quiet += installMinutes + bringMin
		}
	}

	// The final export, the first step of both.
	exp := moveOutStep{ID: "export", Title: "Take the final export", Where: "here", Minutes: exportMin,
		Says: "Everything goes into your backup target in open formats. Tell people to stop working now: what they change after it stays behind."}
	if f.mail != "" {
		exp.Says += " From then on mail from outside waits at its senders, so none is lost."
	}
	if fresh {
		exp.State = "done"
		exp.Says = "Your export from " + f.export.Status.CompletedAt.UTC().Format(cell.Stamp) + " is complete. What people changed since stays behind: export again right before you go on."
	}
	if !f.paused.IsZero() {
		p.MailPaused = &f.paused
		exp.Says += " Mail from outside waits at its senders since " + f.paused.UTC().Format(cell.Stamp) + "; they try again for a few days. If you stay after all, take mail again."
	}
	p.Steps = append(p.Steps, exp)

	end := moveOutStep{ID: "end", Where: "machines", Command: "sudo cell-remove", Machines: f.machines, Minutes: len(f.machines)}
	if len(f.machines) > 1 {
		end.Says = "On each machine in this order, the joined ones first and the server last. Each removes everything of the cell there and proves that nothing is left."
	} else {
		end.Says = "On the server. It removes everything of the cell there and proves that nothing is left."
	}
	people := plural(int32(p.Takes.People), "person", "people")
	if f.leave {
		end.Title = "Remove the cell from your servers"
		p.Steps = append(p.Steps, moveOutStep{ID: "keep", Title: "Keep the export where you want it", Where: "here",
			Says: "It stays in your backup target under exports/. Download gives it as one zip. Its README says what is where, and each app's kubernetes.yaml how it runs without us."})
		if f.mail != "" {
			p.Steps = append(p.Steps, moveOutStep{ID: "mail", Title: "Point your mail elsewhere", Where: "dns",
				Says: "Set the MX record of " + f.mail + " to your new mail provider within a day or two: what waits at its senders arrives there. Then bring the mailboxes there from the export's mail folder."})
		}
		p.Steps = append(p.Steps, end)
		p.Notice = append(p.Notice, "Sign-in, every app, the agents and this console end for "+people+".")
		if f.mail != "" {
			p.Notice = append(p.Notice, "Mail to "+f.mail+" waits at its senders from the final export on and arrives at your new mail provider once the MX record names it; without one, senders get it back after a few days.")
		}
		if f.named {
			p.Notice = append(p.Notice, "The address "+f.domain+" ends with the cell.")
		}
		p.Risks = append(p.Risks, "Removing the cell cannot be undone: afterwards only the export is left.",
			"What people change after the final export is lost.")
	} else {
		end.Title = "End the cell here"
		addr := moveOutStep{ID: "address", Where: "dns", Title: "Point " + f.domain + " at the new server",
			Says: "At your DNS provider, set *." + f.domain + " to the new server's address (A, and AAAA if it has one). From here on this console is away."}
		install := moveOutStep{ID: "install", Where: "new", Title: "Install the cell on the new server", Minutes: installMinutes,
			Command: "curl -fsSL " + f.installer + " | CELL_DOMAIN=" + f.domain + " bash",
			Says:    "As root on the new server, or let your host install a cell for " + f.domain + ". Give it the same backup target in its console under Backups."}
		if f.named {
			addr = moveOutStep{ID: "address", Where: "new", Title: "Give the new server this cell's name",
				Says:    "Copy /etc/cell/names.env from this server to the new one, root's alone, before you install there. The install takes the name over: from then on it leads to the new server, this one leaves it alone, and this console is away.",
				Command: "sudo install -D -m 600 names.env /etc/cell/names.env"}
			install.Command = "curl -fsSL " + f.installer + " | bash"
		}
		p.Steps = append(p.Steps,
			moveOutStep{ID: "server", Where: "new", Title: "Get the new server ready",
				Says: "Ubuntu 24.04 with root over SSH, at least as much memory and disk as this cell has now, and the ports of the installation guide open."},
			addr, install,
			moveOutStep{ID: "bring", Where: "new", Title: "Bring everything in", Minutes: bringMin,
				Says: "In the new console: Backups, Bring a cell here, your export, Bring it all in. Then Send the invites."},
			end)
		if p.Quiet > 0 {
			p.Notice = append(p.Notice, fmt.Sprintf("From the final export until the new cell runs, about %s: apps, sign-in and this console are away.", minutesText(p.Quiet)))
		} else {
			p.Notice = append(p.Notice, "Apps, sign-in and this console are away from the final export until the new cell runs; the export measures how long.")
		}
		p.Notice = append(p.Notice, "Each of the "+people+" sets a new password and second factor from an invite; accounts, groups and data stay as they are.")
		if f.mail != "" {
			p.Notice = append(p.Notice, "Mail to "+f.mail+" sent during the move waits at its senders and arrives at the new cell by itself, within hours of its address pointing there.")
		}
		if f.named {
			p.Notice = append(p.Notice, "The address "+f.domain+" stays, when the new server gets this cell's name.")
		} else {
			p.Notice = append(p.Notice, "The address "+f.domain+" stays; only its DNS record changes.")
		}
		p.Risks = append(p.Risks, "What people change after the final export stays behind.")
		if f.mail != "" {
			p.Risks = append(p.Risks, "Senders keep trying for a few days, some for only one: point "+f.domain+" at the new server within a day of the final export.")
		}
	}
	if len(f.failed) > 0 {
		p.Risks = append(p.Risks, "The newest export holds no complete copy of "+strings.Join(f.failed, ", ")+": export again once they work.")
	}
	if f.plan != nil {
		p.Steps = append(p.Steps, moveOutStep{ID: "plan", Where: "host", Title: "End your plan at " + f.plan.Name,
			Says: "Your plan goes on until you end it there; the cell cannot."})
	}
	for i := range p.Steps {
		if p.Steps[i].State == "" {
			p.Steps[i].State = "later"
		}
	}
	if i := slices.IndexFunc(p.Steps, func(s moveOutStep) bool { return s.State != "done" }); i >= 0 {
		p.Steps[i].State = "next"
	}
	return p
}

func minutesUp(d time.Duration) int { return int((d + time.Minute - 1) / time.Minute) }

// minutesText says minutes as people say them: 50 minutes, 1 hour 10 minutes.
func minutesText(m int) string {
	if m < 60 {
		return plural(int32(m), "minute", "minutes")
	}
	h := plural(int32(m/60), "hour", "hours")
	if m%60 == 0 {
		return h
	}
	return h + " " + plural(int32(m%60), "minute", "minutes")
}
