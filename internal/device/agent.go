package device

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	// every is the time between two reports: short, so that a lock and a
	// fix arrive while the person who asked still looks at the page.
	every = time.Minute
	// hold is how often a locked computer ends what was opened on it.
	hold = 5 * time.Second
	// updateEvery is how often the system's updates are installed, retry
	// how long a failed install rests.
	updateEvery = 24 * time.Hour
	retry       = 30 * time.Minute
	toldKept    = 20
)

// state is what the program remembers, in one file only root reads.
type state struct {
	Host string `json:"host"`
	// Code is the one its key came from: a new one in the package's
	// configuration joins again.
	Code string `json:"code"`
	Key  string `json:"key"`
	// Apps are those it installed itself, the only ones it takes away.
	Apps []string `json:"apps,omitempty"`
	// Updated is when the last run of updates went through.
	Updated time.Time `json:"updated,omitzero"`
	Told    []string  `json:"told,omitempty"`
	Lock    string    `json:"lock,omitempty"`
	Shut    bool      `json:"shut,omitempty"`
}

// Agent is the program.
type Agent struct {
	System System
	// Config and State are its two files, Program the program itself.
	Config, State, Program string
	HTTP                   *http.Client
	Log                    *slog.Logger
	// Base is where the cell's API answers; empty is https at its host.
	Base string

	mu   sync.Mutex
	st   state
	done Done
	// want is what the slow work goes by, tried when each part of it was
	// tried last without success.
	want  Wants
	tried map[string]time.Time
	kick  chan struct{}
	// news wakes the reports early: an app came or did not, a lock too.
	news chan struct{}
	busy bool
	sum  string
}

var errNotJoined = errors.New("this computer has not joined: get the program again on the Devices page")

func (a *Agent) init() error {
	a.tried, a.kick, a.news = map[string]time.Time{}, make(chan struct{}, 1), make(chan struct{}, 1)
	a.done = Done{Apps: map[string]string{}, Failed: map[string]string{}}
	var err error
	if a.sum, err = sumOf(a.Program); err != nil {
		return err
	}
	b, err := os.ReadFile(a.State)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err == nil {
		err = json.Unmarshal(b, &a.st)
	}
	return err
}

// save writes the state; a.mu is held.
func (a *Agent) save() {
	b, _ := json.Marshal(a.st) // plain fields
	if err := errors.Join(os.MkdirAll(filepath.Dir(a.State), 0o700), writeFile(a.State, b, 0o600)); err != nil {
		a.Log.Error("keeping the state", "error", err)
	}
}

// Run reports and carries out until ctx ends or the program was replaced.
func (a *Agent) Run(ctx context.Context) error {
	if err := a.init(); err != nil {
		return err
	}
	go a.slow(ctx)
	for {
		again, err := a.round(ctx)
		if err != nil && ctx.Err() == nil {
			a.Log.Error("the cell", "error", err)
		}
		if again {
			return nil
		}
		if !a.wait(ctx) {
			return nil
		}
	}
}

// wait is until the next report is due. A locked computer stays locked
// meanwhile, also one that signs somebody in by itself or is offline.
func (a *Agent) wait(ctx context.Context) bool {
	next, held := time.After(every), time.NewTicker(hold)
	defer held.Stop()
	for {
		select {
		case <-ctx.Done():
			return false
		case <-next:
			return true
		case <-a.news:
			return true
		case <-held.C:
			a.mu.Lock()
			if a.st.Lock != "" {
				a.note("lock", a.System.Lock(a.st.Lock))
			}
			a.mu.Unlock()
		}
	}
}

// Check says whether this program works here: it reads the computer and
// reaches the cell. A new version proves itself with it before it takes
// over.
func (a *Agent) Check(ctx context.Context) error {
	if err := a.init(); err != nil {
		return err
	}
	if r := a.System.Facts(); r.OS == "" {
		return errors.New("the system does not say what it is")
	}
	if a.st.Key == "" {
		return errNotJoined
	}
	return a.call(ctx, "report?check=1", a.st.Key, struct{}{}, &Wants{})
}

// round is one report and what comes back; true when a new program waits
// to be started.
func (a *Agent) round(ctx context.Context) (bool, error) {
	if err := a.join(ctx); err != nil {
		return false, err
	}
	report := a.System.Facts()
	a.mu.Lock()
	key := a.st.Key
	if a.st.Updated.After(deref(report.Updated)) {
		t := a.st.Updated
		report.Updated = &t
	}
	a.done.Locked = a.st.Lock != "" && a.done.Failed["lock"] == ""
	a.done.Shut = a.st.Shut && a.done.Failed["shut"] == ""
	report.Done = Done{Apps: maps.Clone(a.done.Apps), Failed: maps.Clone(a.done.Failed), Locked: a.done.Locked, Shut: a.done.Shut}
	a.mu.Unlock()
	var w Wants
	if err := a.call(ctx, "report", key, report, &w); err != nil {
		return false, err
	}
	return a.carryOut(ctx, report, w)
}

