package cell

// CellEnd is the ConfigMap in the system namespace with an admin's order to
// end the cell (E-1430). The API writes mode, by and at; the operator notes in
// due when it handed the order to the server (LabelEnd starts the cell-end pod
// there), and cell-remove takes mode and due out again before anything stops.
// What it could not do is in failed, one of the End… reasons, and raw.
const CellEnd = "cell-end"

// EndBack is the key of CellEnd in which the installer says when it brought a
// stopped cell back: whoever does that during a move stays (E-1905).
const EndBack = "back"

// LabelEnd is on the server while its cell-end pod carries out the order.
const LabelEnd = "node-restriction.kubernetes.io/cell-end"

// What cell-remove does with an order: its options without the dashes.
const (
	EndKeepData     = "keep-data"
	EndPurge        = "purge"
	EndPurgeBackups = "purge-backups"
)

// Why cell-remove left the cell as it was (deploy/remove.sh, REMOVE_CODE).
const (
	EndBusy      = "busy"      // an installation or update runs
	EndStuck     = "stuck"     // what writes backups did not stop
	EndElsewhere = "elsewhere" // the cell runs on another server, with these backups
	EndStorage   = "storage"   // the storage did not delete everything
)
