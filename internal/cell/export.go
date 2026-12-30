package cell

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/format"
)

// Exported tells whether an export takes app in: the company's apps and
// people's assistants, sealed (E-1669), not what a person tries alone (E-189),
// a copy or a restore test's copy (E-318).
func Exported(app *cellv1.App) bool {
	return !app.Spec.OwnTrial() && app.Spec.CopyOf == nil && app.DeletionTimestamp.IsZero()
}

// ExportIndex is export.json, the last file an export writes: what it
// holds, and that it is complete. Programs read it; people read README.md.
type ExportIndex struct {
	// Format is that of the cell's data (format.Current) as it was written:
	// a cell brings an older export into its own form as it reads it, and
	// refuses a newer one (E-670).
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

// ReadExportIndex reads export.json of this or an earlier release. The index
// is nil when raw is none; one the cell cannot bring in comes with why.
func ReadExportIndex(raw []byte) (*ExportIndex, error) {
	// The number first: what a newer cell wrote may not even decode here.
	var f struct {
		Format int `json:"format"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, err
	}
	if f.Format > format.Current {
		// Whose it is and from when, where a person can still be told.
		x := &ExportIndex{Format: f.Format}
		var of struct {
			Cell      string    `json:"cell"`
			Completed time.Time `json:"completed"`
		}
		if json.Unmarshal(raw, &of) == nil {
			x.Cell, x.Completed = of.Cell, of.Completed
		}
		return x, format.Newer{Format: f.Format}
	}
	js, err := format.JSON("export/export.json", raw)
	if err != nil {
		return nil, err
	}
	var x ExportIndex
	if err := json.Unmarshal(js, &x); err != nil {
		return nil, err
	}
	return &x, x.Check()
}

// ErrOldExport and ErrUnfinishedExport are why a cell does not bring an
// export in; one from a newer cell is a format.Newer. A person can still
// download any export that was finished.
var (
	ErrOldExport        = errors.New("it is from an early version of the platform and holds the apps without their keys, so they could not open their data: make a new export on the server it came from")
	ErrUnfinishedExport = errors.New("it was never finished, so parts of it are missing: make a new export on the server it came from")
)

// Check refuses an index the cell cannot bring in.
func (x *ExportIndex) Check() error {
	switch {
	case !x.Complete:
		return ErrUnfinishedExport
	case x.Format < format.First:
		return ErrOldExport
	case x.Format > format.Current:
		return format.Newer{Format: x.Format}
	}
	return nil
}

var exportFolder = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{0,120}$`)

// ExportFolder is the folder of an export the cell of domain starts at
// t: the domain and the UTC time, so a person sees whose and when.
func ExportFolder(domain string, t time.Time) string {
	return exportsOf(domain) + t.UTC().Format("2006-01-02-150405")
}

// exportsOf is how the folders of the exports of domain's cell begin.
func exportsOf(domain string) string {
	d := strings.Trim(strings.ToLower(domain), ".")
	if len(d) > 90 {
		d = d[:90]
	}
	return d + "-"
}

// ExportOf tells whether the folder holds an export of the cell of domain;
// remove_exports in deploy/remove.sh goes by the same.
func ExportOf(folder, domain string) bool {
	at, ours := strings.CutPrefix(folder, exportsOf(domain))
	return ours && exportTime.MatchString(at)
}

var exportTime = regexp.MustCompile(`^[0-9][0-9-]*$`)

// ValidExportFolder tells whether f can name an export folder.
func ValidExportFolder(f string) bool {
	return exportFolder.MatchString(f) && !strings.Contains(f, "..")
}
