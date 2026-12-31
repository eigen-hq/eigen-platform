package api

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/netip"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/say"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// What cannot be undone, costs money or lets something in again waits for a
// person's yes to exactly that (x-needs-yes, E-710). Whoever gives it is often
// no IT person and has one card before them on a busy day, so the card says
// what the yes does in their words (E-1035): the thing by the name they know,
// what becomes of it, and what nothing brings back. Every other call is told
// by wordsFor.

// deed is what a call does.
type deed struct {
	// Says is it in a line, without a period.
	Says string
	// Means is what follows from it for good, what stays or what held until
	// now, in whole sentences; empty where the line says it all.
	Means string
}

// whole is the deed as one text.
func (d deed) whole() string {
	if d.Means == "" {
		return d.Says
	}
	return d.Says + ". " + d.Means
}

// sameBudget is a budget for AI put as it already stands, which needs no yes.
var sameBudget = deed{"Leave the budget for AI as it is", "Nothing changes."}

// deedOf says what op does with p, as far as c may know it.
func (s *Server) deedOf(ctx context.Context, c *Caller, op *callable, p planOperation) callWords {
	if op.NeedsYes != "" {
		if d := s.finalDeed(ctx, c, p); d.Says != "" {
			return callWords{deed: d}
		}
	}
	t := s.wordsFor(ctx, c, op, p)
	if op.NeedsYes != "" {
		t.Means = sentence(op.NeedsYes) + "."
	}
	return t
}

// noYesHelps is why op would be refused after the person's yes too: they are
// not asked for what cannot be done.
func (s *Server) noYesHelps(ctx context.Context, c *Caller, op *callable, p planOperation) error {
	switch op.ID {
	case "deleteTask":
		_, err := s.talkToDelete(ctx, c, p.Path["name"])
		return err
	case "endCell":
		var in endRequest
		_ = json.Unmarshal(p.Body["stays"], &in.Stays)
		_ = json.Unmarshal(p.Body["withoutSheet"], &in.WithoutSheet)
		return s.backupsStay(ctx, in)
	case "startMoveOut":
		return s.noMove(ctx)
	}
	return nil
}

func (s *Server) figureDeed(ctx context.Context, c *Caller, id string) deed {
	called := "this figure of your assistant"
	if s.Figures != nil {
		own, _ := s.Figures.Figures(ctx, c.ID)
		for _, f := range own {
			var d figureDoc
			if f.ID == id && json.Unmarshal(f.Doc, &d) == nil && d.Name != "" {
				called = "“" + d.Name + "”"
			}
		}
	}
	return deed{"Delete " + called, "It is gone for good, with everything it learned to do. If your assistant wears it, it looks as before."}
}

