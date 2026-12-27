//go:build linux

package device

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Linux is a computer with systemd and dpkg or rpm.
type Linux struct {
	// Root is where its files are; "/" but in tests.
	Root string
	// Do runs a command and answers what it printed.
	Do func(d time.Duration, name string, args ...string) (string, error)
}

// Here is the system this program runs on.
func Here() System { return &Linux{Root: "/", Do: command} }

func command(d time.Duration, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C.UTF-8", "DEBIAN_FRONTEND=noninteractive")
	var out, errs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errs
	if err := cmd.Run(); err != nil {
		return out.String(), fmt.Errorf("%s: %w: %s", name, err, cmp.Or(last(errs.String()), last(out.String())))
	}
	return out.String(), nil
}

// last is the last line that says something, where the tools put why.
func last(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	l := strings.TrimSpace(lines[len(lines)-1])
	return l[:min(len(l), 300)]
}

// Quick is for looking, long for what downloads and installs.
const (
	quick = 20 * time.Second
	long  = 2 * time.Hour
)

// packages runs a package tool in a unit of its own: an update that
// restarts this program must not end the update halfway.
func (l *Linux) packages(args ...string) error {
	_, err := l.Do(long, "systemd-run", append([]string{"--quiet", "--wait", "--collect", "--pipe", "--property=Environment=DEBIAN_FRONTEND=noninteractive LC_ALL=C.UTF-8"}, args...)...)
	return err
}

func (l *Linux) path(p string) string { return filepath.Join(l.Root, p) }

func (l *Linux) read(p string) string {
	b, err := os.ReadFile(l.path(p))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func (l *Linux) deb() bool {
	_, err := os.Stat(l.path("/var/lib/dpkg/status"))
	return err == nil
}

// ID is the board's id, else the installation's; hashed, as it needs to
// tell apart and nothing else.
func (l *Linux) ID() string {
	id := strings.ToLower(l.read("/sys/class/dmi/id/product_uuid"))
	if len(id) != 36 || strings.HasPrefix(id, "00000000") || strings.HasPrefix(id, "ffffffff") || strings.HasPrefix(id, "03000200-0400-0500") {
		id = l.read("/etc/machine-id")
	}
	sum := sha256.Sum256([]byte("cell-device " + id))
	return hex.EncodeToString(sum[:16])
}

func (l *Linux) Facts() Report {
	osr := map[string]string{}
	for line := range strings.Lines(l.read("/etc/os-release")) {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
			osr[k] = strings.Trim(v, `"'`)
		}
	}
	r := Report{Name: l.read("/proc/sys/kernel/hostname"), OS: osr["NAME"], Version: osr["VERSION"]}
	if r.OS == "" {
		r.OS = "Linux"
	}
	if r.Version == "" {
		r.Version = osr["VERSION_ID"]
	}
	dmi := func(f string) string {
		v := l.read("/sys/class/dmi/id/" + f)
		if slices.Contains([]string{"to be filled by o.e.m.", "default string", "system product name", "system manufacturer", "none", "not specified"}, strings.ToLower(v)) {
			return ""
		}
		return v
	}
	r.Vendor, r.Model, r.Serial = dmi("sys_vendor"), dmi("product_name"), dmi("product_serial")
	if v := dmi("product_version"); strings.EqualFold(r.Vendor, "lenovo") && v != "" {
		r.Model = v // Lenovo keeps the name people know there
	}
	if disk := l.rootDisk(); disk != "" {
		yes := l.encrypted(disk, 0)
		r.Encrypted = &yes
	}
	var st syscall.Statfs_t
	if syscall.Statfs(l.path("/"), &st) == nil {
		r.Size, r.Free = int64(st.Blocks)*st.Bsize, int64(st.Bavail)*st.Bsize //nolint:gosec // a disk's size fits
	}
	r.Updated, r.Restart = l.updated()
	return r
}

