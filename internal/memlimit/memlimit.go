// Package memlimit keeps a program of ours inside its container's memory
// limit: imported by internal/program or by its main, it has Go collect garbage as the program
// nears the limit, before the kernel ends it there. Below that nothing
// changes.
package memlimit

import (
	"os"
	"runtime/debug"
	"strconv"
	"strings"
)

func init() {
	if os.Getenv("GOMEMLIMIT") != "" {
		return
	}
	// A container without a limit says "max"; a machine without cgroup v2
	// has no such file.
	raw, err := os.ReadFile("/sys/fs/cgroup/memory.max")
	if err != nil {
		return
	}
	if n := of(string(raw)); n > 0 {
		debug.SetMemoryLimit(n)
	}
}

// of is what Go may hold under a container's limit: the rest is for what
// it does not count, such as the program itself and the kernel's buffers
// for its connections. 0 is no limit.
func of(limit string) int64 {
	n, err := strconv.ParseInt(strings.TrimSpace(limit), 10, 64)
	if err != nil {
		return 0
	}
	return n / 100 * 85
}
