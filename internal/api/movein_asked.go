package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// A new cell that takes over from another one brings it in by itself
// (E-650): whoever installs it names the export (CELL_MOVE_IN), so nobody
// has to sign in, find it and press a button before the company can work.
// The people come first, so the first person is invited to the account
// their apps know; everyone else gets their invite once the apps are in.

// lostAppsTries is how long a new cell looks for the lost one's apps by
// itself: a first look into large backups takes half an hour, and the place
// they are in may answer late. After that an admin brings them in.
const lostAppsTries = 24 * time.Hour

// byInstallation is who decided a move the installation asked for.
const byInstallation = "the installation"

// askedMove begins the move the installer asked for, tells it when the
// people are here, and invites them once the apps ended.
func (s *Server) askedMove(ctx context.Context) error {
	cm, err := s.systemConfig(ctx, cell.AskedMoveConfig)
	if err != nil || cm == nil {
		return err
	}
	m, err := cell.ReadAskedMove(cm.Data)
	if err != nil {
		return err
	}
	was := m.Status()
	if m.Asked != m.Started {
		tries := inviteTries
		if m.Export == cell.MovedInBackups {
			tries = lostAppsTries
		}
		if at, err := time.Parse(time.RFC3339, m.Asked); err != nil || s.now().Sub(at) > tries {
			return err
		}
		err = s.beginAskedMove(ctx, &m)
	} else if !m.Done {
		err = s.followAskedMove(ctx, &m)
	} else {
		return nil
	}
	if m.Error = ""; err != nil {
		m.Error = err.Error()
	}
	now := m.Status()
	for k, v := range now {
		if was[k] == v {
			delete(now, k)
		}
	}
	if len(now) == 0 {
		return err
	}
	return errors.Join(err, s.patchConfig(ctx, cell.AskedMoveConfig, now))
}

func (s *Server) beginAskedMove(ctx context.Context, m *cell.AskedMove) error {
	folder := m.Export
	if folder == cell.MovedInBackups {
		// A lost cell (E-905): its people came back with the install, so
		// nobody has to wait for the apps.
		m.People = m.Asked
		if ready, err := s.lostAppsKnown(ctx, m.Asked); err != nil || !ready {
			return err
		}
		if f, err := s.foundBackups(ctx); err != nil {
			return err
		} else if len(f.Apps) == 0 {
			m.Folder, m.Started, m.Done = folder, m.Asked, true
			return nil
		}
	}
	if folder == cell.NewestExport {
		var err error
		if folder, err = s.newestExport(ctx); err != nil {
			return err
		}
	}
	// The one it asked for runs already: the API stopped before it noted so,
	// or the installer ran again in the middle.
	last, err := s.lastMove(ctx)
	if err != nil {
		return err
	}
	if last == nil || last.Run.Folder != folder || last.Run.Phase == string(cellv1.RunFailed) {
		if err := s.asOperator(ctx, "startMoveIn", "export/"+folder, "asked for by the installation", func() error {
			// The old cell's backup key, where the installer was given it (E-1669).
			var given corev1.Secret
			if err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.SealSecret}, &given); client.IgnoreNotFound(err) != nil {
				return err
			}
			req := moveInRequest{Folder: folder, Key: string(given.Data[cell.SealGivenKey])}
			if folder == cell.MovedInBackups {
				req = moveInRequest{Backups: true}
			}
			_, err := s.beginMove(ctx, req, &Caller{Username: byInstallation})
			var refused *Error
			if errors.As(err, &refused) && refused.Code == wrongBackupKey {
				// Nobody is there to type it again: everything else moves, and the
				// assistants wait for the right one in the console.
				req.Key = ""
				if err := s.upsertSecret(ctx, cell.SystemNamespace, cell.SealSecret, map[string][]byte{cell.SealGivenKey: nil}); err != nil {
					return err
				}
				_, err = s.beginMove(ctx, req, &Caller{Username: byInstallation})
			}
			return err
		}); err != nil {
			return err
		}
	}
	m.Folder, m.Started, m.Done = folder, m.Asked, false
	return nil
}

// lostAppsKnown tells whether the operator has looked into the backups of
// the lost cell. A look that failed is asked for again: a new cell reaches
// the place of the backups only once everything stands.
func (s *Server) lostAppsKnown(ctx context.Context, asked string) (bool, error) {
	f, err := s.foundBackups(ctx)
	if err != nil || f.Checked.IsZero() || f.Looking {
		return false, err
	}
	if f.Error == "" {
		return s.programsKnown(ctx, f, asked)
	}
	return false, s.patchConfig(ctx, cell.FoundBackupsMap, map[string]string{cell.FoundRequestedKey: s.now().UTC().Format(time.RFC3339Nano)})
}

