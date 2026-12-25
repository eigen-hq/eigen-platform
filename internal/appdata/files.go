package appdata

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/connector"
	"github.com/eigen-hq/eigen-platform/internal/s3"
)

const (
	// filesOf goes before a volume's name, liteMark between an SQLite file
	// and a table in it.
	filesOf     = "files:"
	bucketPlace = "bucket"
	liteMark    = "|"
	// maxWalk entries of a volume are looked at.
	maxWalk = 300000
	// maxLite is the largest SQLite file copied to be read, allLite how much
	// of them together: the copies lie on the machine's disk.
	maxLite, allLite = 512 << 20, 1536 << 20
)

// fileAt is where a listed file is.
type fileAt struct {
	// path on this machine, or key in the bucket.
	path, key string
	// place is the volume or the bucket, name the path in it.
	place, name string
	size        int64
	changed     time.Time
}

var (
	// code in a folder makes it a program's own, with all below it.
	code = regexp.MustCompile(`(?i)\.(php|phtml|js|mjs|cjs|jsx|ts|tsx|vue|svelte|css|scss|less|py|pyc|rb|go|rs|java|class|jar|war|so|dll|exe|pl|pm|sh|bat|c|h|cpp|lua|ex|exs|beam|po|mo|pot|map|wasm|twig|erb|tpl|blade)$|^(package|composer|bower)(-lock)?\.json$|^(gemfile|makefile|dockerfile|cargo\.toml|go\.mod)$`)
	// theirs are the names of folders where programs keep what people give
	// them.
	theirs = regexp.MustCompile(`(?i)^(data|files?|uploads?|documents?|docs|attachments?|content|storage|media|library|notes?|pads?|wiki|user-?(files|data|content|uploads?)|public|assets|vault|inbox|import|archive|archives|consume|originals)$`)
	// given are those of them that mean it also deep in a program.
	given = regexp.MustCompile(`(?i)^(uploads?|attachments?|user-?(files|data|content|uploads?))$`)
	// aside are folders no one looks into: caches, bins, states of before.
	aside = regexp.MustCompile(`(?i)^(\..*|node_modules|vendor|bower_components|__pycache__|.*cache.*|tmp|temp|logs?|locks?|sessions?|thumb(nail)?s?|previews?|appdata_.*|files_(trashbin|versions|encryption|external)|trash(bin)?|deleted|recycle.*|lost\+found|backups?|dumps?|skeleton|locales?|l10n|i18n|lang|languages|translations|licen[cs]es?|fixtures|.*\.git|pg_.*|mysql|performance_schema|indexe?s?|search-?index)$`)
	// notTheirs are files a program brings along.
	notTheirs = regexp.MustCompile(`(?i)^(\..*|(read-?me|licen[cs]e|copying|change-?log|changes|contributing|authors|notice|security|code_of_conduct|install|upgrad(e|ing)|requirements|robots|version|third-?party.*)(\..*)?|index\.html?)$`)
)

// listFiles lists the documents on the app's volumes and in its bucket, and
// the rows of its SQLite files.
func (r *Reader) listFiles(ctx context.Context) ([]connector.Item, []connector.Place, error) {
	var items []connector.Item
	var places []connector.Place
	still, room := map[string]bool{}, int64(allLite)
	type found struct {
		name, title string
		files       []fileAt
	}
	var volumesHave []found
	if r.cfg.Volumes != "" {
		volumes, err := os.ReadDir(r.cfg.Volumes)
		if err != nil {
			return nil, nil, err
		}
		for _, v := range volumes {
			name := filesOf + v.Name()
			files, dbs, whole, err := walk(ctx, filepath.Join(r.cfg.Volumes, v.Name()), name)
			if err != nil {
				return nil, nil, err
			}
			if !whole {
				r.unsure = append(r.unsure, name)
			}
			volumesHave = append(volumesHave, found{name, title(v.Name()), files})
			for _, f := range dbs {
				f.name = v.Name() + "/" + f.name
				if len(r.cfg.Shared) > 0 && len(r.rulesOf(f.name+liteMark)) == 0 {
					continue
				}
				if room -= f.size; room < 0 {
					r.cfg.Log.Warn("too many large SQLite files: this one is not read", "file", f.name)
					continue
				}
				still[f.name] = true
				is, ps := r.listLite(ctx, f)
				items, places = append(items, is...), append(places, ps...)
			}
		}
	}
	for name, c := range r.lite {
		if !still[name] {
			c.close()
			delete(r.lite, name)
		}
	}
	// After the databases: they say which files everyone in the app sees.
	r.shared = r.sharedFiles(ctx)
	for _, v := range volumesHave {
		is, p := r.place(v.name, v.title, v.files)
		items = append(items, is...)
		if p != nil {
			places = append(places, *p)
		}
	}
	if r.cfg.Bucket != nil {
		var files []fileAt
		err := r.cfg.Bucket.Each(ctx, r.cfg.BucketName, "", func(o s3.Object) error {
			if len(files) >= maxWalk {
				return errEnough
			}
			if dir, base := path.Split(o.Key); readable(base) || !strings.Contains(base, ".") && o.Size < maxFile {
				if notTheirs.MatchString(base) || slices.ContainsFunc(strings.Split(dir, "/"), func(d string) bool { return d != "" && aside.MatchString(d) }) {
					return nil
				}
				files = append(files, fileAt{key: o.Key, place: bucketPlace, name: o.Key, size: o.Size, changed: o.Changed})
			}
			return nil
		})
		if err != nil && !errors.Is(err, errEnough) {
			if ctx.Err() != nil {
				return nil, nil, ctx.Err()
			}
			r.cfg.Log.Warn("listing the bucket", "error", err)
			r.unsure = append(r.unsure, bucketPlace)
		}
		is, p := r.place(bucketPlace, "Files", files)
		items = append(items, is...)
		if p != nil {
			places = append(places, *p)
		}
	}
	return items, places, nil
}

