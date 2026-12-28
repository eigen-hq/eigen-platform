package main

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

var (
	// starting guards ours, the programs whose end a session waits for.
	starting sync.Mutex
	ours     = map[int]bool{}
)

// start starts cmd as one of ours.
func start(cmd *exec.Cmd) error {
	starting.Lock()
	defer starting.Unlock()
	err := cmd.Start()
	if err == nil {
		ours[cmd.Process.Pid] = true
	}
	return err
}

// reap clears away what ended and left nobody behind to notice: this is the
// machine's first program, and such children become its own.
func reap() {
	for range time.Tick(5 * time.Second) {
		starting.Lock()
		for _, pid := range ended() {
			if !ours[pid] {
				_, _ = syscall.Wait4(pid, nil, syscall.WNOHANG, nil)
			}
		}
		starting.Unlock()
	}
}

// ended are this program's children that are over and not yet waited for.
func ended() []int {
	dir, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	self := strconv.Itoa(os.Getpid())
	var out []int
	for _, e := range dir {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		b, _ := os.ReadFile("/proc/" + e.Name() + "/stat")
		// "7 (name) Z 1 …": the name may hold anything, a bracket too.
		_, rest, _ := strings.Cut(string(b[max(0, strings.LastIndexByte(string(b), ')')):]), ") ")
		if f := strings.Fields(rest); len(f) > 1 && f[0] == "Z" && f[1] == self {
			out = append(out, pid)
		}
	}
	return out
}
