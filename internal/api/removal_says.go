package api

import (
	"context"
	"net/http"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// removalView is what a removal takes and what it leaves, in the platform's
// words (E-796): who says yes to deleting for good reads it from here,
// whatever the agent or person who asked for it wrote.
type removalView struct {
	Says string `json:"says" said:"platform"`
	// LastBackup is when the newest completed backup was done, which stays.
	LastBackup *time.Time `json:"lastBackup,omitempty"`
}

// removalOf says it for cr, a removal that has not ended, of app as it is
// now (nil once it is gone), by the change controller's rules; newest is
// the app's newest completed backup, title what the app is called (toldApart).
func removalOf(cr *cellv1.ChangeRequest, app *cellv1.App, title string, newest *time.Time) *removalView {
	if cr.Spec.Action != "remove" || cr.Status.Phase.Ended() {
		return nil
	}
	v := &removalView{LastBackup: newest}
	const lost = "No backup holds it, so nothing restores it."
	if app == nil {
		v.Says = "The data " + cr.Spec.App + " left in the cell is deleted for good. "
		if newest == nil {
			v.Says += lost
		} else {
			v.Says += "No new backup is made first. The backups it has stay."
		}
		return v
	}
	if app.Spec.CopyOf != nil {
		v.Says, v.LastBackup = title+" is a copy. It goes with everything in it; the original and its backups stay.", nil
		return v
	}
	if !app.HasData() {
		v.Says = title + " goes. It keeps no data the cell knows of."
		return v
	}
	n := app.Spec.Needs
	var holds []string
	if n.Database != nil {
		holds = append(holds, "its database")
	}
	if len(n.Volumes) > 0 || n.Bucket {
		holds = append(holds, "its files")
	}
	stay := " stay"
	if app.Spec.Source.Helm != nil || len(holds) == 0 {
		holds = []string{"all its data"}
	}
	if holds[0] != "its files" && len(holds) == 1 {
		stay = " stays"
	}
	// A personal app takes its data along whatever was asked (E-189).
	goes := cr.Spec.DeleteData || app.Spec.Owner != ""
	if goes {
		v.Says = cell.AndList(append([]string{title}, holds...)) + " are deleted from the cell for good. "
	} else {
		v.Says = title + " goes; " + cell.AndList(holds) + stay + " in the cell for when you install it again. "
	}
	switch {
	case app.Backed() && !app.Spec.Paused:
		v.Says += "Right before, the platform makes one more backup, and removes nothing if that fails. The backups stay."
	case newest != nil:
		v.Says += "No new backup is made first. The backups it has stay."
	case goes:
		v.Says += lost
	default:
		v.Says += "No backup holds it."
	}
	return v
}

// removal is removalOf for c, with what it needs from the cell.
func (s *Server) removal(ctx context.Context, c *Caller, cr *cellv1.ChangeRequest, app *cellv1.App) (*removalView, error) {
	if cr.Spec.Action != "remove" || cr.Status.Phase.Ended() {
		return nil, nil
	}
	newest, err := s.newestBackups(ctx)
	if err != nil {
		return nil, err
	}
	title := ""
	if app != nil {
		if title, err = s.toldApart(ctx, c, app); err != nil {
			return nil, err
		}
	}
	return removalOf(cr, app, title, newest[cr.Spec.App]), nil
}

// appRemoval is what removing an app would do, said before anybody does it.
type appRemoval struct {
	Says string `json:"says" said:"platform"`
	// DeletesData: data of the app is gone for good afterwards, also where
	// nobody asked for that.
	DeletesData bool `json:"deletesData"`
}

// getAppRemoval answers for the same call as removeApp what it would do, so
// that whoever asks a person, or runs unattended, knows it beforehand.
func (s *Server) getAppRemoval(w http.ResponseWriter, r *http.Request, c *Caller) error {
	app, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	asked := r.URL.Query().Get("deleteData") == "true"
	v, err := s.removal(r.Context(), c, &cellv1.ChangeRequest{Spec: cellv1.ChangeRequestSpec{App: app.Name, Action: "remove", DeleteData: asked}}, app)
	if err != nil {
		return err
	}
	goes := asked || app.Spec.Owner != "" || app.Spec.CopyOf != nil
	writeJSON(w, http.StatusOK, appRemoval{Says: v.Says, DeletesData: goes && app.HasData()})
	return nil
}

// line is the removal as text, with the last backup's time.
func (v *removalView) line() string {
	if v.LastBackup == nil {
		return v.Says
	}
	return v.Says + " The last one is of " + v.LastBackup.Format(cell.Stamp) + "."
}
