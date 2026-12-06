package cell

import (
	"encoding/json"
	"strings"
	"time"
)

const (
	// DatabaseClients is the ConfigMap in the system namespace with the
	// clients outside the cell that log in to an app's database (E-370),
	// and the Secret of the same name in CredentialsNamespace with their
	// passwords; both keyed <app>.<client>.
	DatabaseClients = "cell-database-clients"
	// MeshHost is the name the mesh's devices reach the cell's router at
	// (its hostname and the mesh's DNS domain, deploy/base/mesh.yaml).
	MeshHost = "cell.mesh.internal"
)

// DatabaseClient is one client outside the cell with a login of its own
// to an app's database.
type DatabaseClient struct {
	// Write lets it change data; without, it reads only.
	Write bool `json:"write,omitempty"`
	// Public: it connects from the internet, so the database answers on
	// the cell's address too; else only devices in the mesh reach it.
	Public  bool      `json:"public,omitempty"`
	Created time.Time `json:"created"`
	By      string    `json:"by"`
}

// DatabaseClientKey is the key of an app's client in DatabaseClients.
func DatabaseClientKey(app, client string) string { return app + "." + client }

// DatabaseClientUser is the client's login: the outside_ prefix keeps it
// apart from the app's own roles, and pg_hba refuses it without TLS.
func DatabaseClientUser(client string) string {
	return "outside_" + strings.ReplaceAll(client, "-", "_")
}

// DatabaseClientsOf are the clients of app in data (ConfigMap
// DatabaseClients), by name; a value that does not read is left out.
func DatabaseClientsOf(data map[string]string, app string) map[string]DatabaseClient {
	out := map[string]DatabaseClient{}
	for k, v := range data {
		name, ok := strings.CutPrefix(k, app+".")
		if !ok || strings.Contains(name, ".") {
			continue
		}
		var c DatabaseClient
		if json.Unmarshal([]byte(v), &c) == nil {
			out[name] = c
		}
	}
	return out
}
