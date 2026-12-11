package filescan

import (
	"bufio"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strings"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Stream answers the part of clamd's protocol an app needs to have a file
// checked: PING, VERSION and INSTREAM. Everything else (SHUTDOWN, RELOAD,
// SCAN and the other commands that take a path) is an unknown command.
func (s *Server) Stream(ctx context.Context, c net.Conn) error {
	r := bufio.NewReader(c)
	command, end, err := clamdCommand(r)
	if err != nil {
		return err
	}
	answer := "UNKNOWN COMMAND"
	switch command {
	case "PING":
		answer = "PONG"
	case "VERSION":
		// Without clamd it is the name alone, as clamd's own is before it
		// has signatures.
		if answer, err = s.Version(ctx); err != nil {
			answer = "ClamAV"
		}
	case "INSTREAM":
		if answer, err = s.instream(ctx, r, source(c)); err != nil {
			s.Log.Error("check a stream", "from", source(c), "error", err)
			answer = "The file was not checked: the malware scanner does not answer. ERROR"
		}
		answer = "stream: " + answer
	}
	_, err = io.WriteString(c, answer+end)
	return err
}

// clamdCommand is the next command and what ends its answer: a command
// starts with z and ends with NUL, or starts with n or nothing and ends
// with a line.
func clamdCommand(r *bufio.Reader) (command, end string, err error) {
	first, err := r.Peek(1)
	if err != nil {
		return "", "", err
	}
	delim := byte('\n')
	if first[0] == 'z' {
		delim = 0
	}
	line, err := r.ReadSlice(delim)
	if err != nil {
		return "", "", err
	}
	command = strings.TrimRight(string(line), "\x00\r\n")
	if first[0] == 'z' || first[0] == 'n' {
		command = command[1:]
	}
	return command, string(delim), nil
}

// instream takes a file in chunks, each after its length, and checks it.
func (s *Server) instream(ctx context.Context, r io.Reader, from string) (string, error) {
	f, err := s.take(ctx, "")
	if err != nil {
		return "", err
	}
	defer f.drop()
	for {
		var n uint32
		if err := binary.Read(r, binary.BigEndian, &n); err != nil {
			return "", err
		}
		if n == 0 {
			break
		}
		if _, err := io.CopyN(f, r, int64(n)); err != nil {
			return "", err
		}
	}
	threat, err := s.scan(ctx, f)
	if err != nil || threat == "" {
		return "OK", err
	}
	v, err := s.report(ctx, cell.ScanFind{Kind: cell.ScanFile, Source: from, Size: f.size,
		Files: []cell.ScannedFile{{SHA256: f.hash(), Threat: threat}}}, f)
	if err != nil {
		// Apps read an error in many ways; a find they all stop at.
		s.Log.Error("a find stays out of the quarantine", "error", err)
	}
	if v.Released {
		return "OK", nil
	}
	return fmt.Sprintf("%s FOUND", threat), nil
}
