// Package appdata reads what people wrote in an app that knows nothing of
// the cell's knowledge, straight from where the app keeps it (E-920): its
// PostgreSQL, MariaDB or MySQL, the SQLite files and the documents on its
// volumes, and its bucket. It knows no app: which tables hold words of
// people, which columns are a title, a text or a secret, and which files are
// documents and not the program's own follows from the data alone. It only
// reads, and what looks like a secret never leaves the database.
package appdata

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/connector"
	"github.com/eigen-hq/eigen-platform/internal/s3"
)

// Config is where one app keeps what it holds.
type Config struct {
	// URL is the address people open the app at.
	URL string
	// Database is its own database, nil for none.
	Database *Server
	// Volumes is a folder with each of its volumes in a folder by its name,
	// empty for none.
	Volumes string
	// Bucket is its bucket, nil for none.
	Bucket     *s3.Client
	BucketName string
	// LeaveOut are the places, or paths in one, a person keeps out.
	LeaveOut []string
	// Shared says what of the app everyone in it sees; nil for all of it.
	Shared []Shared
	// Tmp takes copies of SQLite files and files of the bucket.
	Tmp string
	// Extract reads a file's text apart from this process, as a broken file
	// may take all the memory; nil reads it here.
	Extract func(ctx context.Context, name string, f io.Reader) (string, error)
	Log     *slog.Logger
}

// Reader is an app read from where it keeps its data.
type Reader struct {
	cfg Config

	mu sync.Mutex
	// server is the connection to the app's own database.
	server *database
	// rows tells where the text of a listed document is.
	rows   map[string]rowAt
	files  map[string]fileAt
	places []connector.Place
	// unsure are the places the last List could not read.
	unsure []string
	// shared are the files of the last List everyone in the app sees.
	shared map[string]bool
	// naming keeps the names of the round for the rows it reads.
	naming *naming
	// lite are the copies of the app's SQLite files by path.
	lite map[string]*liteCopy
}

const (
	// readerVersion moves on when the same data makes other documents.
	readerVersion = "1"
	// maxRows of a table and maxFiles of a volume go to the index, the
	// newest: a mail archive or a shop's orders would drown the rest.
	// ponytail: fixed; the page says "the newest 3,000 of 41,000".
	maxRows, maxFiles = 3000, 5000
	// partBytes is what one entry of the index holds of a text, maxParts
	// how many of them one text gets.
	partBytes, maxParts = 18000, 20
	// maxFile is the largest file read.
	maxFile = 40 << 20
	// maxPlaces are named, with maxColumns of each.
	maxPlaces, maxColumns = 400, 80
)

// New reads the app cfg describes.
func New(cfg Config) *Reader {
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	return &Reader{cfg: cfg, rows: map[string]rowAt{}, files: map[string]fileAt{}, lite: map[string]*liteCopy{}}
}

// leftOut tells whether a person keeps the place, or the path in it, out.
func (r *Reader) leftOut(name string) bool {
	return slices.ContainsFunc(r.cfg.LeaveOut, func(o string) bool {
		o = strings.TrimSuffix(o, "/")
		return name == o || strings.HasPrefix(name, o+"/")
	})
}

// MayRead sees that the app's database answers. Who may read is the
// platform's to say: whoever may open the app.
func (r *Reader) MayRead(ctx context.Context, _ connector.Person, _ []string) ([]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return nil, r.connect(ctx)
}

func (r *Reader) connect(ctx context.Context) error {
	if r.cfg.Database == nil {
		return nil
	}
	if r.server == nil {
		db, err := r.cfg.Database.open()
		if err != nil {
			return err
		}
		r.server = db
	}
	if err := r.server.db.PingContext(ctx); err != nil {
		// SQLSTATE class 28 and MySQL's 1045: the login is not taken.
		if says := err.Error(); strings.Contains(says, "(SQLSTATE 28") || strings.Contains(says, "Error 1045") {
			return fmt.Errorf("%w: %w", connector.ErrRefused, err)
		}
		return fmt.Errorf("%w: %w", connector.ErrAway, err)
	}
	return nil
}

// Places are those of the last List.
func (r *Reader) Places() []connector.Place {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.places)
}

