package api

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"
	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/inwords"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/say"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// Audit evidence (E-607): what the platform recorded by itself about how
// the company's IT changes, who may do what, whether its backups bring
// data back and whether its software is up to date, for a period, as one
// package an admin hands to an auditor. The action record and the change
// log hold the period exactly; people, rights and the backups' state are
// how they stand when the package is made, with the period's changes to
// them beside.

// evidenceMaxDays bounds a period: a year and a day covers an annual audit.
const evidenceMaxDays = 366

// evidenceFormat names the package's layout, for an auditor's tool.
const evidenceFormat = "cell-evidence/1"

// evidenceSection is one thing an auditor asks about and what the platform
// can show of it.
type evidenceSection struct {
	Key   string `json:"key"`
	Title string `json:"title" said:"platform"`
	// State: covered (the platform holds the proof), gaps (it holds the
	// proof, and the proof shows something to fix) or missing (the
	// platform does not record this yet).
	State string `json:"state"`
	// Says is the section in one sentence; Holds whether it proves the
	// whole period or how things stand now.
	Says  string         `json:"says" said:"platform"`
	Holds string         `json:"holds"`
	Facts []evidenceFact `json:"facts"`
	Gaps  []evidenceGap  `json:"gaps"`
	// Controls are the controls of common audits this evidence supports.
	Controls []string `json:"controls"`
	// Files are the package's files that hold the section.
	Files []string `json:"files"`
}

type evidenceFact struct {
	Label string `json:"label" said:"platform"`
	N     int    `json:"count"`
}

// evidenceGap is something the evidence shows to fix, and the console page
// that fixes it.
type evidenceGap struct {
	Text string `json:"text" said:"platform"`
	Page string `json:"page"`
}

type evidenceSummary struct {
	Since       time.Time         `json:"since"`
	Until       time.Time         `json:"until"`
	GeneratedAt time.Time         `json:"generatedAt"`
	Sections    []evidenceSection `json:"sections"`
}

// evidence is the whole package's data, evidence.json.
type evidencePack struct {
	Format          string               `json:"format"`
	Company         string               `json:"company,omitempty"`
	Cell            string               `json:"cell,omitempty"`
	Since           time.Time            `json:"since"`
	Until           time.Time            `json:"until"`
	GeneratedAt     time.Time            `json:"generatedAt"`
	GeneratedBy     string               `json:"generatedBy"`
	Sections        []evidenceSection    `json:"sections"`
	Changes         []evidenceChange     `json:"changes"`
	AuditLog        []store.Action       `json:"auditLog"`
	Backups         []evidenceRun        `json:"backups"`
	RestoreTests    []evidenceRun        `json:"restoreTests"`
	BackupState     []evidenceBackupApp  `json:"backupState"`
	People          []evidencePerson     `json:"people"`
	LoginPolicy     keycloak.LoginPolicy `json:"loginPolicy"`
	AppAccess       []evidenceAccess     `json:"appAccess"`
	RightsChanges   []store.Action       `json:"rightsChanges"`
	Incidents       []evidenceIncident   `json:"incidents"`
	UpdatesApplied  []evidenceChange     `json:"updatesApplied"`
	UpdatesPending  []pendingUpdate      `json:"updatesPending"`
	Machines        []evidenceMachine    `json:"machines"`
	Vulnerabilities []evidenceVulnApp    `json:"vulnerabilities"`
	// zone is where the company is, for the summary's times.
	zone *time.Location
	// lang is what the summary is written in, "" for English.
	lang string
}

