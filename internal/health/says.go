package health

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// AppState is an app as far as it matters for whether everything runs.
type AppState struct {
	Title string
	Down  bool
	Busy  bool
}

// Says answers whether everything runs (E-842): yes or no first, then the
// one thing to look after. A list invites the reader, most of all a
// model, to go through it; what no person has to act on stays out.
// title gives the name people know an app by.
func (st Status) Says(apps []AppState, title func(app string) string) string {
	if st.Stale() {
		return "Nobody can say right now: the cell has stopped checking itself. That needs a look first."
	}
	head := func(f Finding) string {
		r := f.Result
		if r.Layer == App {
			r.Component = title(r.Component)
		}
		return Headline(r)
	}
	var down, busy []string
	for _, a := range apps {
		if a.Down {
			down = append(down, a.Title)
		} else if a.Busy {
			busy = append(busy, a.Title)
		}
	}
	needs := st.Needs()
	failed := len(needs) > 0 && needs[0].Severity == Fail
	var out []string
	switch n := len(apps); {
	case len(down) == 1 && n == 1:
		out = append(out, "No: "+down[0]+" does not run as it should.")
	case len(down) == 1:
		out = append(out, fmt.Sprintf("No: %s does not run as it should. The other %s.", down[0], others(n-1)))
	case len(down) > 1:
		first := cell.AndList(down)
		if len(down) > 3 {
			first = fmt.Sprintf("%d of %d apps, %s among them,", len(down), n, down[0])
		}
		out = append(out, "No: "+first+" do not run as they should.")
	case failed && n > 0:
		out = append(out, "Not quite: the apps run, but the cell itself has a problem.")
	case failed:
		out = append(out, "No: the cell itself has a problem.")
	case n == 0:
		out = append(out, "Yes, the cell runs. It has no app yet.")
	case n == 1:
		out = append(out, "Yes, everything runs: "+apps[0].Title+" and the cell itself.")
	default:
		out = append(out, fmt.Sprintf("Yes, everything runs: all %d apps and the cell itself.", n))
	}
	if len(busy) == 1 {
		out = append(out, busy[0]+" is in the middle of a change.")
	} else if len(busy) > 1 {
		out = append(out, fmt.Sprintf("%d apps are in the middle of a change.", len(busy)))
	}
	if i := slices.IndexFunc(st.Findings, func(f Finding) bool { return f.Planned != "" }); i >= 0 {
		out = append(out, "Planned work on machine "+st.Findings[i].Planned+" is under way.")
	}
	switch len(needs) {
	case 0:
		if len(down) == 0 {
			out = append(out, "Nothing needs a person.")
		}
	case 1:
		out = append(out, "One thing needs a look: "+head(needs[0])+".")
	default:
		out = append(out, fmt.Sprintf("%d things need a look, this one first: %s.", len(needs), head(needs[0])))
	}
	return strings.Join(out, " ")
}

func others(n int) string {
	if n == 1 {
		return "app runs"
	}
	return fmt.Sprintf("%d apps run", n)
}

// area is one thing the checks look after, in words, with the kinds of
// finding it has.
type area struct {
	says  string
	kinds []string
}

// areas are all of them but the platform's own services, which have the
// other kinds.
var areas = []area{
	{"backups: each app with a schedule has a working one", []string{"backup", "backups", "backup-target", "restore-test", "platform-db-backup", "identity-db-backup"}},
	{"the machines and their disks", []string{"machine", "machines", "runtime", "planned", "pressure", "system-updates", "reboot", "clock", "disk", "disk-failing", "system-disk", "disks", "volumes", "storage", "capacity", "capacity-check", "scheduling", "files", "pods"}},
	{"the memory of the apps", []string{"oom", "restarts", "memory", "evicted"}},
	{"the room of the apps and the mailboxes", []string{"volume"}},
	{"certificates", []string{"cert", "certificates", "cell-cert", "login-cert", "tls-issuer"}},
	{"mail and the warning channels", []string{"mail", "admin-mail", "mail-server", "channel"}},
	{"the versions of the databases", []string{"database-version"}},
	{"addresses", []string{"dns-records", "names-address", "names"}},
	{"malware and known vulnerabilities", []string{"malware", "malware-index", "malware-scanner", "malware-signatures", "vulns", "vuln-db"}},
}

