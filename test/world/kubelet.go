package world

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/remotecommand"
	"k8s.io/streaming/pkg/httpstream"
	"k8s.io/streaming/pkg/httpstream/spdy"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// What Kubernetes asks a machine itself: to run a command in a container, such
// as the hook before a backup, and for what a container wrote. A real
// container answers both. A played one does whatever it is told, and says
// nothing.

// door is where the machine listens for Kubernetes, and what Kubernetes calls
// it by: the network's own address on this computer, or on a computer whose
// Docker runs in a machine of its own, the way out of there.
func door() (ln net.Listener, host string, err error) {
	if ln, err = net.Listen("tcp", "10.42.255.1:0"); err == nil {
		return ln, "10.42.255.1", nil
	}
	ln, err = net.Listen("tcp", "127.0.0.1:0")
	return ln, "host-gateway", err
}

// open answers at the machine's door until ctx ends. It opens for Kubernetes
// alone, which shows its certificate.
func (m *machine) open(ctx context.Context, ln net.Listener) error {
	out, err := docker(ctx, "exec", label+"-k3s", "cat", "/var/lib/rancher/k3s/server/tls/client-kube-apiserver.crt")
	if err != nil {
		return err
	}
	theirs, _ := pem.Decode([]byte(out))
	crt, key, err := m.w.ca.issue([]string{machineName})
	if err != nil {
		return err
	}
	own, err := tls.X509KeyPair(crt, key)
	if err != nil {
		return err
	}
	if theirs == nil {
		return errors.New("the API server shows no certificate")
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /exec/{namespace}/{pod}/{container}", m.exec)
	mux.HandleFunc("GET /exec/{namespace}/{pod}/{container}", m.exec)
	mux.HandleFunc("GET /containerLogs/{namespace}/{pod}/{container}", m.wrote)
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second, ErrorLog: slog.NewLogLogger(slog.DiscardHandler, slog.LevelError),
		TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{own}, ClientAuth: tls.RequireAnyClientCert, NextProtos: []string{"http/1.1"},
			VerifyPeerCertificate: func(raw [][]byte, _ [][]*x509.Certificate) error {
				if len(raw) == 0 || !bytes.Equal(raw[0], theirs.Bytes) {
					return errors.New("only Kubernetes may ask")
				}
				return nil
			}}}
	go func() { _ = srv.ServeTLS(ln, "", "") }()
	go func() { <-ctx.Done(); _ = srv.Close() }()
	return nil
}

// container is the container a request means, "" for one that is played.
func (m *machine) container(r *http.Request) (string, error) {
	var p corev1.Pod
	if err := m.seen.Get(r.Context(), client.ObjectKey{Namespace: r.PathValue("namespace"), Name: r.PathValue("pod")}, &p); err != nil || !m.w.runsReal(&p) {
		return "", err
	}
	return containerOf(&p, r.PathValue("container")), nil
}

