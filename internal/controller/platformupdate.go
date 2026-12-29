package controller

import (
	"cmp"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
)

// PlatformUpdater brings the platform's own releases into the cell (E-750).
// It looks for the newest one every hour, draws this cell's turn, and in the
// update window, with nothing else under way, writes which release the first
// machine is to install (cell.PlatformUpdateRun). deploy/update.sh there
// installs it with the installer of the release that runs, which checks the
// signature (E-65) and goes back when the new one does not come up (E-180).
// So the operator picks a time and a version, and never gets a right on the
// machine; a version it makes up is refused there.
type PlatformUpdater struct {
	Client client.Client
	// Reader reads uncached.
	Reader client.Reader
	HTTP   *http.Client
}

const (
	platformLook = time.Hour
	// platformHurt is how long an update whose time has come waits for a cell
	// that is not well: after that the release may be the cure.
	platformHurt = 72 * time.Hour
	// platformHistory is how many past updates the cell remembers.
	platformHistory = 20
	// platformAgain is when an update that got nowhere may start again: the
	// next night, not every minute of this one.
	platformAgain = 12 * time.Hour
	// platformTries is how often a release goes in that went back only
	// because a part of it could not be downloaded.
	platformTries = 3
)

// notHad are the installer's and Kubernetes' words for a download that failed.
var notHad = regexp.MustCompile(`could not (download|pull) |ImagePullBackOff|ErrImagePull`)

func (p *PlatformUpdater) Start(ctx context.Context) error {
	return again(ctx, time.Minute, "updating the platform", func(ctx context.Context) error { return p.Run(ctx, time.Now()) })
}

// Run is one pass at now.
func (p *PlatformUpdater) Run(ctx context.Context, now time.Time) error {
	cfg, err := cell.LoadConfig(ctx, p.Reader)
	if err != nil || !cell.IsRelease(cfg.Release) || cfg.Releases == "" {
		return err
	}
	u, err := cell.ReadPlatformUpdate(ctx, p.Reader)
	if err != nil {
		return err
	}
	before, err := json.Marshal(u)
	if err != nil {
		return err
	}
	failed := p.step(ctx, cfg, &u, now)
	after, err := json.Marshal(u)
	if err != nil || string(after) == string(before) {
		return errors.Join(failed, err)
	}
	return errors.Join(failed, p.write(ctx, u))
}

func (p *PlatformUpdater) step(ctx context.Context, cfg cell.Config, u *cell.PlatformUpdate, now time.Time) error {
	st := &u.State
	took(u, now)
	if u.Active(now) {
		return nil
	}
	if u.Run != nil {
		why := "the first machine did not take it up: " + cell.PlatformNoTimer
		if u.Result != nil && u.Result.State == cell.PlatformUpdating {
			why = cell.PlatformHangs
		}
		remember(st, cell.PlatformUpdateResult{Version: u.Run.Version, From: cfg.Release, State: cell.PlatformNotLoaded, At: now.UTC(), Error: why}, now)
		u.Run, u.Wish.Now = nil, ""
	}
	st.Waits = ""
	wished := u.Wish.Now != "" && cell.NewerVersion(u.Wish.Now, cfg.Release)
	if now.Sub(st.Looked) >= platformLook || wished && u.Wish.At.After(st.Looked) {
		if err := p.look(ctx, cfg, st, now); err != nil {
			return err
		}
	}
	if !cell.NewerVersion(st.Latest, cfg.Release) {
		st.Behind, st.RunsAt = time.Time{}, time.Time{}
		return nil
	}
	w, err := cell.ReadUpdateWindow(ctx, p.Reader)
	if err != nil {
		return err
	}
	if st.RunsAt.IsZero() {
		if st.Behind.IsZero() {
			st.Behind = now.UTC()
		}
		var ns corev1.Namespace
		if err := p.Reader.Get(ctx, client.ObjectKey{Name: cell.SystemNamespace}, &ns); err != nil {
			return err
		}
		st.RunsAt = cell.PlatformUpdateAt(w, string(ns.UID), st.Latest, now, st.Behind, cfg.Early || st.Urgent != "")
	}
	switch {
	case wished: // somebody asked for it now
	case u.Wish.Hold, st.WentBack[st.Latest] != "", now.Before(st.RunsAt), now.Before(u.Wish.Until), !w.Open(now):
		return nil
	}
	// A cell stuck between two releases is not well for that very reason.
	stuck := u.Result != nil && u.Result.State == cell.PlatformStuck
	if st.Waits, err = busy(ctx, p.Client, p.Reader, now, wished || stuck || now.Sub(st.RunsAt) > platformHurt); err != nil || st.Waits != "" {
		return err
	}
	if restarts, err := machineRestarts(ctx, p.Reader, now); err != nil {
		return err
	} else if restarts {
		st.Waits = "a machine is restarting"
		return nil
	}
	// Asked again right before it starts: a release taken back since then
	// never gets here.
	version := st.Latest
	if err := p.look(ctx, cfg, st, now); err != nil || st.Latest != version {
		return err
	}
	u.Run = &cell.PlatformUpdateRun{Version: version, At: now.UTC()}
	return nil
}

