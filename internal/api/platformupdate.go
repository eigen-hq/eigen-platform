package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
)

// platformUpdateView is how the platform keeps itself up to date (E-750).
type platformUpdateView struct {
	// Version is the release that runs here.
	Version string `json:"version"`
	// Latest is the newer release this cell may take; empty while it runs
	// the newest.
	Latest string `json:"latest,omitempty"`
	// State: current, window (it comes by itself), postponed, held, waits
	// (its time has come and something else runs), running, wentBack (this
	// release did not come up here, so the cell waits for the next one),
	// stuck (going back failed too, the machine keeps trying) or byHand
	// (a cell from a clone of the repository, which takes no releases).
	State string `json:"state"`
	// Says is the same for a person, in one sentence.
	Says string `json:"says"`
	// RunsAt is when it comes, for window and postponed.
	RunsAt *time.Time `json:"runsAt,omitempty"`
	Early  bool       `json:"early,omitempty"`
	Urgent string     `json:"urgent,omitempty"`
	// By and Reason: who postponed or held it, and why.
	By     string `json:"by,omitempty"`
	Reason string `json:"reason,omitempty"`
	// Error is why the last look for a new release failed.
	Error   string                      `json:"error,omitempty"`
	Looked  *time.Time                  `json:"looked,omitempty"`
	History []cell.PlatformUpdateResult `json:"history"`
}

func (s *Server) platformUpdate(ctx context.Context, now time.Time) (platformUpdateView, cell.PlatformUpdate, error) {
	cfg, err := cell.LoadConfig(ctx, s.Kube)
	if err != nil {
		return platformUpdateView{}, cell.PlatformUpdate{}, err
	}
	u, err := cell.ReadPlatformUpdate(ctx, s.Kube)
	if err != nil {
		return platformUpdateView{}, u, err
	}
	win, err := cell.ReadUpdateWindow(ctx, s.Kube)
	if err != nil {
		return platformUpdateView{}, u, err
	}
	return viewPlatformUpdate(cfg, u, win, now), u, nil
}

func viewPlatformUpdate(cfg cell.Config, u cell.PlatformUpdate, win cell.UpdateWindow, now time.Time) platformUpdateView {
	st, wish := u.State, u.Wish
	v := platformUpdateView{Version: cfg.Release, Early: cfg.Early, Error: st.Error, History: st.History}
	if v.History == nil {
		v.History = []cell.PlatformUpdateResult{}
	}
	if !st.Looked.IsZero() {
		v.Looked = &st.Looked
	}
	if !cell.IsRelease(cfg.Release) {
		v.State, v.Says = "byHand", "This cell runs a build of its own, so the platform's releases do not come to it."
		return v
	}
	if r := u.Result; r != nil && r.State == cell.PlatformStuck {
		v.State = "stuck"
		v.Says = fmt.Sprintf("The update to %s failed, and so did going back. The machine tries again every hour.", r.Version)
		return v
	}
	if cell.NewerVersion(st.Latest, cfg.Release) {
		v.Latest, v.Urgent = st.Latest, st.Urgent
	}
	at := win.NextOpen(notBefore(now, st.RunsAt))
	switch {
	case u.Active(now):
		v.State, v.Says = "running", "The platform updates itself right now. Your apps keep running."
	case v.Latest == "":
		v.State, v.Says = "current", "The platform is up to date."
		if wish.Hold {
			v.State, v.By, v.Reason = "held", wish.By, wish.Reason
			v.Says = "The platform stays on " + cfg.Release + " until an admin lets it update again."
		}
	case wish.Now == v.Latest:
		v.State, v.Says = "waits", v.Latest+" comes within a few minutes."
		if st.Waits != "" {
			v.Says = v.Latest + " comes as soon as it can: " + st.Waits + "."
		}
	case wish.Hold:
		v.State, v.By, v.Reason = "held", wish.By, wish.Reason
		v.Says = fmt.Sprintf("%s is out. The platform stays on %s until an admin lets it update again.", v.Latest, cfg.Release)
		if st.WentBack[v.Latest] != "" {
			v.Says = fmt.Sprintf("%s did not start here, so the platform went back to %s. Nothing is lost. It stays there until an admin lets it update again.", v.Latest, cfg.Release)
		}
	case st.WentBack[v.Latest] != "":
		v.State = "wentBack"
		v.Says = fmt.Sprintf("%s did not start here, so the platform went back to %s. Nothing is lost. It takes the next release.", v.Latest, cfg.Release)
	case now.Before(wish.Until):
		at = win.NextOpen(notBefore(at, wish.Until))
		v.State, v.By, v.Reason, v.RunsAt = "postponed", wish.By, wish.Reason, &at
		v.Says = v.Latest + " waits, as an admin asked for."
	case st.Waits != "":
		v.State, v.Says = "waits", v.Latest+" comes as soon as it can: "+st.Waits+"."
	default:
		v.State, v.RunsAt, v.Says = "window", &at, v.Latest+" comes by itself."
	}
	return v
}