// evidenceChange is a change of the change log as an auditor reads it:
// who asked, who decided and how it ended. A status message, a command's
// output and a patch stay out: they can quote logs and settings.
type evidenceChange struct {
	Name          string `json:"name"`
	App           string `json:"app"`
	Action        string `json:"action"`
	RequesterKind string `json:"requesterKind"`
	Requester     string `json:"requester"`
	// Reason is a person's; an agent's can quote a log and stays out.
	Reason string `json:"reason,omitempty" said:"mixed"`
	Risk   string `json:"risk,omitempty"`
	// Approval: approved, rejected, setAside, waiting or notNeeded.
	Approval   string     `json:"approval"`
	DecidedBy  string     `json:"decidedBy,omitempty"`
	DecidedAt  *time.Time `json:"decidedAt,omitempty"`
	Outcome    string     `json:"outcome"`
	CreatedAt  time.Time  `json:"createdAt"`
	StartedAt  *time.Time `json:"startedAt,omitempty"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
	// BackupBefore is the backup taken before it ran, to go back to.
	BackupBefore string `json:"backupBefore,omitempty"`
	From         string `json:"from,omitempty"`
	To           string `json:"to,omitempty"`
}

// evidenceRun is a backup or a restore test the operator ran.
type evidenceRun struct {
	App       string     `json:"app"`
	Backup    string     `json:"backup"`
	Reason    string     `json:"reason,omitempty" said:"mixed"`
	Outcome   string     `json:"outcome"`
	StartedAt time.Time  `json:"startedAt"`
	EndedAt   *time.Time `json:"endedAt,omitempty"`
}

// evidenceBackupApp is how an app's backups stand now.
type evidenceBackupApp struct {
	App      string     `json:"app"`
	Title    string     `json:"title"`
	Schedule string     `json:"schedule"`
	State    string     `json:"state"`
	LastCopy *time.Time `json:"lastCopy,omitempty"`
	// LastTest is the app's last restore test, Proven its last that passed
	// as far as the cell knows.
	LastTest       *time.Time `json:"lastTest,omitempty"`
	LastTestPassed bool       `json:"lastTestPassed"`
	Proven         *time.Time `json:"proven,omitempty"`
}

type evidencePerson struct {
	Username string   `json:"username"`
	Name     string   `json:"name,omitempty"`
	Role     string   `json:"role"`
	Groups   []string `json:"groups"`
	Active   bool     `json:"active"`
	Service  bool     `json:"serviceAccount"`
	Admin    bool     `json:"admin"`
	// SecondFactor is nil for a service account, which signs in with a
	// token.
	SecondFactor *bool      `json:"secondFactor,omitempty"`
	Joined       time.Time  `json:"joined"`
	LastSignIn   *time.Time `json:"lastSignIn,omitempty"`
	Unused       bool       `json:"unused"`
	// Guest is from outside, and Apps are those they were let in to by
	// name (E-939).
	Guest bool     `json:"guest,omitempty"`
	Apps  []string `json:"apps,omitempty"`
}

type evidenceAccess struct {
	App   string `json:"app"`
	Title string `json:"title"`
	// OpensFor are the groups whose people open the app; empty: everyone
	// with an account.
	OpensFor []string `json:"opensFor"`
	Reach    string   `json:"reach"`
}

// evidenceVulnApp is what the last scan of an app's images found (E-606):
// no Scanned while none has.
type evidenceVulnApp struct {
	App      string            `json:"app"`
	Title    string            `json:"title"`
	Scanned  *time.Time        `json:"scanned,omitempty"`
	Database *time.Time        `json:"database,omitempty"`
	Counts   cellv1.VulnCounts `json:"counts"`
	Fixable  cellv1.VulnCounts `json:"fixable"`
	// Unread is how many of its images could not be scanned.
	Unread int    `json:"unread"`
	Update string `json:"update,omitempty"`
}

type evidenceMachine struct {
	Name    string    `json:"name"`
	Joined  time.Time `json:"joined"`
	OS      string    `json:"os"`
	Kernel  string    `json:"kernel"`
	Version string    `json:"version"`
	Ready   bool      `json:"ready"`
}

// rightsActions are the operations that change who may do what, besides
// every action on a person or a group.
var rightsActions = map[string]bool{
	"setAccess": true, "setLoginPolicy": true, "grantSupport": true, "endSupport": true, "answerRight": true,
	"takeRight": true, "takeAgentRight": true, "runPlan": true, "grantIdentityRights": true, "revokeIdentityRights": true,
}

func rightsChange(a store.Action) bool {
	return rightsActions[a.Action] || a.Security != "" || slices.ContainsFunc(a.Targets, func(t string) bool {
		return strings.HasPrefix(t, "user/") || strings.HasPrefix(t, "group/")
	})
}

// evidencePeriod reads a period: since is required, until is now when
// empty or later.
func (s *Server) evidencePeriod(since, until string) (from, to time.Time, err error) {
	bad := func(msg, detail, raw string) error {
		return &Error{Status: http.StatusBadRequest, Msg: msg, Detail: detail, Raw: raw,
			Next: []Step{{Text: "Pick the period again: a start, and an end after it, at most a year apart."}}}
	}
	to = s.now().UTC().Truncate(time.Second)
	if until != "" {
		t, perr := time.Parse(time.RFC3339, until)
		if perr != nil {
			return from, to, bad("The end of the period is no time", "It has to be a day and a time.", fmt.Sprintf("until %q is not in RFC 3339, such as 2026-12-21T00:00:00Z", until))
		}
		if t.Before(to) {
			to = t.UTC()
		}
	}
	if since == "" {
		return from, to, bad("The period has no start", "It is the first day the evidence is about.", "since: RFC 3339, such as 2026-12-14T00:00:00Z")
	}
	from, perr := time.Parse(time.RFC3339, since)
	if perr != nil {
		return from, to, bad("The start of the period is no time", "It has to be a day and a time.", fmt.Sprintf("since %q is not in RFC 3339, such as 2026-12-14T00:00:00Z", since))
	}
	from = from.UTC()
	if !from.Before(to) {
		return from, to, bad("The period ends before it starts", fmt.Sprintf("It starts %s and ends %s.", from.Format(cell.Stamp), to.Format(cell.Stamp)), "")
	}
	if to.Sub(from) > evidenceMaxDays*24*time.Hour {
		return from, to, bad("The period is longer than a year", fmt.Sprintf("It spans %d days; a package covers at most %d. Ask for one year at a time.", int(to.Sub(from).Hours()/24), evidenceMaxDays), "")
	}
	if first := store.RecordFrom(s.now()); from.Before(first) {
		return from, to, bad("The record does not go back that far", fmt.Sprintf("Who changed what is kept for three whole years and the one under way, then it goes. The first day there is now is %s.", first.Format(time.DateOnly)), "")
	}
	return from, to, nil
}

// gatherEvidence reads every source of the period before anything is
// answered, so a source that cannot be read fails the whole request with
// what failed (E-519) instead of a package with a hole.
func (s *Server) gatherEvidence(ctx context.Context, since, until time.Time, skip int64) (*evidencePack, error) {
	if s.Actions == nil {
		return nil, &Error{Status: http.StatusServiceUnavailable, Code: "no-record", Msg: "The cell has no action record",
			Detail: "The record of what was done lives in the platform database, which this cell does not have."}
	}
	e := &evidencePack{Format: evidenceFormat, Cell: s.Domain, Since: since, Until: until, GeneratedAt: s.now().UTC()}
	var (
		changes  cellv1.ChangeRequestList
		left     []cellv1.ChangeRequest
		apps     cellv1.AppList
		backups  cellv1.BackupList
		nodes    corev1.NodeList
		users    []keycloak.User
		factors  map[string]bool
		policy   keycloak.LoginPolicy
		actions  []store.Action
		broke    []evidenceIncident
		company  string
		zone     *time.Location
		pendings []pendingUpdate
	)
	cluster := func(err error) error {
		if err == nil {
			return nil
		}
		return upstream(http.StatusServiceUnavailable, err, "No report was made: the state of the cell cannot be read right now")
	}
	identity := func(err error) error {
		if err == nil {
			return nil
		}
		return upstream(http.StatusServiceUnavailable, err, "No report was made: who may do what cannot be read right now")
	}
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() (err error) {
		if err := cluster(s.Kube.List(gctx, &changes)); err != nil {
			return err
		}
		left, err = s.pastChanges(gctx, store.PastFilter{Since: since, Before: until})
		return err
	})
	g.Go(func() error { return cluster(s.Kube.List(gctx, &apps)) })
	g.Go(func() error { return cluster(s.Kube.List(gctx, &backups)) })
	g.Go(func() error { return cluster(s.Kube.List(gctx, &nodes)) })
	g.Go(func() (err error) { company, err = cell.ReadCompany(gctx, s.Kube); return cluster(err) })
	g.Go(func() (err error) { zone, err = s.zone(gctx); return cluster(err) })
	g.Go(func() (err error) { pendings, err = s.pendingUpdates(gctx, e.GeneratedAt, ""); return cluster(err) })
	g.Go(func() (err error) { users, err = s.Identity.ListUsers(gctx); return identity(err) })
	g.Go(func() (err error) { factors, err = s.Identity.SecondFactors(gctx); return identity(err) })
	g.Go(func() (err error) { policy, err = s.Identity.LoginPolicy(gctx); return identity(err) })
	record := func(err error) error {
		if err == nil {
			return nil
		}
		return upstream(http.StatusServiceUnavailable, err, "No report was made: the record of what happened cannot be read right now")
	}
	g.Go(func() (err error) { broke, err = s.pastIncidents(gctx, since, until); return record(err) })
	g.Go(func() error {
		// ponytail: the period's record in memory, a year of a busy cell is
		// some ten thousand rows; stream it when cells record far more.
		f := store.ActionFilter{Since: since, Until: until, Limit: 1000}
		for {
			page, err := s.Actions.Actions(gctx, f)
			if err != nil {
				return record(err)
			}
			actions = append(actions, page...)
			if len(page) < f.Limit {
				return nil
			}
			f.Before = page[len(page)-1].ID
		}
	})
	if err := g.Wait(); err != nil {
		return nil, err
	}
	e.Company, e.zone, e.LoginPolicy, e.Incidents = company, zone, policy, broke

	if err := s.became(ctx, actions); err != nil {
		return nil, record(err)
	}

	// The action record, oldest first as an auditor reads it, without the
	// call that makes this package.
	slices.Reverse(actions)
	for _, a := range actions {
		if a.ID == skip {
			continue
		}
		a.Security = securityEventOf(a, asRecorded)
		e.AuditLog = append(e.AuditLog, a)
		switch {
		case a.Action == "backup" && a.ActorKind == store.ByOperator:
			e.Backups = append(e.Backups, evidenceRunOf(a))
		case a.Action == "restoreTest" && a.ActorKind == store.ByOperator:
			e.RestoreTests = append(e.RestoreTests, evidenceRunOf(a))
		}
		if rightsChange(a) {
			e.RightsChanges = append(e.RightsChanges, a)
		}
	}

	// The changes that were under way in the period.
	changes.Items = withPast(changes.Items, left)
	slices.SortFunc(changes.Items, func(a, b cellv1.ChangeRequest) int { return a.CreationTimestamp.Compare(b.CreationTimestamp.Time) })
	for i := range changes.Items {
		cr := &changes.Items[i]
		end := cr.Status.FinishedAt
		if !cr.CreationTimestamp.Time.Before(until) || end != nil && end.Time.Before(since) {
			continue
		}
		c := changeEvidence(cr)
		e.Changes = append(e.Changes, c)
		// What changed a setting is a change; an update brings another version.
		if c.To != "" && c.To != c.From && end != nil && !end.Time.Before(since) && end.Time.Before(until) && cr.Status.Phase.Ended() {
			e.UpdatesApplied = append(e.UpdatesApplied, c)
		}
	}

	// The company's apps: not a person's own, not a copy.
	slices.SortFunc(apps.Items, func(a, b cellv1.App) int { return strings.Compare(a.Name, b.Name) })
	for i := range apps.Items {
		a := &apps.Items[i]
		if a.Spec.Owner != "" || a.Spec.CopyOf != nil || !a.DeletionTimestamp.IsZero() {
			continue
		}
		title := cmp.Or(a.Spec.Title, a.Name)
		e.AppAccess = append(e.AppAccess, evidenceAccess{App: a.Name, Title: title, OpensFor: orNone(cell.OpensTo(&a.Spec)), Reach: a.Spec.Reach()})
		// The scan reads the images an app runs: a block runs none of its own.
		if !a.Block() {
			v := evidenceVulnApp{App: a.Name, Title: title}
			if c := a.Status.Vulnerabilities; c != nil {
				v.Scanned, v.Database, v.Counts, v.Fixable, v.Update = timePtr(&c.At), timePtr(c.Database), c.Counts, c.Fixable, c.Update
				v.Unread = tally(c.Images, func(i cellv1.VulnImage) bool { return i.Unread != "" })
			}
			e.Vulnerabilities = append(e.Vulnerabilities, v)
		}
		if !a.Backed() {
			continue
		}
		h := cellv1.BackupHealthOf(a, backups.Items, e.GeneratedAt)
		b := evidenceBackupApp{App: a.Name, Title: title, Schedule: cmp.Or(a.Spec.Backup.Schedule, "daily"), State: h.State}
		if h.Last != nil {
			b.LastCopy = timePtr(h.Last.Status.CompletedAt)
		}
		if t := a.Status.RestoreTest; t != nil {
			b.LastTest, b.LastTestPassed = new(t.At.UTC()), t.Passed
			if t.Passed {
				b.Proven = new(t.At.UTC())
			}
		}
		// A test that passed before the last one failed still proved a
		// backup then.
		for _, r := range e.RestoreTests {
			if r.App == a.Name && r.Outcome == store.Succeeded && (b.Proven == nil || r.StartedAt.After(*b.Proven)) {
				b.Proven = new(r.StartedAt)
			}
		}
		e.BackupState = append(e.BackupState, b)
	}

	for _, u := range users {
		p := evidencePerson{Username: u.Username, Name: u.Name, Role: RoleOf(u.Groups), Groups: orNone(u.Groups), Active: u.Active,
			Service: u.Machine, Admin: u.Superuser || slices.Contains(u.Groups, GroupAdmins), Joined: u.Joined.UTC()}
		if u.LastLogin != nil {
			p.LastSignIn = new(u.LastLogin.UTC())
		}
		if p.Guest = isGuest(u.Groups); p.Guest {
			apps, err := s.Identity.GuestApps(ctx, u.Username)
			if err != nil {
				return nil, identityError(err)
			}
			p.Apps = apps
		}
		if has, person := factors[u.Username]; person {
			p.SecondFactor = new(has)
			last := u.Joined
			if u.LastLogin != nil && u.LastLogin.After(last) {
				last = *u.LastLogin
			}
			p.Unused = u.Active && e.GeneratedAt.Sub(last) > dormantAfter
		}
		e.People = append(e.People, p)
	}
	slices.SortFunc(e.People, func(a, b evidencePerson) int { return strings.Compare(a.Username, b.Username) })

	// Who postponed an update and why is the auditor's business too: only
	// what an admin wrote is in it.
	e.UpdatesPending = pendings

	slices.SortFunc(nodes.Items, func(a, b corev1.Node) int { return strings.Compare(a.Name, b.Name) })
	for i := range nodes.Items {
		n := &nodes.Items[i]
		v := viewNode(n)
		e.Machines = append(e.Machines, evidenceMachine{Name: n.Name, Joined: v.Joined, OS: v.OS, Kernel: n.Status.NodeInfo.KernelVersion, Version: v.Version, Ready: v.Ready})
	}

	e.Sections = e.sections()
	return e, nil
}

// runOf is a backup or a restore test from its row in the record.
func evidenceRunOf(a store.Action) evidenceRun {
	r := evidenceRun{Outcome: a.Outcome, StartedAt: a.StartedAt, EndedAt: a.EndedAt, Reason: a.Detail}
	for _, t := range a.Targets {
		if v, ok := strings.CutPrefix(t, "app/"); ok {
			r.App = v
		} else if v, ok := strings.CutPrefix(t, "backup/"); ok {
			r.Backup = v
		}
	}
	return r
}

func changeEvidence(cr *cellv1.ChangeRequest) evidenceChange {
	ap := cr.Spec.Approval
	c := evidenceChange{Name: cr.Name, App: cr.Spec.App, Action: cmp.Or(cr.Spec.Action, "update", "updates"), RequesterKind: cr.Spec.Requester.Kind,
		Requester: cr.Spec.Requester.Name, Risk: cr.Spec.Risk, DecidedBy: ap.By, DecidedAt: timePtr(ap.At),
		Outcome: cmp.Or(string(cr.Status.Phase), "Pending"), CreatedAt: cr.CreationTimestamp.UTC(),
		StartedAt: timePtr(cr.Status.StartedAt), FinishedAt: timePtr(cr.Status.FinishedAt), BackupBefore: cr.Status.Backup}
	if cr.Spec.Requester.Kind == "Human" {
		c.Reason = cr.Spec.Reason
	}
	switch {
	case ap.SetAside():
		c.Approval = "setAside"
	case ap.Decision == "Approved":
		c.Approval = "approved"
	case ap.Decision == "Rejected":
		c.Approval = "rejected"
	case !ap.Required:
		c.Approval = "notNeeded"
	default:
		c.Approval = "waiting"
	}
	if c.Action == "update" {
		c.From = versionOf(cr.Status.PreviousSpec)
		c.To = cmp.Or(cr.Labels[cell.LabelUpdateTo], versionOf(cr.Spec.Replace), versionOf(cr.Spec.Patch))
	}
	return c
}

// versionOf is the version a manifest or a patch names, "" for none.
func versionOf(m *apiextensionsv1.JSON) string {
	var v struct {
		Version string `json:"version"`
	}
	if m != nil && json.Unmarshal(m.Raw, &v) != nil {
		return "" // a patch that is no object names no version
	}
	return v.Version
}

// The controls of common audits each section supports: SOC 2's Trust
// Services Criteria (2017) and ISO/IEC 27001:2022 Annex A. Supports, not
// meets: an auditor judges the control.
var evidenceControls = map[string][]string{
	"changes":         {"SOC 2 CC8.1", "ISO 27001 A.8.32"},
	"audit":           {"SOC 2 CC7.2", "ISO 27001 A.8.15"},
	"backups":         {"SOC 2 A1.2", "SOC 2 A1.3", "ISO 27001 A.8.13"},
	"incidents":       {"SOC 2 CC7.3", "SOC 2 CC7.4", "SOC 2 CC7.5", "ISO 27001 A.5.25", "ISO 27001 A.5.26", "ISO 27001 A.8.16"},
	"access":          {"SOC 2 CC6.1", "SOC 2 CC6.2", "SOC 2 CC6.3", "ISO 27001 A.5.15", "ISO 27001 A.5.18", "ISO 27001 A.8.2", "ISO 27001 A.8.5"},
	"patches":         {"SOC 2 CC7.1", "ISO 27001 A.8.8"},
	"vulnerabilities": {"SOC 2 CC7.1", "ISO 27001 A.8.8"},
}

func section(key, title, holds, says string, facts []evidenceFact, gaps []evidenceGap, files ...string) evidenceSection {
	state := "covered"
	if len(gaps) > 0 {
		state = "gaps"
	} else {
		gaps = []evidenceGap{}
	}
	return evidenceSection{Key: key, Title: title, State: state, Says: says, Holds: holds, Facts: facts, Gaps: gaps,
		Controls: evidenceControls[key], Files: files}
}

func tally[T any](list []T, keep func(T) bool) int {
	n := 0
	for _, x := range list {
		if keep(x) {
			n++
		}
	}
	return n
}

// sections are the package in a few numbers, and what to fix. They name no
// person: an agent reads them, and what it reads reaches its model.
func (e *evidencePack) sections() []evidenceSection {
	var out []evidenceSection

	byPerson := tally(e.Changes, func(c evidenceChange) bool {
		return c.Approval == "approved" && c.DecidedBy != "" && !strings.HasPrefix(c.DecidedBy, "policy:")
	})
	byRule := tally(e.Changes, func(c evidenceChange) bool {
		return (c.Approval == "approved" || c.Approval == "rejected") && strings.HasPrefix(c.DecidedBy, "policy:")
	})
	out = append(out, section("changes", "Changes", "period",
		fmt.Sprintf("%s in the period, each with who asked for it, who decided and how it ended; a change to an app runs with a backup first and goes back if the app is not healthy.", count(len(e.Changes), "change", "changes")),
		[]evidenceFact{{"changes in all", len(e.Changes)}, {"approved by a person", byPerson}, {"decided by a rule", byRule},
			{"turned down", tally(e.Changes, func(c evidenceChange) bool {
				return c.Approval == "rejected" && !strings.HasPrefix(c.DecidedBy, "policy:")
			})},
			{"rolled back", tally(e.Changes, func(c evidenceChange) bool { return c.Outcome == string(cellv1.RunRolledBack) })},
			{"did not work", tally(e.Changes, func(c evidenceChange) bool { return c.Outcome == string(cellv1.RunFailed) })},
			{"waiting now", tally(e.Changes, func(c evidenceChange) bool { return c.Approval == "waiting" })}},
		nil, "changes.csv"))

	security := tally(e.AuditLog, func(a store.Action) bool { return a.Security != "" })
	out = append(out, section("audit", "Audit log", "period",
		fmt.Sprintf("%s recorded in the period: who did what, a person, an agent or the platform, written before it ran; %s.", count(len(e.AuditLog), "action", "actions"), count(security, "security event", "security events")),
		[]evidenceFact{{"actions in all", len(e.AuditLog)}, {"by people", tally(e.AuditLog, func(a store.Action) bool { return a.ActorKind == store.ByPerson })},
			{"by agents", tally(e.AuditLog, func(a store.Action) bool { return a.ActorKind == store.ByAgent })},
			{"by the platform", tally(e.AuditLog, func(a store.Action) bool { return a.ActorKind == store.ByOperator || a.ActorKind == store.ByMachine })},
			{"refused or failed", tally(e.AuditLog, func(a store.Action) bool { return a.Outcome == store.Failed || a.Outcome == store.RolledBack })},
			{"security events", security}},
		nil, "audit-log.csv"))

	var gaps []evidenceGap
	for _, b := range e.BackupState {
		switch b.State {
		case cellv1.BackupNone:
			gaps = append(gaps, evidenceGap{b.Title + " has no backup yet.", "/backups"})
		case cellv1.BackupFailed:
			gaps = append(gaps, evidenceGap{b.Title + "'s last backup failed.", "/backups"})
		case cellv1.BackupLate:
			gaps = append(gaps, evidenceGap{b.Title + "'s newest backup is older than its schedule allows.", "/backups"})
		case cellv1.BackupIncomplete:
			gaps = append(gaps, evidenceGap{b.Title + "'s newest backup lacks the app's keys.", "/backups"})
		}
		switch {
		case b.LastTest != nil && !b.LastTestPassed:
			gaps = append(gaps, evidenceGap{b.Title + "'s last restore test failed.", "/backups"})
		case b.Proven == nil:
			gaps = append(gaps, evidenceGap{"No restore test has proven " + b.Title + "'s backup yet.", "/backups"})
		}
	}
	proven := tally(e.BackupState, func(b evidenceBackupApp) bool { return b.Proven != nil })
	out = append(out, section("backups", "Backups and restore tests", "period",
		fmt.Sprintf("%s backed up outside the cell; %s and %s in the period; %s.",
			count(len(e.BackupState), "app", "apps"), count(len(e.Backups), "backup", "backups"), count(len(e.RestoreTests), "restore test", "restore tests"), provenWords(proven, len(e.BackupState))),
		[]evidenceFact{{"apps backed up", len(e.BackupState)}, {"backups made", len(e.Backups)},
			{"backups failed", tally(e.Backups, func(r evidenceRun) bool { return r.Outcome == store.Failed })},
			{"restore tests", len(e.RestoreTests)}, {"restore tests failed", tally(e.RestoreTests, func(r evidenceRun) bool { return r.Outcome == store.Failed })},
			{"apps with a proven restore", proven}},
		gaps, "backups.csv", "restore-tests.csv", "backup-state.csv"))

	out = append(out, e.incidentSection())

	gaps = nil
	people := tally(e.People, func(p evidencePerson) bool { return p.Active && !p.Service })
	noFactor := tally(e.People, func(p evidencePerson) bool { return p.Active && p.SecondFactor != nil && !*p.SecondFactor })
	unused := tally(e.People, func(p evidencePerson) bool { return p.Unused })
	// Admins are people; a service account with admin rights is counted apart.
	admins := tally(e.People, func(p evidencePerson) bool { return p.Active && p.Admin && !p.Service })
	adminAccounts := tally(e.People, func(p evidencePerson) bool { return p.Active && p.Admin && p.Service })
	if !e.LoginPolicy.SecondFactorRequired {
		gaps = append(gaps, evidenceGap{"Signing in does not need a code from the phone (second factor).", "/security"})
	}
	if noFactor > 0 {
		gaps = append(gaps, evidenceGap{count(noFactor, "person signs", "people sign") + " in without a code from the phone (second factor).", "/security"})
	}
	if unused > 0 {
		gaps = append(gaps, evidenceGap{count(unused, "account", "accounts") + " unused for 90 days, still open.", "/team"})
	}
	outside := tally(e.People, func(p evidencePerson) bool { return p.Active && p.Guest })
	out = append(out, section("access", "Access review", "now",
		fmt.Sprintf("Who may do what as it stands now: %s, %s, the apps each group opens and the sign-in rules; %s to rights in the period.",
			count(people, "person", "people"), count(admins, "admin", "admins"), count(len(e.RightsChanges), "change", "changes")),
		[]evidenceFact{{"people with an account", people}, {"people from outside", outside}, {"with admin rights", admins}, {"service accounts with admin rights", adminAccounts},
			{"without a second factor", noFactor}, {"unused for 90 days", unused},
			{"service accounts", tally(e.People, func(p evidencePerson) bool { return p.Active && p.Service })},
			{"changes to rights", len(e.RightsChanges)}},
		gaps, "people.csv", "app-access.csv", "rights-changes.csv"))

	gaps = nil
	for _, u := range e.UpdatesPending {
		switch u.State {
		case "holds":
			gaps = append(gaps, evidenceGap{fmt.Sprintf("%s stays on %s while %s is out: it does not update by itself.", u.Title, u.From, u.To), "/updates"})
		case "wentBack":
			gaps = append(gaps, evidenceGap{fmt.Sprintf("The update of %s to %s went back once and waits for a person.", u.Title, u.To), "/updates"})
		}
	}
	applied := tally(e.UpdatesApplied, func(c evidenceChange) bool { return c.Outcome == string(cellv1.RunSucceeded) })
	out = append(out, section("patches", "Updates", "period",
		fmt.Sprintf("%s applied in the period; %s waiting now, each with when it comes; the machines' systems and versions.",
			count(applied, "update", "updates"), count(len(e.UpdatesPending), "update", "updates")),
		[]evidenceFact{{"updates applied", applied},
			{"rolled back", tally(e.UpdatesApplied, func(c evidenceChange) bool { return c.Outcome == string(cellv1.RunRolledBack) })},
			{"waiting now", len(e.UpdatesPending)}, {"machines in use", len(e.Machines)}},
		gaps, "updates-applied.csv", "updates-pending.csv", "machines.csv"))

	gaps = nil
	var serious, fixable, unread int
	for _, v := range e.Vulnerabilities {
		serious += int(v.Counts.Critical + v.Counts.High)
		fixable += int(v.Fixable.Critical + v.Fixable.High)
		unread += v.Unread
		switch {
		case v.Scanned == nil:
			gaps = append(gaps, evidenceGap{v.Title + " has not been scanned yet.", "/security"})
		case v.Fixable.Critical+v.Fixable.High > 0:
			gaps = append(gaps, evidenceGap{fmt.Sprintf("%s has %s with a fix.", v.Title, count(int(v.Fixable.Critical+v.Fixable.High), "critical or high hole", "critical or high holes")), "/security"})
		}
		if v.Unread > 0 {
			gaps = append(gaps, evidenceGap{fmt.Sprintf("%s of %s could not be scanned.", count(v.Unread, "image", "images"), v.Title), "/security"})
		}
	}
	scanned := tally(e.Vulnerabilities, func(v evidenceVulnApp) bool { return v.Scanned != nil })
	out = append(out, section("vulnerabilities", "Vulnerability scan", "now",
		fmt.Sprintf("The apps' images as the last nightly scan found them: %s of %d scanned; %s critical or high known, %d of them with a fix.",
			count(scanned, "app", "apps"), len(e.Vulnerabilities), count(serious, "hole", "holes"), fixable),
		[]evidenceFact{{"apps scanned", scanned}, {"apps not scanned yet", len(e.Vulnerabilities) - scanned},
			{"critical or high", serious}, {"critical or high with a fix", fixable}, {"images not scanned", unread}},
		gaps, "vulnerabilities.csv"))
	return out
}

// provenWords says how many apps' backups a restore has proven.
func provenWords(proven, apps int) string {
	switch {
	case apps == 0:
		return "no app has data to back up"
	case proven == 0:
		return "no restore test has proven a backup yet"
	case proven == apps:
		return "a restore has proven the backup of every app"
	}
	return fmt.Sprintf("a restore has proven the backup of %d of them", proven)
}

func (s *Server) getEvidence(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	since, until, err := s.evidencePeriod(r.URL.Query().Get("since"), r.URL.Query().Get("until"))
	if err != nil {
		return err
	}
	e, err := s.gatherEvidence(r.Context(), since, until, 0)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, evidenceSummary{Since: e.Since, Until: e.Until, GeneratedAt: e.GeneratedAt, Sections: e.Sections})
	return nil
}

// createEvidence answers the package as a zip. Its call is recorded like
// every call that is not a read, with the fingerprint of its manifest, so
// the cell itself proves later that a package is the one it made.
func (s *Server) createEvidence(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		Since string `json:"since"`
		Until string `json:"until"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	since, until, err := s.evidencePeriod(req.Since, req.Until)
	if err != nil {
		return err
	}
	own := int64(0)
	if n, ok := r.Context().Value(actionKey{}).(*actionNote); ok {
		own = n.id
	}
	e, err := s.gatherEvidence(r.Context(), since, until, own)
	if err != nil {
		return err
	}
	e.GeneratedBy = c.Username
	if e.lang, err = s.paperLanguage(r.Context(), w); err != nil {
		return err
	}
	name := fmt.Sprintf("evidence-%s-to-%s", since.In(e.zone).Format(time.DateOnly), until.In(e.zone).Format(time.DateOnly))
	body, fingerprint, err := e.zip(name)
	if err != nil {
		return err
	}
	actionDetail(r.Context(), fmt.Sprintf("%s to %s, fingerprint sha256:%s", since.Format(cell.Stamp), until.Format(cell.Stamp), fingerprint))
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.zip"`)
	w.Header().Set("X-Evidence-Fingerprint", "sha256:"+fingerprint)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body) // a client that left has its record already
	return nil
}