// programsWait is how long a move waits for the programs to come over, and
// programsRetry for one whose copy failed: time for a second try. Then the
// other apps come without it, and the plan names it.
const (
	programsWait  = time.Hour
	programsRetry = 15 * time.Minute
)

// programsKnown tells whether the programs of the lost cell's own apps are
// here, or are nowhere (E-1863): without them these apps would stay out. A
// copy that failed is tried again by the operator.
func (s *Server) programsKnown(ctx context.Context, f *cell.FoundBackups, asked string) (bool, error) {
	var waited time.Duration
	if at, err := time.Parse(time.RFC3339, asked); err == nil {
		waited = s.now().Sub(at)
	}
	if waited > programsWait {
		return true, nil
	}
	cm, err := s.systemConfig(ctx, cell.ProgramsMap)
	if err != nil {
		return false, err
	}
	for _, a := range f.Apps {
		app, _ := s.foundManifest(a)
		if app == nil || app.Spec.OwnTrial() || app.Spec.CopyOf != nil || len(cell.Programs(app)) == 0 {
			continue
		}
		if cm == nil {
			return false, nil
		}
		if p, looked := cell.ReadProgram(cm.Data, app); !looked || !p.Kept && !p.Missing && waited < programsRetry {
			return false, nil
		}
	}
	return true, nil
}

// newestExport is the folder of this domain's newest complete export. An
// old one is refused: what people did since would be missing, and nobody is
// there to notice.
func (s *Server) newestExport(ctx context.Context) (string, error) {
	found, _, err := s.foundExports(ctx, nil)
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(found, func(e foundExport) bool { return strings.EqualFold(e.Cell, s.Domain) })
	if i < 0 {
		return "", errorf(http.StatusNotFound, "There is no export to bring in | The place for backups holds none of %s that was finished. | Make the final export on the old cell first.", s.Domain)
	}
	if e := found[i]; s.now().Sub(e.Completed) > freshExport {
		return "", errorf(http.StatusConflict, "The newest export is old | The last one of %s is from %s, and what people did since would be missing. | Make the final export on the old cell first. To bring in the old one anyway, name its folder: %s.", s.Domain, e.Completed.UTC().Format(cell.Stamp), e.Folder)
	}
	return found[i].Folder, nil
}

func (s *Server) followAskedMove(ctx context.Context, m *cell.AskedMove) error {
	v, err := s.moveView(ctx)
	if err != nil {
		return err
	}
	if v.Run == nil || v.Run.Folder != m.Folder {
		m.Done = true // an admin brought in another one since, and invites
		return nil
	}
	if i := slices.IndexFunc(v.Run.Steps, func(st moveStep) bool { return st.Name == "people" }); i >= 0 {
		switch st := v.Run.Steps[i]; {
		case st.open():
		case st.Phase == string(cellv1.RunFailed) && st.Done == 0:
			// Without their accounts nobody is invited: a new one would not
			// be the one the apps know. The installer says why, and its next
			// run asks again. Single people who did not come stop nobody:
			// the admins' mail names them.
			m.Done = true
			return fmt.Errorf("the people did not come in: %s", st.Message)
		default:
			m.People = m.Started
		}
	}
	if v.Run.Ended == nil || slices.ContainsFunc(v.Apps, func(a moveApp) bool {
		// One without a change was never asked for: its step says why.
		return a.What == "bring" && a.Change != "" && a.Phase != string(cellv1.RunSucceeded) && a.Phase != string(cellv1.RunFailed)
	}) {
		return nil
	}
	if slices.ContainsFunc(v.Run.Steps, moveStep.open) {
		return nil // the mailboxes, which come beside the apps
	}
	return s.endAskedMove(ctx, m, v)
}

// endAskedMove invites everyone the move brought in whom a mail reaches,
// and tells the admins how it went and who needs a password from them.
func (s *Server) endAskedMove(ctx context.Context, m *cell.AskedMove, v *moveView) error {
	reach, err := s.adminReach(ctx)
	if err != nil {
		return err
	}
	o, err := s.ownMail(ctx)
	if err != nil {
		return err
	}
	first := ""
	if cm, err := s.systemConfig(ctx, cell.FirstAdminConfig); err != nil {
		return err
	} else if cm != nil {
		first = cm.Data["username"]
	}
	var byHand []string
	for _, name := range v.Waiting {
		if name == first || m.Has(name) {
			continue
		}
		i := slices.IndexFunc(reach.users, func(u keycloak.User) bool { return u.Username == name })
		if i < 0 {
			continue // removed since
		}
		_, d, _ := strings.Cut(reach.users[i].Email, "@")
		// Nobody is here to read a one-time password: whom no mail reaches
		// stays on the admins' list.
		if d == "" || reach.mail == nil || o != nil && strings.EqualFold(d, o.domain) {
			byHand = append(byHand, name)
			continue
		}
		if err := s.asOperator(ctx, "inviteUser", "user/"+name, "came with the move", func() error {
			inv, err := s.invite(ctx, name, inviteValid)
			if err == nil && !inv.Mailed {
				err = errors.New("no mail reaches them")
			}
			return err
		}); err != nil {
			s.log().Warn("the invite after the move", "person", name, "error", err)
			byHand = append(byHand, name)
			continue
		}
		// Noted one by one: a restart in between invites nobody twice.
		m.Invited = append(m.Invited, name)
		if err := s.patchConfig(ctx, cell.AskedMoveConfig, map[string]string{"invited": m.Status()["invited"]}); err != nil {
			return err
		}
	}
	if err := reach.tell(ctx, s, "", movedLetter(v, len(m.Invited), byHand, reach.cfg).Alike()); err != nil {
		s.log().Warn("the admins did not hear how the move went", "error", err)
	}
	m.Done = true
	return nil
}