func deref(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

// join trades the package's code for a key, once per code.
func (a *Agent) join(ctx context.Context) error {
	b, err := os.ReadFile(a.Config)
	if err != nil {
		return err
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return fmt.Errorf("%s: %w", a.Config, err)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.st.Key != "" && a.st.Code == c.Code && a.st.Host == c.Host {
		return nil
	}
	old := a.st.Host
	a.st.Host = c.Host
	var got struct {
		Key string `json:"key"`
	}
	if err := a.call(ctx, "join", "", Join{Code: c.Code, Host: a.System.ID()}, &got); err != nil {
		a.st.Host = old
		return err
	}
	if got.Key == "" {
		a.st.Host = old
		if a.st.Key != "" && old == c.Host {
			return nil // a package installed again: the key it has still works
		}
		return errNotJoined
	}
	a.st.Key, a.st.Code = got.Key, c.Code
	a.save()
	a.Log.Info("joined", "host", c.Host)
	return nil
}

// carryOut does at once what takes a moment, and hands the rest to slow.
func (a *Agent) carryOut(ctx context.Context, report Report, w Wants) (bool, error) {
	if w.Erase {
		report.Done.Erasing = true
		a.mu.Lock()
		key := a.st.Key
		a.mu.Unlock()
		// The cell must hear it now: afterwards nothing here can speak. One
		// that does not answer is asked again in the next round.
		var again Wants
		if err := a.call(ctx, "report", key, report, &again); err != nil || !again.Erase {
			return false, err
		}
		a.Log.Info("erasing this computer")
		return false, a.System.Erase()
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	lock, shut := a.st.Lock, a.st.Shut
	if w.Lock != "" || a.st.Lock != "" && !w.Off {
		// What went only half way has to be undone later, too.
		if a.note("lock", a.System.Lock(w.Lock)) || w.Lock != "" {
			a.st.Lock = w.Lock
		}
	}
	if len(w.Shut) > 0 || a.st.Shut {
		if a.note("shut", a.System.Shut(w.Shut)) || len(w.Shut) > 0 {
			a.st.Shut = len(w.Shut) > 0
		}
	}
	if a.st.Lock != lock || a.st.Shut != shut {
		wake(a.news) // whoever reported it lost waits to see it locked
	}
	a.note("screen", a.System.Screen(w.Screen))
	a.note("wifi", a.System.WiFi(w.WiFi))
	if t := w.Tell; t != nil && !slices.Contains(a.st.Told, t.ID) && a.System.Tell(*t) == nil {
		a.st.Told = append(a.st.Told, t.ID)
		a.st.Told = a.st.Told[max(0, len(a.st.Told)-toldKept):]
	}
	a.save()
	if w.Off {
		return false, nil // the apps stay: they may hold the person's work
	}
	a.want = w
	wake(a.kick)
	if w.Program == "" || w.Program == a.sum || a.busy || !a.due("program "+w.Program) {
		return false, nil
	}
	err := a.replace(ctx, w.Program)
	if !a.note("program", err) {
		a.tried["program "+w.Program] = time.Now() // a newer one is tried at once
	}
	return err == nil, nil
}

func wake(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default:
	}
}

// note keeps how a step went for the next report; true when it did.
func (a *Agent) note(what string, err error) bool {
	if err == nil {
		delete(a.done.Failed, what)
		return true
	}
	if a.done.Failed[what] != err.Error() {
		a.Log.Error(what, "error", err)
	}
	a.done.Failed[what] = err.Error()
	return false
}

// due is whether to try what failed again; attempt notes how it went.
func (a *Agent) due(what string) bool { return time.Since(a.tried[what]) > retry }

func (a *Agent) attempt(what string, err error) {
	if a.note(what, err) {
		delete(a.tried, what)
	} else {
		a.tried[what] = time.Now()
	}
}

// slow installs and updates, one thing at a time, while the reports go on:
// a lock never waits for a download.
func (a *Agent) slow(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-a.kick:
		}
		a.mu.Lock()
		a.busy = true
		w, ours := a.want, slices.Clone(a.st.Apps)
		a.mu.Unlock()
		a.apps(w.Apps, ours)
		a.mu.Lock()
		update := w.Updates && time.Since(a.st.Updated) > updateEvery && a.due("updates")
		if !w.Updates {
			a.note("updates", nil)
		}
		a.mu.Unlock()
		if update {
			start := time.Now().UTC()
			err := a.System.Update()
			a.mu.Lock()
			if a.attempt("updates", err); err == nil {
				a.st.Updated = start
				a.save()
			}
			a.mu.Unlock()
		}
		a.mu.Lock()
		a.busy = false
		a.mu.Unlock()
	}
}

