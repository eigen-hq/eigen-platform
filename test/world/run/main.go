// Command run brings a world up (test/world), runs a command in it and takes
// it down again with the command's exit code. Without a command it stays up
// until it is interrupted; a command then runs in the world that is up.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/go-logr/logr"
	"sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/eigen-hq/eigen-platform/test/world"
)

func main() { os.Exit(run()) }

func run() int {
	log.SetLogger(logr.Discard()) // the client's own remarks on what it asks
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	root, err := os.Getwd()
	if err != nil {
		return failed(err)
	}
	command := os.Args[1:]
	env, w := world.Running(ctx, root), (*world.World)(nil)
	if env == nil {
		start := time.Now()
		fmt.Println("The cell comes up; the first time takes longer, since it fetches the images. What an earlier one kept in", filepath.Join(root, "bin", "world"), "goes.")
		w, err = world.Up(ctx, root)
		defer func() {
			if err := w.Down(context.Background()); err != nil {
				failed(err)
			}
		}()
		if err != nil {
			return failed(err)
		}
		env = w.Env()
		fmt.Printf("The cell is up after %s.\n", time.Since(start).Round(time.Second))
	} else if len(command) == 0 {
		return failed(errors.New("a world is up already"))
	} else if err := world.Renewed(ctx, env); err != nil {
		return failed(err)
	}
	if len(command) == 0 {
		if err := w.Stay(); err != nil {
			return failed(err)
		}
		for _, e := range env {
			fmt.Println("export", e)
		}
		fmt.Println("make smoke and make stories run in it, with what you changed since, until you end it with Ctrl-C.")
		<-ctx.Done()
		return 0
	}
	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr, cmd.Env = os.Stdin, os.Stdout, os.Stderr, append(os.Environ(), env...)
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = 10 * time.Second
	err = cmd.Run()
	if err != nil && w != nil {
		if e := w.Tell(context.Background()); e != nil {
			failed(e)
		}
	}
	if exit := new(exec.ExitError); errors.As(err, &exit) && exit.ExitCode() > 0 {
		return exit.ExitCode()
	}
	if err != nil {
		return failed(err)
	}
	return 0
}

func failed(err error) int {
	fmt.Fprintln(os.Stderr, err)
	return 1
}