// finalDeed says what a call does that needs a yes; TestFinalDeeds wants
// words for each. What it cannot look up keeps the name the call has: the
// person decides all the same. A new operation gets a case here with what the
// console asks before it does the same.
func (s *Server) finalDeed(ctx context.Context, c *Caller, p planOperation) deed {
	name, id := p.Path["name"], p.Path["id"]
	text := func(field string) string {
		var v string
		_ = json.Unmarshal(p.Body[field], &v)
		return strings.TrimSpace(v)
	}
	person := func() string {
		now, _ := s.peopleNow(ctx)
		return now.called("user/" + name)
	}
	app := func(name string) string {
		a, err := s.app(ctx, name)
		if err != nil {
			return name
		}
		return s.calledApart(ctx, c, a)
	}
	switch p.Operation {
	case "setModelsBudget":
		return s.budgetDeed(ctx, p)
	case "bookMachine":
		return deed{"Ask your host for one more machine", "You see what it costs and buy it on your host's page. Until then it costs nothing."}
	case "askMachineBudget":
		return deed{"Let the platform book machines by itself, up to a limit you set", "You set the limit on your host's page. Nothing changes before that."}

	case "removeUser":
		return s.goodbyeDeed(ctx, p)
	case "deleteGroup":
		rm, _, err := s.removalOf(ctx, name)
		if err != nil {
			return deed{"Remove the group " + name, "Its people keep their accounts and lose what it opened for them, for good."}
		}
		now, _ := s.peopleNow(ctx)
		return rm.deed(now)
	case "removeMyPhone":
		d := deed{"Take a phone out of your sign-in", "Its codes no longer let you in."}
		if in, err := s.Identity.CredentialsOf(ctx, c.Username); err == nil {
			for _, f := range in.Factors {
				if f.ID == id && f.Name != "" {
					d.Says = "Take the phone “" + f.Name + "” out of your sign-in"
				}
			}
		}
		return d
	case "eraseDevice":
		return deed{"Erase the computer " + text("name"), "Everything on it goes for good as soon as it is online, its person's own files too. Nothing restores them."}
	case "deleteAssistantFile":
		return deed{"Delete the file “" + name + "” of your assistant", "It is gone for good, and what your assistant already sent of it stays sent."}
	case "deleteMyFigure":
		return s.figureDeed(ctx, c, id)
	case "deleteMyFigureScene":
		return deed{"Have the figure of your assistant no longer do this", "The film of it is gone for good. Making a new one costs money again."}
	case "forgetAssistantNote":
		return deed{"Let your assistant forget this note", "Nothing brings it back until you tell it again."}
	case "forgetAssistantSkill":
		return deed{"Let your assistant forget how it does “" + name + "”", "Nothing brings it back until you show it again."}
	case "removeMyAssistant":
		d := deed{"Delete your assistant", "What it learned, its schedules and every mail in it go for good."}
		if a, err := s.assistantOf(ctx, c.Username); err == nil && a != nil {
			d.Says = "Delete your assistant " + titleOf(a)
		}
		return d

	case "removeMailbox":
		return deed{"Delete the mailbox of " + person() + " with all its mail", "Nothing restores it, and mail to it bounces from then on."}
	case "shareMailbox":
		return deed{"Turn the mailbox of " + person() + " into a shared one", "Its mail stays and new mail keeps arriving. " + person() + " can no longer open it, and nobody reads it until you add people."}
	case "removeSharedMailbox":
		return deed{"Delete the shared mailbox " + name + " with all its mail", "Everyone who reads it loses it at once. Nothing restores it, and mail to it bounces from then on."}
	case "restoreMail":
		d := deed{"Restore everyone's mailbox to an earlier night", "Mail that came or was sent since then is lost."}
		if at, ok := cell.MailCopyTime(text("copy")); ok {
			d.Says = "Restore everyone's mailbox to how it was on " + at.UTC().Format(cell.Stamp)
		}
		return d
	case "switchOver":
		d := deed{"Switch everyone over to this cell", "From then on they work here. Each gets an invite in the mailbox they know."}
		if v, err := s.lastSwitch(ctx); err == nil && v != nil && v.Domain != "" && hasMail(v) {
			d.Means = "From then on they work here, and mail to " + v.Domain + " arrives here. Each gets an invite in the mailbox they know."
		}
		return d

	case "reconnectApp":
		d := deed{"Let " + app(name) + " back onto the network", "The malware check had disconnected it."}
		var accepts []json.RawMessage
		if _ = json.Unmarshal(p.Body["accepts"], &accepts); len(accepts) > 0 {
			d.Means = "The malware check disconnected it, and what it found is still in it."
		}
		if why := text("reason"); why != "" {
			quote := begin(strings.TrimSuffix(why, "."), 300)
			d.Means += " The reason that goes on record: “" + quote + "”."
		}
		return d
	case "deleteFind":
		d := deed{"Delete what the malware check locked away", "Nobody gets it back after that."}
		if s.Finds == nil || c.Role != RoleAdmin {
			return d
		}
		q, err := s.Finds.Quarantined(ctx, id)
		if err != nil {
			return d
		}
		file := q.Path
		if file == "" && len(q.Files) > 0 {
			file = q.Files[0].Name
		}
		switch {
		case q.Kind == cell.ScanMail && q.Subject == "":
			d.Says = "Delete a mail without a subject that the malware check stopped"
		case q.Kind == cell.ScanMail:
			subject := begin(q.Subject, 80)
			d.Says = "Delete the mail “" + subject + "” that the malware check stopped"
		case file != "":
			file = begin(path.Base(file), 80)
			d.Says = "Delete the file “" + file + "” that the malware check locked away"
		}
		return d
	case "purgeNote":
		// Its text stays out of the card: a note goes for good when a password got into it.
		d := deed{"Delete a forgotten note for good", "Nothing restores it."}
		if s.Notes == nil || c.Role != RoleAdmin {
			return d
		}
		notes, err := s.Notes.Notes(ctx, nil, true)
		if err != nil {
			return d
		}
		for _, n := range notes {
			if strconv.FormatInt(n.ID, 10) == id && notOthers(c)(n) == nil {
				d.Says = "Delete the forgotten note of " + n.CreatedAt.UTC().Format(cell.Stamp) + " for good"
			}
		}
		return d
	case "deleteContextEntry":
		d := deed{"Delete an entry of the company's knowledge", "It is gone for good, also for everyone it is shared with."}
		if e := s.ownEntry(ctx, c, id); e != nil {
			title := begin(e.Title, 120)
			d.Says = "Delete “" + title + "” from the company's knowledge"
		}
		return d

	case "deleteTask":
		d := deed{"Delete a conversation with the agents for good", "Every word, file and step in it goes, and nothing restores them. What came of it stays as it is."}
		t, _, err := s.taskToRead(ctx, name)
		if err != nil || !readsTask(c, t) {
			return d
		}
		by, said, from := t.Person(), begin(strings.Join(strings.Fields(t.Spec.Input), " "), 80), t.CreationTimestamp.UTC().Format(cell.Stamp)
		switch theirs := by.Kind == "Human" && by.ID != c.ID; {
		case theirs && said != "":
			d.Says = "Delete the conversation of " + s.team(ctx).called(by.Name) + " “" + said + "” from " + from + " for good"
		case theirs:
			d.Says = "Delete the conversation of " + s.team(ctx).called(by.Name) + " from " + from + " for good"
		case said != "":
			d.Says = "Delete the conversation “" + said + "” from " + from + " for good"
		default:
			d.Says = "Delete the conversation from " + from + " for good"
		}
		return d

	case "removeMachine":
		return deed{"Take the machine " + name + " out of the cell", "What runs on it moves to the other machines first. After that nothing of the cell is on it."}
	case "endCell":
		return s.endDeed(ctx, p, text("stays"))
	case "startMoveOut":
		d := deed{"Move the whole cell to the new server", "Every app, the sign-in and the mail are away from the last step on until the new server is up. Nothing is deleted: this server keeps its data, and you can go back to it."}
		// The company's entries lead there in the end, so the yes is for it too.
		if ip, err := netip.ParseAddr(text("address")); err == nil {
			d.Says = "Move the whole cell to the new server at " + ip.String()
		}
		return d
	case "declareGone":
		return deed{"Give up the machine " + name + " for good", "Its apps start again on the other machines. What only it held comes back from the newest backup, and is lost where there is none."}
	case "removeLeftover":
		d := deed{"Delete the data that " + name + " left behind when it was removed", "It is gone from the cell for good."}
		switch newest, err := s.newestBackups(ctx); {
		case err != nil:
		case newest[name] == nil:
			d.Means = "No backup holds it, so nothing restores it."
		default:
			d.Means += " Its backup of " + newest[name].Format(cell.Stamp) + " stays."
		}
		return d
	case "releaseBackup":
		d := deed{"No longer keep a backup", "It is deleted for good once it is older than the backups you keep."}
		var b cellv1.Backup
		if err := s.Kube.Get(ctx, client.ObjectKey{Name: name}, &b); err == nil && b.Status.CompletedAt != nil {
			d.Says = "No longer keep the backup of " + app(b.Spec.App) + " from " + b.Status.CompletedAt.UTC().Format(cell.Stamp)
		}
		if days, err := cell.RetentionDays(ctx, s.Kube); err == nil {
			d.Means = "It is deleted for good once it is older than " + count(days, "day", "days") + "."
		}
		return d
	case "removeBackupPlace":
		where := name
		if t, err := s.backupTarget(ctx); err == nil {
			for _, x := range t.Places {
				if x.Name == name {
					where = cmp.Or(x.Title, x.Where, name)
				}
			}
		}
		return deed{"Stop copying the backups to " + where, "The copies that are there stay. No new ones come."}
	case "setBackupSettings":
		return s.keepingDeed(ctx, p)
	case "deleteExport":
		d := deed{"Delete an export", "It is gone from the backup storage for good."}
		const at = "2006-01-02-150405" // how ExportFolder ends
		if f := p.Path["folder"]; len(f) > len(at) {
			if t, err := time.Parse(at, f[len(f)-len(at):]); err == nil {
				d.Says = "Delete the export of " + t.Format(cell.Stamp)
			}
		}
		return d
	}
	return deed{}
}