// took takes in what the machine said of the last update.
func took(u *cell.PlatformUpdate, now time.Time) {
	st, r := &u.State, u.Result
	if r == nil || r.State == cell.PlatformUpdating {
		return
	}
	if len(st.History) > 0 && !st.History[0].At.Before(r.At) {
		return
	}
	other := u.Run != nil && u.Run.Version != r.Version && r.State == cell.PlatformStuck
	if u.Run != nil && !r.At.Before(u.Run.At) {
		u.Run = nil
	}
	u.Wish.Now = ""
	remember(st, *r, now)
	if other {
		// Still stuck on an earlier release, as it could not have this one.
		st.RunsAt = now.Add(platformAgain).UTC()
	}
}

// remember adds a result to the history and says what follows from it.
func remember(st *cell.PlatformUpdateState, r cell.PlatformUpdateResult, now time.Time) {
	// Trying again to go back is one update, not many.
	if len(st.History) > 0 && st.History[0].Version == r.Version && st.History[0].State == cell.PlatformStuck {
		st.History = st.History[1:]
	}
	st.History = append([]cell.PlatformUpdateResult{r}, st.History[:min(len(st.History), platformHistory-1)]...)
	switch r.State {
	case cell.PlatformUpdated:
		// What came before it no longer matters.
		st.WentBack, st.Behind, st.RunsAt = nil, time.Time{}, time.Time{}
	case cell.PlatformWentBack, cell.PlatformStuck:
		// What could not be downloaded says nothing about the release: another
		// night, but not every night (E-1052).
		tries := 0
		for _, h := range st.History {
			if h.Version == r.Version && notHad.MatchString(h.Error) {
				tries++
			}
		}
		if notHad.MatchString(r.Error) && tries < platformTries {
			st.RunsAt = now.Add(platformAgain).UTC()
			return
		}
		if st.WentBack == nil {
			st.WentBack = map[string]string{}
		}
		st.WentBack[r.Version] = cmp.Or(r.Error, "it did not come up")
	case cell.PlatformNotLoaded:
		st.RunsAt = now.Add(platformAgain).UTC()
	}
}

