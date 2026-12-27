//go:build linux

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"unsafe"
)

// place is where the work folder is, seen from inside.
const place = "/mnt/faults"

// sandboxed runs a test where nothing can be broken. A planted fault may leave out
// the very check that keeps a deletion small, so the test sees every disk
// read-only, nothing of what hangs under /mnt, a /tmp of its own that is gone
// afterwards, no network and none of the other programs.
func sandboxed(work, dir string, env []string, args ...string) *exec.Cmd {
	c := exec.Command("/proc/self/exe", append([]string{"inside", work, dir}, args...)...)
	c.Env = env
	c.SysProcAttr = &syscall.SysProcAttr{Cloneflags: syscall.CLONE_NEWNS | syscall.CLONE_NEWNET | syscall.CLONE_NEWPID | syscall.CLONE_NEWIPC, Pdeathsig: syscall.SIGKILL}
	return c
}

// inside closes the doors and then becomes the test.
func inside(work, dir string, args []string) error {
	if os.Getpid() != 1 {
		return fmt.Errorf("not in a sandbox")
	}
	hold, err := os.Open(work) // stays in reach when /mnt or /tmp is covered
	if err != nil {
		return err
	}
	steps := []struct {
		from, to, kind string
		flags          uintptr
	}{
		{"", "/", "", syscall.MS_REC | syscall.MS_PRIVATE},
		{"tmpfs", "/mnt", "tmpfs", 0},
		{fmt.Sprintf("/proc/self/fd/%d", hold.Fd()), place, "", syscall.MS_BIND},
		{"tmpfs", "/tmp", "tmpfs", 0},
		{"proc", "/proc", "proc", 0},
	}
	for _, s := range steps {
		if s.to == place {
			if err := os.Mkdir(place, 0o755); err != nil {
				return err
			}
		}
		if err := syscall.Mount(s.from, s.to, s.kind, s.flags, ""); err != nil {
			return fmt.Errorf("mount %s: %w", s.to, err)
		}
	}
	b, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return err
	}
	open := []string{place, "/tmp", "/proc"}
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		at := strings.ReplaceAll(strings.Fields(l)[4], `\040`, " ")
		if slices.Contains(open, at) {
			continue
		}
		if err := syscall.Mount("", at, "", syscall.MS_REMOUNT|syscall.MS_BIND|syscall.MS_RDONLY, ""); err != nil && !covered(at) {
			return fmt.Errorf("read-only %s: %w", at, err)
		}
	}
	// Not on trust: a file that can be made here could be deleted here.
	for _, at := range []string{"/", dir, "/home", "/root", "/var", "/var/tmp", "/etc", "/usr", "/run", "/mnt", "/dev", "/dev/shm"} {
		probe := filepath.Join(at, ".faults-probe")
		if f, err := os.OpenFile(probe, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600); err == nil {
			_ = f.Close()
			_ = os.Remove(probe)
			return fmt.Errorf("%s can be written to in the sandbox", at)
		}
	}
	if err := loopback(); err != nil {
		return err
	}
	if err := os.Chdir(dir); err != nil {
		return err
	}
	return syscall.Exec(args[0], args, os.Environ())
}

// covered is a mount something else lies over now: out of reach anyway.
func covered(at string) bool {
	return strings.HasPrefix(at, "/mnt/") || strings.HasPrefix(at, "/tmp/") || strings.HasPrefix(at, "/proc/")
}

// loopback switches on the one network a test needs: its own servers.
func loopback() error {
	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_DGRAM, 0)
	if err != nil {
		return err
	}
	defer func() { _ = syscall.Close(fd) }()
	req := struct {
		name  [16]byte
		flags uint16
		_     [22]byte
	}{flags: syscall.IFF_UP | syscall.IFF_RUNNING}
	copy(req.name[:], "lo")
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), syscall.SIOCSIFFLAGS, uintptr(unsafe.Pointer(&req))); e != 0 {
		return fmt.Errorf("loopback: %w", e)
	}
	return nil
}
