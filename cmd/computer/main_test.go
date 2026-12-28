package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pkg/sftp"
	gossh "golang.org/x/crypto/ssh"
)

func key(t *testing.T) (gossh.Signer, []byte) {
	t.Helper()
	_, k, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := gossh.MarshalPrivateKey(k, "")
	if err != nil {
		t.Fatal(err)
	}
	s, err := gossh.NewSignerFromKey(k)
	if err != nil {
		t.Fatal(err)
	}
	return s, pem.EncodeToMemory(block)
}

// The app runs commands, moves files and reaches what a program on the
// computer serves; nobody else gets in.
func TestComputer(t *testing.T) {
	keys := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	app, _ := key(t)
	host, hostPEM := key(t)
	for name, b := range map[string][]byte{"client.pub": gossh.MarshalAuthorizedKey(app.PublicKey()), "host": hostPEM} {
		if err := os.WriteFile(filepath.Join(keys, name), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	srv, err := server("", keys)
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve(l) }()
	t.Cleanup(func() { _ = srv.Close() })
	dial := func(s gossh.Signer) (*gossh.Client, error) {
		return gossh.Dial("tcp", l.Addr().String(), &gossh.ClientConfig{User: "user", Auth: []gossh.AuthMethod{gossh.PublicKeys(s)}, HostKeyCallback: gossh.FixedHostKey(host.PublicKey())})
	}
	stranger, _ := key(t)
	if _, err := dial(stranger); err == nil {
		t.Fatal("a stranger got in")
	}
	c, err := dial(app)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()

	run := func(command, in string, screen bool) (string, int) {
		s, err := c.NewSession()
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = s.Close() }()
		if screen {
			if err := s.RequestPty("xterm", 24, 80, nil); err != nil {
				t.Fatal(err)
			}
		}
		var out bytes.Buffer
		s.Stdout, s.Stdin = &out, strings.NewReader(in)
		err = s.Run(command)
		var end *gossh.ExitError
		if errors.As(err, &end) {
			return out.String(), end.ExitStatus()
		} else if err != nil {
			t.Fatal(err)
		}
		return out.String(), 0
	}
	if out, code := run("cat; pwd; exit 3", "hello\n", false); out != "hello\n"+os.Getenv("HOME")+"\n" || code != 3 {
		t.Errorf("a command: %q, %d", out, code)
	}
	if _, code := run("kill -9 $$", "", false); code != 137 {
		t.Errorf("a killed command ends with %d", code)
	}
	if out, _ := run("[ -t 1 ] && echo screen", "", true); !strings.Contains(out, "screen") {
		t.Errorf("a screen: %q", out)
	}

	f, err := sftp.NewClient(c)
	if err != nil {
		t.Fatal(err)
	}
	w, err := f.Create("note.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("kept")); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()
	if b, err := os.ReadFile(filepath.Join(os.Getenv("HOME"), "note.txt")); err != nil || string(b) != "kept" {
		t.Errorf("a file: %q, %v", b, err)
	}

	inside, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = inside.Close() }()
	go func() {
		if n, err := inside.Accept(); err == nil {
			_, _ = n.Write([]byte("served"))
			_ = n.Close()
		}
	}()
	n, err := c.Dial("tcp", inside.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 6)
	if _, err := n.Read(b); err != nil || string(b) != "served" {
		t.Errorf("a server on it: %q, %v", b, err)
	}

	to := filepath.Join(t.TempDir(), "computer")
	if err := install(to); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(to); err != nil || st.Mode().Perm()&0o111 == 0 {
		t.Errorf("the program for the image: %v, %v", st, err)
	}
}
