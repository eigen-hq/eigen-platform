// Package mover copies a company's mail, calendars, contacts and files from
// Microsoft 365 or Google Workspace into the cell (E-960). It runs two
// tools, Vandelay for mail and what comes with it and rclone for files, and
// does what the platform API tells it (switchover.Work); the API decides
// who comes along and when, and only it can act in people's apps.
package mover

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/switchover"
)

// Mover copies while the API has work for it.
type Mover struct {
	// API is the platform API, Key the mover's own for it.
	API *url.URL
	Key string
	// Mail is the cell's mail server with its management, MailPassword its
	// admin's.
	Mail         *url.URL
	MailPassword string
	// Front is where the mail tool finds that server. It stays the same: the
	// tool goes on with a copy only at the address it began with.
	Front string
	// Dir keeps what must survive a restart, Secrets is in memory.
	Dir, Secrets string
	// Vandelay and Rclone are the two programs.
	Vandelay, Rclone string
	HTTP             *http.Client
	Log              *slog.Logger
	// Hour is how long an hour takes; tests make it short.
	Hour time.Duration

	mu       sync.Mutex
	progress map[string]*switchover.Progress
	trouble  string
}

const (
	askEvery = 5 * time.Second
	// again is how long a part that failed waits.
	again = 5 * time.Minute
	// news is how often files and calendars are looked through once more
	// before the switch.
	news = time.Hour
	// filesAtOnce is how many people's files run at a time.
	filesAtOnce = 2
)

func randomText() string { return rand.Text() }

// every is d in the hours of this mover.
func (m *Mover) every(d time.Duration) time.Duration {
	if m.Hour == 0 {
		return d
	}
	return time.Duration(float64(d) * float64(m.Hour) / float64(time.Hour))
}

// Run works until ctx ends.
func (m *Mover) Run(ctx context.Context) error {
	a := &apps{api: m.API, key: m.Key, own: randomText()}
	if err := a.open(); err != nil {
		return err
	}
	defer a.close()
	var now *shift
	defer func() { now.end() }()
	for {
		w, err := m.ask(ctx)
		switch {
		case err != nil:
			// The API restarts or updates: what runs goes on.
			m.Log.Warn("no word from the platform", "error", err)
		case w == nil:
			now.end()
			now = nil
		default:
			if now == nil || now.id != w.ID {
				now.end()
				if err := m.begin(w.ID); err != nil {
					return err
				}
				now = &shift{m: m, id: w.ID, apps: a, busy: map[string]bool{}, room: make(chan struct{}, filesAtOnce)}
			}
			now.give(ctx, w)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(m.every(askEvery)):
		}
	}
}

// begin clears what another move left.
func (m *Mover) begin(id string) error {
	m.mu.Lock()
	m.progress, m.trouble = map[string]*switchover.Progress{}, ""
	m.mu.Unlock()
	mark := filepath.Join(m.Dir, "move")
	if was, err := os.ReadFile(mark); err == nil && string(was) == id { //nolint:gosec // the mover's own file
		return nil
	}
	for _, d := range []string{"mail", "dates"} {
		if err := os.RemoveAll(filepath.Join(m.Dir, d)); err != nil {
			return err
		}
	}
	return os.WriteFile(mark, []byte(id), 0o600)
}

// ask tells the API how far everything is and reads what to do; nil:
// nothing.
func (m *Mover) ask(ctx context.Context) (*switchover.Work, error) {
	m.mu.Lock()
	rep := switchover.Report{Trouble: m.trouble, Progress: map[string]switchover.Progress{}}
	if raw, err := os.ReadFile(filepath.Join(m.Dir, "move")); err == nil {
		rep.ID = string(raw)
	}
	for k, p := range m.progress {
		rep.Progress[k] = *p
	}
	raw, err := json.Marshal(rep)
	m.mu.Unlock()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.API.JoinPath("/v0/switchover/work").String(), bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+m.Key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := m.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, err
	}
	switch resp.StatusCode {
	case http.StatusNoContent:
		return nil, nil
	case http.StatusOK:
		var w switchover.Work
		return &w, json.Unmarshal(body, &w)
	}
	return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, tail(string(body)))
}

// set notes how far a part of an errand is.
func (m *Mover) set(key string, change func(p *switchover.Progress)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.progress[key]
	if p == nil {
		p = &switchover.Progress{}
		m.progress[key] = p
	}
	change(p)
}

func (m *Mover) at(key string) switchover.Progress {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p := m.progress[key]; p != nil {
		return *p
	}
	return switchover.Progress{}
}

// shift is the work on one move.
type shift struct {
	m    *Mover
	id   string
	apps *apps
	// mail is what the mail tool runs with; stop ends it.
	mail [32]byte
	stop context.CancelFunc
	wg   sync.WaitGroup
	mu   sync.Mutex
	busy map[string]bool
	room chan struct{}
	// others ends files and calendars.
	others context.CancelFunc
	ctx    context.Context
}

