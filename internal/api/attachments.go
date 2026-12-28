package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// Attachments keeps the files people send to agents with tasks and
// replies (E-209).
type Attachments interface {
	PutAttachment(ctx context.Context, a store.Attachment, data []byte, room int64) error
	Attachments(ctx context.Context, task string, ids []string) ([]store.Attachment, error)
	BindAttachments(ctx context.Context, task, uploader string, ids []string) (int, error)
	AttachmentData(ctx context.Context, id string) (store.Attachment, []byte, error)
}

// The bounds of files (E-209): a model reads a text file whole, every
// file goes to the model again on each turn of its task, and all files of
// the cell live in its database.
const (
	maxFile      = 5 << 20
	maxTextFile  = 32 << 10
	maxFiles     = 4
	maxTaskFiles = 20
	maxTaskBytes = 10 << 20
	// An archive no model reads: the agent hands it on, to install an app
	// from it, say (E-880). They count apart from what goes to the model.
	maxArchive      = 20 << 20
	maxTaskArchives = 40 << 20
	fileRoom        = 256 << 20
)

// sniffed are the types of files a model reads besides text, as
// http.DetectContentType names them.
var sniffed = []string{"image/png", "image/jpeg", "image/gif", "image/webp", "application/pdf"}

func (s *Server) attachments() (Attachments, error) {
	if s.Attachments == nil {
		return nil, errorf(http.StatusServiceUnavailable, "The cell's own database is missing | It keeps what agents and people note down. | Ask the Ops agent to check the installation.")
	}
	return s.Attachments, nil
}

const typeZip, typeGzip = "application/zip", "application/gzip"

func archive(mediaType string) bool { return mediaType == typeZip || mediaType == typeGzip }

// fileType is the type of data by its content: an image, a PDF, an archive
// or UTF-8 text; "" for any other.
func fileType(data []byte) string {
	if t := http.DetectContentType(data); slices.Contains(sniffed, t) {
		return t
	}
	switch {
	case bytes.HasPrefix(data, []byte("PK\x03\x04")):
		return typeZip
	case bytes.HasPrefix(data, []byte{0x1f, 0x8b}):
		return typeGzip
	}
	if utf8.Valid(data) && !bytes.Contains(data, []byte{0}) {
		return "text/plain"
	}
	return ""
}

// fileName is the base name of a file as a person's device named it,
// without control characters, at most 200 characters.
func fileName(name string) string {
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == utf8.RuneError {
			return -1
		}
		return r
	}, name)
	if r := []rune(strings.TrimSpace(name)); len(r) > 200 {
		name = string(r[:200])
	}
	if name = strings.TrimSpace(name); name == "" {
		return "file"
	}
	return name
}

// uploadAttachment keeps a file a person sends with their next task or
// reply (E-209); a file no task names goes after a day.
func (s *Server) uploadAttachment(w http.ResponseWriter, r *http.Request, c *Caller) error {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxArchive))
	if errors.As(err, new(*http.MaxBytesError)) {
		return errorf(http.StatusRequestEntityTooLarge, "This file is too large | %d MB is the most, and %d MB for an archive. | Send a smaller one, or a part of it.", maxFile>>20, maxArchive>>20)
	}
	if err != nil {
		return errorf(http.StatusBadRequest, "The file did not arrive whole | The connection may have broken off. | Send it again. | raw: %v", err)
	}
	f, err := s.keepFile(r.Context(), c, r.URL.Query().Get("name"), data)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, f)
	return nil
}

// keepFile keeps data as a file c sends with their next message.
func (s *Server) keepFile(ctx context.Context, c *Caller, name string, data []byte) (f cellv1.TaskAttachment, err error) {
	as, err := s.attachments()
	if err != nil {
		return f, err
	}
	if len(data) == 0 {
		return f, errorf(http.StatusBadRequest, "This file is empty | There is nothing in it. | Pick another one.")
	}
	kind := fileType(data)
	if kind == "" {
		return f, errorf(http.StatusUnsupportedMediaType, "I cannot read this kind of file | I read pictures (PNG, JPEG, GIF, WebP), PDFs and plain text, and I take an app as a .zip or .tar.gz. | Save it as one of these and send it again.")
	}
	if !archive(kind) && len(data) > maxFile {
		return f, errorf(http.StatusRequestEntityTooLarge, "This file is too large | %d MB is the most, and %d MB for an archive. | Send a smaller one, or a part of it.", maxFile>>20, maxArchive>>20)
	}
	if kind == "text/plain" && len(data) > maxTextFile {
		return f, errorf(http.StatusRequestEntityTooLarge, "This text is too long | The agent reads all of it, and %d KB is the most. | Send only the part that matters.", maxTextFile>>10)
	}
	a := store.Attachment{ID: strings.ToLower(rand.Text()), Uploader: c.Username, Name: fileName(name), MediaType: kind}
	if err := as.PutAttachment(ctx, a, data, fileRoom); errors.Is(err, store.ErrNoRoom) {
		return f, errorf(http.StatusInsufficientStorage, "There is no room for more files | %v (%d MB). Files go by themselves: after 30 days, or a day when nobody uses them. | Try a smaller file, or try again tomorrow.", err, fileRoom>>20)
	} else if err != nil {
		return f, err
	}
	affects(ctx, "attachment/"+a.ID)
	return cellv1.TaskAttachment{ID: a.ID, Name: a.Name, MediaType: kind, Size: int64(len(data))}, nil
}

