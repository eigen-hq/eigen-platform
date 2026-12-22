package device

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// headEnd is how much of an encrypted disk holds its keys and what follows
// them: LUKS keeps both copies of its header and every key slot within the
// first 16 MiB unless someone asked for more. Without them the rest is
// noise, also to who knows the password.
const headEnd = 64 << 20

// Erase makes every built-in disk unreadable: first the keys of what is
// encrypted, in a second, then the content of all of them, for as long as
// the computer runs; then it restarts into nothing. What it still needs is
// this program, held in memory.
func (l *Linux) Erase() error {
	if err := unix.Mlockall(unix.MCL_CURRENT | unix.MCL_FUTURE); err != nil {
		slog.Warn("holding the program in memory", "error", err)
	}
	disks, parts, err := l.disks()
	if err != nil {
		return err
	}
	if len(disks) == 0 {
		return errors.New("found no disk to erase")
	}
	reboot, err := os.OpenFile(l.path("/proc/sysrq-trigger"), os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	// Open all of it before the first is gone.
	open := func(names []string) (files []*os.File) {
		for _, n := range names {
			f, e := os.OpenFile(l.path("/dev/"+n), os.O_WRONLY, 0)
			if e != nil {
				err = errors.Join(err, e)
				continue
			}
			files = append(files, f)
		}
		return files
	}
	heads, whole := open(append(parts, disks...)), open(disks)
	if len(whole) == 0 {
		return err
	}
	each(heads, func(f *os.File) error { return zero(f, headEnd) })
	each(whole, discard)
	each(whole, func(f *os.File) error { return zero(f, 0) })
	if _, err := reboot.WriteString("b"); err != nil {
		return err
	}
	time.Sleep(time.Minute)
	return errors.New("the computer did not restart")
}

func each(files []*os.File, do func(*os.File) error) {
	var wg sync.WaitGroup
	for _, f := range files {
		wg.Go(func() {
			if err := do(f); err != nil {
				slog.Error("erasing", "disk", f.Name(), "error", err)
			}
		})
	}
	wg.Wait()
}

// zero writes the start of a disk over, all of it with n 0.
func zero(f *os.File, n int64) error {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	size, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	if n == 0 || n > size {
		n = size
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	buf := make([]byte, 4<<20)
	for left := n; left > 0; {
		k, err := f.Write(buf[:min(left, int64(len(buf)))])
		if err != nil {
			return fmt.Errorf("%d bytes before the end: %w", left, err)
		}
		left -= int64(k)
		if err := f.Sync(); err != nil {
			return err
		}
	}
	return nil
}

// discard tells the drive that all of it is free: a flash drive then
// forgets it within moments, long before zeros are through.
func discard(f *os.File) error {
	size, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	span := [2]uint64{0, uint64(size)} //nolint:gosec // a size is not negative
	if _, _, no := unix.Syscall(unix.SYS_IOCTL, f.Fd(), unix.BLKDISCARD, uintptr(unsafe.Pointer(&span))); no != 0 {
		return no
	}
	return nil
}

// disks are the built-in disks and their partitions. A stick or a disk on
// USB may be somebody else's, and stays.
func (l *Linux) disks() (disks, parts []string, err error) {
	all, err := os.ReadDir(l.path("/sys/block"))
	if err != nil {
		return nil, nil, err
	}
	for _, d := range all {
		name := d.Name()
		at := l.path("/sys/block/" + name)
		where, err := filepath.EvalSymlinks(at)
		if err != nil {
			continue
		}
		// Virtual ones (loop, dm, md, zram) lie on the real ones.
		if strings.Contains(where, "/devices/virtual/") || strings.Contains(where, "/usb") ||
			l.read("/sys/block/"+name+"/removable") != "0" || l.read("/sys/block/"+name+"/ro") == "1" || l.read("/sys/block/"+name+"/size") == "0" {
			continue
		}
		disks = append(disks, name)
		sub, _ := filepath.Glob(at + "/" + name + "*/partition") // the pattern is well formed
		for _, p := range sub {
			parts = append(parts, filepath.Base(filepath.Dir(p)))
		}
	}
	return disks, parts, nil
}