// rootDisk is the block device / is on, as /sys/class/block names it; empty
// for one that is none (ZFS, a container).
func (l *Linux) rootDisk() string {
	f, err := os.Open(l.path("/proc/self/mountinfo"))
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	dev, number := "", ""
	for s := bufio.NewScanner(f); s.Scan(); {
		at, rest, ok := strings.Cut(s.Text(), " - ")
		fields, src := strings.Fields(at), strings.Fields(rest)
		if ok && len(fields) > 4 && len(src) > 1 && fields[4] == "/" {
			dev, number = src[1], fields[2]
		}
	}
	if !strings.HasPrefix(dev, "/dev/") {
		return ""
	}
	// Started without an initial system, Linux only says /dev/root.
	if p, err := os.Readlink(l.path("/sys/dev/block/" + number)); err == nil {
		return filepath.Base(p)
	}
	if p, err := filepath.EvalSymlinks(l.path(dev)); err == nil {
		dev = p
	}
	name := filepath.Base(dev)
	if _, err := os.Stat(l.path("/sys/class/block/" + name)); err != nil {
		return ""
	}
	return name
}

// encrypted is whether everything of a block device lies on an encrypted
// one.
func (l *Linux) encrypted(name string, depth int) bool {
	at := "/sys/class/block/" + name
	if strings.HasPrefix(l.read(at+"/dm/uuid"), "CRYPT-") {
		return true
	}
	under, err := os.ReadDir(l.path(at + "/slaves"))
	if err != nil || len(under) == 0 || depth > 8 {
		return false
	}
	for _, d := range under {
		if !l.encrypted(d.Name(), depth+1) {
			return false
		}
	}
	return true
}

// updated is when a package every update touches last changed, and whether
// one waits for a restart.
func (l *Linux) updated() (*time.Time, *bool) {
	var newest time.Time
	restart := false
	if l.deb() {
		for _, pattern := range []string{"/var/lib/dpkg/info/linux-image-*.list", "/var/lib/dpkg/info/libc6*.list", "/var/lib/dpkg/info/systemd.list", "/var/lib/apt/periodic/upgrade-stamp"} {
			files, _ := filepath.Glob(l.path(pattern)) // the patterns are fixed
			for _, f := range files {
				if st, err := os.Stat(f); err == nil && st.ModTime().After(newest) {
					newest = st.ModTime()
				}
			}
		}
		_, err := os.Stat(l.path("/run/reboot-required"))
		restart = err == nil
	} else {
		// rpm answers what it has and fails for what is missing.
		out, _ := l.Do(quick, "rpm", "-q", "--qf", "%{INSTALLTIME} %{NAME} %{VERSION}-%{RELEASE}.%{ARCH}\n", "kernel-core", "glibc", "systemd", "openssl-libs")
		kernel, at := "", int64(0)
		for line := range strings.Lines(out) {
			f := strings.Fields(line)
			if len(f) != 3 {
				continue
			}
			n, err := strconv.ParseInt(f[0], 10, 64)
			if err != nil {
				continue
			}
			if t := time.Unix(n, 0); t.After(newest) {
				newest = t
			}
			if f[1] == "kernel-core" && n >= at {
				kernel, at = f[2], n
			}
		}
		restart = kernel != "" && kernel != l.read("/proc/sys/kernel/osrelease")
	}
	if newest.IsZero() {
		return nil, nil
	}
	newest = newest.UTC()
	return &newest, &restart
}

// put writes a file unless it holds that already; empty takes it away.
func (l *Linux) put(p, text string, mode os.FileMode) (changed bool, err error) {
	at := l.path(p)
	is, err := os.ReadFile(at)
	switch {
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return false, err
	case text == "" && err != nil, text != "" && err == nil && string(is) == text:
		return false, nil
	case text == "":
		return true, os.Remove(at)
	}
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		return false, err
	}
	return true, writeFile(at, []byte(text), mode)
}

// lockMark ends the message in /etc/nologin, so that only ours is taken
// away.
const lockMark = "\n(Company computer)\n"

func (l *Linux) Lock(message string) error {
	const file = "/etc/nologin"
	if message == "" {
		if b, err := os.ReadFile(l.path(file)); err == nil && strings.HasSuffix(string(b), lockMark) {
			_, err := l.put(file, "", 0)
			return err
		}
		return nil
	}
	if _, err := l.put(file, message+lockMark, 0o644); err != nil {
		return err
	}
	open, err := l.sessions()
	if err != nil {
		return err
	}
	for _, s := range open {
		_, e := l.Do(quick, "loginctl", "terminate-session", s.id)
		err = errors.Join(err, e)
	}
	return err
}