// end stops everything of the shift and waits for it.
func (s *shift) end() {
	if s == nil {
		return
	}
	for _, stop := range []context.CancelFunc{s.stop, s.others} {
		if stop != nil {
			stop()
		}
	}
	s.wg.Wait()
}

// once runs do in the background; false: one of the name runs already.
func (s *shift) once(name string, do func()) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy[name] {
		return false
	}
	s.busy[name] = true
	s.wg.Go(func() {
		defer func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			delete(s.busy, name)
		}()
		do()
	})
	return true
}

// give brings what runs to what the work says now.
func (s *shift) give(ctx context.Context, w *switchover.Work) {
	if s.ctx == nil {
		s.ctx, s.others = context.WithCancel(ctx)
	}
	s.runMail(ctx, w)
	for i := range w.Errands {
		e := &w.Errands[i]
		p := s.m.at(e.Key)
		if e.Files != "" && s.due(p.Files, w.Round, nil) {
			s.once("files "+e.Key, func() {
				select {
				case s.room <- struct{}{}:
				case <-s.ctx.Done():
					return
				}
				defer func() { <-s.room }()
				var before switchover.Part
				if p.Files != nil {
					before = *p.Files
				}
				keep := func(n switchover.Part) {
					n.Bytes, n.Round, n.At = max(n.Bytes, before.Bytes), before.Round, before.At
					if n.State != switchover.Running {
						at := time.Now().UTC()
						n.At, n.Round = &at, w.Round
					}
					s.m.set(e.Key, func(p *switchover.Progress) { p.Files = &n })
				}
				keep(switchover.Part{State: switchover.Running, Here: before.Here})
				keep(s.m.files(s.ctx, w, e, s.apps, keep))
			})
		}
	}
	s.once("dates", func() {
		for i := range w.Errands {
			e := &w.Errands[i]
			p := s.m.at(e.Key)
			if !e.Dates || e.Mailbox == "" || p.Mail == nil || p.Mail.State != switchover.Done || !s.due(p.Dates, w.Round, p.Mail.At) || s.ctx.Err() != nil {
				continue
			}
			n := s.m.dates(s.ctx, w, e, s.apps)
			at := time.Now().UTC()
			n.At, n.Round = &at, w.Round
			s.m.set(e.Key, func(p *switchover.Progress) { p.Dates = &n })
		}
	})
}

// due tells whether a part runs now: it never did, the platform asked once
// more, it failed a while ago, or there may be news (since, where known).
func (s *shift) due(p *switchover.Part, round int, since *time.Time) bool {
	switch {
	case p == nil || p.At == nil || p.Round < round:
		return true
	case p.State == switchover.Failed:
		return time.Since(*p.At) > s.m.every(again)
	case since != nil && !since.After(*p.At):
		return false
	}
	return time.Since(*p.At) > s.m.every(news)
}

// runMail keeps the mail tool running with what the work says of mail, and
// reads how far it is.
func (s *shift) runMail(ctx context.Context, w *switchover.Work) {
	of := struct {
		Access switchover.Access
		Domain string
		Boxes  map[string]string
	}{w.Access, w.Domain, map[string]string{}}
	for _, e := range w.Errands {
		if e.Mailbox != "" {
			of.Boxes[e.Key] = e.Mailbox
		}
	}
	raw, _ := json.Marshal(of)
	switch sum := sha256.Sum256(raw); {
	case s.stop != nil && sum != s.mail:
		// Somebody came along, or the domain moved: with a new plan it goes
		// on where it was, once it ended the step it is in.
		s.stop()
		s.stop = nil
	case s.stop == nil && len(of.Boxes) > 0:
		run, stop := context.WithCancel(ctx)
		if !s.once("mail", func() { s.keepMail(run, w) }) {
			stop()
			break
		}
		s.mail, s.stop = sum, stop
	}
	s.once("look", func() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(s.m.every(askEvery)):
		}
		parts, err := s.m.readMail(ctx, w)
		if err != nil {
			s.m.Log.Warn("how far the mail is", "error", err)
			return
		}
		for k, p := range parts {
			if _, ours := of.Boxes[k]; !ours {
				continue
			}
			s.m.set(k, func(x *switchover.Progress) { x.Mail = p })
			if p.State != switchover.Waiting {
				s.m.fails("")
			}
		}
	})
}

// keepMail runs the mail tool until ctx ends, again after a while when it
// stops.
func (s *shift) keepMail(ctx context.Context, w *switchover.Work) {
	for wait := s.m.every(30 * time.Second); ctx.Err() == nil; wait = min(2*wait, s.m.every(again)) {
		if err := s.m.mail(ctx, w); err != nil {
			s.m.Log.Error("the mail stands still", "error", err)
			s.m.fails(err.Error())
		}
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
	}
}

// fails notes why no mail comes at all, "" once some does.
func (m *Mover) fails(why string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.trouble = tail(why)
}
