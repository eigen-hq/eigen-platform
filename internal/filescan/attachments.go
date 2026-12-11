package filescan

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"io/fs"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// maxParts and maxDepth bound how far into a mail the search for the
// attachment goes; clamd found the malware either way.
const (
	maxParts = 200
	maxDepth = 8
)

// walk is how far the search through a mail came.
type walk struct {
	parts int
	// partly: some of the mail could not be read part by part.
	partly bool
}

// attachments are the attachments of the mail f that contain malware. The
// mail itself is one more find unless they account for all clamd saw: so
// releasing a known attachment never lets through what came along with it.
func (s *Server) attachments(ctx context.Context, f *file, threat string) ([]cell.ScannedFile, error) {
	var found []cell.ScannedFile
	var w walk
	if m, err := mail.ReadMessage(f.content()); err == nil {
		if found, err = s.parts(ctx, textproto.MIMEHeader(m.Header), m.Body, 0, &w); err != nil {
			return nil, err
		}
	}
	if w.partly || !slices.ContainsFunc(found, func(x cell.ScannedFile) bool { return x.Threat == threat }) {
		found = append(found, cell.ScannedFile{SHA256: f.hash(), Threat: threat})
	}
	return found, nil
}

// parts checks one part of a mail, or each part of a multipart one.
func (s *Server) parts(ctx context.Context, h textproto.MIMEHeader, body io.Reader, depth int, w *walk) ([]cell.ScannedFile, error) {
	typ := h.Get("Content-Type")
	kind, params, err := mime.ParseMediaType(typ)
	if err != nil && typ != "" {
		w.partly = true // clamd may read it as a type with parts
	}
	if strings.HasPrefix(kind, "multipart/") && depth < maxDepth {
		var found []cell.ScannedFile
		for mr := multipart.NewReader(body, params["boundary"]); ; w.parts++ {
			p, err := mr.NextRawPart()
			if errors.Is(err, io.EOF) {
				return found, nil
			}
			if err != nil || w.parts >= maxParts {
				w.partly = true
				return found, nil
			}
			more, err := s.parts(ctx, p.Header, p, depth+1, w)
			if err != nil {
				return nil, err
			}
			found = append(found, more...)
		}
	}
	// A mail in a mail, or parts too deep: checked in one piece, not told apart.
	if strings.HasPrefix(kind, "message/") || strings.HasPrefix(kind, "multipart/") {
		w.partly = true
	}
	f, err := s.open("")
	if err != nil {
		return nil, err
	}
	defer f.drop()
	switch strings.ToLower(strings.TrimSpace(h.Get("Content-Transfer-Encoding"))) {
	case "base64":
		body = base64.NewDecoder(base64.StdEncoding, body)
	case "quoted-printable":
		body = quotedprintable.NewReader(body)
	case "", "7bit", "8bit", "binary":
	default:
		w.partly = true // an encoding clamd may read and this does not
	}
	// Only the spool fails the check: of a part that is not well formed,
	// what is there is checked.
	if _, err := io.Copy(f, body); errors.As(err, new(*fs.PathError)) {
		return nil, err
	} else if err != nil {
		w.partly = true
	}
	threat, err := s.scan(ctx, f)
	if err != nil || threat == "" {
		return nil, err
	}
	return []cell.ScannedFile{{Name: partName(h, params), SHA256: f.hash(), Threat: threat}}, nil
}

// partName is the name the sender gave an attachment.
func partName(h textproto.MIMEHeader, params map[string]string) string {
	name := params["name"]
	if _, d, err := mime.ParseMediaType(h.Get("Content-Disposition")); err == nil && d["filename"] != "" {
		name = d["filename"]
	}
	if d, err := new(mime.WordDecoder).DecodeHeader(name); err == nil {
		name = d
	}
	return line(name)
}

// line is text a sender chose as one line people can trust to be one: no
// line breaks, no signs that hide or turn around what stands there.
func line(s string) string {
	out := []rune(strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case unicode.IsControl(r), unicode.Is(unicode.Cf, r), r == utf8.RuneError:
			return -1
		}
		return r
	}, s))
	if len(out) > 200 {
		out = append(out[:200], []rune("...")...)
	}
	return strings.TrimSpace(string(out))
}
