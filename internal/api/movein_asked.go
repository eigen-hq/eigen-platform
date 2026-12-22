package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// A new cell that takes over from another one brings it in by itself
// (E-650): whoever installs it names the export (CELL_MOVE_IN), so nobody
// has to sign in, find it and press a button before the company can work.
// The people come first, so the first person is invited to the account
// their apps know; everyone else gets their invite once the apps are in.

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
		if at, err := time.Parse(time.RFC3339, m.Asked); err != nil || s.now().Sub(at) > inviteTries {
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
			_, err := s.beginMove(ctx, moveInRequest{Folder: folder}, &Caller{Username: byInstallation})
			return err
		}); err != nil {
			return err
		}
	}
	m.Folder, m.Started, m.Done = folder, m.Asked, false
	return nil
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
			inv, err := s.invite(ctx, name, inviteValid, true)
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
	if err := reach.tell(ctx, s, movedSubject(v), movedBody(v, len(m.Invited), byHand, reach.cfg)); err != nil {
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

func movedSubject(v *moveView) string {
	if len(movedGaps(v)) > 0 {
		return "Your cell has moved, but something is missing"
	}
	return "Your cell has moved, and everything is here"
}

func movedBody(v *moveView, invited int, byHand []string, cfg cell.Config) string {
	in := 0
	for _, a := range v.Apps {
		if a.What == "bring" && a.Phase == string(cellv1.RunSucceeded) {
			in++
		}
	}
	came := plural(int32(in), "app", "apps") + " came with their data"
	switch in {
	case 0:
		came = "no app came yet"
	case 1:
		came = "1 app came with its data"
	}
	l := cell.Letter{Say: []string{fmt.Sprintf("Everything from your old cell %s is here: %s.", v.Run.From, came)},
		See: "See how the move went", Link: "https://" + cfg.Host("console") + "/backups", Domain: cfg.Domain}
	if gaps := movedGaps(v); len(gaps) > 0 {
		l.Say = []string{fmt.Sprintf("Your old cell %s has moved here, but not all of it: %s. This is missing:", v.Run.From, came),
			"- " + strings.Join(gaps, "\n- "),
			"It is not lost: your export still holds it. Open Backups, then Move or bring a cell here. It shows what to do for each."}
	}
	if invited > 0 {
		l.Say = append(l.Say, fmt.Sprintf("%s got an invite by mail to set a new password.", plural(int32(invited), "person", "people")))
	}
	if len(byHand) > 0 {
		l.Say = append(l.Say, fmt.Sprintf("These people get no mail before they first sign in: %s. Under Backups, Move or bring a cell here, press Send the invites and hand each of them their one-time password.", strings.Join(byHand, ", ")))
	}
	l.Say = append(l.Say, "Please keep the old cell until you have looked around here.")
	return l.Text()
}