// goodbyeDeed is a removal of a person, or of a script's account.
func (s *Server) goodbyeDeed(ctx context.Context, p planOperation) deed {
	name := p.Path["name"]
	now, _ := s.peopleNow(ctx)
	called := now.called("user/" + name)
	if u, _ := userNamed(now.users, name); u.Machine {
		return deed{"Delete the account of the script " + called, "Whatever signs in with it stops working at once. Nothing restores it."}
	}
	var apps cellv1.AppList
	_ = s.Kube.List(ctx, &apps)
	made, assistant := 0, false
	for _, a := range apps.Items {
		if a.Spec.Owner == name && a.Spec.IsAssistant() {
			assistant = true
		} else if a.Spec.Owner == name {
			made++
		}
	}
	var d deed
	if box := p.Query["mailbox"] == "true"; p.Query["now"] == "true" {
		d = deed{"Delete the account of " + called + " at once", "Nothing restores it."}
		if box {
			d.Means += " Their mailbox goes with it, with all its mail."
		}
	} else {
		then := "their account is deleted for good"
		if box {
			then = "their account and their mailbox are deleted for good"
		}
		d = deed{"Remove " + called, fmt.Sprintf("They get in nowhere from now on. After %d days %s; until then you can restore them.", int(removeAfter.Hours()/24), then)}
	}
	switch {
	case assistant && made == 0:
		d.Means += " Their assistant goes at once, for good."
	case assistant && made == 1:
		d.Means += " Their assistant and 1 app they made for themselves go at once, for good."
	case assistant:
		d.Means += fmt.Sprintf(" Their assistant and %d apps they made for themselves go at once, for good.", made)
	case made == 1:
		d.Means += " 1 app they made for themselves goes at once, for good."
	case made > 1:
		d.Means += fmt.Sprintf(" %d apps they made for themselves go at once, for good.", made)
	}
	return d
}

