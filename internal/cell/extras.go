package cell

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// The extras: services the cell runs only where memory is left for them, so
// a small machine carries the apps first (E-700). Their settings are the
// scanner's: ScanAuto, ScanOn and ScanOff.
const (
	// Extras is the ConfigMap with an admin's settings by extra (ExtraMode
	// says what an empty one means); the API writes it.
	Extras = "cell-extras"
	// ExtrasState is the ConfigMap with how they are (ExtraState by extra as
	// JSON under ScanStateKey); the operator writes it.
	ExtrasState = "cell-extras-status"

	VoiceInput = "voice-input"
	ReadAloud  = "read-aloud"
	// MalwareScan has its own settings and state (E-470); the API lists it
	// with the others.
	MalwareScan = "malware-scan"
)

// ExtraServices are the Deployments of the extras by name, in the order they
// get the room.
var ExtraServices = []struct{ Name, Service string }{
	{VoiceInput, "cell-speech"},
	{ReadAloud, "cell-tts"},
}

// ExtraMode is how an extra runs: as an admin set it, else only once an app
// needs it (E-797).
func ExtraMode(set string, needed bool) string {
	switch {
	case set != "":
		return set
	case needed:
		return ScanAuto
	}
	return ScanOff
}

// ExtraState is an extra as the operator sees it. Its phases are the
// scanner's: off, noRoom, starting and on.
type ExtraState struct {
	Phase string    `json:"phase"`
	Since time.Time `json:"since"`
	// Need and Free are bytes of memory; Machine has the most free.
	Need    int64  `json:"need,omitempty"`
	Free    int64  `json:"free,omitempty"`
	Machine string `json:"machine,omitempty"`
	// Why is why it does not run.
	Why string `json:"why,omitempty"`
}

// ReadExtras reads how the extras are; none before the operator wrote it.
func ReadExtras(ctx context.Context, c client.Reader) (map[string]ExtraState, error) {
	out := map[string]ExtraState{}
	var cm corev1.ConfigMap
	if err := c.Get(ctx, client.ObjectKey{Namespace: SystemNamespace, Name: ExtrasState}, &cm); err != nil {
		return out, client.IgnoreNotFound(err)
	}
	if raw := cm.Data[ScanStateKey]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &out); err != nil {
			return out, fmt.Errorf("ConfigMap %s: %w", ExtrasState, err)
		}
	}
	return out, nil
}
