package api

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Clients outside the cell with a login of their own to an app's database
// (E-370): a BI tool, a laptop, another server. An admin adds one and sees
// its password once; the API writes the password into the credentials
// namespace, which it never reads, and the operator makes the login. A
// personal app's owner opens its database to their own devices in the
// mesh, without anyone's approval (E-430).

var dbClientName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,29}$`)

type dbClientView struct {
	App string `json:"app"`
	// Engine of the database: postgres, mariadb or mysql.
	Engine   string    `json:"engine"`
	Name     string    `json:"name"`
	User     string    `json:"user"`
	Database string    `json:"database"`
	Write    bool      `json:"write"`
	Public   bool      `json:"public"`
	Created  time.Time `json:"created"`
	By       string    `json:"by"`
	// Owner of a personal app: only their devices reach its database.
	Owner string `json:"owner,omitempty"`
	// Where clients connect, once the operator opened the database.
	Outside *cellv1.OutsideStatus `json:"outside,omitempty"`
}

type dbClientMade struct {
	dbClientView
	Password string `json:"password"`
}

func (s *Server) dbClients(ctx context.Context) (map[string]string, error) {
	var cm corev1.ConfigMap
	err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.DatabaseClients}, &cm)
	return cm.Data, client.IgnoreNotFound(err)
}

func dbClientOf(app *cellv1.App, name string, c cell.DatabaseClient) dbClientView {
	engine := ""
	if db := app.Spec.Needs.Database; db != nil {
		engine = db.Engine
	}
	return dbClientView{App: app.Name, Engine: engine, Name: name, User: cell.DatabaseClientUser(name), Database: strings.ReplaceAll(app.Name, "-", "_"),
		Write: c.Write, Public: c.Public, Created: c.Created, By: c.By, Owner: app.Spec.Owner, Outside: app.Status.Outside}
}

func (s *Server) listDBClients(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	data, err := s.dbClients(r.Context())
	if err != nil {
		return err
	}
	var apps cellv1.AppList
	if err := s.Kube.List(r.Context(), &apps); err != nil {
		return err
	}
	out := []dbClientView{}
	for i := range apps.Items {
		a := &apps.Items[i]
		clients := cell.DatabaseClientsOf(data, a.Name)
		for _, name := range slices.Sorted(maps.Keys(clients)) {
			out = append(out, dbClientOf(a, name, clients[name]))
		}
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) addDBClient(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		Name   string `json:"name"`
		Write  bool   `json:"write"`
		Public bool   `json:"public"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if !dbClientName.MatchString(req.Name) {
		return errorf(http.StatusBadRequest, "name %q: lowercase letters, digits and dashes, starting with a letter, at most 30", req.Name)
	}
	app, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	switch db := app.Spec.Needs.Database; {
	case app.Spec.CopyOf != nil:
		return errorf(http.StatusBadRequest, "%s is a copy: its database stays inside the cell, so the original's data never changes through it", app.Name)
	case db == nil:
		return errorf(http.StatusBadRequest, "%s has no database", app.Name)
	case app.Spec.Owner != "" && app.Spec.Owner != c.Username:
		return errorf(http.StatusForbidden, "%s is %s's personal app: only its owner opens its database", app.Name, app.Spec.Owner)
	case app.Spec.Owner != "" && req.Public:
		return errorf(http.StatusBadRequest, "a personal app's database opens only to its owner's devices in the cell's network, not to the internet: make it a company app for that")
	case db.Engine == "mysql" && len(cell.DatabaseClientUser(req.Name)) > 32:
		// Its login outside_<name> must fit; MariaDB and Postgres take more.
		return errorf(http.StatusBadRequest, "MySQL takes logins of at most 32 characters, outside_ and the client's name: give the client a name of at most 24 characters")
	}
	data, err := s.dbClients(r.Context())
	if err != nil {
		return err
	}
	key := cell.DatabaseClientKey(app.Name, req.Name)
	if _, ok := data[key]; ok {
		return errorf(http.StatusConflict, "%s has a client %q: remove it first to make a new one", app.Name, req.Name)
	}
	password := rand.Text()
	// The password first: the operator acts on the client list.
	if err := s.patchDBPassword(r.Context(), key, password); err != nil {
		return err
	}
	dc := cell.DatabaseClient{Write: req.Write, Public: req.Public, Created: s.now().UTC().Truncate(time.Second), By: c.Username}
	v, err := json.Marshal(dc)
	if err != nil {
		return err
	}
	if err := s.patchDBClients(r.Context(), key, string(v)); err != nil {
		return err
	}
	affects(r.Context(), "database-client/"+key)
	actionDetail(r.Context(), fmt.Sprintf("write %t, public %t", req.Write, req.Public))
	writeJSON(w, http.StatusCreated, dbClientMade{dbClientView: dbClientOf(app, req.Name, dc), Password: password})
	return nil
}

func (s *Server) removeDBClient(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	key := cell.DatabaseClientKey(r.PathValue("name"), r.PathValue("client"))
	data, err := s.dbClients(r.Context())
	if err != nil {
		return err
	}
	if _, ok := data[key]; !ok {
		return errorf(http.StatusNotFound, "no client %q of %s", r.PathValue("client"), r.PathValue("name"))
	}
	// A merge patch removes a key with null; the login goes first.
	if err := s.patchDBClients(r.Context(), key, nil); err != nil {
		return err
	}
	if err := s.patchDBPassword(r.Context(), key, nil); err != nil {
		return err
	}
	affects(r.Context(), "database-client/"+key)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) patchDBClients(ctx context.Context, key string, value any) error {
	patch, err := json.Marshal(map[string]any{"data": map[string]any{key: value}})
	if err != nil {
		return err
	}
	cm := &corev1.ConfigMap{}
	cm.Namespace, cm.Name = cell.SystemNamespace, cell.DatabaseClients
	return s.Kube.Patch(ctx, cm, client.RawPatch(types.MergePatchType, patch))
}

// patchDBPassword sets (value a string) or removes (nil) a client's
// password; the API writes the Secret and never reads it.
func (s *Server) patchDBPassword(ctx context.Context, key string, value any) error {
	data := map[string]any{key: value}
	if v, ok := value.(string); ok {
		data[key] = []byte(v) // base64 in JSON, as Secret data is
	}
	patch, err := json.Marshal(map[string]any{"data": data})
	if err != nil {
		return err
	}
	store := &corev1.Secret{}
	store.Namespace, store.Name = cell.CredentialsNamespace, cell.DatabaseClients
	err = s.Kube.Patch(ctx, store, client.RawPatch(types.MergePatchType, patch))
	if apierrors.IsNotFound(err) && value != nil {
		store.Data = map[string][]byte{key: []byte(value.(string))}
		if err = s.Kube.Create(ctx, store); apierrors.IsAlreadyExists(err) {
			err = s.Kube.Patch(ctx, store, client.RawPatch(types.MergePatchType, patch))
		}
	}
	if apierrors.IsNotFound(err) {
		return nil // nothing to remove
	}
	return err
}

// engineName is how people know a database engine.
func engineName(engine string) string {
	return map[string]string{"postgres": "PostgreSQL", "mariadb": "MariaDB", "mysql": "MySQL"}[engine]
}