// Fine is what has no open finding now (E-843). What is well shows
// nowhere else, so an older text that says otherwise would stand unopposed.
func (st Status) Fine() []string {
	out := []string{}
	if st.Stale() || st.Checked.IsZero() {
		return out
	}
	open := map[string]bool{}
	for _, f := range st.Findings {
		kind, _, _ := strings.Cut(f.ID, "/")
		if kind == DutyID || kind == "models" {
			continue // who does the work, not whether the services run
		}
		i := slices.IndexFunc(areas, func(a area) bool { return slices.Contains(a.kinds, kind) })
		if i < 0 {
			open["services"] = true
		} else {
			open[areas[i].says] = true
		}
	}
	for _, a := range areas {
		if !open[a.says] {
			out = append(out, a.says)
		}
	}
	if !open["services"] {
		out = append(out, "the platform's own services, the attack detection among them")
	}
	return out
}

// Needs are the findings a person should look at, the most important
// first: failures that lasted, and warnings no agent has in hand.
func (st Status) Needs() []Finding {
	var out []Finding
	for _, f := range st.Findings {
		if f.Planned == "" && f.needsPerson() {
			out = append(out, f)
		}
	}
	slices.SortStableFunc(out, func(a, b Finding) int { return cmp.Compare(rank(a), rank(b)) })
	return out
}

// needsPerson: the operator told IT of the warning's task once an agent
// left something for a person, or tried to (E-460). A warning without a
// task counts when only a person can end it.
func (f Finding) needsPerson() bool {
	if f.Severity == Fail {
		return f.Confirmed
	}
	if !f.Again.IsZero() {
		return true
	}
	if f.Warned != "" {
		_, err := time.Parse(time.RFC3339, f.Warned)
		return err == nil || strings.HasPrefix(f.Warned, "nobody at first") || strings.HasPrefix(f.Warned, "nobody: no admin") || f.Warned == Asleep || strings.HasPrefix(f.Warned, "with change ")
	}
	if f.Task != "" {
		return false
	}
	kind, _, _ := strings.Cut(f.ID, "/")
	return kind == "malware" && f.Layer == App || f.ID == "dns-records/waiting" || f.ID == "scheduling" || f.ID == DutyID || kind == "models" || f.ID == "backup-target" && strings.HasPrefix(f.Detail, noTarget)
}

// rank orders by what is lost by waiting: a failure, an attack, data,
// what people notice, the rest.
func rank(f Finding) int {
	kind, _, _ := strings.Cut(f.ID, "/")
	switch {
	case f.Severity == Fail:
		return 0
	case kind == "malware":
		return 1
	case DataAtRisk(f.ID):
		return 2
	case slices.Contains([]string{"cert", "restarts", "oom", "names", "names-address", "mail", "files", "models"}, kind):
		return 3
	}
	return 4
}

