package mover

import (
	"bufio"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/switchover"
)

// mailEvery is how often what is new at the provider comes over once the
// first copy is here.
const mailEvery = 15 * time.Minute

// mail runs Vandelay for all mailboxes of the work until ctx ends or it
// stops. It keeps what it read in its folder and goes on from there, and
// once everything is here it looks for news every mailEvery by itself.
func (m *Mover) mail(ctx context.Context, w *switchover.Work) error {
	asked := ctx
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	f := &front{server: m.Mail, password: m.MailPassword, own: randomText()}
	if err := f.open(m.Front); err != nil {
		return err
	}
	defer f.close()
	plan := filepath.Join(m.Secrets, "plan.toml")
	text, env, err := m.plan(w, f.here)
	if err == nil {
		err = os.WriteFile(plan, []byte(text), 0o600)
	}
	if err == nil {
		err = os.WriteFile(m.vault(), []byte(m.vaultKey()+"\n"), 0o600)
	}
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(m.project(), "state.sqlite")); errors.Is(err, os.ErrNotExist) {
		if out, err := m.vandelay(ctx, "init", "--project", m.project(), "--scope", "server").CombinedOutput(); err != nil {
			return fmt.Errorf("the mail tool makes no project: %w: %s", err, tail(string(out)))
		}
	}
	cmd := m.vandelay(ctx, "--project", m.project(), "--key-file", m.vault(), "run", "--plan", plan, "--color", "never", "--wait")
	cmd.Env = append(cmd.Environ(), append(env, "TARGET_PASSWORD="+f.own)...)
	// What it says goes into the pod's log; its last words say why it
	// stopped.
	said := last{failed: func(why string) {
		m.fails(why)
		// What it checks before the first mail fails for everyone and is
		// not tried again by itself.
		if !m.begun() {
			stop()
		}
	}}
	cmd.Stdout, cmd.Stderr = &said, &said
	err = cmd.Run()
	if asked.Err() != nil {
		return nil //nolint:nilerr // it was asked to stop
	}
	return fmt.Errorf("the mail tool stopped (%v): %s", err, said.String())
}

func (m *Mover) vandelay(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, m.Vandelay, append([]string{"migrate"}, args...)...) //nolint:gosec // our own tool and arguments
	// It ends its step first when asked to stop.
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = time.Minute
	return cmd
}

func (m *Mover) project() string { return filepath.Join(m.Dir, "mail") }
func (m *Mover) vault() string   { return filepath.Join(m.Secrets, "vault.key") }

// vaultKey locks what Vandelay keeps of the access on its volume; it follows
// from the mover's own key, so nothing on the volume opens it.
func (m *Mover) vaultKey() string {
	h := hmac.New(sha256.New, []byte(m.Key))
	h.Write([]byte("vandelay"))
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}

// plan is Vandelay's plan: the listed mailboxes only, nothing made or
// changed but what is in them, and no switch of its own.
func (m *Mover) plan(w *switchover.Work, server string) (text string, env []string, err error) {
	var source, list, accounts strings.Builder
	switch w.Access.Provider {
	case switchover.Google:
		key := filepath.Join(m.Secrets, "google.json")
		if err := os.WriteFile(key, []byte(w.Access.Key), 0o600); err != nil {
			return "", nil, err
		}
		fmt.Fprintf(&source, "system = \"google\"\nservice_account = %q\nadmin = %q\n", "file:"+key, w.Access.Admin)
	case switchover.Microsoft:
		fmt.Fprintf(&source, "system = \"m365\"\ntenant = %q\nclient_id = %q\nclient_secret = \"env:SOURCE_SECRET\"\n", w.Access.Tenant, w.Access.ClientID)
		env = append(env, "SOURCE_SECRET="+w.Access.ClientSecret)
	default:
		return "", nil, fmt.Errorf("no mail from %q", w.Access.Provider)
	}
	list.WriteString("address\n")
	for _, e := range w.Errands {
		if e.Mailbox == "" {
			continue
		}
		fmt.Fprintln(&list, e.Key)
		fmt.Fprintf(&accounts, "[[accounts]]\naddress = %q\ntarget = %q\n", e.Key, e.Mailbox+"@"+w.Domain)
	}
	csv := filepath.Join(m.Secrets, "accounts.csv")
	if err := os.WriteFile(csv, []byte(list.String()), 0o600); err != nil {
		return "", nil, err
	}
	return fmt.Sprintf(`format_version = 1
scope = "server"
[target]
url = %q
allow_ip = false
[target.auth]
kind = "basic"
user = "admin"
password = "env:TARGET_PASSWORD"
[source]
%s[selection]
csv = %q
include_disabled = true
[data]
files = false
[provisioning]
passwords = "external"
quotas = false
aliases = false
lists_and_groups = false
[cutover]
mode = "none"
deltas = "%ds"
parallel_accounts = 4
%s`, server, source.String(), csv, int(m.every(mailEvery).Seconds()), accounts.String()), env, nil
}