// exec runs a command in a container, with its input and outputs as streams
// of the one connection, and says at the end how it went.
func (m *machine) exec(w http.ResponseWriter, r *http.Request) {
	name, err := m.container(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	if _, err := httpstream.Handshake(r, w, []string{remotecommand.StreamProtocolV4Name}); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	type opened struct {
		httpstream.Stream
		told <-chan struct{}
	}
	opens := make(chan opened, 4)
	conn := spdy.NewResponseUpgrader().UpgradeResponse(w, r, func(s httpstream.Stream, told <-chan struct{}) error {
		opens <- opened{s, told}
		return nil
	})
	if conn == nil {
		return // it said why
	}
	defer func() { _ = conn.Close() }()
	q := r.URL.Query()
	want := 1 // how it went
	for _, of := range []string{"input", "output", "error"} {
		if q.Get(of) == "1" || q.Get(of) == "true" {
			want++
		}
	}
	streams := map[string]httpstream.Stream{}
	for late := time.After(10 * time.Second); len(streams) < want; {
		select {
		case s := <-opens:
			<-s.told
			streams[s.Headers().Get(corev1.StreamType)] = s
		case <-late:
			return
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-conn.CloseChan(): // whoever asked has gone
			cancel()
		case <-ctx.Done():
		}
	}()
	said := metav1.Status{Status: metav1.StatusSuccess}
	if name != "" {
		args := []string{"exec", name}
		if streams[corev1.StreamTypeStdin] != nil {
			args = []string{"exec", "-i", name}
		}
		cmd := exec.CommandContext(ctx, "docker", append(args, q["command"]...)...)
		cmd.WaitDelay = time.Second
		if s := streams[corev1.StreamTypeStdin]; s != nil {
			cmd.Stdin = s
		}
		if s := streams[corev1.StreamTypeStdout]; s != nil {
			cmd.Stdout = s
		}
		if s := streams[corev1.StreamTypeStderr]; s != nil {
			cmd.Stderr = s
		}
		err := cmd.Run()
		var ended *exec.ExitError
		switch {
		case errors.As(err, &ended):
			said = metav1.Status{Status: metav1.StatusFailure, Reason: remotecommand.NonZeroExitCodeReason, Message: fmt.Sprintf("command terminated with non-zero exit code: %v", err),
				Details: &metav1.StatusDetails{Causes: []metav1.StatusCause{{Type: remotecommand.ExitCodeCauseType, Message: strconv.Itoa(ended.ExitCode())}}}}
		case err != nil:
			said = metav1.Status{Status: metav1.StatusFailure, Reason: metav1.StatusReasonInternalError, Message: err.Error()}
		}
	}
	if b, err := json.Marshal(said); err == nil {
		_, _ = streams[corev1.StreamTypeError].Write(b)
	}
	for _, s := range streams {
		_ = s.Close()
	}
}

// wrote is what a container wrote, as far back and as much as was asked for.
func (m *machine) wrote(w http.ResponseWriter, r *http.Request) {
	name, err := m.container(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	q := r.URL.Query()
	if q.Get("previous") == "true" { // Docker keeps the runs of a container in one log
		http.Error(w, "previous terminated container not found", http.StatusBadRequest)
		return
	}
	if name == "" { // Only played: it says what a test wrote down for its namespace.
		said, _ := os.ReadFile(filepath.Join(m.w.dir, "says", filepath.Base(r.PathValue("namespace"))))
		_, _ = w.Write(said)
		return
	}
	args := []string{"logs"}
	for of, flag := range map[string]string{"tailLines": "--tail", "sinceTime": "--since"} {
		if v := q.Get(of); v != "" {
			args = append(args, flag, v)
		}
	}
	if v := q.Get("sinceSeconds"); v != "" {
		args = append(args, "--since", v+"s")
	}
	for of, flag := range map[string]string{"timestamps": "-t", "follow": "-f"} {
		if q.Get(of) == "true" {
			args = append(args, flag)
		}
	}
	out := io.Writer(&flushes{w, http.NewResponseController(w)})
	if n, err := strconv.ParseInt(q.Get("limitBytes"), 10, 64); err == nil {
		out = &first{out, n}
	}
	cmd := exec.CommandContext(r.Context(), "docker", append(args, name)...)
	cmd.Stdout, cmd.Stderr = out, out
	_ = cmd.Run()
}

// flushes passes on what is written at once.
type flushes struct {
	io.Writer
	at *http.ResponseController
}

func (f *flushes) Write(b []byte) (int, error) {
	n, err := f.Writer.Write(b)
	_ = f.at.Flush()
	return n, err
}

// first passes on the first left bytes and drops the rest.
type first struct {
	io.Writer
	left int64
}

func (f *first) Write(b []byte) (int, error) {
	n := min(int64(len(b)), f.left)
	f.left -= n
	if n > 0 {
		if _, err := f.Writer.Write(b[:n]); err != nil {
			return 0, err
		}
	}
	return len(b), nil
}
