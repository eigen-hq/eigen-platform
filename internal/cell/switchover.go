package cell

// Switchover is the ConfigMap and the Secret in SystemNamespace of a move
// from Microsoft or Google (E-960). The ConfigMap tells the operator what
// the copying needs; the Secret holds the cell's access at the old provider,
// the mover's own key and the first passwords of the accounts it made. Both
// ship empty, the API fills them, and they are empty again after the move.
const Switchover = "cell-switchover"

// Keys of ConfigMap Switchover: SwitchoverRuns is the id of the move while
// the mover is needed, SwitchoverRoom the bytes of mail that come over.
const (
	SwitchoverRuns = "run"
	SwitchoverRoom = "mail"
)

// Mover is the Deployment that copies, and its volume.
const Mover = "cell-mover"
