package api

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-platform/internal/store"
)

// maxCallBody is the most bytes of a callOperation or an A2A message, which
// may carry a file as Base64.
const maxCallBody = 30 << 20

// callFile is the file of an operation that takes one, as an AI gives it
// (E-880): one the person attached to the conversation, its text or bytes,
// or a folder of text files, which goes as a .zip.
type callFile struct {
	Name       string            `json:"name,omitempty"`
	Attachment string            `json:"attachment,omitempty"`
	Text       string            `json:"text,omitempty"`
	Base64     string            `json:"base64,omitempty"`
	Files      map[string]string `json:"files,omitempty"`
}

// check refuses a file given in no way or in several.
func (f *callFile) check() error {
	n := 0
	for _, given := range []bool{f.Attachment != "", f.Text != "", f.Base64 != "", len(f.Files) > 0} {
		if given {
			n++
		}
	}
	if n != 1 {
		return errorf(http.StatusBadRequest, "file: give it in exactly one way: attachment, text, base64 or files")
	}
	return nil
}

// says is the file for the person who decides on the call.
func (f *callFile) says() string {
	if len(f.Files) > 0 {
		return strings.Join(slices.Sorted(maps.Keys(f.Files)), ", ")
	}
	if f.Name != "" {
		return f.Name
	}
	return "the attached file"
}

// fileBytes is the name and the content of f, for a call that ctx makes for
// c: of a task's files only those of that task, else only c's own.
func (s *Server) fileBytes(ctx context.Context, c *Caller, f *callFile) (string, []byte, error) {
	if err := f.check(); err != nil {
		return "", nil, err
	}
	switch {
	case f.Attachment != "":
		as, err := s.attachments()
		if err != nil {
			return "", nil, err
		}
		a, data, err := as.AttachmentData(ctx, f.Attachment)
		if err != nil && !errors.Is(err, store.ErrNoFile) {
			return "", nil, err
		}
		mine := err == nil && c.ID != "" && a.Uploader == c.Username
		if name := agentsTask(ctx); err == nil && name != "" {
			t, err := s.task(ctx, name)
			if err != nil {
				return "", nil, err
			}
			key, err := transcriptOf(t)
			if err != nil {
				return "", nil, err
			}
			mine = a.Task == key
		}
		if !mine {
			return "", nil, errorf(http.StatusNotFound, "This file is not in the conversation | Files go with their conversation, and after 30 days. | Attach it again. | raw: %s", f.Attachment)
		}
		if f.Name != "" {
			a.Name = f.Name
		}
		return fileName(a.Name), data, nil
	case f.Base64 != "":
		data, err := base64.StdEncoding.DecodeString(f.Base64)
		if err != nil {
			return "", nil, errorf(http.StatusBadRequest, "The file did not arrive whole | Its bytes are no standard Base64. | Send it again. | raw: %v", err)
		}
		return fileName(f.Name), data, nil
	case f.Text != "":
		return fileName(f.Name), []byte(f.Text), nil
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, name := range slices.Sorted(maps.Keys(f.Files)) {
		w, err := z.Create(strings.TrimPrefix(name, "/"))
		if err != nil {
			return "", nil, err
		}
		if _, err := w.Write([]byte(f.Files[name])); err != nil {
			return "", nil, err
		}
	}
	if err := z.Close(); err != nil {
		return "", nil, err
	}
	name := fileName(f.Name)
	if !strings.HasSuffix(name, ".zip") {
		name += ".zip"
	}
	return name, buf.Bytes(), nil
}

// requestAs is op.request with the file of p, which c gives.
func (s *Server) requestAs(ctx context.Context, c *Caller, op *callable, p planOperation) (*http.Request, error) {
	if p.File == nil {
		return op.request(ctx, p)
	}
	name, data, err := s.fileBytes(ctx, c, p.File)
	if err != nil {
		return nil, err
	}
	// Where the operation takes the file's name, it need not be said twice.
	query, _ := op.takes["query"].(map[string]any)
	props, _ := query["properties"].(map[string]any)
	for _, key := range []string{"file", "name"} {
		if _, takes := props[key]; takes && p.Query[key] == "" {
			q := maps.Clone(p.Query)
			if q == nil {
				q = strs{}
			}
			q[key] = name
			p.Query = q
		}
	}
	r, err := op.request(ctx, p)
	if err != nil {
		return nil, err
	}
	raw, err := http.NewRequestWithContext(ctx, r.Method, r.URL.String(), bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	raw.Header.Set("Content-Type", "application/octet-stream")
	for k, v := range p.Path {
		raw.SetPathValue(k, v)
	}
	raw.Pattern = r.Pattern
	return raw, nil
}