// files are the files of ids that c sends to task (its UID; "" for a new
// one), in their order, within the bounds of a message and of a task.
func (s *Server) files(ctx context.Context, c *Caller, task string, ids []string) ([]cellv1.TaskAttachment, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	as, err := s.attachments()
	if err != nil {
		return nil, err
	}
	if len(ids) > maxFiles {
		return nil, errorf(http.StatusBadRequest, "That is one file too many | A message takes %d at most. | Send the rest in a second message.", maxFiles)
	}
	for i, id := range ids {
		if slices.Contains(ids[:i], id) {
			return nil, errorf(http.StatusBadRequest, "The same file is in this message twice | Once is enough. | Take one of them out. | raw: %s", id)
		}
	}
	rows, err := as.Attachments(ctx, task, ids)
	if err != nil {
		return nil, err
	}
	var size, archives int64
	for _, a := range rows {
		if archive(a.MediaType) {
			archives += a.Size
		} else {
			size += a.Size
		}
	}
	if len(rows) > maxTaskFiles || size > maxTaskBytes || archives > maxTaskArchives {
		return nil, errorf(http.StatusBadRequest, "This conversation is full | It holds %d files and %d MB at most. | Go on in a new one.", maxTaskFiles, maxTaskBytes>>20)
	}
	out := make([]cellv1.TaskAttachment, 0, len(ids))
	for _, id := range ids {
		i := slices.IndexFunc(rows, func(a store.Attachment) bool { return a.ID == id })
		if i < 0 || rows[i].Uploader != c.Username || rows[i].Task != "" && rows[i].Task != task {
			return nil, errorf(http.StatusBadRequest, "This file is gone | Files nobody sends are cleared away after a day. | Attach it again. | raw: %s", id)
		}
		a := rows[i]
		out = append(out, cellv1.TaskAttachment{ID: a.ID, Name: a.Name, MediaType: a.MediaType, Size: a.Size})
	}
	return out, nil
}

// getAttachment is a file sent with task, for its agent and for people.
func (s *Server) getAttachment(w http.ResponseWriter, r *http.Request, c *Caller) error {
	as, err := s.attachments()
	if err != nil {
		return err
	}
	ctx := r.Context()
	t, err := s.task(ctx, r.PathValue("name"))
	if err != nil {
		return err
	}
	if agentOf(ctx) != nil && t.Status.Assignee != c.Username {
		return errorf(http.StatusForbidden, "an agent reads only the files of its own tasks")
	}
	if err := mayListen(c, t); err != nil {
		return err
	}
	key, err := transcriptOf(t)
	if err != nil {
		return err
	}
	id := r.PathValue("id")
	a, data, err := as.AttachmentData(ctx, id)
	if err != nil && !errors.Is(err, store.ErrNoFile) {
		return err
	}
	// A task's own files are bound once it is created; if that failed,
	// they are now.
	if err == nil && a.Task == "" && a.Uploader == t.Spec.Requester.Name &&
		slices.ContainsFunc(t.Spec.Attachments, func(f cellv1.TaskAttachment) bool { return f.ID == id }) {
		n, err := as.BindAttachments(ctx, key, a.Uploader, []string{id})
		if err != nil {
			return err
		}
		if n == 1 {
			a.Task = key
		}
	}
	if err != nil || a.Task != key {
		return errorf(http.StatusNotFound, "This file is not there any more | It went with its conversation, or never arrived. | Send it again. | raw: %s has no %s", t.Name, id)
	}
	kind := a.MediaType
	if kind == "text/plain" {
		kind += "; charset=utf-8"
		// What reaches a model goes without secrets, as logs do; people
		// read the file as sent.
		if agentOf(ctx) != nil || c.toModel() {
			data = []byte(cell.WithholdText(string(data)))
		}
	}
	h := w.Header()
	h.Set("Content-Type", kind)
	h.Set("Content-Length", strconv.Itoa(len(data)))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "sandbox")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
	return nil
}
