package device

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// fake is a computer that remembers what was done to it.
type fake struct {
	mu                 sync.Mutex
	lock               string
	shut               []string
	screen             int
	wifi               *WiFi
	told               []string
	apps               map[string]bool
	updates            int
	erased             bool
	failInstall, noOne error
	failLock           error
}

func (f *fake) with(do func()) error { f.mu.Lock(); defer f.mu.Unlock(); do(); return nil }

func (f *fake) Facts() Report { return Report{Name: "laptop", OS: "Test"} }
func (f *fake) ID() string    { return "hardware" }
func (f *fake) Lock(m string) error {
	return errors.Join(f.with(func() { f.lock = m }), f.failLock)
}
func (f *fake) Shut(h []string) error  { return f.with(func() { f.shut = h }) }
func (f *fake) Screen(m int) error     { return f.with(func() { f.screen = m }) }
func (f *fake) WiFi(w *WiFi) error     { return f.with(func() { f.wifi = w }) }
func (f *fake) Update() error          { return f.with(func() { f.updates++ }) }
func (f *fake) Erase() error           { return f.with(func() { f.erased = true }) }
func (f *fake) Remove(id string) error { return f.with(func() { delete(f.apps, id) }) }
func (f *fake) Tell(n Notice) error {
	if f.noOne == nil {
		f.told = append(f.told, n.ID)
	}
	return f.noOne
}
func (f *fake) Apps() (map[string]bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	have := map[string]bool{}
	for id := range f.apps {
		have[id] = true
	}
	return have, nil
}
func (f *fake) Install(id string) error {
	if f.failInstall == nil {
		return f.with(func() { f.apps[id] = true })
	}
	return f.failInstall
}

// The program joins once per code, does what the cell wants and undoes it,
// takes away only the apps it brought, and says what it could not do.
func TestAgent(t *testing.T) {
	var mu sync.Mutex
	var want Wants
	var last Report
	joins := 0
	cell := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if strings.HasSuffix(r.URL.Path, "/join") {
			joins++
			_, _ = w.Write([]byte(`{"key":"k"}`))
			return
		}
		if r.Header.Get("Device-Key") != "k" {
			t.Errorf("key %q", r.Header.Get("Device-Key"))
		}
		last = Report{}
		_ = json.NewDecoder(r.Body).Decode(&last)
		_ = json.NewEncoder(w).Encode(want)
	}))
	defer cell.Close()
	dir := t.TempDir()
	program := filepath.Join(dir, "program")
	if err := errors.Join(os.WriteFile(program, []byte("x"), 0o600), os.WriteFile(filepath.Join(dir, "config"), []byte(`{"host":"api.x","code":"c"}`), 0o600)); err != nil {
		t.Fatal(err)
	}
	f := &fake{apps: map[string]bool{"org.own.App": true}}
	a := &Agent{System: f, Config: filepath.Join(dir, "config"), State: filepath.Join(dir, "state", "state.json"), Program: program, HTTP: cell.Client(), Log: slog.New(slog.DiscardHandler), Base: cell.URL}
	if err := a.init(); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	go a.slow(ctx)
	round := func(w Wants) {
		t.Helper()
		mu.Lock()
		want = w
		mu.Unlock()
		if _, err := a.round(ctx); err != nil {
			t.Fatal(err)
		}
	}
	until := func(what string, ok func() bool) {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
			f.mu.Lock()
			a.mu.Lock()
			done := ok()
			a.mu.Unlock()
			f.mu.Unlock()
			if done {
				return
			}
		}
		t.Fatalf("never: %s", what)
	}

	full := Wants{Apps: []string{"org.own.App", "org.new.App"}, Updates: true, Screen: 10, WiFi: &WiFi{"Office", "secret"}, Shut: []string{"a.x"}, Lock: "lost", Tell: &Notice{ID: "1"}}
	round(full)
	until("everything is done", func() bool { return f.apps["org.new.App"] && f.updates == 1 && !a.busy })
	round(full)
	if f.lock != "lost" || f.screen != 10 || f.wifi == nil || len(f.shut) != 1 || !slices.Equal(f.told, []string{"1"}) || joins != 1 {
		t.Errorf("%+v, joins %d", f, joins)
	}
	round(full)
	if !last.Done.Locked || !last.Done.Shut || last.Updated == nil || last.Done.Apps["org.new.App"] != "" || len(last.Done.Apps) != 2 {
		t.Errorf("the report: %+v", last)
	}

	// A cell that does not know it any more: it lets go of everything but
	// the lock and the apps.
	round(Wants{Off: true})
	if f.lock != "lost" || len(f.shut) != 0 || f.screen != 0 || f.wifi != nil || !f.apps["org.new.App"] {
		t.Errorf("off: %+v", f)
	}
	round(Wants{})
	until("only its own app goes", func() bool { return !f.apps["org.new.App"] && !a.busy })
	if f.lock != "" || !f.apps["org.own.App"] {
		t.Errorf("found: %+v", f)
	}

	f.failInstall = errors.New("no space")
	round(Wants{Apps: []string{"org.big.App"}})
	until("the failure is known", func() bool { return a.done.Apps["org.big.App"] == "no space" })
	round(Wants{Apps: []string{"org.big.App"}})
	if last.Done.Apps["org.big.App"] != "no space" {
		t.Errorf("the failure is not told: %+v", last.Done)
	}

	// Off the list and on it again: tried at once, not in an hour.
	round(Wants{})
	until("nothing is wanted", func() bool { return len(a.done.Apps) == 0 && len(a.tried) == 0 && !a.busy })
	f.failInstall = nil
	round(Wants{Apps: []string{"org.big.App"}})
	until("it is there", func() bool { return f.apps["org.big.App"] && a.done.Apps["org.big.App"] == "" && !a.busy })

	// A lock that worked only in part is no lock to the cell, and goes too.
	f.failLock = errors.New("a session stays")
	round(Wants{Lock: "lost"})
	round(Wants{Lock: "lost"})
	if last.Done.Locked || last.Done.Failed["lock"] == "" {
		t.Errorf("half locked: %+v", last.Done)
	}
	f.failLock = nil
	select {
	case <-a.news:
	default:
	}
	round(Wants{})
	if f.lock != "" {
		t.Error("half locked, it never unlocks")
	}
	if len(a.news) != 1 {
		t.Error("the cell hears of the lock a minute late")
	}
	<-a.news
	round(Wants{})
	if len(a.news) != 0 {
		t.Error("it reports without a pause")
	}

	round(Wants{Erase: true})
	if !f.erased || !last.Done.Erasing {
		t.Errorf("erase: %v, told %v", f.erased, last.Done.Erasing)
	}
}