// movedGaps are what did not come, each a line.
func movedGaps(v *moveView) []string {
	var out []string
	for _, st := range v.Run.Steps {
		if st.Phase == string(cellv1.RunFailed) {
			out = append(out, strings.ToUpper(st.Name[:1])+st.Name[1:]+": "+st.Message)
		}
	}
	for _, a := range v.Apps {
		if a.What == "skip" {
			out = append(out, a.Title+": "+a.Why)
		} else if a.What == "bring" && a.Phase != string(cellv1.RunSucceeded) && a.Change != "" {
			out = append(out, a.Title+": "+a.Message)
		}
	}
	return out
}

// movedOtherwise are the apps that came, but not quite as they were.
func movedOtherwise(v *moveView) []string {
	var out []string
	for _, a := range v.Apps {
		if a.What == "bring" && a.Why != "" {
			out = append(out, a.Title+": "+a.Why)
		}
	}
	return out
}

func movedSubject(v *moveView) string {
	if v.Run.Folder == cell.MovedInBackups {
		if len(movedGaps(v)) > 0 {
			return "Your cell is back, but something is missing"
		}
		return "Your cell is back, with everything from its backups"
	}
	if len(movedGaps(v)) > 0 {
		return "Your cell has moved, but something is missing"
	}
	return "Your cell has moved, and everything is here"
}

func movedLetter(v *moveView, invited int, byHand []string, cfg cell.Config) cell.Letter {
	in := 0
	for _, a := range v.Apps {
		if a.What == "bring" && a.Phase == string(cellv1.RunSucceeded) {
			in++
		}
	}
	came := plural(int32(in), "app", "apps") + " with their data"
	switch in {
	case 0:
		came = "none yet"
	case 1:
		came = "1 app with its data"
	}
	l := cell.Letter{Subject: movedSubject(v), Feels: cell.Glad, Facts: []cell.Fact{{Name: "From", Is: v.Run.From}, {Name: "Here now", Is: came}},
		See: "See how the move went", Link: "https://" + cfg.Host("console") + "/backups", Domain: cfg.Domain}
	if gaps := movedGaps(v); len(gaps) > 0 {
		l.Feels = cell.Asks
		l.Say = []string{"This is missing:", "- " + strings.Join(gaps, "\n- "),
			"It is not lost: your export still holds it. What to do for each is under Backups, Restore something, Everything, Move or bring a cell here."}
	}
	if v.Run.Folder == cell.MovedInBackups {
		l.Say = []string{fmt.Sprintf("Your cell %s runs again on its new server. Everyone signs in as before.", cfg.Domain)}
		l.Facts = []cell.Fact{{Name: "Here now", Is: came}, {Name: "As of", Is: "their last backup"}}
		if gaps := movedGaps(v); len(gaps) > 0 {
			l.Say = append(l.Say, "This did not come back by itself:", "- "+strings.Join(gaps, "\n- "),
				"Its backups are still there. Backups shows what to do for each.")
		}
		if other := movedOtherwise(v); len(other) > 0 {
			l.Say = append(l.Say, "This is different from before:", "- "+strings.Join(other, "\n- "))
		}
		if len(movedGaps(v)) == 0 {
			l.More = append(l.More, "Do you still have the old server? Look around here first. Then you can cancel it at your provider.")
		}
		l.More = append(l.More, "The emergency sheet you used names the old server. Get a new one under Backups and keep it where the old one was.")
		return l
	}
	if invited > 0 {
		l.Facts = append(l.Facts, cell.Fact{Name: "Invited by mail", Is: plural(int32(invited), "person", "people")})
	}
	if len(byHand) > 0 {
		l.Say = append(l.Say, fmt.Sprintf("These people get no mail before they first sign in: %s. Under Backups, Restore something, Everything, Move or bring a cell here, press Send the invites and hand each of them their one-time password.", strings.Join(byHand, ", ")))
	}
	l.More = append(l.More, "Keep the old cell until you have looked around here.")
	return l
}