// Headline says what a warning is about in a few words.
func Headline(r Result) string {
	kind, rest, _ := strings.Cut(r.ID, "/")
	who := r.Component
	if r.Layer != App {
		who = "A part of the platform (" + who + ")"
	}
	switch r.ID {
	case "backup/mail":
		return "The mailboxes have no working backup"
	case "backup/mail-damaged":
		return "Copies of the mailboxes are damaged at the backup target"
	case "backup/names":
		return "The naming service's addresses have no working backup"
	case "backup/log":
		return "Changes in some apps do not reach the backup target"
	case "database-version":
		return "A database stays on its earlier version"
	case "names-address":
		return "The naming service does not take the cell's address"
	case "names/held":
		return "Another server holds the cell's name"
	case "platform-update":
		return "The platform cannot update itself"
	case "runs":
		return "Something the cell began does not end"
	case "exports":
		return "The regular exports stay incomplete"
	case "metrics":
		return "The cell cannot read its measurements"
	case "mail/paused":
		return "Mail from outside waits at its senders"
	case "admin-mail":
		return "An admin gets no mail from the cell"
	case "mail-server":
		return "The mail server takes no mail from the cell"
	case "capacity":
		return "The cell is too full"
	case "malware-index":
		return "The list of malicious packages is out of date"
	case "malware-scanner":
		return "Files and mail are not checked for malware"
	case "malware-signatures":
		return "The malware scanner's signatures are out of date"
	case "vuln-db":
		return "The list of known vulnerabilities is out of date"
	case "dns-records/waiting":
		return "Changes to your domain's addresses wait for an admin"
	case StaleID:
		return "The cell has stopped checking itself"
	case DutyID:
		return "The AI assistant that looks after the cell stays away"
	case "scheduling":
		return "Something waits for room on a machine"
	case "platform-db", "platform-db-backup", "identity-db-backup", "storage", "volumes":
		return map[string]string{"platform-db": "The platform's database runs without its reserve", "platform-db-backup": "The platform's own data has no working backup",
			"identity-db-backup": "The accounts and passwords have no working backup",
			"storage":            "The cell's storage has a problem", "volumes": "The storage of some apps has a problem"}[r.ID]
	}
	if p, ok := strings.CutPrefix(r.ID, "backup/place-"); ok {
		return "The copy of the backups to " + p + " is behind"
	}
	switch kind {
	case "machine":
		return "Machine " + rest + " does not answer as it should"
	case "runtime":
		return "Machine " + rest + " has trouble running its apps"
	case "workloads":
		return "A part of the platform does not run as it should"
	case "oom":
		return who + " ran out of memory"
	case "restarts":
		return who + " restarts again and again"
	case "memory":
		return who + " is near its memory limit"
	case "volume":
		switch rest {
		case cell.SystemNamespace:
			return "The mailboxes or the platform's own data run out of room"
		case "cell-build":
			return "The store for the company's own apps runs out of room"
		}
		return who + " is running out of room"
	case "evicted":
		return who + " was stopped: its machine ran short"
	case "pressure":
		return "Machine " + rest + " is short of memory"
	case "system-updates":
		return "Machine " + rest + " does not update its system by itself"
	case "reboot":
		return "Machine " + rest + " waits for a restart"
	case "clock":
		return "Nothing sets the clock of machine " + rest
	case "disk-failing":
		return "A disk of machine " + rest + " is failing"
	case "models":
		return "The AI provider " + rest + " refuses the cell"
	case "channel":
		return "The channel " + rest + " takes no messages from the cell"
	case "cert":
		_, name, _ := strings.Cut(rest, "/")
		return "Certificate " + name + " is not renewed"
	case "disk":
		return "The disk of machine " + rest + " fills up"
	case "system-disk":
		return "The system's disk of machine " + rest + " fills up"
	case "backup":
		return who + " has no working backup"
	case "restore-test":
		if strings.HasPrefix(rest, "held-") {
			return who + "'s backup could not be tried out for weeks"
		}
		return who + "'s backup did not come back as a working app"
	case "vulns":
		return who + " has known vulnerabilities, and an update waits"
	case "mail":
		return "The cell's mail is at risk"
	case "backup-target":
		if strings.HasPrefix(r.Detail, noTarget) {
			return "There is no place for backups outside the cell yet"
		}
		if rest == "rule" {
			return "The place for the backups deletes them by itself"
		}
		return "The backup target failed its check"
	case "files":
		return "The room for the apps' files fills up"
	case "malware":
		return who + " brings a malicious package"
	case "dns-records":
		return "The cell could not set its addresses at your domain"
	}
	return "The cell found a problem"
}

// Worse says what the level a finding reached means, "" for the first.
func Worse(r Result) string {
	kind, _, _ := strings.Cut(r.ID, "/")
	switch {
	case r.Level == 0:
	case kind == "cert":
		return "It has run out by now: browsers warn people away from the address."
	case kind == "backup-target":
		return "By now the cell had to stop collecting each change for it: apps go back to the newest backup only, not to a minute after it."
	case kind == "files":
		return "By now nothing more fits: apps cannot save new files."
	case r.Level > 1:
		return "By now it is almost full. Soon apps on this machine stop."
	default:
		return "By now it is so full that the machine takes no new app and gives none more room."
	}
	return ""
}

