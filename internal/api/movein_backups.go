package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/format"
)

// A lost cell's backups (E-522): the operator lists the apps whose backups
// lie in this cell's folder of the backup target and that do not run here;
// an admin brings them all back with one move, each from its newest backup
// that holds its keys.

// moveName says what a move brings in: an export's folder, or the backups.
func moveName(folder string) string {
	if folder == cell.MovedInBackups {
		return "a lost cell's backups"
	}
	return "export " + folder
}

// foundBackups reads what the operator found.
func (s *Server) foundBackups(ctx context.Context) (*cell.FoundBackups, error) {
	var cm corev1.ConfigMap
	err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.FoundBackupsMap}, &cm)
	f := &cell.FoundBackups{Apps: []cell.FoundApp{}}
	if err != nil {
		return f, client.IgnoreNotFound(err)
	}
	if raw := cm.Data[cell.FoundKey]; raw != "" {
		if err := json.Unmarshal([]byte(raw), f); err != nil {
			return nil, fmt.Errorf("%s: %w", cell.FoundBackupsMap, err)
		}
	}
	// An app brought back since the last look runs here again: it is not
	// lost any more.
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return nil, err
	}
	f.Apps = slices.DeleteFunc(f.Apps, func(a cell.FoundApp) bool {
		return slices.ContainsFunc(apps.Items, func(x cellv1.App) bool { return x.Name == a.Name })
	})
	if f.Apps == nil {
		f.Apps = []cell.FoundApp{}
	}
	if req, err := time.Parse(time.RFC3339Nano, cm.Data[cell.FoundRequestedKey]); err == nil && req.After(f.Checked) {
		f.Looking = true
	}
	return f, nil
}

type foundBackupsView struct {
	// Checked is when the cell last looked, nil before its first look.
	Checked *time.Time `json:"checked,omitempty"`
	Looking bool       `json:"looking"`
	Error   string     `json:"error,omitempty" said:"platform"`
	Apps    []foundApp `json:"apps"`
	// Newest is the newest backup of all, Bytes what the newest backup of
	// each app comes to.
	Newest *time.Time `json:"newest,omitempty"`
	Bytes  int64      `json:"bytes"`
}

type foundApp struct {
	Name    string             `json:"name"`
	Title   string             `json:"title"`
	Backups []cell.FoundBackup `json:"backups"`
	Error   string             `json:"error,omitempty" said:"platform"`
}

func (s *Server) listFoundBackups(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	f, err := s.foundBackups(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, viewFound(f))
	return nil
}

func viewFound(f *cell.FoundBackups) foundBackupsView {
	v := foundBackupsView{Looking: f.Looking, Error: f.Error, Apps: []foundApp{}}
	if !f.Checked.IsZero() {
		v.Checked = &f.Checked
	}
	for _, a := range f.Apps {
		v.Apps = append(v.Apps, foundApp{Name: a.Name, Title: cmp.Or(a.Title, a.Name), Backups: a.Backups, Error: a.Error})
		if len(a.Backups) > 0 {
			b := a.Backups[0]
			v.Bytes += b.Bytes
			if v.Newest == nil || b.At.After(*v.Newest) {
				at := b.At
				v.Newest = &at
			}
		}
	}
	return v
}

// lookForBackups asks the operator to look again now.
func (s *Server) lookForBackups(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ctx := r.Context()
	if err := s.patchConfig(ctx, cell.FoundBackupsMap, map[string]string{cell.FoundRequestedKey: s.now().UTC().Format(time.RFC3339Nano)}); err != nil {
		if client.IgnoreNotFound(err) == nil {
			return errorf(http.StatusConflict, "The cell is still getting ready | It has not looked for backups yet. | Try again in a minute.")
		}
		return err
	}
	f, err := s.foundBackups(ctx)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusAccepted, viewFound(f))
	return nil
}