func (a *Agent) apps(want, ours []string) {
	is := map[string]string{}
	show := func() {
		a.mu.Lock()
		changed := !maps.Equal(a.done.Apps, is)
		a.done.Apps = maps.Clone(is)
		a.mu.Unlock()
		if changed {
			wake(a.news)
		}
	}
	a.mu.Lock()
	// One that was taken off the list and comes back is tried at once.
	maps.DeleteFunc(a.tried, func(k string, _ time.Time) bool {
		id, app := strings.CutPrefix(k, "app ")
		return app && !slices.Contains(want, id)
	})
	a.mu.Unlock()
	if len(want)+len(ours) == 0 {
		show()
		return
	}
	have, err := a.System.Apps()
	if err != nil {
		have = map[string]bool{} // no store yet; the first install brings it
	}
	a.mu.Lock()
	for _, id := range want {
		switch {
		case have[id]:
			is[id] = ""
			delete(a.tried, "app "+id)
		case a.due("app " + id):
			is[id] = Coming
		default:
			is[id] = a.done.Apps[id]
		}
	}
	a.mu.Unlock()
	show()
	own := func(change func([]string) []string) {
		a.mu.Lock()
		a.st.Apps = change(a.st.Apps)
		a.save()
		a.mu.Unlock()
	}
	for _, id := range want {
		if is[id] != Coming {
			continue
		}
		is[id] = ""
		if err := a.System.Install(id); err != nil {
			is[id] = err.Error()
			a.Log.Error("installing", "app", id, "error", err)
			a.mu.Lock()
			a.tried["app "+id] = time.Now()
			a.mu.Unlock()
		} else {
			own(func(l []string) []string {
				return append(slices.DeleteFunc(l, func(x string) bool { return x == id }), id)
			})
		}
		show()
	}
	for _, id := range ours {
		if slices.Contains(want, id) {
			continue
		}
		if have[id] {
			if err := a.System.Remove(id); err != nil {
				a.Log.Error("removing", "app", id, "error", err)
				continue
			}
		}
		own(func(l []string) []string { return slices.DeleteFunc(l, func(x string) bool { return x == id }) })
	}
}

// Leave undoes what the program set, for when it is taken off the computer.
// The apps it installed stay: they may hold the person's work.
func (a *Agent) Leave() error {
	err := errors.Join(a.System.Lock(""), a.System.Shut(nil), a.System.Screen(0), a.System.WiFi(nil))
	return errors.Join(err, os.RemoveAll(filepath.Dir(a.State)))
}

// replace puts the program with this sum in its own place, after it proved
// that it works here.
func (a *Agent) replace(ctx context.Context, sum string) error {
	next := a.Program + ".new"
	defer func() { _ = os.Remove(next) }()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.url("program/"+runtime.GOOS+"/"+runtime.GOARCH), nil)
	if err != nil {
		return err
	}
	res, err := a.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	b, err := io.ReadAll(io.LimitReader(res.Body, 100<<20))
	if err != nil {
		return err
	}
	if s := sha256.Sum256(b); res.StatusCode != http.StatusOK || hex.EncodeToString(s[:]) != sum {
		return fmt.Errorf("the new program did not arrive whole (%s)", res.Status)
	}
	if err := writeFile(next, b, 0o755); err != nil {
		return err
	}
	cctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	if out, err := exec.CommandContext(cctx, next, "check").CombinedOutput(); err != nil {
		return fmt.Errorf("the new program does not work here, so the old one stays: %w: %s", err, bytes.TrimSpace(out))
	}
	return os.Rename(next, a.Program)
}

func (a *Agent) url(path string) string {
	if a.Base != "" {
		return a.Base + "/v0/devices/" + path
	}
	return "https://" + a.st.Host + "/v0/devices/" + path
}

func (a *Agent) call(ctx context.Context, path, key string, in, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	b, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.url(path), bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Device-System", runtime.GOOS+"-"+runtime.GOARCH)
	if key != "" {
		req.Header.Set("Device-Key", key)
	}
	res, err := a.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answers %s", req.URL.Host, res.Status)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(out)
}

func sumOf(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// writeFile puts a file in place whole, or not at all.
func writeFile(path string, b []byte, mode os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".cell-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, err = f.Write(b)
	return errors.Join(err, f.Chmod(mode), f.Sync(), f.Close(), os.Rename(f.Name(), path))
}