// busy says what an update of the platform or a restart of a machine waits
// for, "" for nothing.
func busy(ctx context.Context, c, reader client.Reader, now time.Time, anyway bool) (string, error) {
	var changes cellv1.ChangeRequestList
	var backups cellv1.BackupList
	var restores cellv1.RestoreList
	var exports cellv1.ExportList
	var deploys cellv1.DeployList
	for _, l := range []client.ObjectList{&changes, &backups, &restores, &exports, &deploys} {
		if err := c.List(ctx, l); err != nil {
			return "", err
		}
	}
	for _, c := range changes.Items {
		if c.Status.Phase == cellv1.RunRunning {
			return "a change of " + c.Spec.App + " is running", nil
		}
	}
	for _, b := range backups.Items {
		if b.Status.Phase == cellv1.RunRunning || waitsForTurn(&b) {
			return "a backup of " + b.Spec.App + " is running", nil
		}
	}
	for _, r := range restores.Items {
		if r.Status.Phase == cellv1.RunRunning {
			return "a restore of " + r.Spec.App + " is running", nil
		}
	}
	for _, e := range exports.Items {
		if e.Status.Phase == cellv1.RunRunning {
			return "an export is running", nil
		}
	}
	// Starting and checking an app is its change, seen above while it runs: one
	// that waits for room or a certificate may wait for weeks, and the
	// platform's fixes with it. A build that waits for memory has not begun
	// either (E-1243).
	for _, d := range deploys.Items {
		if (d.Status.Stage == cellv1.DeployBuild || d.Status.Stage == cellv1.DeployTry) && d.Status.NeedsMemory == 0 {
			return "an app is being set up", nil
		}
	}
	if anyway {
		return "", nil
	}
	h, err := health.Load(ctx, reader, now)
	if err != nil || h.State == health.StateOK {
		return "", err
	}
	return "the cell is not well right now", nil
}

// look asks for the newest release this cell may take.
func (p *PlatformUpdater) look(ctx context.Context, cfg cell.Config, st *cell.PlatformUpdateState, now time.Time) error {
	newest := p.newest
	if cfg.Early {
		newest = p.newestEarly
	}
	v, err := newest(ctx, cfg.Releases)
	st.Looked, st.Error = now.UTC(), ""
	if err != nil {
		// What it knew stays: the machine asks for the release itself.
		st.Error = err.Error()
		return fmt.Errorf("looking for a new release: %w", err)
	}
	last := v
	if v, err = p.way(ctx, cfg.Releases, v, cfg.Release); err != nil {
		st.Error = err.Error()
		return fmt.Errorf("asking how to get to %s: %w", last, err)
	}
	if v == st.Latest {
		return nil
	}
	// Known only once it is known whether it is urgent: a release is asked
	// about once. A step on the way to an urgent one is urgent too.
	urgent := ""
	for _, r := range slices.Compact([]string{v, last}) {
		why, found, err := p.get(ctx, cfg.Releases+"/download/"+r+"/cell-"+r+".urgent")
		if err != nil {
			st.Error = err.Error()
			return fmt.Errorf("asking whether %s is urgent: %w", r, err)
		}
		if found {
			urgent = cmp.Or(oneLine(string(why), 200), "it closes a hole")
		}
	}
	st.Latest, st.Urgent, st.RunsAt = v, urgent, time.Time{}
	return nil
}

// way is the release a cell that runs from takes next on its way to v: v, or
// an earlier one when its own is too old for one step, since Longhorn and
// Kubernetes refuse to skip a version (E-1067). The release says so itself, in
// a file of the oldest one that may go there and the one an older cell takes
// first (deploy/release.sh); deploy/lib.sh and get.sh go the same way.
func (p *PlatformUpdater) way(ctx context.Context, releases, v, from string) (string, error) {
	for cell.NewerVersion(v, from) {
		raw, found, err := p.get(ctx, releases+"/download/"+v+"/cell-"+v+".from")
		if err != nil {
			return "", err
		}
		f := strings.Fields(string(raw))
		if !found || len(f) != 2 || !cell.IsRelease(f[0]) || !cell.IsRelease(f[1]) || !cell.NewerVersion(f[0], from) || !cell.NewerVersion(v, f[1]) {
			break
		}
		v = f[1]
	}
	return v, nil
}

// newest is the release every cell may take: the one the releases page calls
// the latest, from its redirect (no API, no rate limit), as get.sh asks.
func (p *PlatformUpdater) newest(ctx context.Context, releases string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, releases+"/latest", nil)
	if err != nil {
		return "", err
	}
	res, err := p.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	_ = res.Body.Close()
	v := path.Base(res.Request.URL.Path)
	if res.StatusCode != http.StatusOK || !cell.IsRelease(v) {
		return "", fmt.Errorf("%s/latest names no release (%s)", releases, res.Status)
	}
	return v, nil
}

