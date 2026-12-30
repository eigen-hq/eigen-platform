package api

import (
	"cmp"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	corev1 "k8s.io/api/core/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// The databases of the cell (E-534): each app's database with its engine,
// its size and growth as the platform measured them, and the spans a
// restore of a PostgreSQL database to a minute reaches.

type databaseView struct {
	App   string `json:"app"`
	Title string `json:"title"`
	// Engine: postgres, mariadb or mysql.
	Engine string `json:"engine"`
	// Owner of a personal app.
	Owner string `json:"owner,omitempty"`
	// Room is the disk room the database has.
	Room string `json:"room"`
	// Machine it runs on, which may be another than its app's (E-1825).
	Machine string `json:"machine,omitempty"`
	// Size in bytes when last read, null where the platform does not
	// measure it.
	Size   *int64     `json:"size"`
	SizeAt *time.Time `json:"sizeAt"`
	// Growth in bytes from GrowthSince, the oldest sample of the last 30
	// days, to SizeAt; null until two days hold a sample.
	Growth      *int64     `json:"growth"`
	GrowthSince *time.Time `json:"growthSince"`
	// Restore are the spans a restore to a minute reaches, oldest first.
	Restore []restoreSpan `json:"restore"`
}

// restoreSpan is a stretch of the database's past a restore to a minute
// reaches: from a base backup in a WAL archive to the archive's newest
// one, or to now for the archive the database writes to.
type restoreSpan struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
	// Now: the span reaches until now.
	Now     bool `json:"now"`
	archive string
}

// sizeWindow is how far back growth is counted.
const sizeWindow = 30 * 24 * time.Hour

// listDatabases answers every app's database, the one growing most first.
// An agent on a task about an app reads that app's.
func (s *Server) listDatabases(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	only := ""
	if err := agentApp(ctx, &only); err != nil {
		return err
	}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return err
	}
	var backups cellv1.BackupList
	if err := s.Kube.List(ctx, &backups); err != nil {
		return err
	}
	pods, err := s.cellPods(ctx)
	if err != nil {
		return err
	}
	now := s.now().UTC()
	var samples []store.DatabaseSize
	if s.Traffic != nil {
		var err error
		if samples, err = s.Traffic.DatabaseSizes(ctx, now.Add(-sizeWindow)); err != nil {
			return err
		}
	}
	out := []databaseView{}
	for i := range apps.Items {
		a := &apps.Items[i]
		db := a.Spec.Needs.Database
		if db == nil || a.Hidden() || !a.DeletionTimestamp.IsZero() || only != "" && a.Name != only {
			continue
		}
		room := db.Room()
		v := databaseView{App: a.Name, Title: titleOf(a), Engine: db.Engine, Owner: a.Spec.Owner, Room: room.String(), Machine: databaseOn(a.Name, pods), Restore: []restoreSpan{}}
		// An earlier installation's samples are not this database's.
		mine := slices.DeleteFunc(slices.Clone(samples), func(x store.DatabaseSize) bool {
			return x.App != a.Name || x.At.Before(a.CreationTimestamp.Time)
		})
		if n := len(mine); n > 0 {
			last := mine[n-1]
			v.Size, v.SizeAt = &last.Bytes, &last.At
			if first := mine[0]; n > 1 {
				g := last.Bytes - first.Bytes
				v.Growth, v.GrowthSince = &g, &first.At
			}
		}
		if a.Postgres() && a.Spec.Owner == "" && a.Backed() {
			v.Restore = restoreSpans(a, backups.Items, now)
		}
		out = append(out, v)
	}
	growth := func(v databaseView) int64 {
		if v.Growth == nil {
			return math.MinInt64
		}
		return *v.Growth
	}
	slices.SortFunc(out, func(x, y databaseView) int {
		return cmp.Or(cmp.Compare(growth(y), growth(x)), cmp.Compare(x.App, y.App))
	})
	writeJSON(w, http.StatusOK, out)
	return nil
}

