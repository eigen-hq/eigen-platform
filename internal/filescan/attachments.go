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
	"strings"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// maxParts and maxDepth bound how far into a mail the search for the
// attachment goes; clamd found the malware either way.
const (
	maxParts = 200
	maxDepth = 8
)

// attachments are the attachments of the mail f that contain malware. A
// mail whose parts are clean one by one, or one that is not well formed,
// is a find by itself.
func (s *Server) attachments(ctx context.Context, f *file, threat string) ([]cell.ScannedFile, error) {
	var found []cell.ScannedFile
	if m, err := mail.ReadMessage(f.content()); err == nil {
		n := 0
		if found, err = s.parts(ctx, textproto.MIMEHeader(m.Header), m.Body, 0, &n); err != nil {
			return nil, err
		}
	}
	if len(found) == 0 {
		found = []cell.ScannedFile{{SHA256: f.hash(), Threat: threat}}
	}
	return found, nil
}

// parts checks one part of a mail, or each part of a multipart one.
func (s *Server) parts(ctx context.Context, h textproto.MIMEHeader, body io.Reader, depth int, n *int) ([]cell.ScannedFile, error) {
	kind, params, _ := mime.ParseMediaType(h.Get("Content-Type"))
	if strings.HasPrefix(kind, "multipart/") && depth < maxDepth {
		var found []cell.ScannedFile
		for mr := multipart.NewReader(body, params["boundary"]); *n < maxParts; *n++ {
			p, err := mr.NextRawPart()
			if err != nil {
				break // the end, or a part that is not well formed
			}
			more, err := s.parts(ctx, p.Header, p, depth+1, n)
			if err != nil {
				return nil, err
			}
			found = append(found, more...)
		}
		return found, nil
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
	}
	// Only the spool fails the check: of a part that is not well formed,
	// what is there is checked.
	if _, err := io.Copy(f, body); errors.As(err, new(*fs.PathError)) {
		return nil, err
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
	return name
}