// readBackupSource is a move's source from the backups the operator found:
// each app with its newest backup that holds its keys, installed from the
// manifest its newest backup holds.
func (s *Server) readBackupSource(ctx context.Context) (*moveSource, error) {
	f, err := s.foundBackups(ctx)
	if err != nil {
		return nil, err
	}
	if len(f.Apps) == 0 {
		return nil, errorf(http.StatusNotFound, "There is nothing to restore | Every app with a backup in this place runs here already. | Nothing to do here.")
	}
	settings := false
	if cm, err := s.systemConfig(ctx, cell.SettingsBackup); err != nil {
		return nil, err
	} else if cm != nil {
		from := cm.Data[cell.SettingsFrom]
		settings = from != "" && from != cell.SettingsNone && cm.Data[cell.SettingsMissing] == ""
	}
	x := &cell.ExportIndex{Format: format.Current, Folder: cell.MovedInBackups, Complete: true, Left: backupsLeft(f.People, settings)}
	src := &moveSource{folder: cell.MovedInBackups, index: x, apps: map[string]*cellv1.App{}, backups: map[string]string{}}
	for _, a := range f.Apps {
		e := cellv1.ExportedApp{Name: a.Name, Title: cmp.Or(a.Title, a.Name), Phase: cellv1.RunCompleted}
		var b *cell.FoundBackup
		for i := range a.Backups {
			if a.Backups[i].Keys {
				b = &a.Backups[i]
				break
			}
		}
		app, why := s.foundManifest(a)
		switch {
		case a.Error != "":
			e.Phase, e.Message = cellv1.RunFailed, a.Error
		case b == nil:
			e.Phase, e.Message = cellv1.RunFailed, "none of its backups holds its keys: they were made before backups did, so only the lost cell could open them"
		case app == nil:
			e.Phase, e.Message = cellv1.RunFailed, why
		case app.Spec.Owner != "":
			e.Phase, e.Message = cellv1.RunFailed, "it is "+app.Spec.Owner+"'s own app: they install it again themselves"
		case app.Spec.CopyOf != nil:
			e.Phase, e.Message = cellv1.RunFailed, "it is a copy of "+app.Spec.CopyOf.App+": restore the original instead"
		}
		if b != nil {
			e.Bytes = b.Bytes
			src.backups[a.Name] = b.Name
			if x.Completed.Before(b.At) {
				x.Completed = b.At
			}
		}
		if app == nil {
			app = &cellv1.App{}
		}
		x.Apps = append(x.Apps, e)
		src.apps[a.Name] = app
	}
	return src, nil
}

// foundManifest is the app as its newest backup holds it; why says why
// there is none. No catalog entry stands in for a missing one: the
// manifest is what says whose app it was.
func (s *Server) foundManifest(a cell.FoundApp) (*cellv1.App, string) {
	if a.Manifest != "" {
		app, err := format.App([]byte(a.Manifest))
		if err == nil && app.Name == a.Name {
			return app, ""
		}
		if errors.As(err, new(format.Newer)) {
			return nil, err.Error()
		}
	}
	return nil, "its backups do not say how it was installed: install it again under the same name, then restore its backup on its page"
}

// backupsLeft is what app backups do not hold, with what to do. A cell that
// started with the lost one's accounts has the people and the knowledge
// (E-871), and the settings where the lost cell left a copy of them (E-872).
func backupsLeft(people, settings bool) []cellv1.ExportLeft {
	const install = "they come back only while a cell is installed, and this one was installed without this backup target or found "
	left := []cellv1.ExportLeft{}
	if !people {
		left = append(left, cellv1.ExportLeft{What: "People and groups", Why: install + "no accounts in it",
			Todo: "Install this cell once more and name the backup target and the backup key right away: everyone then signs in as before. If the lost cell made an export into this target, you can bring that in instead. Otherwise add the people under Team: each app sees them as new, and an admin of the app gives them their old data"})
	}
	switch {
	case !people:
		// With the people the mailboxes come back by themselves (E-1861).
		left = append(left, cellv1.ExportLeft{What: "The mailboxes", Why: "their nightly copy is not an app's backup",
			Todo: "On a cell with its own mail server, restore a copy on the Mail page, under Mail backup"})
		left = append(left, cellv1.ExportLeft{What: "The knowledge and the cell's settings", Why: "they come back with the people, or with an export",
			Todo: "Share the knowledge again and set backups, updates and sign-in rules under their pages"})
	case !settings:
		left = append(left, cellv1.ExportLeft{What: "The cell's settings", Why: "this target holds no copy of them that this cell could take back whole",
			Todo: "Look through Agents, Mail and Settings, and set again what is missing there"})
	}
	return append(left, cellv1.ExportLeft{What: "DNS records", Why: "they point at the lost cell's address",
		Todo: "Point them at this cell: each app's page shows its records"})
}