// ownEntry is the entry of the company's knowledge that c shared; nil when
// it is not there or somebody else's.
func (s *Server) ownEntry(ctx context.Context, c *Caller, id string) *store.ContextEntry {
	ix, err := s.contextIndex()
	n, bad := strconv.ParseInt(id, 10, 64)
	if err != nil || bad != nil || c.ID == "" {
		return nil
	}
	q, _, err := s.reader(ctx, c)
	if err != nil {
		return nil
	}
	q.ID, q.Limit = n, 1
	es, err := ix.ContextEntries(ctx, q)
	if err != nil || len(es) == 0 || !mine(es[0], c) {
		return nil
	}
	return &es[0]
}

// keepingDeed is how long backups are kept from now on, and what that ends.
func (s *Server) keepingDeed(ctx context.Context, p planOperation) deed {
	var next BackupSettings
	raw, err := json.Marshal(p.Body)
	if err != nil || json.Unmarshal(raw, &next) != nil {
		return deed{}
	}
	d := deed{Says: fmt.Sprintf("Keep backups for %s, and always the last %d of each app", count(next.RetentionDays, "day", "days"), next.KeepCopies)}
	days, copies, err := cell.Retention(ctx, s.Kube)
	if err != nil {
		return d
	}
	d.Means = fmt.Sprintf("Until now it was %s, and always the last %d of each app.", count(days, "day", "days"), copies)
	if next.RetentionDays < days || next.KeepCopies < copies {
		d.Means += " What is older than that is deleted for good."
	}
	return d
}

