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
	"k8s.io/apimachinery/pkg/types"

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
	Notice []string            `json:"notice" said:"platform"`
	Risks  []string            `json:"risks" said:"platform"`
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
	Title string `json:"title" said:"platform"`
	Says  string `json:"says" said:"platform"`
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
	hostsTo   bool           // the backup target is part of the plan and ends with it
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

// hostPlan is the plan at whoever hosts the cell; nil on the company's own servers.
func (s *Server) hostPlan(ctx context.Context) (*planView, cell.Hosting, error) {
	cm, err := s.systemConfig(ctx, cell.HostingProfile)
	if err != nil || cm == nil {
		return nil, cell.Hosting{}, err
	}
	h, err := cell.ReadHosting(cm.Data)
	if err != nil || h.PlanURL == "" {
		return nil, h, err
	}
	return &planView{Name: h.PlanName, URL: h.PlanURL}, h, nil
}

// serverLast names the machines in the order a cell ends on them.
func serverLast(nodes []corev1.Node) []string {
	joined, server := []string{}, []string{}
	for i := range nodes {
		if v := viewNode(&nodes[i]); v.Role == "server" {
			server = append(server, v.Name)
		} else {
			joined = append(joined, v.Name)
		}
	}
	slices.Sort(joined)
	return append(joined, server...)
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
	var h cell.Hosting
	if f.plan, h, err = s.hostPlan(ctx); err != nil {
		return f, err
	} else if f.plan != nil {
		t, err := s.backupTarget(ctx)
		if err != nil {
			return f, err
		}
		f.hostsTo = h.HostsTarget(t.Where)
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
	f.machines = serverLast(nodes.Items)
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

	// What the host keeps ends with the plan: the export must lie elsewhere
	// before anybody ends it (E-651).
	if f.hostsTo {
		says := "Your backups and exports lie in storage of " + f.plan.Name + ", which ends with your plan. Set one of your own under Backups first: the final export goes there, and the new cell uses it too."
		if f.leave {
			says = "Your backups and exports lie in storage of " + f.plan.Name + ", which ends with your plan. Set one of your own under Backups first, or download the export below before you end the plan."
		}
		p.Steps = append(p.Steps, moveOutStep{ID: "target", Title: "Set a backup target of your own", Where: "here", Says: says})
		p.Risks = append(p.Risks, "The export is lost with your plan at "+f.plan.Name+" while it lies in its storage.")
	}

	// The final export, the first step of both.
	exp := moveOutStep{ID: "export", Title: "Take the final export", Where: "here", Minutes: exportMin,
		Says: "Everything goes into your backup target in open formats. Tell people to stop working now: what they change after it stays behind."}
	if f.mail != "" && f.paused.IsZero() {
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

	// The server takes it off the machines that joined first (E-1430).
	end := moveOutStep{ID: "end", Where: "machines", Command: "sudo cell-remove --purge", Machines: f.machines[max(len(f.machines)-1, 0):], Minutes: 2 * len(f.machines)}
	if len(f.machines) > 1 {
		end.Says = "On the server. It removes everything of the cell there and on the machines that joined it, and proves that nothing is left. Your backups and exports stay."
	} else {
		end.Says = "On the server. It removes everything of the cell there and proves that nothing is left. Your backups and exports stay."
	}
	// On a host's servers nobody of the company has root: the host ends the
	// cell there, once the plan ends.
	ends := []moveOutStep{end}
	if f.plan != nil {
		ends = []moveOutStep{{ID: "plan", Where: "host", Title: "End your plan at " + f.plan.Name,
			Says: "Look around the new cell first. Then end the plan there: " + f.plan.Name + " deletes this cell with its servers and what is on them. On a machine of your own that joined this cell, run sudo cell-remove before."}}
		if f.leave {
			ends[0].Says = "Your plan goes on until you end it there. " + f.plan.Name + " then deletes this cell with its servers and what is on them. On a machine of your own that joined this cell, run sudo cell-remove before."
		}
	}
	people := plural(int32(p.Takes.People), "person", "people")
	if f.leave {
		p.Steps = append(p.Steps, moveOutStep{ID: "keep", Title: "Keep the export where you want it", Where: "here",
			Says: "It stays in your backup target under exports/. Download gives it as one zip. Its README says what is where, and each app's kubernetes.yaml how it runs without us."})
		if f.mail != "" {
			p.Steps = append(p.Steps, moveOutStep{ID: "mail", Title: "Point your mail elsewhere", Where: "dns",
				Says: "Set the MX record of " + f.mail + " to your new mail provider within a day or two: what waits at its senders arrives there. Then bring the mailboxes there from the export's mail folder."})
		}
		if f.plan == nil {
			ends[0].Title = "Remove the cell from your servers"
		}
		p.Steps = append(p.Steps, ends...)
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
		if f.plan == nil {
			ends[0].Title = "End the cell here"
		}
		addr := moveOutStep{ID: "address", Where: "dns", Title: "Point " + f.domain + " at the new server",
			Says: "At your DNS provider, set *." + f.domain + " to the new server's address (A, and AAAA if it has one). From here on this console is away."}
		install := moveOutStep{ID: "install", Where: "new", Title: "Install the cell on the new server", Minutes: installMinutes,
			Command: "curl -fsSL " + f.installer + " | CELL_DOMAIN=" + f.domain + " bash",
			Says:    "As root on the new server, or let your host install a cell for " + f.domain + ". Give it the same backup target in its console under Backups."}
		if f.named {
			addr = moveOutStep{ID: "address", Where: "new", Title: "Give the new server this cell's name",
				Says:    "Download names.env here and copy it to the new server, root's alone, before you install there, or give its lines to the host that installs it for you. The install takes the name over: from then on it leads to the new server, this one leaves it alone, and this console is away.",
				Command: "sudo install -D -m 600 names.env /etc/cell/names.env"}
			install.Command = "curl -fsSL " + f.installer + " | bash"
		}
		p.Steps = append(p.Steps,
			moveOutStep{ID: "server", Where: "new", Title: "Get the new server ready",
				Says: "Ubuntu 24.04 with root over SSH, at least as much memory and disk as this cell has now, and the ports of the installation guide open."},
			addr, install,
			moveOutStep{ID: "bring", Where: "new", Title: "Bring everything in", Minutes: bringMin,
				Says: "In the new console: Backups, Bring a cell here, your export, Bring it all in. Then Send the invites. A host can have the new cell do all this by itself while it installs."})
		p.Steps = append(p.Steps, ends...)
		if p.Quiet > 0 {
			p.Notice = append(p.Notice, fmt.Sprintf("From the final export until the new cell runs, about %s: apps, sign-in and this console are away.", cell.Took(time.Duration(p.Quiet)*time.Minute)))
		} else {
			p.Notice = append(p.Notice, "Apps, sign-in and this console are away from the final export until the new cell runs; the export measures how long.")
		}
		p.Notice = append(p.Notice, "Each of the "+people+" sets a new password from an invite and connects their phone again; accounts, groups and data stay as they are.")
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

// moveOutName hands an admin the cell's name from the naming service, as
// the file the installer reads on the new server (E-651). It lay only on
// this cell's server: a company we host has no root there, and others had to
// copy it over SSH. Whoever holds it points the name, so only an admin gets
// it, on record; an agent or assistant gets a link for them (x-for-person).
func (s *Server) moveOutName(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	cfg, err := cell.LoadConfig(r.Context(), s.Kube)
	if err != nil {
		return err
	}
	if !cfg.Wildcard {
		return errorf(http.StatusConflict, "There is no name to take along | %s is your company's own domain. | Point its DNS record at the new server.", cfg.Domain)
	}
	var sec corev1.Secret
	if err := s.Kube.Get(r.Context(), types.NamespacedName{Namespace: cell.NamesSecretNamespace, Name: cell.NamesSecret}, &sec); err != nil {
		return err
	}
	var b strings.Builder
	for _, kv := range [][2]string{{"URL", string(sec.Data["url"])}, {"LABEL", string(sec.Data["label"])}, {"DOMAIN", cfg.Domain}, {"TOKEN", string(sec.Data["token"])}} {
		if kv[1] == "" {
			return fmt.Errorf("secret %s has no %s", cell.NamesSecret, strings.ToLower(kv[0]))
		}
		fmt.Fprintf(&b, "CELL_NAMES_%s=%s\n", kv[0], kv[1])
	}
	affects(r.Context(), "name/"+cfg.Domain)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]string{"file": b.String()})
	return nil
}

func minutesUp(d time.Duration) int { return int((d + time.Minute - 1) / time.Minute) }
