package filescan

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// ICAP answers OPTIONS, REQMOD and RESPMOD for any service name. A clean
// file is "204 No Content"; malware is the app's own request or response
// turned into "403 Forbidden", with the malware's name in X-Infection-Found
// and X-Virus-ID, the headers the known ICAP servers send.
//
// ponytail: 204 also answers a client that does not send "Allow: 204"; the
// other way is to send the whole file back. Add it when a client needs it.
func (s *Server) ICAP(ctx context.Context, c net.Conn) error {
	r := bufio.NewReader(c)
	for {
		open, err := s.icap(ctx, c, r)
		if err != nil || !open {
			return err
		}
	}
}

// icap answers one request and tells whether the connection stays open.
func (s *Server) icap(ctx context.Context, c net.Conn, r *bufio.Reader) (bool, error) {
	tp := textproto.NewReader(r)
	line, err := tp.ReadLine()
	if err != nil {
		return false, err
	}
	method, rest, _ := strings.Cut(line, " ")
	if !strings.HasSuffix(rest, " ICAP/1.0") {
		_, err := io.WriteString(c, "ICAP/1.0 400 Bad Request\r\nConnection: close\r\n\r\n")
		return false, err
	}
	h, err := tp.ReadMIMEHeader()
	if err != nil {
		return false, err
	}
	tag := "ISTag: " + s.tag(ctx) + "\r\n"
	if method == "OPTIONS" {
		_, err := fmt.Fprintf(c, "ICAP/1.0 200 OK\r\nMethods: REQMOD, RESPMOD\r\nService: Malware scanner\r\n%sAllow: 204\r\nMax-Connections: %d\r\nOptions-TTL: 600\r\nEncapsulated: null-body=0\r\n\r\n", tag, streams)
		return !closes(h), err
	}
	if method != "REQMOD" && method != "RESPMOD" {
		_, err := io.WriteString(c, "ICAP/1.0 405 Method Not Allowed\r\n"+tag+"Connection: close\r\n\r\n")
		return false, err
	}
	header, body, err := encapsulated(r, h.Get("Encapsulated"))
	if err != nil {
		_, _ = io.WriteString(c, "ICAP/1.0 400 Bad Request\r\n"+tag+"Connection: close\r\n\r\n")
		return false, err
	}
	f, err := s.take(ctx, "")
	if err != nil {
		return false, err
	}
	defer f.drop()
	if body {
		whole, err := chunks(f, r)
		if err == nil && h.Get("Preview") != "" && !whole {
			if _, err = io.WriteString(c, "ICAP/1.0 100 Continue\r\n\r\n"); err == nil {
				_, err = chunks(f, r)
			}
		}
		if err != nil {
			return false, err
		}
	}
	threat, err := s.scan(ctx, f)
	released := false
	if err == nil && threat != "" {
		var v verdict
		v, err = s.report(ctx, cell.ScanFind{Kind: cell.ScanFile, Source: source(c), Path: requested(header), User: user(h), Size: f.size,
			Files: []cell.ScannedFile{{SHA256: f.hash(), Threat: threat}}}, f)
		released = v.Released
	}
	switch {
	// Neither clean nor kept: the app takes it as not checked, refuses the
	// upload and leaves a file it has alone.
	case err != nil:
		s.Log.Error("check a file", "from", source(c), "error", err)
		_, err := io.WriteString(c, "ICAP/1.0 500 Server Error\r\n"+tag+"Connection: close\r\n\r\n")
		return false, err
	case threat == "" || released:
		_, err := io.WriteString(c, "ICAP/1.0 204 No Content\r\n"+tag+"\r\n")
		return !closes(h), err
	}
	page := "The file contains malware (" + threat + ") and was stopped.\n"
	reply := fmt.Sprintf("HTTP/1.1 403 Forbidden\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Length: %d\r\n\r\n", len(page))
	_, err = fmt.Fprintf(c, "ICAP/1.0 200 OK\r\n%sX-Infection-Found: Type=0; Resolution=2; Threat=%s;\r\nX-Virus-ID: %s\r\nEncapsulated: res-hdr=0, res-body=%d\r\n\r\n%s%x\r\n%s\r\n0\r\n\r\n",
		tag, threat, threat, len(reply), reply, len(page), page)
	return !closes(h), err
}

func closes(h textproto.MIMEHeader) bool { return strings.EqualFold(h.Get("Connection"), "close") }

// tag changes with the signatures, so a client checks again what it kept.
func (s *Server) tag(ctx context.Context) string {
	v, _ := s.Version(ctx)
	return fmt.Sprintf(`"%x"`, sha256.Sum256([]byte(v)))[:17] + `"`
}

// encapsulated reads the HTTP headers inside a request, "req-hdr=0,
// res-hdr=120, res-body=240", and tells whether a body follows.
func encapsulated(r *bufio.Reader, parts string) (header []byte, body bool, err error) {
	for part := range strings.SplitSeq(parts, ",") {
		name, at, ok := strings.Cut(strings.TrimSpace(part), "=")
		n, err := strconv.Atoi(at)
		if !ok || err != nil || n < 0 || n > 64<<10 {
			return nil, false, fmt.Errorf("the request's Encapsulated header is %q", parts)
		}
		if !strings.HasSuffix(name, "-body") {
			continue
		}
		header = make([]byte, n)
		_, err = io.ReadFull(r, header)
		return header, name != "null-body", err
	}
	return nil, false, fmt.Errorf("the request's Encapsulated header names no body: %q", parts)
}

// chunks copies a chunked body to w up to its last chunk, and tells whether
// that one says a preview was all there is ("0; ieof").
func chunks(w io.Writer, r *bufio.Reader) (whole bool, err error) {
	for {
		line, err := r.ReadSlice('\n')
		if err != nil {
			return false, err
		}
		size, ext, _ := strings.Cut(strings.TrimSpace(string(line)), ";")
		n, err := strconv.ParseInt(strings.TrimSpace(size), 16, 63)
		if err != nil || n < 0 {
			return false, errors.New("a chunk without a size")
		}
		if n > 0 {
			if _, err := io.CopyN(w, r, n); err != nil {
				return false, err
			}
		}
		// The end of the chunk, or of the empty trailer.
		if line, err = r.ReadSlice('\n'); err != nil || len(bytes.TrimSpace(line)) > 0 {
			return false, errors.Join(err, errors.New("a chunk that does not end"))
		}
		if n == 0 {
			return strings.TrimSpace(ext) == "ieof", nil
		}
	}
}

// requested is the path the app gave with the file: that of the HTTP request
// around it, "PUT /anna/files/offer.pdf HTTP/1.0".
func requested(header []byte) string {
	line, _, _ := bytes.Cut(header, []byte("\r\n"))
	f := strings.Fields(string(line))
	if len(f) < 2 || strings.HasPrefix(f[0], "HTTP/") {
		return ""
	}
	u, err := url.Parse(f[1])
	if err != nil {
		return ""
	}
	return strings.Trim(u.Path, "/")
}

// user is whom the app says the file is from, in the headers ICAP clients
// use for it.
func user(h textproto.MIMEHeader) string {
	return h.Get("X-Client-Username")
}
