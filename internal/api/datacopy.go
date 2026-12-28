package api

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"time"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/api/resource"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// A person's own app works on a copy of company data (E-493): its owner
// picks a company database, an admin reads whose app gets which data and
// says yes, and the operator recovers the newest backup into the app's own
// database. Never the live database, never a login to it.

type dataSource struct {
	App   string `json:"app"`
	Title string `json:"title"`
	// Backup is the newest completed backup with the database, the one
	// the copy comes from.
	Backup string    `json:"backup"`
	At     time.Time `json:"at"`
	// Size is the room the copy takes, the source database's.
	Size string `json:"size"`
	// Fits is false when no machine's disks have that room left.
	Fits bool `json:"fits"`
}

// dataSources are the company databases with a backup an own app can copy.
func (s *Server) dataSources(r *http.Request) ([]dataSource, error) {
	var apps cellv1.AppList
	if err := s.Kube.List(r.Context(), &apps); err != nil {
		return nil, err
	}
	backups, err := s.backupsWhere(r.Context(), func(b *cellv1.Backup) bool {
		return b.Status.Phase == cellv1.RunCompleted && b.Status.Database != nil
	})
	if err != nil {
		return nil, err
	}
	disks, longhorn := s.disks(r.Context())
	most := int64(0)
	for _, d := range disks {
		most = max(most, d.Room())
	}
	out := []dataSource{}
	for _, a := range apps.Items {
		// Company data only: a person's assistant is backed up too (E-503).
		if !a.Backed() || a.Spec.Owner != "" || !a.Postgres() || !a.DeletionTimestamp.IsZero() {
			continue
		}
		i := slices.IndexFunc(backups, func(b backupView) bool { return b.App == a.Name })
		if i < 0 {
			continue
		}
		room := a.Spec.Needs.Database.Room()
		out = append(out, dataSource{App: a.Name, Title: cmp.Or(a.Spec.Title, a.Name), Backup: backups[i].Name, At: backups[i].CreatedAt,
			Size: room.String(), Fits: !longhorn || len(disks) == 0 || room.Value() <= most})
	}
	return out, nil
}

// listDataSources answers the owner of an own app what it can work on.
func (s *Server) listDataSources(w http.ResponseWriter, r *http.Request, c *Caller) error {
	app, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	if app.Spec.Owner == "" || app.Spec.Owner != c.Username && c.Role != RoleAdmin {
		return errorf(http.StatusForbidden, "This is not your own app | %s belongs to someone else or to everyone. | See yours under Your own apps.", app.Name)
	}
	out, err := s.dataSources(r)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// askDataCopy proposes the copy as a change of the app, which waits for an
// admin: it reads what belongs to the company (ForAdmin).
func (s *Server) askDataCopy(w http.ResponseWriter, r *http.Request, c *Caller) error {
	app, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	var req struct {
		From string `json:"from"`
	}
	switch db := app.Spec.Needs.Database; {
	case app.Spec.Owner == "" || app.Spec.Owner != c.Username:
		return errorf(http.StatusForbidden, "This is not your own app | %s belongs to someone else, and only they ask for company data in it. | Ask them.", app.Name)
	case db != nil && db.Engine != "postgres":
		return errorf(http.StatusConflict, "Company data cannot come into this app | %s keeps its data in %s, and the copy comes for PostgreSQL. | Use an app or a version that works with PostgreSQL.", app.Name, db.Engine)
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	sources, err := s.dataSources(r)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(sources, func(d dataSource) bool { return d.App == req.From })
	if i < 0 {
		return errorf(http.StatusBadRequest, "This database cannot be copied | It has no backup yet, or it was removed. | Choose another one, or back it up first. | raw: %q", req.From)
	}
	src := sources[i]
	if !src.Fits {
		return errorf(http.StatusConflict, "There is no room for a full copy | A copy of %s takes %s, more than any machine has left. | Free some room, or add a disk (listNodes)", src.Title, src.Size)
	}
	db := cellv1.Database{Engine: "postgres", Size: resource.MustParse(src.Size), CopyOf: &cellv1.DataCopy{App: src.App, Backup: src.Backup}}
	if cur := app.Spec.Needs.Database; cur != nil {
		db.Memory = cur.Memory
		if room := cur.Room(); room.Cmp(db.Size) > 0 {
			db.Size = room
		}
	}
	needs := map[string]any{"database": db}
	closes := ""
	if app.Spec.Internet() {
		// An own app has the internet from the start (E-1670); with company
		// data in it that is a decision of its own.
		needs["internet"] = false
		closes = " The internet closes for it, until its owner opens it again."
	}
	if len(app.Spec.Needs.Models) > 0 {
		closes += " It uses the AI models, which then read the copy too."
	}
	patch, err := json.Marshal(map[string]any{"needs": needs})
	if err != nil {
		return err
	}
	reason := fmt.Sprintf("Put a copy of the data of %s, from its backup of %s (%s), into %s, the own app of %s. Only %s opens it; it replaces what its database holds now, and goes when the app goes.",
		src.Title, src.At.UTC().Format("2006-01-02 15:04 UTC"), src.Size, app.Name, app.Spec.Owner, app.Spec.Owner) + closes
	return s.record(r.Context(), c, w, cellv1.ChangeRequestSpec{App: app.Name, Action: "update", Reason: reason, Risk: "medium",
		Patch: &apiextensionsv1.JSON{Raw: patch}})
}