var errEnough = errors.New("enough")

// place makes the files found in one place documents, the newest first.
func (r *Reader) place(name, title string, files []fileAt) ([]connector.Item, *connector.Place) {
	if len(r.cfg.Shared) > 0 {
		files = slices.DeleteFunc(files, func(f fileAt) bool { return !r.shared[docID(f.place+"/"+f.name)] })
	}
	if len(files) == 0 {
		return nil, nil
	}
	p := &connector.Place{Name: name, Kind: "files", Title: title, Found: len(files)}
	files = slices.DeleteFunc(files, func(f fileAt) bool { return r.leftOut(f.place+"/"+f.name) || r.leftOut(name) })
	if len(files) == 0 {
		p.Skipped = skipLeft
		return nil, p
	}
	slices.SortStableFunc(files, func(a, b fileAt) int { return b.changed.Compare(a.changed) })
	files = files[:min(len(files), maxFiles)]
	var items []connector.Item
	for _, f := range files {
		id := docID(f.place + "/" + f.name)
		r.files[id] = f
		h := sha256.Sum256(fmt.Appendf(nil, "%s %d %d %s", readerVersion, f.size, f.changed.UnixNano(), r.cfg.URL))
		items = append(items, connector.Item{Partial: true, Document: connector.Document{ID: id, Version: hex.EncodeToString(h[:10])}})
	}
	p.Read = len(items)
	return items, p
}

// walk finds the documents people keep below root and its SQLite files;
// whole is false when something could not be looked at.
func walk(ctx context.Context, root, place string) (files, dbs []fileAt, whole bool, err error) {
	whole = true
	seen := 0
	// inCode is whether a program's own files are in the folder or above
	// it, and no folder of people's between; deep, further up than right
	// above.
	var in func(dir, rel string, inCode, deep bool) error
	in = func(dir, rel string, inCode, deep bool) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		es, err := os.ReadDir(dir)
		if err != nil {
			whole = whole && errors.Is(err, fs.ErrNotExist)
			return nil
		}
		if seen += len(es); seen > maxWalk {
			whole = false
			return nil
		}
		inCode = inCode || slices.ContainsFunc(es, func(e fs.DirEntry) bool { return !e.IsDir() && code.MatchString(e.Name()) })
		for _, e := range es {
			name, at := path.Join(rel, e.Name()), filepath.Join(dir, e.Name())
			if e.IsDir() {
				if aside.MatchString(e.Name()) {
					continue
				}
				people := theirs.MatchString(e.Name()) && (!deep || given.MatchString(e.Name()))
				if err := in(at, name, inCode && !people, inCode && !people); err != nil {
					return err
				}
				continue
			}
			// No link: it may lead out of the volume.
			if !e.Type().IsRegular() || inCode && !lite(e.Name()) || notTheirs.MatchString(e.Name()) || !readable(e.Name()) && !lite(e.Name()) {
				continue
			}
			info, err := e.Info()
			if err != nil {
				continue // gone meanwhile
			}
			f := fileAt{path: at, place: place, name: name, size: info.Size(), changed: info.ModTime()}
			switch {
			case lite(e.Name()):
				if isLite(at) && f.size <= maxLite {
					dbs = append(dbs, f)
				}
			case f.size > 0 && f.size <= maxFile:
				files = append(files, f)
			}
		}
		return nil
	}
	return files, dbs, whole, in(root, "", false, false)
}

