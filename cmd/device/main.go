// Command device runs on a person's computer (E-790): it tells the cell how
// the computer is and carries out what the company set for it. What it can
// do is in internal/device/device.go.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/eigen-hq/eigen-platform/internal/device"
)

const (
	config = "/etc/cell-device.json"
	state  = "/var/lib/cell-device/state.json"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	system := device.Here()
	if system == nil {
		return errors.New("this system cannot join yet")
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	a := &device.Agent{System: system, Config: config, State: state, Program: self, HTTP: http.DefaultClient, Log: slog.New(slog.NewTextHandler(os.Stderr, nil))}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	what := ""
	if len(os.Args) == 2 {
		what = os.Args[1]
	}
	switch what {
	case "run":
		return a.Run(ctx)
	case "check":
		return a.Check(ctx)
	case "leave":
		return a.Leave()
	}
	return errors.New("usage: cell-device run|check|leave")
}