type session struct{ id, user, uid, kind string }

// sessions are those of people, without the sign-in screen's own.
func (l *Linux) sessions() ([]session, error) {
	out, err := l.Do(quick, "loginctl", "list-sessions", "--no-legend")
	if err != nil {
		return nil, err
	}
	var all []session
	for line := range strings.Lines(out) {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		show, err := l.Do(quick, "loginctl", "show-session", f[0], "-p", "Class", "-p", "Name", "-p", "User", "-p", "Type")
		if err != nil {
			continue // it ended meanwhile
		}
		p := map[string]string{}
		for kv := range strings.Lines(show) {
			k, v, _ := strings.Cut(strings.TrimSpace(kv), "=")
			p[k] = v
		}
		if p["Class"] == "user" {
			all = append(all, session{f[0], p["Name"], p["User"], p["Type"]})
		}
	}
	return all, nil
}

const (
	shutBegin = "# Company apps are closed on this computer (cell-device)\n"
	shutEnd   = "# end of cell-device\n"
)

// Shut names the addresses in /etc/hosts as going nowhere: every browser
// and program on the computer reads it.
func (l *Linux) Shut(hosts []string) error {
	at := l.path("/etc/hosts")
	b, err := os.ReadFile(at)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	text := string(b)
	if before, rest, ok := strings.Cut(text, shutBegin); ok {
		_, after, _ := strings.Cut(rest, shutEnd)
		text = before + after
	}
	if len(hosts) > 0 {
		if text != "" && !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		text += shutBegin
		for _, h := range hosts {
			if hostName.MatchString(h) {
				text += "0.0.0.0 " + h + "\n:: " + h + "\n"
			}
		}
		text += shutEnd
	}
	if text == string(b) {
		return nil
	}
	// In place: a sandboxed browser holds on to the file it saw at its start.
	return os.WriteFile(at, []byte(text), 0o644) //nolint:gosec // everyone reads this file
}