// evidenceFile is a file of the package and what it holds.
type evidenceFile struct {
	Name   string `json:"name"`
	Holds  string `json:"holds" said:"platform"`
	SHA256 string `json:"sha256"`
	Bytes  int    `json:"bytes"`
	body   []byte
}

// zip writes the package: the summary to read, the data for an auditor's
// tool, and the manifest with each file's hash, whose own hash is the
// package's fingerprint.
func (e *evidencePack) zip(folder string) ([]byte, string, error) {
	files := []*evidenceFile{
		{Name: "summary.html", Holds: "The summary to read and hand over; print it to keep it as a PDF."},
		{Name: "evidence.json", Holds: "Everything below in one JSON document (format " + evidenceFormat + ")."},
		{Name: "changes.csv", Holds: "The change log: each change, who asked, who decided and how it ended."},
		{Name: "audit-log.csv", Holds: "The action record: every action of a person, an agent or the platform."},
		{Name: "backups.csv", Holds: "Every backup the platform ran in the period."},
		{Name: "restore-tests.csv", Holds: "Every restore test of the period."},
		{Name: "backup-state.csv", Holds: "Each app's backups as they stand now, and its last proven restore."},
		{Name: "incidents.csv", Holds: "What broke or was at risk in the period: when it began, when it was over and what became of it."},
		{Name: "people.csv", Holds: "Every account now: role, groups, admin, second factor, last sign-in; who is from outside and their apps."},
		{Name: "app-access.csv", Holds: "Who may open each app now."},
		{Name: "rights-changes.csv", Holds: "The actions of the period that changed who may do what."},
		{Name: "updates-applied.csv", Holds: "The updates of the period."},
		{Name: "updates-pending.csv", Holds: "The updates waiting now and when each comes."},
		{Name: "machines.csv", Holds: "The machines now: system, kernel and Kubernetes version."},
		{Name: "vulnerabilities.csv", Holds: "Each app's known vulnerabilities by severity, as the last scan found them."},
	}
	var err error
	if files[0].body, err = e.html(); err != nil {
		return nil, "", err
	}
	if files[1].body, err = json.MarshalIndent(e, "", "  "); err != nil {
		return nil, "", err
	}
	tables := [][][]string{e.changesCSV(e.Changes), actionsCSV(e.AuditLog), runsCSV(e.Backups), runsCSV(e.RestoreTests), e.backupStateCSV(),
		e.incidentsCSV(), e.peopleCSV(), e.accessCSV(), actionsCSV(e.RightsChanges), e.changesCSV(e.UpdatesApplied), e.pendingCSV(), e.machinesCSV(), e.vulnsCSV()}
	for i, rows := range tables {
		if files[i+2].body, err = csvOf(rows); err != nil {
			return nil, "", err
		}
	}
	for _, f := range files {
		sum := sha256.Sum256(f.body)
		f.SHA256, f.Bytes = hex.EncodeToString(sum[:]), len(f.body)
	}
	manifest, err := json.MarshalIndent(struct {
		Format      string          `json:"format"`
		Company     string          `json:"company,omitempty"`
		Cell        string          `json:"cell,omitempty"`
		Since       time.Time       `json:"since"`
		Until       time.Time       `json:"until"`
		GeneratedAt time.Time       `json:"generatedAt"`
		GeneratedBy string          `json:"generatedBy"`
		Check       string          `json:"check"`
		Files       []*evidenceFile `json:"files"`
	}{evidenceFormat, e.Company, e.Cell, e.Since, e.Until, e.GeneratedAt, e.GeneratedBy,
		"Each file's SHA-256 is below and in SHA256SUMS (sha256sum -c SHA256SUMS). This manifest's own SHA-256 is in the cell's audit log, in the action createEvidence of " + e.GeneratedAt.Format(cell.Stamp) + ".", files}, "", "  ")
	if err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(manifest)
	fingerprint := hex.EncodeToString(sum[:])
	var sums strings.Builder
	for _, f := range files {
		fmt.Fprintf(&sums, "%s  %s\n", f.SHA256, f.Name)
	}
	fmt.Fprintf(&sums, "%s  manifest.json\n", fingerprint)

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	put := func(name string, body []byte) error {
		f, err := zw.CreateHeader(&zip.FileHeader{Name: folder + "/" + name, Method: zip.Deflate, Modified: e.GeneratedAt})
		if err == nil {
			_, err = f.Write(body)
		}
		return err
	}
	for _, f := range files {
		if err := put(f.Name, f.body); err != nil {
			return nil, "", err
		}
	}
	if err := put("manifest.json", manifest); err != nil {
		return nil, "", err
	}
	if err := put("SHA256SUMS", []byte(sums.String())); err != nil {
		return nil, "", err
	}
	if err := zw.Close(); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), fingerprint, nil
}