func notBefore(a, b time.Time) time.Time {
	if a.Before(b) {
		return b
	}
	return a
}

// getPlatformUpdate answers which release runs and when the next one comes.
func (s *Server) getPlatformUpdate(w http.ResponseWriter, r *http.Request, c *Caller) error {
	v, _, err := s.platformUpdate(r.Context(), s.now())
	if err != nil {
		return err
	}
	// Who moved it and why is the admins' business (E-63).
	if forViewer(c) || c.Role == RoleAgent {
		v.By, v.Reason = "", ""
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// platformUpdateRequest is what an admin wants of the platform's updates.
type platformUpdateRequest struct {
	// Do: now, later, hold or auto.
	Do      string `json:"do"`
	Windows int    `json:"windows,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

func (q *platformUpdateRequest) fits() error {
	q.Reason = strings.TrimSpace(q.Reason)
	switch {
	case q.Do != "now" && q.Do != "later" && q.Do != "hold" && q.Do != "auto":
		return errorf(http.StatusBadRequest, "That is no choice for the platform's update | It can run now, come later, stay on this version or come by itself again. | Pick one of the four (setPlatformUpdate) | raw: do is now, later, hold or auto, not %q", q.Do)
	case q.Do == "later" && (q.Windows < 1 || q.Windows > 30), q.Do != "later" && q.Windows != 0:
		return errorf(http.StatusBadRequest, "An update can wait for 1 to 30 windows | After that a cell would miss too many fixes. To stay longer, hold this version. | Pick how long it waits (setPlatformUpdate) | raw: windows is %d with do %q", q.Windows, q.Do)
	case len([]rune(q.Reason)) > 200:
		return errorf(http.StatusBadRequest, "The reason is too long | It holds up to 200 characters, so everyone can read it at a glance. | Say it shorter (setPlatformUpdate)")
	}
	return nil
}

// proposePlatformUpdate checks what an agent proposes (E-202).
func proposePlatformUpdate(body []byte) (any, []string, error) {
	var q platformUpdateRequest
	if err := strictJSON(body, &q); err != nil {
		return nil, nil, err
	}
	return q, nil, q.fits()
}

func platformUpdateDone(_ context.Context, _ *Server, answer []byte) (string, error) {
	var v platformUpdateView
	if err := json.Unmarshal(answer, &v); err != nil {
		return "", err
	}
	return v.Says, nil
}

// setPlatformUpdate updates now, moves the update past the next windows,
// holds the release, or lets the updates come by themselves again. What an
// admin sets here stands until they change it (E-643).
func (s *Server) setPlatformUpdate(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx, now := r.Context(), s.now().UTC()
	var q platformUpdateRequest
	if err := readJSON(r, &q); err != nil {
		return err
	}
	if err := q.fits(); err != nil {
		return err
	}
	v, u, err := s.platformUpdate(ctx, now)
	if err != nil {
		return err
	}
	if v.State == "byHand" {
		return errorf(http.StatusConflict, "This cell does not update by itself | It runs a build of its own, so the platform's releases do not come to it. | Whoever installed it updates it the same way")
	}
	if v.State == "running" && q.Do != "auto" {
		return errorf(http.StatusConflict, "The platform updates itself right now | It has begun, so it can no longer be moved. Your apps keep running, and if it does not work the version before comes back. | Look again in half an hour (getPlatformUpdate)")
	}
	wish := cell.PlatformUpdateWish{By: c.Username, Reason: q.Reason, At: now}
	switch q.Do {
	case "now":
		if v.Latest == "" {
			return errorf(http.StatusConflict, "The platform is up to date | It runs %s, the newest version for this cell. The next one comes by itself. | See what it brought (getPlatformUpdateNotes)", v.Version)
		}
		// What an admin set before stands: this is one update.
		wish = u.Wish
		wish.Now, wish.At = v.Latest, now
	case "later":
		win, err := cell.ReadUpdateWindow(ctx, s.Kube)
		if err != nil {
			return err
		}
		from := now
		if v.RunsAt != nil {
			from = *v.RunsAt
		}
		wish.Until = win.SkipWindows(from, q.Windows)
	case "hold":
		wish.Hold = true
	case "auto":
		wish = cell.PlatformUpdateWish{}
	}
	raw, err := json.Marshal(wish)
	if err != nil {
		return err
	}
	if err := s.patchConfig(ctx, cell.PlatformUpdates, map[string]string{"wish": string(raw)}); err != nil {
		return err
	}
	if v, _, err = s.platformUpdate(ctx, now); err != nil {
		return err
	}
	actionDetail(ctx, v.Says)
	writeJSON(w, http.StatusOK, v)
	return nil
}

// getPlatformUpdateNotes answers what a release of the platform brings: the
// one that waits, or the one that runs.
func (s *Server) getPlatformUpdateNotes(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	cfg, err := cell.LoadConfig(r.Context(), s.Kube)
	if err != nil {
		return err
	}
	version := r.URL.Query().Get("version")
	if version == "" {
		v, _, err := s.platformUpdate(r.Context(), s.now())
		if err != nil {
			return err
		}
		version = cmp.Or(v.Latest, v.Version)
	}
	if len(version) > 40 {
		return errorf(http.StatusBadRequest, "There is no such version | A version looks like v0.5.0. | See which one runs here (getPlatformUpdate) | raw: version has %d characters", len(version))
	}
	n := updateNotes{Version: version, Lines: []string{}}
	if err := readNotes(r.Context(), &n, cfg.Releases); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, n)
	return nil
}

// hostTold is what the cell tells its host of the platform (E-750): the form
// of the installer's result (E-474), so the host reads one thing.
type hostTold struct {
	State   string `json:"state"`
	Release string `json:"release"`
	Early   bool   `json:"early,omitempty"`
	// Healthy: the platform's own checks pass; the apps are the company's.
	Healthy bool `json:"healthy"`
	// From and WentBack: the last update, and the one that did not work.
	From     string    `json:"from,omitempty"`
	WentBack *hostBack `json:"wentBack,omitempty"`
	Held     bool      `json:"held,omitempty"`
}

type hostBack struct {
	Release string `json:"release"`
	Error   string `json:"error,omitempty"`
}

// TellHost tells the cell's host, when it has one, which release runs and
// how the last update went: every hour, and at once when that changes. The
// host holds a release back that went wrong, and sees a cell that went
// silent. It learns nothing about the company's apps, people or data.
func (s *Server) TellHost(ctx context.Context, every time.Duration) {
	var last string
	var at time.Time
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if said, err := s.tellHost(ctx, last, at); err != nil {
			s.log().Warn("the cell's host did not hear which release runs", "error", err)
		} else if said != "" {
			last, at = said, s.now()
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// tellHost sends what there is to say, when it differs from last or an hour
// passed since at, and answers what it sent.
func (s *Server) tellHost(ctx context.Context, last string, at time.Time) (string, error) {
	h, err := s.host(ctx)
	if err != nil || h == nil {
		return "", err
	}
	cfg, err := cell.LoadConfig(ctx, s.Kube)
	if err != nil {
		return "", err
	}
	u, err := cell.ReadPlatformUpdate(ctx, s.Kube)
	if err != nil {
		return "", err
	}
	st, err := health.Load(ctx, s.Kube, s.now())
	if err != nil {
		return "", err
	}
	told := hostTold{State: "ready", Release: cfg.Release, Early: cfg.Early, Healthy: st.State != health.StateDegraded, Held: u.Wish.Hold}
	if r := u.Result; r != nil {
		told.From = r.From
		if r.State == cell.PlatformWentBack || r.State == cell.PlatformStuck {
			told.WentBack = &hostBack{Release: r.Version, Error: r.Error}
		}
	}
	raw, err := json.Marshal(told)
	if err != nil || string(raw) == last && s.now().Sub(at) < time.Hour {
		return "", err
	}
	err = h.call(ctx, http.MethodPost, "/result", told, nil)
	// A host that does not listen for this is none to warn about.
	if no := (hostRefusal{}); errors.As(err, &no) && no.code == http.StatusNotFound {
		err = nil
	}
	return string(raw), err
}
