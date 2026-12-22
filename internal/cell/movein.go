package cell

import (
	"fmt"
	"slices"
	"strings"
)

// AskedMoveConfig is the ConfigMap in SystemNamespace with the move an
// installation asks for (E-650): the new cell brings a cell's export in by
// itself. The installer writes export and asked, the API the rest.
const AskedMoveConfig = "cell-move-in"

// NewestExport names, instead of a folder, the newest complete export of
// the cell of the same domain.
const NewestExport = "newest"

// AskedMove is the move an installation asked for, and how far it is.
type AskedMove struct {
	// Export is an export's folder or NewestExport.
	Export string
	// Asked is the installer's request as it wrote it; Started the last one
	// whose move began, People the last one whose people are here: from then
	// on the first person can be invited to the account they had.
	Asked, Started, People string
	// Folder is the export it brings in.
	Folder string
	// Invited are the people who got their invite, by username.
	Invited []string
	// Done: the move ended and the invites are out.
	Done bool
	// Error is why the last try to begin failed.
	Error string
}

// ReadAskedMove reads AskedMoveConfig's data.
func ReadAskedMove(data map[string]string) (AskedMove, error) {
	m := AskedMove{Export: data["export"], Asked: data["asked"], Started: data["started"], People: data["people"], Folder: data["folder"],
		Invited: strings.Fields(data["invited"]), Done: data["done"] == "true", Error: data["error"]}
	if !ValidExportFolder(m.Export) || m.Folder != "" && !ValidExportFolder(m.Folder) {
		return AskedMove{}, fmt.Errorf("configmap %s: export names an export's folder, or %s", AskedMoveConfig, NewestExport)
	}
	return m, nil
}

// Status is what the API writes of m.
func (m AskedMove) Status() map[string]string {
	return map[string]string{"started": m.Started, "people": m.People, "folder": m.Folder, "invited": strings.Join(m.Invited, " "),
		"done": fmt.Sprint(m.Done), "error": m.Error}
}

// Has tells whether username got their invite.
func (m AskedMove) Has(username string) bool { return slices.Contains(m.Invited, username) }