var hostName = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]*[a-z0-9])?$`)

// Screen sets it for GNOME (and what builds on it) and for KDE, as a rule
// the person cannot loosen.
func (l *Linux) Screen(minutes int) error {
	var set, locks, kde string
	if minutes > 0 {
		set = fmt.Sprintf("[org/gnome/desktop/session]\nidle-delay=uint32 %d\n\n[org/gnome/desktop/screensaver]\nlock-enabled=true\nlock-delay=uint32 0\n", minutes*60)
		locks = "/org/gnome/desktop/session/idle-delay\n/org/gnome/desktop/screensaver/lock-enabled\n/org/gnome/desktop/screensaver/lock-delay\n"
		kde = fmt.Sprintf("[Daemon][$i]\nAutolock=true\nTimeout=%d\nLockGrace=0\n", minutes)
	}
	const profile = "/etc/dconf/profile/user"
	if p := l.read(profile); minutes > 0 && !slices.Contains(strings.Fields(p), "system-db:local") {
		if p == "" {
			p = "user-db:user"
		}
		if _, err := l.put(profile, p+"\nsystem-db:local\n", 0o644); err != nil {
			return err
		}
	}
	a, err := l.put("/etc/dconf/db/local.d/90-cell-device", set, 0o644)
	b, err2 := l.put("/etc/dconf/db/local.d/locks/90-cell-device", locks, 0o644)
	_, err3 := l.put("/etc/xdg/kscreenlockerrc", kde, 0o644)
	if err := errors.Join(err, err2, err3); err != nil {
		return err
	}
	if a || b {
		if _, err := l.Do(quick, "dconf", "update"); err != nil && !errors.Is(err, exec.ErrNotFound) {
			return err
		}
	}
	return nil
}

// WiFi keeps the network for everyone on the computer, so it is there
// before anybody signs in and while the computer is locked.
func (l *Linux) WiFi(w *WiFi) error {
	text := ""
	if w != nil {
		esc := func(s string) string { return strings.ReplaceAll(s, `\`, `\\`) }
		// The name as bytes: the one form that takes every name.
		ssid := ""
		for _, b := range []byte(w.Name) {
			ssid += strconv.Itoa(int(b)) + ";"
		}
		text = "[connection]\nid=" + esc(w.Name) + "\nuuid=5d3f0c1e-7c0b-4c56-9f0e-00ce11de71ce\ntype=wifi\n\n[wifi]\nmode=infrastructure\nssid=" + ssid +
			"\n\n[wifi-security]\nkey-mgmt=wpa-psk\npsk=" + esc(w.Password) + "\n\n[ipv4]\nmethod=auto\n\n[ipv6]\nmethod=auto\n"
	}
	changed, err := l.put("/etc/NetworkManager/system-connections/cell-device.nmconnection", text, 0o600)
	if err != nil || !changed {
		return err
	}
	_, err = l.Do(quick, "nmcli", "connection", "reload")
	if errors.Is(err, exec.ErrNotFound) {
		return errors.New("this computer has no NetworkManager to give the network to")
	}
	return err
}

func (l *Linux) Tell(n Notice) error {
	open, err := l.sessions()
	if err != nil {
		return err
	}
	err = errors.New("nobody is signed in")
	for _, s := range open {
		if s.kind != "wayland" && s.kind != "x11" {
			continue
		}
		_, e := l.Do(quick, "runuser", "-u", s.user, "--", "env", "DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/"+s.uid+"/bus",
			"notify-send", "--urgency=critical", "--app-name=Company computer", "--icon=dialog-information", "--", n.Title, n.Text)
		if e == nil {
			err = nil
		} else if err != nil {
			err = e
		}
	}
	return err
}

// The apps come from Flathub as Flatpaks: the same on every distribution,
// each in a sandbox of its own.
const (
	store    = "flathub"
	storeURL = "https://dl.flathub.org/repo/flathub.flatpakrepo"
)

func (l *Linux) Apps() (map[string]bool, error) {
	out, err := l.Do(quick, "flatpak", "list", "--system", "--app", "--columns=application")
	if err != nil {
		return nil, err
	}
	have := map[string]bool{}
	for _, id := range strings.Fields(out) {
		have[id] = true
	}
	return have, nil
}

func (l *Linux) Install(app string) error {
	if _, err := l.Do(quick, "flatpak", "--version"); err != nil {
		if err := l.add("flatpak"); err != nil {
			return err
		}
	}
	if err := l.packages("flatpak", "remote-add", "--system", "--if-not-exists", store, storeURL); err != nil {
		return err
	}
	// A distribution may bring the store switched off or cut down.
	if err := l.packages("flatpak", "remote-modify", "--system", "--enable", "--no-filter", store); err != nil {
		return err
	}
	return l.packages("flatpak", "install", "--system", "--noninteractive", "-y", store, app)
}

func (l *Linux) Remove(app string) error {
	return l.packages("flatpak", "uninstall", "--system", "--noninteractive", "-y", app)
}

func (l *Linux) add(pkg string) error {
	if !l.deb() {
		return l.packages("dnf", "-y", "install", pkg)
	}
	if err := l.lists(); err != nil {
		return err
	}
	return l.packages("apt-get", "-y", "-o", "DPkg::Lock::Timeout=600", "install", pkg)
}

// lists reads apt's lists of packages anew. While the computer's own updates
// read them it waits, 10 minutes at most: apt-get does so by itself for dpkg
// (DPkg::Lock::Timeout), but never for the lists.
func (l *Linux) lists() error {
	for end := time.Now().Add(10 * time.Minute); ; time.Sleep(5 * time.Second) {
		err := l.packages("apt-get", "update")
		if err == nil || !strings.Contains(err.Error(), "Unable to lock") || time.Now().After(end) {
			return err
		}
	}
}

func (l *Linux) Update() error {
	var err error
	if l.deb() {
		if err = l.lists(); err == nil {
			// The person's own changes to a program's settings stay.
			err = l.packages("apt-get", "-y", "-o", "DPkg::Lock::Timeout=600", "-o", "Dpkg::Options::=--force-confdef", "-o", "Dpkg::Options::=--force-confold", "--with-new-pkgs", "upgrade")
		}
	} else {
		err = l.packages("dnf", "-y", "--refresh", "upgrade")
	}
	if have, e := l.Apps(); e == nil && len(have) > 0 {
		err = errors.Join(err, l.packages("flatpak", "update", "--system", "--noninteractive", "-y"))
	}
	return err
}