// databaseOn is the machine the app's database runs on: the instance that
// writes, where there are several.
func databaseOn(app string, pods []corev1.Pod) string {
	on := ""
	for _, p := range pods {
		_, pg := p.Labels["cnpg.io/cluster"]
		_, my := p.Labels[cellv1.GroupVersion.Group+"/database"]
		if p.Namespace != "app-"+app || !pg && !my || p.Status.Phase != corev1.PodRunning {
			continue
		}
		if on == "" || p.Labels["cnpg.io/instanceRole"] == "primary" {
			on = p.Spec.NodeName
		}
	}
	return on
}

// baseBackups are the app's completed backups with a base backup of its
// database, made by this installation, oldest first.
func baseBackups(app *cellv1.App, backups []cellv1.Backup) []*cellv1.Backup {
	var out []*cellv1.Backup
	for i := range backups {
		b := &backups[i]
		if b.Spec.App == app.Name && b.Status.Phase == cellv1.RunCompleted && b.Status.CompletedAt != nil && b.Status.Database != nil &&
			b.Status.Database.BackupID != "" && !b.CreationTimestamp.Before(&app.CreationTimestamp) {
			out = append(out, b)
		}
	}
	slices.SortFunc(out, func(x, y *cellv1.Backup) int { return x.Status.CompletedAt.Compare(y.Status.CompletedAt.Time) })
	return out
}

// restoreSpans are, per WAL archive of the app's database, the minutes a
// restore reaches (E-534): from the archive's oldest base backup to its
// newest, or to now for the archive the database writes to, unless it paused
// (E-1050). Each restore
// starts a new archive (E-25), whose first base backup comes with the
// app's next backup: between the two is a gap.
func restoreSpans(app *cellv1.App, backups []cellv1.Backup, now time.Time) []restoreSpan {
	current, paused := "", false
	if n := len(app.Status.Archives); n > 0 {
		current, paused = app.Status.Archives[n-1].Name, app.Status.Archives[n-1].Paused != nil
	}
	spans := []restoreSpan{}
	at := map[string]int{}
	for _, b := range baseBackups(app, backups) {
		done, archive := b.Status.CompletedAt.UTC(), b.Status.Database.ServerName
		i, ok := at[archive]
		if !ok {
			i = len(spans)
			at[archive] = i
			spans = append(spans, restoreSpan{From: done, archive: archive})
		}
		spans[i].To = done
	}
	// Not recorded yet: the newest base backup's archive is the one in use.
	if n := len(spans); current == "" && n > 0 {
		current = spans[n-1].archive
	}
	for i := range spans {
		if spans[i].archive == current && !paused {
			spans[i].To, spans[i].Now = now, true
		}
	}
	return spans
}

// baseFor is the backup whose base backup a restore of the app's database
// to at starts from: the newest that ended by then, when its archive
// reaches at. nil when none does.
func baseFor(app *cellv1.App, backups []cellv1.Backup, at, now time.Time) (*cellv1.Backup, []restoreSpan) {
	spans := restoreSpans(app, backups, now)
	var base *cellv1.Backup
	for _, b := range baseBackups(app, backups) {
		if !b.Status.CompletedAt.After(at) {
			base = b
		}
	}
	if base != nil && slices.ContainsFunc(spans, func(s restoreSpan) bool {
		return s.archive == base.Status.Database.ServerName && !at.After(s.To)
	}) {
		return base, spans
	}
	return nil, spans
}

type databaseRestoreRequest struct {
	At     time.Time `json:"at"`
	Reason string    `json:"reason"`
}

