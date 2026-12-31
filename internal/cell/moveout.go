package cell

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// MoveOut is the ConfigMap in SystemNamespace with an admin's order to move
// the whole cell to a new server (E-1862). The API writes who gave it and
// when, and takes it back; the operator carries it out and notes how far it
// is. It ships empty, and is empty again once nothing moves.
const MoveOut = "cell-move-out"

// The keys of MoveOut. The API writes those before MoveStep.
const (
	MoveBy   = "by"
	MoveAt   = "at"   // when it was ordered (RFC 3339); empty: nothing moves
	MoveStop = "stop" // when it was called off
	// MoveTo is the new server's address, for the records of a DNS zone the
	// cell keeps itself; MoveNamed tells that they lead there.
	MoveTo    = "to"
	MoveNamed = "named"
	MoveStep  = "step"  // one of the steps below
	MoveSince = "since" // when the step began
	MoveQuiet = "quiet" // since when nobody gets into the apps
	MoveDone  = "done"  // how many of MoveOf the step has
	MoveOf    = "of"
	// MoveUpload is when the upload of the mailboxes that belongs to it began.
	MoveUpload = "upload"
	// MoveFailed says why the last move stopped: the cell went on then.
	MoveFailed = "failed"
	MoveRaw    = "raw"
	// MoveTold is when the people were told the move begins (RFC 3339), and
	// MoveToldTo how many got that mail.
	MoveTold   = "told"
	MoveToldTo = "told-to"
)

// MoveRun are the keys of one order: a new one starts without them, and one
// that ended leaves none. What the people were told outlives it.
var MoveRun = []string{MoveBy, MoveAt, MoveStop, MoveTo, MoveNamed, MoveStep, MoveSince, MoveQuiet, MoveDone, MoveOf, MoveUpload, MoveFailed, MoveRaw}

// The steps of a move, in their order: a backup of every app while everyone
// works, the doors shut, what changed since, the platform's own data, and the
// cell stops with its data kept.
const (
	MoveApps     = "apps"
	MoveDoors    = "doors"
	MoveRest     = "rest"
	MovePlatform = "platform"
	MoveStops    = "stops"
)

// MoveSteps are all of them.
var MoveSteps = []string{MoveApps, MoveDoors, MoveRest, MovePlatform, MoveStops}

// MovingOut tells since when nobody gets into the apps because the cell moves
// to a new server; zero while they are open.
func MovingOut(ctx context.Context, c client.Reader) (time.Time, error) {
	var cm corev1.ConfigMap
	if err := c.Get(ctx, client.ObjectKey{Namespace: SystemNamespace, Name: MoveOut}, &cm); err != nil {
		return time.Time{}, client.IgnoreNotFound(err)
	}
	at, _ := time.Parse(time.RFC3339, cm.Data[MoveQuiet])
	return at, nil
}

// StaysBehind says why a does not come along when the cell moves, "" when it
// does.
func StaysBehind(a *cellv1.App) string {
	switch {
	case !a.DeletionTimestamp.IsZero():
		return "it is being removed"
	case a.Spec.OwnTrial():
		return "it is personal: the platform keeps no backups of it"
	case a.Spec.CopyOf != nil:
		return "it is a copy of " + a.Spec.CopyOf.App + " and reads its backups"
	}
	return ""
}

// NoBackup says why the platform makes no backup of a, "" when it does.
func NoBackup(a *cellv1.App) string {
	switch why := StaysBehind(a); {
	case why != "":
		return why
	case !a.HasData():
		return "it keeps no data"
	case a.Spec.Paused:
		return "it is paused: the backup its pause took holds all of its data"
	}
	return ""
}

// BuiltHere tells an app whose program was built in this cell: its image lies
// in the cell's own registry and nowhere else.
func BuiltHere(a *cellv1.App) bool {
	return a.Spec.Source.Image != nil && strings.HasPrefix(a.Spec.Source.Image.Repository, AppRegistry+"/")
}

// Programs are the images of a the cell built, as its registry names them
// (repo@digest), in one order; none for an app from elsewhere.
func Programs(a *cellv1.App) []string {
	img := a.Spec.Source.Image
	if img == nil {
		return nil
	}
	var out []string
	add := func(repo, digest string) {
		if repo, ok := strings.CutPrefix(repo, AppRegistry+"/"); ok && digest != "" {
			out = append(out, repo+"@"+digest)
		}
	}
	add(img.Repository, string(a.Spec.Digests[a.Spec.Version]))
	for _, c := range img.Containers {
		add(cmp.Or(c.Repository, img.Repository), strings.TrimPrefix(PinnedTag.FindString(c.Tag), "@"))
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// ProgramsMap is the ConfigMap in SystemNamespace that says of each app with
// Programs whether the backup target and the registry hold them (E-1863); only
// the operator writes it. The key is the app's name, the value a Program.
const (
	ProgramsMap = "cell-programs"
	// ProgramsKey is their name at the backup gateway: the copies live at
	// <root>/apps/cell-programs.
	ProgramsKey = "cell-programs"
)

// Program is how the programs of one app stand.
type Program struct {
	Images []string `json:"images"`
	// Kept: the target holds them, and this cell too.
	Kept bool `json:"kept,omitempty"`
	// Missing: neither does. Any other error may be over with the next try.
	Missing bool `json:"missing,omitempty"`
	// Error says why not, At when that was.
	Error string    `json:"error,omitempty"`
	At    time.Time `json:"at,omitzero"`
}

// ReadProgram reads how the programs of a stand; ok is false until the cell
// looked at the ones a names.
func ReadProgram(data map[string]string, a *cellv1.App) (p Program, ok bool) {
	if json.Unmarshal([]byte(data[a.Name]), &p) != nil {
		return Program{}, false
	}
	return p, slices.Equal(p.Images, Programs(a))
}
