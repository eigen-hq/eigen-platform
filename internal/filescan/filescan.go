// Package filescan is the scan-only front of the cell's malware scanner
// (E-470). Apps and the cell's mail server reach it in the protocols they
// already speak: ICAP (RFC 3507), clamd's stream protocol and milter. Only
// it reaches clamd, so nobody else can stop, reload or point clamd at a
// path. A find goes to the platform API with its bytes, which keeps it in
// quarantine or says an admin released exactly this content.
//
// It runs whenever something uses the scanner, also while clamd does not: as
// long as the operator's state does not say that checks are armed, everything
// passes, so apps and the mail server keep one setting and never restart.
package filescan

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"log/slog"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The bounds of a check.
const (
	// streams is how many files are taken at once, the others wait: with
	// MaxFile, the room the spool volume has (deploy/base/scan.yaml).
	streams = 16
	// idle ends a client that sends nothing.
	idle = 2 * time.Minute
	// scanTime ends before clamd's own bound for one file (MaxScanTime of
	// deploy/base/scan.yaml), after which clamd calls it clean without having
	// seen all of it: what takes longer is refused, not let through (E-1473).
	scanTime = 4 * time.Minute
)

// Server answers the three protocols.
type Server struct {
	// Clamd is clamd's address, Spool the directory for files on their way.
	Clamd, Spool string
	// State is the file with the operator's state (cell.ScanState).
	State string
	// API takes finds at POST /v0/quarantine with Key.
	API, Key string
	HTTP     *http.Client
	Log      *slog.Logger

	slots chan struct{}
	mu    sync.Mutex
	// version is clamd's answer to VERSION, read at most once a minute.
	version   string
	versionAt time.Time
}

// New is a server with its room for files.
func New(s *Server) *Server {
	s.slots = make(chan struct{}, streams)
	return s
}

// Listen serves each connection of address until ctx ends.
func (s *Server) Listen(ctx context.Context, address string, serve func(context.Context, net.Conn) error) error {
	l, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	go func() { <-ctx.Done(); _ = l.Close() }()
	for {
		c, err := l.Accept()
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			return err
		}
		go func() {
			defer func() { _ = c.Close() }()
			if err := serve(ctx, idleConn{c}); err != nil && !errors.Is(err, io.EOF) {
				s.Log.Error("check", "from", c.RemoteAddr().String(), "error", err)
			}
		}()
	}
}

// idleConn ends when nothing moves for a while.
type idleConn struct{ net.Conn }

func (c idleConn) Read(p []byte) (int, error) {
	_ = c.SetReadDeadline(time.Now().Add(idle))
	return c.Conn.Read(p)
}

func (c idleConn) Write(p []byte) (int, error) {
	_ = c.SetWriteDeadline(time.Now().Add(idle))
	return c.Conn.Write(p)
}

// source is the address of the pod that asks.
func source(c net.Conn) string {
	host, _, _ := net.SplitHostPort(c.RemoteAddr().String())
	return strings.TrimPrefix(host, "::ffff:")
}

// file is what a client sent, in the spool: its first MaxFile bytes.
type file struct {
	f *os.File
	// lead is how many bytes of ours come before the client's.
	lead int64
	// size is what the client sent in all.
	size int64
	sum  hash.Hash
	// done gives its room back.
	done func()
}

