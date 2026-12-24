package mover

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/switchover"
)

// maxLeft is how many names of what does not come along are kept.
const maxLeft = 20

// files copies one errand's files with rclone into the new folder. What is
// there already stays, and so does a file somebody changed here since.
// tell gets how far it is while it runs.
func (m *Mover) files(ctx context.Context, w *switchover.Work, e *switchover.Errand, a *apps, tell func(switchover.Part)) switchover.Part {
	p := switchover.Part{State: switchover.Running}
	fail := func(err error) switchover.Part {
		p.State, p.Raw = switchover.Failed, tail(err.Error())
		return p
	}
	dir, err := os.MkdirTemp(m.Secrets, "files")
	if err != nil {
		return fail(err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	from, err := source(w, e)
	if err != nil {
		return fail(err)
	}
	pass, err := m.obscure(ctx, a.own)
	if err != nil {
		return fail(err)
	}
	to := section("here", map[string]string{"type": "webdav", "url": a.here + strings.TrimSuffix(e.Files, "/"), "vendor": cmp.Or(e.Vendor, "other"), "user": e.Key, "pass": pass})
	conf := filepath.Join(dir, "rclone.conf")
	if err := os.WriteFile(conf, []byte(from+to), 0o600); err != nil {
		return fail(err)
	}
	// Once more for what did not come at once; each run counts anew.
	for range 3 {
		if p, err = m.copyFiles(ctx, conf, dir, e.Folder, tell); err == nil || p.LeftOver == 0 || ctx.Err() != nil {
			break
		}
	}
	// A few files the provider does not hand over are no reason to hold up
	// the rest: they are named instead.
	if ctx.Err() != nil || err != nil && (p.LeftOver == 0 || p.Here == 0) {
		return fail(cmp.Or(err, ctx.Err()))
	}
	p.State = switchover.Done
	return p
}

// copyFiles runs rclone once.
func (m *Mover) copyFiles(ctx context.Context, conf, dir, folder string, tell func(switchover.Part)) (switchover.Part, error) {
	p := switchover.Part{State: switchover.Running}
	cmd := exec.CommandContext(ctx, m.Rclone, "copy", "there:", "here:"+folder, "--config", conf, "--update", //nolint:gosec // our own tool and arguments
		"--use-json-log", "--log-level", "INFO", "--stats", "3s", "--stats-log-level", "NOTICE",
		"--transfers", "4", "--checkers", "8", "--retries", "1", "--create-empty-src-dirs", "--cache-dir", dir)
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = 10 * time.Second
	said, err := cmd.StderrPipe()
	if err != nil {
		return p, err
	}
	if err := cmd.Start(); err != nil {
		return p, err
	}
	var wrong last
	left := map[string]string{}
	lines := bufio.NewScanner(said)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		var l struct {
			Level  string `json:"level"`
			Msg    string `json:"msg"`
			Object string `json:"object"`
			Stats  *struct {
				Bytes     int64 `json:"bytes"`
				Checks    int64 `json:"checks"`
				Transfers int64 `json:"transfers"`
			} `json:"stats"`
		}
		if json.Unmarshal(lines.Bytes(), &l) != nil {
			_, _ = wrong.Write(lines.Bytes())
			continue
		}
		switch {
		case l.Stats != nil:
			p.Here, p.Bytes = l.Stats.Checks+l.Stats.Transfers, l.Stats.Bytes
			tell(p)
		case strings.HasPrefix(l.Msg, "No export formats found"), strings.HasPrefix(l.Msg, "Can't download"):
			// A Google form or site: nothing of it is a file.
			left[l.Object] = l.Msg
		case l.Level == "error" || l.Level == "critical":
			if l.Object != "" {
				left[l.Object] = l.Msg
			}
			_, _ = wrong.Write([]byte(strings.TrimSpace(l.Object + " " + l.Msg)))
		case strings.HasPrefix(l.Msg, "Copied"):
			delete(left, l.Object)
		}
	}
	err = cmd.Wait()
	p.LeftOver = len(left)
	for name := range left {
		p.Left = append(p.Left, name)
	}
	slices.Sort(p.Left)
	p.Left = p.Left[:min(len(p.Left), maxLeft)]
	if err != nil {
		err = fmt.Errorf("%w: %s", err, wrong.String())
	}
	return p, err
}

// source is rclone's side of the provider.
func source(w *switchover.Work, e *switchover.Errand) (string, error) {
	switch w.Access.Provider {
	case switchover.Google:
		var key any
		if err := json.Unmarshal([]byte(w.Access.Key), &key); err != nil {
			return "", fmt.Errorf("the key: %w", err)
		}
		one, err := json.Marshal(key)
		if err != nil {
			return "", err
		}
		v := map[string]string{"type": "drive", "scope": "drive.readonly", "service_account_credentials": string(one), "impersonate": e.Reader,
			"export_formats": "docx,xlsx,pptx,svg", "acknowledge_abuse": "false", "skip_dangling_shortcuts": "true"}
		if e.Team {
			v["team_drive"] = e.Drive
		}
		return section("there", v), nil
	case switchover.Microsoft:
		kind := "business"
		if e.Team {
			kind = "documentLibrary"
		}
		return section("there", map[string]string{"type": "onedrive", "client_credentials": "true", "tenant": w.Access.Tenant, "client_id": w.Access.ClientID,
			"client_secret": w.Access.ClientSecret, "drive_id": e.Drive, "drive_type": kind}), nil
	}
	return "", fmt.Errorf("no files from %q", w.Access.Provider)
}

// section is one remote of rclone's config.
func section(name string, v map[string]string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "[%s]\n", name)
	for k, x := range v {
		fmt.Fprintf(&b, "%s = %s\n", k, strings.NewReplacer("\n", " ", "\r", " ").Replace(x))
	}
	return b.String()
}

// obscure is a password as rclone's config wants it.
func (m *Mover) obscure(ctx context.Context, s string) (string, error) {
	cmd := exec.CommandContext(ctx, m.Rclone, "obscure", "-") //nolint:gosec // our own tool
	cmd.Stdin = strings.NewReader(s)
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}