// lite tells whether a file is named as SQLite files are.
func lite(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".db", ".sqlite", ".sqlite3", ".db3":
		return true
	}
	return false
}

func isLite(at string) bool {
	f, err := os.Open(at)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	head := make([]byte, 16)
	_, err = io.ReadFull(f, head)
	return err == nil && bytes.Equal(head, []byte("SQLite format 3\x00"))
}

// open is the file, from its volume or the bucket.
func (r *Reader) open(ctx context.Context, f fileAt) (io.ReadCloser, error) {
	if f.path != "" {
		return os.Open(f.path)
	}
	body, size, err := r.cfg.Bucket.Get(ctx, r.cfg.BucketName, f.key)
	if errors.Is(err, s3.ErrNotFound) {
		return nil, connector.ErrGone
	}
	if err == nil && size > maxFile {
		_ = body.Close()
		return nil, errEnough
	}
	return body, err
}

// text is what the file says, empty for one whose words cannot be read.
func (r *Reader) text(ctx context.Context, f fileAt) (string, error) {
	body, err := r.open(ctx, f)
	if err != nil {
		return "", err
	}
	defer func() { _ = body.Close() }()
	extract := r.cfg.Extract
	if extract == nil {
		extract = func(_ context.Context, name string, f io.Reader) (string, error) { return Text(name, f) }
	}
	text, err := extract(ctx, f.name, body)
	if err != nil && ctx.Err() == nil {
		r.cfg.Log.Info("a file whose words cannot be read", "file", f.place+"/"+f.name, "error", err)
		return "", nil
	}
	return text, ctx.Err()
}

func (r *Reader) readFile(ctx context.Context, f fileAt, d *connector.Document) error {
	text, err := r.text(ctx, f)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return connector.ErrGone
	case err != nil && !errors.Is(err, errEnough):
		return err
	}
	dir, base := path.Split(f.name)
	d.Kind, d.Title, d.URL = "document", oneLine(base, 180), r.cfg.URL
	if !strings.ContainsFunc(base, isWord) || !strings.Contains(base, ".") {
		// Programs number the files people give them: its first line says
		// more. One without a text says nothing at all.
		if d.Title = oneLine(text, 90); d.Title == "" {
			d.Title = "File " + oneLine(base, 60)
		}
	}
	head := "File: " + f.name
	if dir == "" {
		head = "File: " + base
	}
	if text == "" {
		// Found by its name at least, and not tried again at every round.
		fill(d, head+"\nIts words cannot be read, only its name.")
		return nil
	}
	fill(d, head+"\n\n"+text)
	return nil
}

func isWord(r rune) bool { return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r > 0x7f }

// liteCopy is a copy of one of the app's SQLite files: the app writes on
// while it is read.
type liteCopy struct {
	*database
	from, at string
	state    string
	items    []connector.Item
	rows     map[string]rowAt
	places   []connector.Place
	leftOut  string
}

func (c *liteCopy) close() {
	if c.database != nil {
		_ = c.db.Close()
		c.database = nil
	}
	if c.at != "" {
		for _, end := range []string{"", "-wal", "-shm"} {
			_ = os.Remove(c.at + end)
		}
	}
	c.state = ""
}

// stateOf is what changes when the app writes to the file.
func stateOf(file string) string {
	var out string
	for _, end := range []string{"", "-wal"} {
		if i, err := os.Stat(file + end); err == nil {
			out += fmt.Sprintf("%d %d;", i.Size(), i.ModTime().UnixNano())
		}
	}
	return out
}

// refresh copies the file again if the app wrote to it since. Rows listed
// before stay readable, and the next List reads the file anew.
func (c *liteCopy) refresh(ctx context.Context, tmp string) error {
	state := stateOf(c.from)
	if state == c.state && c.database != nil {
		return nil
	}
	old := c.database
	if old != nil {
		_ = old.db.Close()
	}
	c.database, c.state = nil, ""
	sum := sha256.Sum256([]byte(c.from))
	c.at = filepath.Join(tmp, "lite-"+hex.EncodeToString(sum[:8]))
	_ = os.Remove(c.at + "-shm")
	for _, end := range []string{"", "-wal"} {
		if err := copyFile(ctx, c.from+end, c.at+end); err != nil && (end == "" || !errors.Is(err, os.ErrNotExist)) {
			return err
		} else if err != nil {
			_ = os.Remove(c.at + end)
		}
	}
	db, err := openLite(c.at)
	if err != nil {
		return err
	}
	if old != nil {
		// The rows listed from it are read from the new copy.
		old.db, db = db.db, old
	}
	c.database, c.state, c.items = db, state, nil
	return nil
}

