package api

import (
	"encoding/json"
	"net/http"
	"strings"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

type restoreRequest struct {
	Backup string `json:"backup"`
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

func (s *Server) restoreApp(w http.ResponseWriter, r *http.Request, c *Caller) error {
	app, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	if app.Spec.Owner != "" {
		return errorf(http.StatusConflict, "Personal apps get no backups | %s belongs to one person, who tries it alone. | Make it a company app if its data matters.", app.Name)
	}
	if app.Spec.CopyOf != nil {
		return errorf(http.StatusConflict, "A copy has no backups of its own | %s is a copy of %s, made to try things on. | To see another day, remove it and copy that backup.", app.Name, app.Spec.CopyOf.App)
	}
	var req restoreRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if req.Path != "" {
		return s.restoreFile(w, r, c, app, req)
	}
	// The change names the backup, so approvers see what comes back.
	if req.Backup == "" || req.Backup == "latest" {
		backups, err := s.backupsOf(r.Context(), app.Name)
		if err != nil {
			return err
		}
		for _, b := range backups {
			if b.Phase == string(cellv1.RunCompleted) {
				req.Backup = b.Name
				break
			}
		}
		if req.Backup == "" || req.Backup == "latest" {
			return errorf(http.StatusBadRequest, "There is no finished backup of %s here | So there is nothing to go back to. | Back it up first (createBackup)", app.Name)
		}
	}
	if req.Reason == "" {
		req.Reason = "restore backup " + req.Backup
	}
	return s.record(r.Context(), c, w, cellv1.ChangeRequestSpec{App: app.Name, Action: "restore", Reason: req.Reason, Risk: "high", Backup: req.Backup})
}

// restoreFile proposes to bring back one file of a backup next to the
// original (E-570), or what is missing in one folder (E-1032). Its name stays
// out of the reason, which every role reads.
func (s *Server) restoreFile(w http.ResponseWriter, r *http.Request, c *Caller, app *cellv1.App, req restoreRequest) error {
	if req.Backup == "" {
		return errorf(http.StatusBadRequest, "backup: name the backup the file comes back from (getBackupChanges lists its files)")
	}
	b, _, _, err := s.fileBackup(r.Context(), req.Backup)
	if err != nil {
		return err
	}
	if b.Spec.App != app.Name {
		return errorf(http.StatusBadRequest, "This backup belongs to another app | It holds %[2]s, not %[3]s. | Pick one from the list of %[3]s (listBackups) | raw: backup %[1]s", b.Name, b.Spec.App, app.Name)
	}
	if err := filePath(b, req.Path); err != nil {
		return err
	}
	if req.Reason == "" {
		req.Reason = "bring back one file of backup " + b.Name + " next to the original"
		if strings.HasSuffix(req.Path, "/") {
			req.Reason = "bring back what is missing in one folder, from backup " + b.Name
		}
	}
	return s.record(r.Context(), c, w, cellv1.ChangeRequestSpec{App: app.Name, Action: "restore", Reason: req.Reason, Risk: "low", Backup: b.Name, Path: req.Path})
}

// copyName is the name of an app's copy: one per app (E-318).
func copyName(app string) string { return app + "-copy" }

type copyRequest struct {
	Backup string `json:"backup"`
	Reason string `json:"reason"`
	// WhenRoom: where it does not fit it waits, as an install does (E-791).
	WhenRoom bool `json:"whenRoom"`
}

// copyApp proposes a copy of an app restored from one of its backups, at
// an address of its own next to it (E-318): an install change of app
// <name>-copy, for a person to approve, or an agent's to try a change on
// (E-460). The copy's spec is the original's
// without what only the original may hold (its extra hosts and ports, its
// MCP tools, a second copy, a public bucket). Only this sets copyOf.
func (s *Server) copyApp(w http.ResponseWriter, r *http.Request, c *Caller) error {
	app, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	switch {
	case app.Spec.IsAssistant():
		return errorf(http.StatusForbidden, "This belongs to one person alone | %s is %s's own assistant, and nobody gets a copy of it. | Ask them.", app.Name, app.Spec.Owner)
	case app.Spec.Owner != "":
		return errorf(http.StatusConflict, "Personal apps get no backups | %s belongs to one person, who tries it alone. | Make it a company app if its data matters.", app.Name)
	case app.Spec.CopyOf != nil:
		return errorf(http.StatusConflict, "This is a copy already | %s is there to try things on. | Copy the original, %s, instead.", app.Name, app.Spec.CopyOf.App)
	case app.Spec.Needs.SharedDatabase != "":
		return errorf(http.StatusConflict, "This app cannot be copied safely | %s works on the shared database %s, and a copy would change the real data. | Try it at a quiet time in the app itself.", app.Name, app.Spec.Needs.SharedDatabase)
	case !app.HasData():
		return errorf(http.StatusConflict, "There is nothing to bring back | %s keeps no data. | Install it again instead.", app.Name)
	}
	var req copyRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	name := copyName(app.Name)
	if !appName.MatchString(name) {
		return errorf(http.StatusBadRequest, "The name of %s is too long for a copy | The copy would be called %s, and 40 characters are the most. | Give the copy a shorter name.", app.Name, name)
	}
	// One copy per app: the next replaces it once a person removed it.
	if _, err := s.app(r.Context(), name); err == nil {
		return errorf(http.StatusConflict, "There is already a copy | It is called %s. | Remove it before you make another copy of %s.", name, app.Name)
	}
	if req.Backup == "" || req.Backup == "latest" {
		backups, err := s.backupsOf(r.Context(), app.Name)
		if err != nil {
			return err
		}
		req.Backup = ""
		for _, b := range backups {
			if b.Phase == string(cellv1.RunCompleted) {
				req.Backup = b.Name
				break
			}
		}
		if req.Backup == "" {
			return errorf(http.StatusBadRequest, "There is no finished backup of %s here | So there is nothing to go back to. | Back it up first (createBackup)", app.Name)
		}
	}
	spec := app.CopySpec(req.Backup, "-copy", "copy")
	spec.CopyOf.Trial = c.Role == RoleAgent
	if err := s.subdomainFree(r.Context(), name, spec.Access.Subdomains()...); err != nil {
		return err
	}
	if err := s.roomForInstall(r.Context(), name, &spec, req.WhenRoom); err != nil {
		return err
	}
	raw, err := json.Marshal(spec)
	if err != nil {
		return err
	}
	if req.Reason == "" {
		req.Reason = "restore backup " + req.Backup + " of " + app.Name + " as a copy"
	}
	return s.record(r.Context(), c, w, cellv1.ChangeRequestSpec{App: name, Action: "install", Reason: req.Reason, Risk: "low",
		Patch: &apiextensionsv1.JSON{Raw: raw}})
}