// csvOf writes rows as CSV a spreadsheet opens as plain text: a field that
// could start a formula gets a leading apostrophe, as the console's export
// does, since reasons and names come from people and agents.
func csvOf(rows [][]string) ([]byte, error) {
	var buf bytes.Buffer
	cw := csv.NewWriter(&buf)
	for _, r := range rows {
		safe := make([]string, len(r))
		for i, v := range r {
			if v != "" && strings.ContainsAny(v[:1], "=+-@ \t\r\n") || strings.HasPrefix(v, "\uFF1D") || strings.HasPrefix(v, "\uFF0B") || strings.HasPrefix(v, "\uFF0D") || strings.HasPrefix(v, "\uFF20") {
				v = "'" + v
			}
			safe[i] = v
		}
		if err := cw.Write(safe); err != nil {
			return nil, err
		}
	}
	cw.Flush()
	return buf.Bytes(), cw.Error()
}

// orNone is a list, never null in JSON.
func orNone(l []string) []string {
	if l == nil {
		return []string{}
	}
	return l
}

func stamp(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func actionsCSV(list []store.Action) [][]string {
	rows := [][]string{{"id", "started", "ended", "actor kind", "actor", "action", "targets", "task", "outcome", "detail", "security"}}
	for _, a := range list {
		rows = append(rows, []string{strconv.FormatInt(a.ID, 10), stamp(&a.StartedAt), stamp(a.EndedAt), a.ActorKind, a.Actor, a.Action,
			strings.Join(a.Targets, " "), a.Task, a.Outcome, a.Detail, a.Security})
	}
	return rows
}

func runsCSV(list []evidenceRun) [][]string {
	rows := [][]string{{"started", "ended", "app", "backup", "reason", "outcome"}}
	for _, r := range list {
		rows = append(rows, []string{stamp(&r.StartedAt), stamp(r.EndedAt), r.App, r.Backup, r.Reason, r.Outcome})
	}
	return rows
}

func (e *evidencePack) changesCSV(list []evidenceChange) [][]string {
	rows := [][]string{{"change", "app", "action", "requester kind", "requester", "reason", "risk", "approval", "decided by", "decided at",
		"outcome", "created", "started", "finished", "backup before", "from version", "to version"}}
	for _, c := range list {
		rows = append(rows, []string{c.Name, c.App, c.Action, c.RequesterKind, c.Requester, c.Reason, c.Risk, c.Approval, c.DecidedBy, stamp(c.DecidedAt),
			c.Outcome, stamp(&c.CreatedAt), stamp(c.StartedAt), stamp(c.FinishedAt), c.BackupBefore, c.From, c.To})
	}
	return rows
}

func (e *evidencePack) backupStateCSV() [][]string {
	rows := [][]string{{"app", "title", "schedule", "state now", "last copy", "last restore test", "last test passed", "last proven restore"}}
	for _, b := range e.BackupState {
		passed := ""
		if b.LastTest != nil {
			passed = yes(b.LastTestPassed)
		}
		rows = append(rows, []string{b.App, b.Title, b.Schedule, b.State, stamp(b.LastCopy), stamp(b.LastTest), passed, stamp(b.Proven)})
	}
	return rows
}

func (e *evidencePack) peopleCSV() [][]string {
	rows := [][]string{{"username", "name", "role", "groups", "active", "service account", "admin", "second factor", "joined", "last sign-in", "unused 90 days", "from outside", "let in to"}}
	for _, p := range e.People {
		factor := ""
		if p.SecondFactor != nil {
			factor = yes(*p.SecondFactor)
		}
		rows = append(rows, []string{p.Username, p.Name, p.Role, strings.Join(p.Groups, " "), yes(p.Active), yes(p.Service), yes(p.Admin), factor,
			stamp(&p.Joined), stamp(p.LastSignIn), yes(p.Unused), yes(p.Guest), strings.Join(p.Apps, " ")})
	}
	return rows
}

func (e *evidencePack) accessCSV() [][]string {
	rows := [][]string{{"app", "title", "opens for", "reach"}}
	for _, a := range e.AppAccess {
		rows = append(rows, []string{a.App, a.Title, cmp.Or(strings.Join(a.OpensFor, " "), "everyone who works here"), a.Reach})
	}
	return rows
}

func (e *evidencePack) pendingCSV() [][]string {
	rows := [][]string{{"app", "title", "from version", "to version", "state", "runs at", "postponed by", "postponed because"}}
	for _, u := range e.UpdatesPending {
		by, why := "", ""
		if u.Postponed != nil {
			by, why = u.Postponed.By, u.Postponed.Reason
		}
		rows = append(rows, []string{u.App, u.Title, u.From, u.To, u.State, stamp(u.RunsAt), by, why})
	}
	return rows
}

func (e *evidencePack) machinesCSV() [][]string {
	rows := [][]string{{"machine", "joined", "system", "kernel", "kubernetes", "ready"}}
	for _, m := range e.Machines {
		rows = append(rows, []string{m.Name, stamp(&m.Joined), m.OS, m.Kernel, m.Version, yes(m.Ready)})
	}
	return rows
}

func (e *evidencePack) vulnsCSV() [][]string {
	rows := [][]string{{"app", "title", "scanned", "database", "critical", "high", "medium", "low", "unknown",
		"critical with a fix", "high with a fix", "images not scanned", "newer version"}}
	n := func(i int32) string { return strconv.Itoa(int(i)) }
	for _, v := range e.Vulnerabilities {
		rows = append(rows, []string{v.App, v.Title, stamp(v.Scanned), stamp(v.Database), n(v.Counts.Critical), n(v.Counts.High), n(v.Counts.Medium),
			n(v.Counts.Low), n(v.Counts.Unknown), n(v.Fixable.Critical), n(v.Fixable.High), strconv.Itoa(v.Unread), v.Update})
	}
	return rows
}

// The summary's tables show this many rows; the CSV holds them all.
const evidenceRows = 40

// evidencePlain says for a reader what the data calls by one word: how
// something ended, how an app's backups stand, from where it opens and what
// kind of incident it was.
var evidencePlain = map[string]string{
	string(cellv1.RunSucceeded): "went through", string(cellv1.RunFailed): "did not work", string(cellv1.RunRolledBack): "rolled back",
	string(cellv1.RunRejected): "turned down", string(cellv1.RunPending): "still waiting", string(cellv1.RunWaitingForApproval): "waiting for approval",
	string(cellv1.RunRunning): "under way",
	store.Succeeded:           "went through", store.Accepted: "waiting for approval", store.RolledBack: "rolled back",
	cellv1.BackupOK: "in good order", cellv1.BackupNone: "no copy yet", cellv1.BackupLate: "older than planned", cellv1.BackupIncomplete: "without its keys", cellv1.BackupRetry: "tried again",
	cellv1.AppReachAnyone: "from anywhere", cellv1.AppReachSignedIn: "from anywhere, signed in", cellv1.AppReachNetwork: "from the company network",
	"outage": "was down", "attack": "sign of an attack", "warning": "was at risk",
}

var evidencePage = paper("evidence", "evidence", func(lang string) template.FuncMap {
	return template.FuncMap{
		"who":   func(account string) string { return say.In(lang, cell.Who(account)) },
		"plain": func(word string) string { return say.In(lang, cmp.Or(evidencePlain[word], word)) },
		"at": func(t any) string {
			switch v := t.(type) {
			case time.Time:
				return v.UTC().Format(cell.Stamp)
			case *time.Time:
				if v != nil {
					return v.UTC().Format(cell.Stamp)
				}
			}
			return ""
		},
		"day":     func(t time.Time) string { return say.Day(lang, t) },
		"decider": func(c evidenceChange) string { return say.In(lang, decider(c)) },
		"first":   func(n int, list any) any { v := reflect.ValueOf(list); return v.Slice(0, min(n, v.Len())).Interface() },
		"more":    func(n int, list any) int { return max(reflect.ValueOf(list).Len()-n, 0) },
		"join":    strings.Join,
		"deref":   func(b *bool) bool { return b != nil && *b },
		"rows":    func() int { return evidenceRows },
	}
})

// decider says in words who decided a change.
func decider(c evidenceChange) string {
	words := map[string]string{
		cellv1.PolicyPersonal: "by rule: the owner's own app", cellv1.PolicyExpiry: "by rule: an unused own app ends after 14 days",
		cellv1.PolicyAutonomy: "by rule: an agent's change the platform can undo", cellv1.PolicyUpdates: "by rule: the catalog's update in the update window",
		cellv1.PolicyRoom: "by rule: more room before it ran full", cellv1.PolicyReturn: "by rule: the mail of the cell before this one", cellv1.PolicySource: "by rule: a new build of the app's own source", cellv1.PolicyMalware: "by rule: malware found",
		cellv1.PolicySensor: "by rule: the sensor saw an attack", cellv1.PolicyExclusive: "by rule: another option was approved",
		cellv1.PolicyRevised: "by rule: a revised change replaced it", cellv1.PolicySettled: "by rule: the problem it was for is gone",
	}
	switch {
	case c.DecidedBy == "" && c.Approval == "notNeeded":
		return "needed no approval"
	case c.DecidedBy == "":
		return "still waiting"
	case words[c.DecidedBy] != "":
		return words[c.DecidedBy]
	}
	return c.DecidedBy
}

// html is the summary, its times in the company's zone with UTC beside
// (E-426).
func (e *evidencePack) html() ([]byte, error) {
	var buf bytes.Buffer
	page := *e
	page.Since, page.Until = e.Since.In(e.zone), e.Until.In(e.zone) // a day is the company's too
	if err := evidencePage[e.lang].Execute(&buf, &page); err != nil {
		return nil, err
	}
	if e.lang != "" {
		return []byte(say.Times(e.lang, buf.String(), e.zone)), nil
	}
	return []byte(inwords.LocalTimes(buf.String(), e.zone)), nil
}
