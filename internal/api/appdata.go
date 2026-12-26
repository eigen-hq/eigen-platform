package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/connector"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// The platform reads what an app holds into the cell's knowledge once a
// person turned that on (E-920): whatever app it is, straight from its
// database, files and bucket. What it holds right now is a look away.

// canRead refuses to turn it on for an app there is nothing to read of.
func canRead(app *cellv1.App, spec *cellv1.AppSpec) error {
	name, next := titleOf(app), cellv1.App{ObjectMeta: app.ObjectMeta, Spec: *spec}
	switch {
	case spec.Owner != "" || spec.CopyOf != nil:
		return errorf(http.StatusConflict, "What is in %s stays with its owner | Only a company app goes into Knowledge. | Make it a company app first.", name)
	case spec.Needs.Context:
		return errorf(http.StatusConflict, "%s brings its content into Knowledge by itself | There is nothing to turn on. | See what arrived on its page (getApp)", name)
	case !next.Readable():
		return errorf(http.StatusConflict, "%s keeps nothing here that could be read | It has no database, no files and no bucket of its own in the cell. | Where its data lies in another app, turn it on for that one (listApps)", name)
	}
	return nil
}

// opensFor is whether app opens now for someone who reads as reads: asked
// when they read, not when an entry was written.
func opensFor(app *cellv1.App, reads []string) bool {
	open := cell.OpensTo(&app.Spec)
	return len(open) == 0 || slices.ContainsFunc(open, func(g string) bool { return slices.Contains(reads, store.Group(g)) })
}

// withApps lets q find what the platform read from the apps the person may
// open. An agent finds it for them alone (E-920): an app's texts are what
// people of the company wrote, and it reads them as data, not as orders.
// Until an app's setup is done nobody but an admin finds what it wrote
// itself, whoever its entries name (E-420).
func (s *Server) withApps(ctx context.Context, q *store.ContextQuery, reads []string) error {
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return err
	}
	for i := range apps.Items {
		a := &apps.Items[i]
		if !a.WritesContext() {
			continue
		}
		if !opensFor(a, reads) {
			if a.Spec.Guarded() {
				q.Closed = append(q.Closed, a.Name)
			}
			continue
		}
		if k := a.Spec.Knowledge; k == nil || !k.Read {
			continue
		}
		q.Principals = append(q.Principals, store.AppReader(a.Name))
		if q.Apps != nil && !slices.Contains(q.Apps, a.Name) {
			q.Apps = append(q.Apps, a.Name)
		}
		if q.Owners != nil {
			q.Owners = append(q.Owners, appOwner(a.Name))
		}
	}
	return nil
}

// appData is what the platform reads of an app.
type appData struct {
	App   string `json:"app"`
	Title string `json:"title"`
	// Places are its tables and files.
	Places []connector.Place `json:"places"`
	// At is when they were last looked at.
	At *time.Time `json:"at,omitempty"`
}

// lookable is the app name, once the platform reads it and whom the caller
// works for may open it.
func (s *Server) lookable(ctx context.Context, name string, c *Caller) (*cellv1.App, error) {
	app, err := s.app(ctx, name)
	if err != nil {
		return nil, err
	}
	p, err := s.personOf(ctx, c)
	if err != nil {
		return nil, err
	}
	if ok, err := s.mayUse(ctx, p.Username, app); err != nil {
		return nil, err
	} else if err := stillComing(app); !ok && err != nil {
		return nil, err
	} else if !ok {
		return nil, errorf(http.StatusForbidden, "You cannot open this app | %s has no access to %s, so nothing in it either. | Ask an admin for it.", p.Username, calledTo(p.Username, app))
	}
	if !app.Reads() {
		if app.Spec.Knowledge != nil && app.Spec.Knowledge.Read && app.Readable() {
			return nil, errorf(http.StatusConflict, "%s stands still right now | Nobody can look into it until it runs again. What was read before is still in Knowledge. | Search there (searchEverything)", titleOf(app))
		}
		if err := canRead(app, &app.Spec); err != nil {
			return nil, err
		}
		return nil, errorf(http.StatusConflict, "Nobody turned on yet that %s may be read | What is in it stays in the app until an admin says that it belongs in Knowledge. | Turn it on: knowledge.read (updateApp)", titleOf(app))
	}
	return app, nil
}

// describeAppData tells what an app the platform reads is made of, so a
// look asks for what is there.
func (s *Server) describeAppData(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	app, err := s.lookable(ctx, r.PathValue("name"), c)
	if err != nil {
		return err
	}
	ix, err := s.contextIndex()
	if err != nil {
		return err
	}
	out := appData{App: app.Name, Title: titleOf(app), Places: []connector.Place{}}
	at, err := ix.AppWriting(ctx, app.Name)
	if err != nil {
		return err
	}
	if at != nil && len(at.Places) > 0 {
		if err := json.Unmarshal(at.Places, &out.Places); err != nil {
			return err
		}
		out.At = &at.At
	}
	out.Places = slices.DeleteFunc(out.Places, func(p connector.Place) bool { return p.Skipped == connector.LeftOut })
	writeJSON(w, http.StatusOK, out)
	return nil
}

// lookClient waits for an answer from an app's data: a search in a large
// table takes a while.
var lookClient = &http.Client{Timeout: 40 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// queryAppData answers what an app holds right now.
func (s *Server) queryAppData(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	app, err := s.lookable(ctx, r.PathValue("name"), c)
	if err != nil {
		return err
	}
	var look connector.Look
	if err := readJSON(r, &look); err != nil {
		return err
	}
	if look.Place == "" {
		return errorf(http.StatusBadRequest, "It is not said where to look | An app keeps its data in several places. | See which there are first (describeAppData)")
	}
	// What an agent reads for one person is no one else's (E-236).
	if task := taskOf(ctx); c.Role == RoleAgent && !task.Private {
		if err := s.taint(ctx, task.Name); err != nil {
			return err
		}
	}
	res, err := s.postApp(ctx, lookClient, app.Name, cmp.Or(s.Apps, cell.ConnectorURL(app.Name))+cell.ConnectorLookPath, look)
	if err != nil {
		if client.IgnoreNotFound(err) == nil {
			err = errors.New("no context key yet")
		}
		return errorf(http.StatusBadGateway, "%s cannot be looked into right now | The part that reads it does not answer. It starts by itself within a minute or two. | Search what was read before (searchEverything) | raw: %v", titleOf(app), err)
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusUnprocessableEntity:
		return errorf(http.StatusBadRequest, "That is not in %s | %s. | See what there is to look at (describeAppData)", titleOf(app), sentence(string(raw)))
	default:
		return errorf(http.StatusBadGateway, "%s did not give an answer | Its database or its files are busy or away. | Search what was read before (searchEverything) | raw: %s", titleOf(app), strings.TrimSpace(string(raw)))
	}
	var out connector.Looked
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	actionDetail(ctx, fmt.Sprintf("looked into %s of %s: %d found", look.Place, app.Name, out.Total))
	writeJSON(w, http.StatusOK, out)
	return nil
}

// sentence is s as the start of one, without its full stop.
func sentence(s string) string {
	s = strings.TrimRight(strings.TrimSpace(strings.ReplaceAll(s, "|", "/")), ".")
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