// restoreDatabase proposes to bring the app's PostgreSQL database back to
// a minute (E-534): a restore change from the base backup before it,
// replayed from the WAL archive to that minute. Its files stay as they are.
func (s *Server) restoreDatabase(w http.ResponseWriter, r *http.Request, c *Caller) error {
	app, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	title := titleOf(app)
	wholeBackup := Step{Text: "Restore a whole backup of the app.", Operation: "restoreApp"}
	refuse := func(code, msg, detail string, next ...Step) error {
		return &Error{Status: http.StatusConflict, Code: code, Msg: msg, Detail: detail, Next: next}
	}
	db := app.Spec.Needs.Database
	switch shared := app.Spec.Needs.SharedDatabase; {
	case app.Spec.Owner != "":
		return refuse("personal", fmt.Sprintf("%s is personal: the platform keeps no backups of it", title),
			"A personal app's data is its owner's, so nothing archives its database.")
	case app.Spec.CopyOf != nil:
		return refuse("copy", fmt.Sprintf("%s is a copy of %s and has no backups of its own", title, app.Spec.CopyOf.App),
			"A copy's database archives nowhere.", Step{Text: "Remove the copy and copy another backup of " + app.Spec.CopyOf.App + ".", Operation: "copyApp"})
	case shared != "":
		return refuse("shared-database", fmt.Sprintf("%s keeps its data in the shared database %s", title, shared),
			"Restoring it to a minute changes it for every app that uses it, so it is the shared database that goes back.",
			Step{Text: "Restore the shared database " + shared + " to the minute.", Operation: "restoreDatabase"})
	case db == nil:
		return refuse("no-database", title+" has no database", "Only a database goes back to a minute.", wholeBackup)
	case !app.Postgres():
		return refuse("no-point-in-time", fmt.Sprintf("The %s database of %s comes back only as a whole backup", engineName(db.Engine), title),
			"Only PostgreSQL keeps an archive of every change that a restore replays to a minute; MariaDB and MySQL are backed up as a dump.", wholeBackup)
	}
	var req databaseRestoreRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	now := s.now().UTC()
	// To the minute: the database as it was when that minute began.
	at := req.At.UTC().Truncate(time.Minute)
	switch {
	case req.At.IsZero():
		return errorf(http.StatusBadRequest, "The time is missing | The database goes back to a certain minute. | Choose one. | raw: at, RFC 3339")
	case at.After(now):
		return errorf(http.StatusBadRequest, "This moment has not come yet | %s lies ahead. | Pick one that has passed.", at.Format(cell.Stamp))
	}
	var backups cellv1.BackupList
	if err := s.Kube.List(r.Context(), &backups); err != nil {
		return err
	}
	base, spans := baseFor(app, backups.Items, at, now)
	if base == nil {
		reach := make([]string, len(spans))
		for i, sp := range spans {
			to := sp.To.Format(cell.Stamp)
			if sp.Now {
				to = "now"
			}
			reach[i] = sp.From.Format(cell.Stamp) + " to " + to
		}
		detail := "It reaches " + strings.Join(reach, ", and ") + ": a restore starts from a base backup in its archive and replays the changes after it."
		next := []Step{{Text: "Choose a minute inside that.", Operation: "listDatabases"}, wholeBackup}
		if len(spans) == 0 {
			detail = "It has no base backup in its archive yet: the first comes with the app's next backup, also after each restore."
			next = []Step{{Text: "Back the app up now; from then on its database goes back to any minute.", Operation: "createBackup"}, wholeBackup}
		}
		return refuse("outside-window", fmt.Sprintf("The database of %s cannot go back to %s", title, at.Format(cell.Stamp)), detail, next...)
	}
	reason := cmp.Or(req.Reason, fmt.Sprintf("Restore the database of %s to %s, from base backup %s. What was written to it after that minute is gone; its files stay as they are.",
		title, at.Format(cell.Stamp), base.Name))
	return s.record(r.Context(), c, w, cellv1.ChangeRequestSpec{App: app.Name, Action: "restore", Reason: reason, Risk: "high",
		Backup: base.Name, At: &metav1.Time{Time: at}})
}