// Unsure is a document of a place the last List could not read.
func (r *Reader) Unsure(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.cfg.Shared) > 0 && (strings.HasPrefix(id, filesOf) || strings.HasPrefix(id, bucketPlace+"/")) && !r.shared[id] {
		return false // private by now
	}
	return slices.ContainsFunc(r.unsure, func(p string) bool {
		return strings.HasPrefix(id, p+"/") || strings.HasSuffix(p, liteMark) && strings.HasPrefix(id, p)
	})
}

// List names everything people wrote in the app, each with a version that
// moves on when it changes.
func (r *Reader) List(ctx context.Context) ([]connector.Item, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.connect(ctx); err != nil {
		return nil, err
	}
	r.rows, r.files, r.unsure, r.naming = map[string]rowAt{}, map[string]fileAt{}, nil, nil
	var items []connector.Item
	var places []connector.Place
	if r.server != nil {
		is, ps, err := r.listTables(ctx, r.server, "")
		if err != nil {
			return nil, err
		}
		items, places = append(items, is...), append(places, ps...)
	}
	fis, fps, err := r.listFiles(ctx)
	if err != nil {
		return nil, err
	}
	items, places = append(items, fis...), append(places, fps...)
	r.places = overview(places)
	return items, ctx.Err()
}

// overview is places as the app's page and an agent can take them in: an
// app of a thousand tables names the ones that hold something of people.
func overview(places []connector.Place) []connector.Place {
	places = slices.DeleteFunc(places, func(p connector.Place) bool { return p.Found == 0 })
	if len(places) > maxPlaces {
		places = slices.DeleteFunc(places, func(p connector.Place) bool { return p.Skipped != "" && p.Skipped != skipLeft })
	}
	places = places[:min(len(places), maxPlaces)]
	for i := range places {
		places[i].Columns = places[i].Columns[:min(len(places[i].Columns), maxColumns)]
	}
	return places
}

// Read fills in the text of a listed document.
func (r *Reader) Read(ctx context.Context, d *connector.Document) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if at, ok := r.rows[d.ID]; ok {
		return r.readRow(ctx, at, d)
	}
	if at, ok := r.files[d.ID]; ok {
		return r.readFile(ctx, at, d)
	}
	return connector.ErrGone
}

// fill puts text into d, in as many parts as it takes.
func fill(d *connector.Document, text string) {
	var parts []string
	for len(text) > partBytes && len(parts) < maxParts-1 {
		cut := strings.LastIndex(text[:partBytes], "\n\n")
		if cut < partBytes/2 {
			cut = strings.LastIndexAny(text[:partBytes], "\n ")
		}
		if cut < partBytes/2 {
			cut = partBytes
		}
		parts = append(parts, strings.TrimSpace(strings.ToValidUTF8(text[:cut], "")))
		text = text[cut:]
	}
	parts = append(parts, strings.TrimSpace(strings.ToValidUTF8(text, "")))
	d.Body, d.More = parts[0], slices.DeleteFunc(parts[1:], func(p string) bool { return p == "" })
}

// Close ends the connections.
func (r *Reader) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.server != nil {
		_ = r.server.db.Close()
	}
	for _, c := range r.lite {
		c.close()
	}
}

// Look answers what the app holds right now.
func (r *Reader) Look(ctx context.Context, l connector.Look) (*connector.Looked, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.connect(ctx); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	if r.leftOut(l.Place) {
		return nil, connector.BadLook("a person keeps " + l.Place + " out")
	}
	if strings.HasPrefix(l.Place, filesOf) || l.Place == bucketPlace {
		return r.lookFiles(ctx, l)
	}
	db := r.server
	name := l.Place
	if file, table, ok := strings.Cut(l.Place, liteMark); ok {
		c := r.lite[file]
		if c == nil {
			return nil, r.noPlace(l.Place)
		}
		if err := c.refresh(ctx, r.cfg.Tmp); err != nil {
			return nil, err
		}
		db, name = c.database, table
	}
	if db == nil {
		return nil, r.noPlace(l.Place)
	}
	out, err := db.look(ctx, name, l)
	if errors.Is(err, errNoTable) {
		return nil, r.noPlace(l.Place)
	}
	if out != nil {
		out.Place = l.Place
	}
	return out, err
}

func (r *Reader) noPlace(name string) error {
	names := map[string]bool{}
	for _, p := range r.places {
		names[p.Name] = true
	}
	return connector.BadLook(fmt.Sprintf("there is no place %q; there are %s", name, strings.Join(slices.Sorted(maps.Keys(names)), ", ")))
}