func copyFile(ctx context.Context, from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, io.LimitReader(in, maxLite))
	return errors.Join(err, out.Close(), ctx.Err())
}

// listLite lists the rows of one SQLite file; one the app did not write to
// since the last round is not read again.
func (r *Reader) listLite(ctx context.Context, f fileAt) ([]connector.Item, []connector.Place) {
	c := r.lite[f.name]
	if c == nil {
		c = &liteCopy{from: f.path}
		r.lite[f.name] = c
	}
	left := strings.Join(r.cfg.LeaveOut, "\n")
	if c.items != nil && c.state == stateOf(f.path) && c.leftOut == left {
		for id, at := range c.rows {
			r.rows[id] = at
		}
		return c.items, c.places
	}
	fail := func(err error) ([]connector.Item, []connector.Place) {
		if ctx.Err() == nil {
			r.cfg.Log.Warn("reading an SQLite file", "file", f.name, "error", err)
		}
		c.close()
		r.unsure = append(r.unsure, f.name+liteMark)
		return nil, c.places
	}
	c.items = nil
	if err := c.refresh(ctx, r.cfg.Tmp); err != nil {
		return fail(err)
	}
	before := map[string]bool{}
	for id := range r.rows {
		before[id] = true
	}
	unsure := len(r.unsure)
	items, places, err := r.listTables(ctx, c.database, f.name+liteMark)
	if err != nil {
		return fail(err)
	}
	c.rows = map[string]rowAt{}
	for id, at := range r.rows {
		if !before[id] {
			c.rows[id] = at
		}
	}
	if c.places, c.leftOut = places, left; len(r.unsure) == unsure {
		c.items = append([]connector.Item{}, items...)
	}
	return items, places
}

// lookFiles finds files by their name, or answers one's text.
func (r *Reader) lookFiles(ctx context.Context, l connector.Look) (*connector.Looked, error) {
	var files []fileAt
	var shared map[string]bool
	if len(r.cfg.Shared) > 0 {
		shared = r.sharedFiles(ctx)
	}
	for id, f := range r.files {
		if f.place == l.Place && (shared == nil || shared[id]) {
			files = append(files, f)
		}
	}
	if len(files) == 0 {
		return nil, r.noPlace(l.Place)
	}
	if len(l.Where) > 0 || l.Sort != "" || len(l.Columns) > 0 {
		return nil, connector.BadLook("files are found with search, a part of their path, and read with file")
	}
	if l.File != "" {
		i := slices.IndexFunc(files, func(f fileAt) bool { return f.name == l.File })
		if i < 0 {
			return nil, connector.BadLook(fmt.Sprintf("there is no file %q in %s: search for a part of its name first", l.File, l.Place))
		}
		text, err := r.text(ctx, files[i])
		if err != nil {
			return nil, err
		}
		out := &connector.Looked{Place: l.Place, Total: 1, Rows: []map[string]any{describe(files[i])}}
		if l.Offset < len(text) {
			text = text[max(0, l.Offset):]
			out.More = len(text) > lookBytes
			out.Text = strings.ToValidUTF8(text[:min(len(text), lookBytes)], "")
		}
		return out, nil
	}
	words := strings.Fields(strings.ToLower(l.Search))
	files = slices.DeleteFunc(files, func(f fileAt) bool {
		return slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(strings.ToLower(f.name), w) })
	})
	slices.SortFunc(files, func(a, b fileAt) int { return b.changed.Compare(a.changed) })
	out := &connector.Looked{Place: l.Place, Total: len(files), Rows: []map[string]any{}}
	for i := max(0, l.Offset); i < len(files) && len(out.Rows) < limitOf(l); i++ {
		out.Rows = append(out.Rows, describe(files[i]))
	}
	out.More = max(0, l.Offset)+len(out.Rows) < len(files)
	return out, nil
}

func describe(f fileAt) map[string]any {
	out := map[string]any{"file": f.name, "bytes": f.size}
	if !f.changed.IsZero() {
		out["changed"] = sayTime(f.changed)
	}
	return out
}