// Matters says what the warning id means for the people of the cell, "" when
// its headline says it all.
func Matters(id string) string {
	kind, _, _ := strings.Cut(id, "/")
	switch id {
	case "malware-index", "malware-scanner", "malware-signatures", "vuln-db":
		return "Everything keeps running, but until this works again a new threat may go unnoticed."
	case "names-address", "names/held", "dns-records":
		return "People may not reach the cell or some of its apps."
	case "backup-target/rule":
		return "Nothing is lost now. But a rule at the provider takes the older parts of each backup away, and then none can be brought back."
	case "metrics":
		return "Everything keeps running. But until it works again the cell does not notice in time when an app or a machine runs short of memory or room, and the charts have a gap."
	case "admin-mail":
		return "If something breaks, this person does not hear of it. The other admins and the channels do."
	case "mail-server":
		return "If something breaks, nobody hears of it by mail, only in a channel, if you have one. Invitations do not arrive either."
	case "mail/paused":
		return "Nothing is lost: the senders' servers try again for a few days."
	case "runs":
		return "Your apps keep running. But until it ends, the platform gets no updates and nobody tests whether the backups can be brought back."
	case "exports":
		return "Your apps and backups are fine. But without a complete export you cannot take everything along to another place. Ask an agent to put right what is missing, then press Export now."
	case "platform-update":
		return "Your apps keep running, but fixes no longer reach the platform, those that close a security hole among them."
	case DutyID:
		return "Everything the platform does by itself goes on: updates, backups, checks and undoing what went wrong. But what needs someone to think waits until somebody comes by."
	case "capacity":
		return "Everything runs. If it gets tighter, apps get slow, and new ones have no room."
	}
	switch kind {
	case "channel":
		return "If something breaks, whoever relies on this channel does not hear of it. Mail and the other channels still tell you."
	case "models":
		return "What the agents work on waits for it, or the next provider answers, if there is one. Nothing is lost."
	case "oom":
		return "It wanted more memory than it may use, so a part of it was stopped and started again. People may have been thrown out for a moment."
	case "database-version":
		return "Everything runs as before. The earlier version keeps getting security fixes for years, so there is time."
	case "restarts":
		return "It stops shortly after each start, so people may not be able to use it."
	case "memory":
		return "It still runs. If it needs more, it is stopped and starts again, and people are thrown out for a moment."
	case "evicted":
		return "There was not enough room for everything on the machine, so this app had to make way for a moment."
	case "pressure":
		return "Everything runs. If it gets tighter, apps on this machine are stopped to make room."
	case "system-updates", "reboot":
		return "Everything runs. But someone could use a known hole in the machine's system to get in."
	case "clock":
		return "Everything runs. But once the clock is off, the codes from people's phones no longer fit, and backups may stop."
	case "disk-failing":
		return "Disks announce themselves like this days or hours before they stop. Once this one does, everything on it is gone and only the backups are left."
	case "cert":
		return "It proves to browsers that the address is really yours. Once it runs out, they warn people away from it."
	case "volume":
		return "It still runs. Once its room is full it cannot save anything new, and it may stop."
	case "system-disk":
		return "The apps' data lies on another disk. But once this one is full, apps on the machine stop."
	case "disk", "files":
		return "Once it is full, apps cannot save anything new."
	case "backup", "backup-target", "platform-db-backup", "identity-db-backup":
		return "Nothing is lost now. But if something broke today, the newest data could not be brought back."
	case "restore-test":
		return "The cell tries out backups to be sure of them. This one is there, but do not rely on it yet."
	case "vulns":
		return "Someone could use a known hole to get in. The update closes it."
	case "mail":
		return "Mail from your company may end up in spam or not arrive."
	}
	return ""
}
