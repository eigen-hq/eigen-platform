// Command computer makes any image a computer that an app of the cell works on
// over SSH (needs.computer, E-1616): the operator copies it in and starts it as
// the one program there. SSH is the way in because every agent and every tool
// speaks it; the image needs nothing but a shell.
package main

import (
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"
	"github.com/gliderlabs/ssh"
	"github.com/pkg/sftp"
	gossh "golang.org/x/crypto/ssh"

	_ "github.com/eigen-hq/eigen-platform/internal/memlimit"
)

func main() {
	if len(os.Args) == 3 && os.Args[1] == "install" {
		if err := install(os.Args[2]); err != nil {
			slog.Error("the machine's program could not be put in place", "error", err)
			os.Exit(1)
		}
		return
	}
	go reap()
	if memory > 0 {
		go watchMemory(memory)
	}
	srv, err := server(env("COMPUTER_ADDR", ":2222"), env("COMPUTER_KEYS", "/etc/computer"))
	if err == nil {
		err = srv.ListenAndServe()
	}
	slog.Error("the machine cannot be reached", "error", err)
	os.Exit(1)
}

// memory is how much the machine may hold; 0 if nobody said.
var memory, _ = strconv.ParseInt(os.Getenv("COMPUTER_MEMORY"), 10, 64)

func env(name, or string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return or
}

// install copies this program to path, where the machine's own image finds it.
func install(path string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	b, err := os.ReadFile(self)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o755)
}

// server lets in whoever holds the key whose public half is keys/client.pub,
// and shows itself with keys/host. Everyone in is the machine's one user.
func server(addr, keys string) (*ssh.Server, error) {
	pub, err := os.ReadFile(keys + "/client.pub")
	if err != nil {
		return nil, err
	}
	known, _, _, _, err := ssh.ParseAuthorizedKey(pub)
	if err != nil {
		return nil, err
	}
	host, err := os.ReadFile(keys + "/host")
	if err != nil {
		return nil, err
	}
	signer, err := gossh.ParsePrivateKey(host)
	if err != nil {
		return nil, err
	}
	srv := &ssh.Server{
		Addr:                        addr,
		HostSigners:                 []ssh.Signer{signer},
		Handler:                     run,
		PublicKeyHandler:            func(_ ssh.Context, key ssh.PublicKey) bool { return ssh.KeysEqual(key, known) },
		LocalPortForwardingCallback: func(ssh.Context, string, uint32) bool { return true },
		SubsystemHandlers:           map[string]ssh.SubsystemHandler{"sftp": files},
		ChannelHandlers:             map[string]ssh.ChannelHandler{"session": ssh.DefaultSessionHandler, "direct-tcpip": ssh.DirectTCPIPHandler},
	}
	return srv, nil
}

// run is one command, or a shell when none is given.
func run(s ssh.Session) {
	args := []string{"-l"}
	if c := s.RawCommand(); c != "" {
		args = []string{"-c", c}
	}
	cmd := exec.Command("bash", args...)
	cmd.Env = append(os.Environ(), s.Environ()...)
	cmd.Dir = os.Getenv("HOME")
	if req, sizes, ok := s.Pty(); ok {
		terminal(s, cmd, req, sizes)
		return
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Stdout, cmd.Stderr = s, s.Stderr()
	in, err := cmd.StdinPipe()
	if err == nil {
		err = start(cmd)
	}
	if err != nil {
		_, _ = io.WriteString(s.Stderr(), err.Error()+"\n")
		_ = s.Exit(127)
		return
	}
	go func() { _, _ = io.Copy(in, s); _ = in.Close() }()
	// A program left running holds the output open: the command is over
	// when it is, a moment for its last words aside.
	cmd.WaitDelay = 2 * time.Second
	leave(s, cmd)
}

// terminal is a command with a screen of its own.
func terminal(s ssh.Session, cmd *exec.Cmd, req ssh.Pty, sizes <-chan ssh.Window) {
	cmd.Env = append(cmd.Env, "TERM="+req.Term)
	starting.Lock()
	f, err := pty.StartWithSize(cmd, size(req.Window))
	if err == nil {
		ours[cmd.Process.Pid] = true
	}
	starting.Unlock()
	if err != nil {
		_, _ = io.WriteString(s.Stderr(), err.Error()+"\n")
		_ = s.Exit(127)
		return
	}
	// A new size may come while the terminal closes, and its number may be
	// another file's by then.
	var open sync.Mutex
	over := false
	defer func() {
		open.Lock()
		defer open.Unlock()
		over = true
		_ = f.Close()
	}()
	go func() {
		for w := range sizes {
			open.Lock()
			if !over {
				_ = pty.Setsize(f, size(w))
			}
			open.Unlock()
		}
	}()
	go func() { _, _ = io.Copy(f, s) }()
	_, _ = io.Copy(s, f)
	leave(s, cmd)
}

func size(w ssh.Window) *pty.Winsize {
	return &pty.Winsize{Rows: uint16(min(w.Height, 9999)), Cols: uint16(min(w.Width, 9999))} // #nosec G115 -- both bounded
}

// leave waits for cmd and says how it went.
func leave(s ssh.Session, cmd *exec.Cmd) {
	err := cmd.Wait()
	starting.Lock()
	delete(ours, cmd.Process.Pid)
	starting.Unlock()
	code := cmd.ProcessState.ExitCode()
	if st, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); ok && st.Signaled() {
		code = 128 + int(st.Signal())
	}
	if err != nil && code == 0 && !errors.Is(err, exec.ErrWaitDelay) {
		code = 1
	}
	_, _ = io.WriteString(s.Stderr(), outOfMemory(memory, code))
	_ = s.Exit(code)
}

// files is the machine's file system, for scp and sftp.
func files(s ssh.Session) {
	srv, err := sftp.NewServer(s, sftp.WithServerWorkingDirectory(os.Getenv("HOME")))
	if err != nil {
		return
	}
	defer func() { _ = srv.Close() }()
	if err := srv.Serve(); err != nil && !errors.Is(err, io.EOF) {
		_ = s.Exit(1)
		return
	}
	_ = s.Exit(0)
}

// init listens for the word to end: as the first program of its machine it
// gets no default action for it.
func init() {
	c := make(chan os.Signal, 1)
	signal.Notify(c, syscall.SIGTERM, syscall.SIGINT)
	go func() { <-c; os.Exit(0) }()
}