// budgetDeed says each limit a call changes, that for all AI first:
// "monthly 5000" tells nobody that it was 50.
func (s *Server) budgetDeed(ctx context.Context, p planOperation) deed {
	was, err := s.budget(ctx)
	raw, bad := json.Marshal(p.Body)
	if err != nil || bad != nil || len(p.Body) == 0 {
		return deed{}
	}
	next, err := was.with(raw)
	if err != nil {
		return deed{}
	}
	// What stays as it was, in the currency from now on.
	same := was
	if next.Currency != was.Currency {
		same = was.in(next.Currency)
	}
	var out []deed
	limit := func(who string, before, same, now float64) {
		if same == now {
			return
		}
		d := deed{"Let " + who + " spend up to " + amount(now, next.Currency) + " a month", "Until now it was " + amount(before, was.Currency) + "."}
		if now <= 0 {
			d.Says = "Let " + who + " spend without a limit"
		}
		if before <= 0 {
			d.Means = "Until now there was no limit."
		}
		out = append(out, d)
	}
	limits := func(was, same, now map[string]float64, who func(name string) string) {
		names := slices.AppendSeq(slices.Collect(maps.Keys(same)), maps.Keys(now))
		slices.Sort(names)
		for _, n := range slices.Compact(names) {
			limit(who(n), was[n], same[n], now[n])
		}
	}
	people, _ := s.peopleNow(ctx)
	limit("all AI together", was.Monthly, same.Monthly, next.Monthly)
	limits(was.Agents, same.Agents, next.Agents, func(n string) string { return say.Ours("the " + sentence(n) + " agent") })
	limits(was.Departments, same.Departments, next.Departments, func(n string) string {
		return say.Ours("the agents working for " + people.called("group/"+n))
	})
	limits(was.Apps, same.Apps, next.Apps, func(n string) string {
		if a, err := s.app(ctx, n); err == nil {
			return titleOf(a)
		}
		return n
	})
	limits(was.Keys, same.Keys, next.Keys, func(n string) string { return say.Ours("whoever uses the key " + n) })
	limit("the search of the company's knowledge", was.Knowledge, same.Knowledge, next.Knowledge)
	// Of these, none means none.
	const own = "the apps each person makes for themselves"
	switch {
	case same.OwnApps == next.OwnApps:
	case next.OwnApps <= 0:
		out = append(out, deed{"Let " + own + " use no AI any more", "Until now they could spend " + amount(was.OwnApps, was.Currency) + " a month."})
	case was.OwnApps <= 0:
		out = append(out, deed{"Let " + own + " use AI for up to " + amount(next.OwnApps, next.Currency) + " a month", "Until now they could not."})
	default:
		limit(own, was.OwnApps, same.OwnApps, next.OwnApps)
	}
	for _, m := range slices.Sorted(maps.Keys(next.Prices)) {
		if now, old := next.Prices[m], same.Prices[m]; now.Input != old.Input || now.Output != old.Output {
			out = append(out, deed{Says: fmt.Sprintf("Count %s at %s for a million tokens it reads and %s for a million it writes", m, amount(now.Input, next.Currency), amount(now.Output, next.Currency))})
		}
	}
	for _, m := range slices.Sorted(maps.Keys(same.Prices)) {
		if _, ok := next.Prices[m]; !ok {
			out = append(out, deed{Says: "Count " + m + " at the price the platform knows for it"})
		}
	}
	if next.Currency != was.Currency {
		d := deed{Says: "Count what AI costs in " + next.Currency + " instead of " + was.Currency}
		if same.Monthly == next.Monthly && was.Monthly > 0 {
			d.Means = "The limit of " + amount(was.Monthly, was.Currency) + " a month becomes " + amount(next.Monthly, next.Currency) + "."
		}
		out = append(out, d)
	}
	if len(out) == 0 {
		return sameBudget
	}
	d := out[0]
	for _, more := range out[1:] {
		d.Means = strings.TrimSpace(d.Means + " " + strings.TrimSuffix(more.whole(), ".") + ".")
	}
	return d
}

// amount is money as a person reads it: 5,000 USD, 12.50 EUR.
func amount(v float64, currency string) string {
	whole, cents, _ := strings.Cut(strconv.FormatFloat(v, 'f', 2, 64), ".")
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	if cents != "00" {
		whole += "." + cents
	}
	return whole + " " + currency
}

// endDeed says what ending the cell this way takes away.
func (s *Server) endDeed(ctx context.Context, p planOperation, stays string) deed {
	// The same words the console shows before the yes, what is lost first.
	var f endFacts
	if t, err := s.backupTarget(ctx); err != nil || t.Configured {
		f.backups = "-"
	}
	for _, w := range endingWays(f) {
		if w.Stays != stays {
			continue
		}
		switch w.Stays {
		case "data":
			return deed{"Stop the whole cell, for everyone", "Every app, the sign-in and the mail stop. Nothing is lost: the data stays on the server. " + w.Back}
		case "backups":
			var in endRequest
			_ = json.Unmarshal(p.Body["withoutSheet"], &in.WithoutSheet)
			if in.WithoutSheet && s.backupsStay(ctx, endRequest{Stays: "backups"}) != nil {
				return deed{"Delete the whole cell from its servers, without the key to its backups", "Lost for good: all data on the servers. The backups stay, but nobody can ever open them: nobody has the current emergency sheet, and their key goes with the cell."}
			}
			return deed{"Delete the whole cell from its servers", "Lost for good: all data on the servers, and what people did since the last backup. The backups stay. " + w.Back}
		}
		d := deed{"Delete the whole cell and everything in it, for good", "Lost for good: every app with its files, all accounts and all mail. " + w.Back}
		if f.backups != "" {
			d.Means = "Lost for good: every app with its files, all accounts, all mail, and every backup and export. " + w.Back
		}
		return d
	}
	return deed{}
}
