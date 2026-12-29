package main

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

// ranOut is when a program was last ended for want of memory.
var ranOut atomic.Int64

// watchMemory keeps the machine below its limit (E-1626): short of it, its
// largest program ends, such as a page of a browser, and the machine stays.
// Without this the whole machine ends, or it takes the memory of its
// neighbors.
func watchMemory(limit int64) {
	for range time.Tick(time.Second) {
		if held := memoryHeld("/sys/fs/cgroup"); held < limit/100*85 {
			continue
		}
		pid := largest("/proc", limit)
		if pid == 0 {
			continue
		}
		ranOut.Store(time.Now().UnixNano())
		slog.Warn("the memory is used up, the largest program ends", "pid", pid)
		_ = syscall.Kill(pid, syscall.SIGKILL)
		time.Sleep(2 * time.Second)
	}
}

// outOfMemory is said to whoever's program ended because of it, never to one
// that went on: somebody may read its answer as it is.
func outOfMemory(limit int64, code int) string {
	if limit == 0 || code != 128+int(syscall.SIGKILL) || time.Since(time.Unix(0, ranOut.Load())) > 5*time.Second {
		return ""
	}
	return fmt.Sprintf("This computer has %d MB of memory, and they were used up. The program that held the most was ended. Work through it in smaller pieces.\n", limit>>20)
}

// memoryHeld is what the machine holds, whichever way its system says it; 0
// if it does not.
func memoryHeld(dir string) int64 {
	for _, f := range []string{"memory/memory.usage_in_bytes", "memory.current"} {
		if b, err := os.ReadFile(filepath.Join(dir, f)); err == nil {
			n, _ := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
			return n
		}
	}
	return 0
}

// largest is the program that holds the most, counted as Linux does when a
// machine is full: a browser marks its pages as the first to go.
func largest(proc string, limit int64) (pid int) {
	dir, _ := os.ReadDir(proc)
	var most int64
	for _, e := range dir {
		n, err := strconv.Atoi(e.Name())
		if err != nil || n == os.Getpid() {
			continue
		}
		b, _ := os.ReadFile(filepath.Join(proc, e.Name(), "statm"))
		f := strings.Fields(string(b))
		if len(f) < 2 {
			continue
		}
		pages, _ := strconv.ParseInt(f[1], 10, 64)
		b, _ = os.ReadFile(filepath.Join(proc, e.Name(), "oom_score_adj"))
		first, _ := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
		if held := pages*int64(os.Getpagesize()) + first*(limit/1000); pages > 0 && held > most {
			pid, most = n, held
		}
	}
	return pid
}
