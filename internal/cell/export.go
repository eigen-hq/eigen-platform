package cell

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// ExportFormat is the version of export.json and the layout around it
// (E-507). A cell reads only an export of a format it knows. Format 2
// holds each app's keys (E-521).
const ExportFormat = 2

// Exported tells whether an export takes app in: the company's apps, not
// a person's own (E-189), a copy or a restore test's copy (E-318).
func Exported(app *cellv1.App) bool {
	return app.Spec.Owner == "" && app.Spec.CopyOf == nil && app.DeletionTimestamp.IsZero()
}

// ExportIndex is export.json, the last file an export writes: what it
// holds, and that it is complete. Programs read it; people read README.md.
type ExportIndex struct {
	Format int `json:"format"`
	// Cell is the domain of the cell it came from.
	Cell      string               `json:"cell"`
	Folder    string               `json:"folder"`
	Started   time.Time            `json:"started"`
	Completed time.Time            `json:"completed"`
	By        string               `json:"by,omitempty"`
	Complete  bool                 `json:"complete"`
	Apps      []cellv1.ExportedApp `json:"apps"`
	Parts     []cellv1.ExportPart  `json:"parts"`
	Left      []cellv1.ExportLeft  `json:"left"`
}

// ExportMailbox is one mailbox of an export, in mail/mailboxes.json: its
// person and folders.
type ExportMailbox struct {
	Username string             `json:"username"`
	Folders  []ExportMailFolder `json:"folders"`
	Messages int64              `json:"messages"`
	Bytes    int64              `json:"bytes"`
}

// ExportMailFolder is one mail folder, an mbox file under mail/<username>/.
type ExportMailFolder struct {
	// Name is the folder's path as the mail server shows it, its levels
	// joined by "/".
	Name string `json:"name"`
	// File is its mbox under mail/<username>/.
	File string `json:"file"`
	// Role is the folder's role (inbox, sent, drafts, trash, junk,
	// archive), which a new mail server gives a folder of its own name.
	Role     string `json:"role,omitempty"`
	Messages int64  `json:"messages"`
	Bytes    int64  `json:"bytes"`
}

// App is the app's part of the export, if it has one.
func (x *ExportIndex) App(name string) *cellv1.ExportedApp {
	for i := range x.Apps {
		if x.Apps[i].Name == name {
			return &x.Apps[i]
		}
	}
	return nil
}

// Check refuses an index the cell cannot bring in.
func (x *ExportIndex) Check() error {
	switch {
	case x.Format < ExportFormat:
		return fmt.Errorf("it was made by an older cell (export.json has format %d, this cell reads %d): make a new export there", x.Format, ExportFormat)
	case x.Format > ExportFormat:
		return fmt.Errorf("it was made by a newer cell (export.json has format %d, this cell reads %d): update this cell first", x.Format, ExportFormat)
	case !x.Complete:
		return fmt.Errorf("the export did not complete")
	}
	return nil
}

var exportFolder = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{0,120}$`)

// ExportFolder is the folder of an export the cell of domain starts at
// t: the domain and the UTC time, so a person sees whose and when.
func ExportFolder(domain string, t time.Time) string {
	d := strings.Trim(strings.ToLower(domain), ".")
	if len(d) > 90 {
		d = d[:90]
	}
	return d + "-" + t.UTC().Format("2006-01-02-150405")
}

// ValidExportFolder tells whether f can name an export folder.
func ValidExportFolder(f string) bool {
	return exportFolder.MatchString(f) && !strings.Contains(f, "..")
}
