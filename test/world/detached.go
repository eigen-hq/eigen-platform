package world

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// detached lets a program outlive the one that started it.
func detached() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setsid: true} }

// place is a file only one world on this computer holds.
func place() (*os.File, error) {
	return os.OpenFile(filepath.Join(os.TempDir(), "cell-world.lock"), os.O_CREATE|os.O_RDWR, 0o600)
}

// alone waits until no other world is up on this computer, and takes its
// place. It is free again when the program that holds it is gone, however it
// ended.
func (w *World) alone(ctx context.Context) error {
	f, err := place()
	if err != nil {
		return err
	}
	for {
		switch err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); { //nolint:gosec // a file's number
		case err == nil:
			w.place = f
			return nil
		case !errors.Is(err, syscall.EWOULDBLOCK) || !sleep(ctx, 300*time.Millisecond):
			return errors.Join(err, f.Close(), ctx.Err())
		}
	}
}

// taken is whether a world is up on this computer, or comes up.
func taken() bool {
	f, err := place()
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	return errors.Is(syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB), syscall.EWOULDBLOCK) //nolint:gosec // a file's number
}
