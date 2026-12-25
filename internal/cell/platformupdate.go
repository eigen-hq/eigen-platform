package cell

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"regexp"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// PlatformUpdates is the ConfigMap in SystemNamespace with how the cell takes
// the platform's own releases (E-750). Each key holds JSON and has one
// writer: "state" and "run" the operator, "wish" the API, for an admin, and
// "result" the update's script on the first machine (deploy/update.sh). It
// ships without data, so an update keeps all of it.
const PlatformUpdates = "cell-platform-updates"

// PlatformUpdate is all of it.
type PlatformUpdate struct {
	State  PlatformUpdateState
	Run    *PlatformUpdateRun
	Wish   PlatformUpdateWish
	Result *PlatformUpdateResult
}

// PlatformUpdateState is what the operator knows and plans.
type PlatformUpdateState struct {
	// Looked is when the operator last read the newest release; Error why
	// the last look failed.
	Looked time.Time `json:"looked,omitzero"`
	Error  string    `json:"error,omitempty"`
	// Latest is the newest release this cell may take, Urgent why it does
	// not wait for its turn.
	Latest string `json:"latest,omitempty"`
	Urgent string `json:"urgent,omitempty" said:"platform"`
	// Behind is since when a newer release than the cell's is out, RunsAt
	// when the cell takes Latest: the operator starts it in the first open
	// window from then on.
	Behind time.Time `json:"behind,omitzero"`
	RunsAt time.Time `json:"runsAt,omitzero"`
	// Waits is why the update did not start though its time has come.
	Waits string `json:"waits,omitempty" said:"platform"`
	// WentBack are the releases that did not come up here, with the reason:
	// the cell takes none of them again by itself.
	WentBack map[string]string `json:"wentBack,omitempty" said:"platform"`
	// History is the updates that ran, the newest first.
	History []PlatformUpdateResult `json:"history,omitempty"`
}

// PlatformUpdateRun tells the first machine to install Version now.
type PlatformUpdateRun struct {
	Version string    `json:"version"`
	At      time.Time `json:"at"`
}

// PlatformUpdateWish is what an admin set.
type PlatformUpdateWish struct {
	// Hold: the cell stays on its release until an admin takes that back.
	Hold bool `json:"hold,omitempty"`
	// Until: no update before this time.
	Until time.Time `json:"until,omitzero"`
	// Now asks for this version at once, also outside the window.
	Now    string    `json:"now,omitempty"`
	By     string    `json:"by,omitempty"`
	Reason string    `json:"reason,omitempty"`
	At     time.Time `json:"at,omitzero"`
}

// How an update of the platform went.
const (
	PlatformUpdating  = "running"
	PlatformUpdated   = "updated"
	PlatformWentBack  = "wentBack"  // the new release did not come up; the one before runs again
	PlatformStuck     = "stuck"     // going back failed too; the machine keeps trying
	PlatformNotLoaded = "notLoaded" // the release never started: no download, no space
)

// PlatformNoTimer is why an update did not begin on a machine that never
// answered.
const PlatformNoTimer = "its timer cell-update does not run"

// PlatformHangs is why the operator stops waiting for an update that began.
// systemd stops one that hangs, after six hours (deploy/install.sh, E-1244).
const PlatformHangs = "the first machine was still at it after 3 hours"

// PlatformUpdateResult is one update that ran.
type PlatformUpdateResult struct {
	Version string    `json:"version"`
	From    string    `json:"from"`
	State   string    `json:"state"`
	Error   string    `json:"error,omitempty"`
	At      time.Time `json:"at"`
}

// PlatformRunHolds is how long the machine may take up a run: longer, and
// the window it was meant for is over.
const PlatformRunHolds = time.Hour

// Active says whether an update of the platform runs or is about to at now.
// Nothing else should start then.
func (u PlatformUpdate) Active(now time.Time) bool {
	if u.Result != nil && u.Result.State == PlatformUpdating {
		return now.Sub(u.Result.At) < 3*time.Hour
	}
	return u.Run != nil && now.Sub(u.Run.At) < PlatformRunHolds
}

// ReadPlatformUpdate reads PlatformUpdates; empty on a cell without it.
func ReadPlatformUpdate(ctx context.Context, c client.Reader) (PlatformUpdate, error) {
	var cm corev1.ConfigMap
	if err := c.Get(ctx, client.ObjectKey{Namespace: SystemNamespace, Name: PlatformUpdates}, &cm); err != nil && !apierrors.IsNotFound(err) {
		return PlatformUpdate{}, err
	}
	var u PlatformUpdate
	for key, into := range map[string]any{"state": &u.State, "run": &u.Run, "wish": &u.Wish, "result": &u.Result} {
		if raw := cm.Data[key]; raw != "" {
			if err := json.Unmarshal([]byte(raw), into); err != nil {
				return PlatformUpdate{}, fmt.Errorf("ConfigMap %s, %s: %w", PlatformUpdates, key, err)
			}
		}
	}
	return u, nil
}

var releaseVersion = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)

// IsRelease says whether version is one of the platform's releases, not a
// clone's commit or a trial build: only a cell on a release updates itself.
func IsRelease(version string) bool { return releaseVersion.MatchString(version) }

const (
	// platformSpread is over how many windows the cells take a new release:
	// the first ones find what our own production did not, and a release
	// taken back by then spares the rest.
	platformSpread = 3
	// platformPatience is how long new releases may push a cell's turn back.
	platformPatience = 7 * 24 * time.Hour
)

// PlatformUpdateAt is when a cell takes version, which it first saw at seen,
// behind being since when it is behind at all. Each cell draws its own place
// from its id and the version: another one for each release, the same each
// time it asks, with no one keeping a list. early and urgent take the next window.
func PlatformUpdateAt(w UpdateWindow, id, version string, seen, behind time.Time, atOnce bool) time.Time {
	at := w.NextOpen(seen)
	if atOnce {
		return at
	}
	h := fnv.New64a()
	_, _ = h.Write([]byte(id + " " + version))
	place := h.Sum64()
	if n := int(place % platformSpread); n > 0 {
		at = w.NextOpen(w.SkipWindows(at, n))
	}
	// Not all of a night's cells at the same minute.
	at = at.Add(time.Duration(place/platformSpread%60) * time.Minute * time.Duration(w.Hours) / 2)
	if last := behind.Add(platformPatience); !behind.IsZero() && at.After(last) {
		at = w.NextOpen(last)
	}
	if at.Before(seen) {
		return seen.UTC()
	}
	return at.UTC()
}
