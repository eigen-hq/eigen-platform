package connector

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/appdata"
)

// A file someone put into an app may be made to break whoever reads it, and
// the connector holds the app's password and reads every file. So another
// process takes a file's words: as nobody, without the connector's
// environment, with a bound on its time and memory.
const (
	nobody     = 65532
	textTime   = 60 * time.Second
	textMemory = 192 << 20
	maxWords   = 4 << 20
)

// extract reads the text of the file name in a process of its own.
func extract(ctx context.Context, name string, f io.Reader) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, textTime)
	defer cancel()
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, self, "text", name)
	cmd.Args[0] = os.Args[0] // the name that starts this program
	var out, errs bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = f, &bounded{&out, maxWords}, &bounded{&errs, 4 << 10}
	cmd.Env, cmd.Dir, cmd.WaitDelay = []string{}, "/", 5*time.Second
	if os.Getuid() == 0 {
		cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: nobody, Gid: nobody}}
	}
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", fmt.Errorf("it took longer than %s", textTime)
		}
		if first, _, _ := strings.Cut(errs.String(), "\n"); first != "" {
			return "", errors.New(first)
		}
		return "", err
	}
	return out.String(), nil
}

// bounded takes n bytes and refuses the rest.
type bounded struct {
	to *bytes.Buffer
	n  int
}

func (b *bounded) Write(p []byte) (int, error) {
	if len(p) > b.n {
		return 0, errors.New("too much")
	}
	b.n -= len(p)
	return b.to.Write(p)
}

// text is the child: the file's words from stdin to stdout.
func text(name string) error {
	if err := syscall.Setrlimit(syscall.RLIMIT_DATA, &syscall.Rlimit{Cur: textMemory, Max: textMemory}); err != nil {
		return err
	}
	debug.SetMemoryLimit(textMemory * 2 / 3)
	debug.SetMaxStack(16 << 20)
	words, err := appdata.Text(name, os.Stdin)
	if err != nil {
		return err
	}
	_, err = io.WriteString(os.Stdout, words)
	return err
}
