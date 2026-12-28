package cell

// WebAccess is the ConfigMap in SystemNamespace that says whether the
// cell's agents and people's assistants may search and read the web (E-359):
// key "enabled", on unless it is "false" (E-1614), and "since", when that was set (E-943). It ships without data, so an update keeps what an admin set;
// the API writes it, the operator runs the search engine while it is on.
const WebAccess = "cell-web"

// Search is the name of the cell's own search engine (SearXNG): its
// Deployment, Service and settings in SystemNamespace (E-359).
const Search = "cell-search"

// WebOn says whether the data of ConfigMap WebAccess leaves web access on.
func WebOn(data map[string]string) bool { return data["enabled"] != "false" }

// OwnAppsPolicy is the ConfigMap in SystemNamespace that says who may start
// own apps (E-191, E-500): key "who", "admins" or absent for everyone, once
// the cell has a second domain for them (E-1670).
// It ships without data, so an update keeps what an admin set.
const OwnAppsPolicy = "cell-own-apps"