// take opens a file in the spool once there is room for one more.
func (s *Server) take(ctx context.Context, lead string) (*file, error) {
	select {
	case s.slots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	f, err := s.open(lead)
	if err != nil {
		<-s.slots
		return nil, err
	}
	f.done = func() { <-s.slots }
	return f, nil
}

// open opens a file in the spool that starts with lead.
func (s *Server) open(lead string) (*file, error) {
	f, err := os.CreateTemp(s.Spool, "in-")
	if err != nil {
		return nil, err
	}
	out := &file{f: f, lead: int64(len(lead)), sum: sha256.New(), done: func() {}}
	if _, err := f.WriteString(lead); err != nil {
		out.drop()
		return nil, err
	}
	return out, nil
}

func (f *file) drop() {
	_ = f.f.Close()
	_ = os.Remove(f.f.Name())
	f.done()
}

// Write keeps the first MaxFile bytes and counts the rest: a file larger
// than that is checked by its beginning, as the console says.
func (f *file) Write(p []byte) (int, error) {
	f.sum.Write(p)
	if room := cell.ScanMaxFile - f.size; room > 0 {
		if _, err := f.f.Write(p[:min(int64(len(p)), room)]); err != nil {
			return 0, err
		}
	}
	f.size += int64(len(p))
	return len(p), nil
}

func (f *file) hash() string { return hex.EncodeToString(f.sum.Sum(nil)) }

// content is what the client sent, from its start.
func (f *file) content() io.Reader {
	return io.NewSectionReader(f.f, f.lead, min(f.size, cell.ScanMaxFile))
}

// armed is whether the operator says files are checked.
func (s *Server) armed() bool {
	var st cell.ScanState
	raw, err := os.ReadFile(s.State)
	if err == nil && len(raw) > 0 {
		err = json.Unmarshal(raw, &st)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		s.Log.Error("read the scanner's state", "error", err)
		return true // checked, or refused: never silently open
	}
	return st.Armed
}

// ask sends clamd one command, with the content of f if there is one, and
// returns its answer.
func (s *Server) ask(ctx context.Context, command string, f *file) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, scanTime)
	defer cancel()
	c, err := (&net.Dialer{}).DialContext(ctx, "tcp", s.Clamd)
	if err != nil {
		return "", err
	}
	defer func() { _ = c.Close() }()
	end, _ := ctx.Deadline()
	_ = c.SetDeadline(end)
	if _, err := fmt.Fprintf(c, "z%s\x00", command); err != nil {
		return "", err
	}
	if f != nil {
		if _, err := f.f.Seek(0, io.SeekStart); err != nil {
			return "", err
		}
		for buf := make([]byte, 4+64<<10); ; {
			n, err := io.ReadFull(f.f, buf[4:])
			if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
				return "", err
			}
			// A length of 0 ends the stream.
			binary.BigEndian.PutUint32(buf, uint32(n))
			if _, err := c.Write(buf[:4+n]); err != nil {
				return "", err
			}
			if n == 0 {
				break
			}
		}
	}
	answer, err := bufio.NewReader(c).ReadString(0)
	if err != nil {
		return "", fmt.Errorf("clamd answered %q: %w", answer, err)
	}
	return strings.TrimSuffix(answer, "\x00"), nil
}

// scan is the malware clamd knows f by, "" for none and while checks are
// not armed.
func (s *Server) scan(ctx context.Context, f *file) (string, error) {
	if !s.armed() {
		return "", nil
	}
	answer, err := s.ask(ctx, "INSTREAM", f)
	if err != nil {
		return "", err
	}
	answer = strings.TrimPrefix(answer, "stream: ")
	if threat, found := strings.CutSuffix(answer, " FOUND"); found {
		return threat, nil
	}
	if answer != "OK" {
		return "", fmt.Errorf("clamd: %s", answer)
	}
	return "", nil
}

// verdict is what happens to content clamd found malware in.
type verdict struct {
	// Released: an admin released exactly this content.
	Released bool `json:"released"`
	// Kept: the quarantine has a copy.
	Kept bool `json:"kept"`
}

// report gives a find with its bytes to the platform API.
func (s *Server) report(ctx context.Context, find cell.ScanFind, f *file) (verdict, error) {
	var v verdict
	s.mu.Lock()
	find.Engine = s.version
	s.mu.Unlock()
	meta, err := json.Marshal(find)
	if err != nil {
		return v, err
	}
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	go func() {
		err := mw.WriteField("find", string(meta))
		if err == nil && f.size <= cell.ScanKeep {
			var w io.Writer
			if w, err = mw.CreateFormFile("file", "content"); err == nil {
				_, err = io.Copy(w, f.content())
			}
		}
		if err == nil {
			err = mw.Close()
		}
		_ = pw.CloseWithError(err)
	}()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.API+"/v0/quarantine", pr)
	if err != nil {
		return v, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+s.Key)
	resp, err := s.HTTP.Do(req)
	if err != nil {
		return v, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return v, err
	}
	if resp.StatusCode != http.StatusOK {
		return v, fmt.Errorf("the platform API did not take the find: HTTP %d %s", resp.StatusCode, bytes.TrimSpace(body))
	}
	s.Log.Info("malware found", "kind", find.Kind, "from", find.Source, "files", len(find.Files), "threat", find.Files[0].Threat)
	return v, json.Unmarshal(body, &v)
}

// Version is clamd's version and that of its signatures, as clamd answers
// VERSION: "ClamAV 1.5.5/28208/Thu Dec 10 09:26:44 2026".
func (s *Server) Version(ctx context.Context) (string, error) {
	s.mu.Lock()
	v, at := s.version, s.versionAt
	s.mu.Unlock()
	if v != "" && time.Since(at) < time.Minute {
		return v, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	v, err := s.ask(ctx, "VERSION", nil)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	s.version, s.versionAt = v, time.Now()
	s.mu.Unlock()
	return v, nil
}

// Status is what the operator reads: whether clamd answers, and with which
// signatures.
func (s *Server) Status(w http.ResponseWriter, r *http.Request) {
	var st cell.ScanStatus
	v, err := s.Version(r.Context())
	if err != nil {
		st.Down = err.Error()
	}
	// Without signatures it is "ClamAV 1.5.5".
	if p := strings.SplitN(v, "/", 3); len(p) == 3 {
		st.Engine, st.Signatures = p[0], p[1]
		if at, err := time.Parse(time.ANSIC, p[2]); err == nil {
			st.SignaturesAt = at.UTC()
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(st)
}
