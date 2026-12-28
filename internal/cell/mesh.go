package cell

import "time"

// MeshUse is the ConfigMap in SystemNamespace that says when a device last
// asked to come into the people's network (E-1468); MeshWanted is the time.
// The API writes it, and the operator starts the network for it.
const (
	MeshUse    = "cell-mesh-use"
	MeshWanted = "wantedAt"
)

// MeshWish is how long the network runs for a device that asked and has not
// joined: signing in takes a person a moment, looking for the password longer.
const MeshWish = 2 * time.Hour