// report is what the mover reads of Vandelay's own report.
type report struct {
	Accounts []struct {
		Address string `json:"address"`
		State   struct {
			Type string `json:"type"`
		} `json:"state"`
		Failure *struct {
			Kind string `json:"kind"`
			Text string `json:"text"`
		} `json:"failure"`
		Times struct {
			Import *time.Time `json:"last_import_at"`
			Delta  *time.Time `json:"last_delta_at"`
		} `json:"times"`
		Import counts `json:"import"`
		Export counts `json:"export"`
	} `json:"accounts"`
}

type counts struct {
	Types []struct {
		Type     string `json:"type"`
		Created  int64  `json:"created"`
		Skipped  int64  `json:"skipped"`
		Failed   int64  `json:"failed"`
		Archived int64  `json:"archived"`
	} `json:"types"`
}

func (c counts) of(kind string) (archived, here, failed int64) {
	for _, t := range c.Types {
		if t.Type == kind {
			return t.Archived, t.Created + t.Skipped, t.Failed
		}
	}
	return 0, 0, 0
}

// readMail asks Vandelay how far each mailbox is.
func (m *Mover) readMail(ctx context.Context, w *switchover.Work) (map[string]*switchover.Part, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	if _, err := os.Stat(filepath.Join(m.project(), "state.sqlite")); err != nil {
		return nil, nil //nolint:nilerr // it has not begun
	}
	if out, err := m.vandelay(ctx, "--project", m.project(), "--key-file", m.vault(), "report", "--format", "json").CombinedOutput(); err != nil {
		return nil, fmt.Errorf("the mail tool's report: %w: %s", err, tail(string(out)))
	}
	files, err := filepath.Glob(filepath.Join(m.project(), "reports", "*.json"))
	if err != nil || len(files) == 0 {
		return nil, fmt.Errorf("the mail tool wrote no report (%v)", err)
	}
	slices.Sort(files)
	raw, err := os.ReadFile(files[len(files)-1]) //nolint:gosec // our own tool wrote it
	for _, f := range files {
		_ = os.Remove(f)
	}
	if err != nil {
		return nil, err
	}
	return readReport(raw, w.Round)
}

func readReport(raw []byte, round int) (map[string]*switchover.Part, error) {
	var r report
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, fmt.Errorf("the mail tool's report: %w", err)
	}
	out := map[string]*switchover.Part{}
	for _, a := range r.Accounts {
		p := &switchover.Part{State: switchover.Running, Round: round}
		var unread, refused int64
		p.Read, _, unread = a.Import.of("email")
		_, p.Here, refused = a.Export.of("email")
		_, p.Events, _ = a.Export.of("calendarevent")
		_, p.Contacts, _ = a.Export.of("contactcard")
		p.LeftOver = int(unread + refused)
		for _, at := range []*time.Time{a.Times.Import, a.Times.Delta} {
			if at != nil && (p.At == nil || at.After(*p.At)) {
				p.At = at
			}
		}
		switch a.State.Type {
		case "synced", "switched", "verified", "completed":
			p.State = switchover.Done
		case "discovered", "selected":
			p.State = switchover.Waiting
		}
		if a.Failure != nil {
			p.State, p.Raw = switchover.Failed, a.Failure.Kind+": "+tail(a.Failure.Text)
		}
		out[strings.ToLower(a.Address)] = p
	}
	return out, nil
}

// begun tells whether any mail was read yet.
func (m *Mover) begun() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range m.progress {
		if p.Mail != nil && p.Mail.State != switchover.Waiting {
			return true
		}
	}
	return false
}

// taskFailed is how Vandelay says that a step for everyone went wrong.
var taskFailed = regexp.MustCompile(`^task \d+ failed: (.+)`)

// last keeps the end of what a program says and passes all of it on to the
// pod's log.
type last struct {
	lines  []string
	failed func(why string)
}

func (l *last) Write(b []byte) (int, error) {
	s := bufio.NewScanner(bytes.NewReader(b))
	for s.Scan() {
		t := strings.TrimSpace(s.Text())
		if t == "" {
			continue
		}
		fmt.Fprintln(os.Stderr, strconv.Quote(t))
		if l.lines = append(l.lines, t); len(l.lines) > 8 {
			l.lines = l.lines[1:]
		}
		if f := taskFailed.FindStringSubmatch(t); f != nil && l.failed != nil {
			l.failed(f[1])
		}
	}
	return len(b), nil
}

func (l *last) String() string { return tail(strings.Join(l.lines, "\n")) }

// tail is the end of what a program said, short enough for a report.
func tail(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 800 {
		s = "…" + s[len(s)-800:]
	}
	return strings.ToValidUTF8(s, "")
}