// newestEarly is the newest release of all, also one the other cells do not
// take yet: from the releases feed, which GitHub, Forgejo and Gitea serve.
func (p *PlatformUpdater) newestEarly(ctx context.Context, releases string) (string, error) {
	raw, found, err := p.get(ctx, releases+".atom")
	if err != nil {
		return "", err
	}
	var feed struct {
		Entries []struct {
			Link struct {
				Href string `xml:"href,attr"`
			} `xml:"link"`
		} `xml:"entry"`
	}
	if !found || xml.Unmarshal(raw, &feed) != nil {
		return "", fmt.Errorf("%s.atom is no feed of releases", releases)
	}
	best := ""
	for _, e := range feed.Entries {
		v := path.Base(e.Link.Href)
		if !cell.IsRelease(v) || best != "" && !cell.NewerVersion(v, best) {
			continue
		}
		// A tag is in the feed before its release is signed and there.
		signed, err := p.there(ctx, releases+"/download/"+v+"/SHA256SUMS.sig")
		if err != nil {
			return "", err
		}
		if signed {
			best = v
		}
	}
	if best == "" {
		return "", fmt.Errorf("%s.atom names no release", releases)
	}
	return best, nil
}

func (p *PlatformUpdater) there(ctx context.Context, url string) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, url, nil)
	if err != nil {
		return false, err
	}
	res, err := p.HTTP.Do(req)
	if err != nil {
		return false, err
	}
	_ = res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
		return true, nil
	case http.StatusNotFound:
		return false, nil
	}
	return false, fmt.Errorf("%s answered %s", url, res.Status)
}

// get reads url; found is false when it is not there.
func (p *PlatformUpdater) get(ctx context.Context, url string) (raw []byte, found bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, false, err
	}
	res, err := p.HTTP.Do(req)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = res.Body.Close() }()
	switch res.StatusCode {
	case http.StatusOK:
		raw, err = io.ReadAll(io.LimitReader(res.Body, 4<<20))
		return raw, true, err
	case http.StatusNotFound:
		return nil, false, nil
	}
	return nil, false, fmt.Errorf("%s answered %s", url, res.Status)
}

// write keeps the operator's keys. A wish that is done goes with them, unless
// an admin wrote another one meanwhile.
func (p *PlatformUpdater) write(ctx context.Context, u cell.PlatformUpdate) error {
	data := map[string]*string{"run": nil}
	state, err := json.Marshal(u.State)
	if err != nil {
		return err
	}
	data["state"] = ptr(string(state))
	if u.Run != nil {
		raw, err := json.Marshal(u.Run)
		if err != nil {
			return err
		}
		data["run"] = ptr(string(raw))
	}
	now, err := cell.ReadPlatformUpdate(ctx, p.Reader)
	if err != nil {
		return err
	}
	if now.Wish.Now != "" && u.Wish.Now == "" && now.Wish.At.Equal(u.Wish.At) {
		raw, err := json.Marshal(u.Wish)
		if err != nil {
			return err
		}
		data["wish"] = ptr(string(raw))
	}
	patch, err := json.Marshal(map[string]any{"data": data})
	if err != nil {
		return err
	}
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.PlatformUpdates}}
	err = p.Client.Patch(ctx, cm, client.RawPatch(types.MergePatchType, patch))
	if apierrors.IsNotFound(err) {
		cm.Data = map[string]string{}
		for k, v := range data {
			if v != nil {
				cm.Data[k] = *v
			}
		}
		return p.Client.Create(ctx, cm)
	}
	return err
}

// platformUpdateRuns says whether the platform updates itself at now: no
// app's update starts beside it.
func platformUpdateRuns(ctx context.Context, rd client.Reader, now time.Time) (bool, error) {
	u, err := cell.ReadPlatformUpdate(ctx, rd)
	return err == nil && u.Active(now), err
}
