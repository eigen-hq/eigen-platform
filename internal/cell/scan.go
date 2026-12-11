package cell

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// The malware scanner for files and mail (E-470): one clamd for the cell
// behind a front that only scans.
const (
	// Scan names the scanner's Deployment, Service, ConfigMap (its setting),
	// Secret (its key to the platform API, "key") and pods.
	Scan = "cell-scan"
	// ScanKey is the key of the setting in the ConfigMap, ScanAuto when
	// empty.
	ScanKey = "mode"
	// ScanState is the ConfigMap with how the scanner is (ScanState as
	// JSON under ScanStateKey); the operator writes it.
	ScanStateMap = "cell-scan-status"
	ScanStateKey = "status.json"

	// The ports of the scanner.
	ScanICAP   = 1344
	ScanClamd  = 3310
	ScanMilter = 8894
	ScanHTTP   = 8080

	// ScanMaxFile is how much of a file the scanner looks at: the first
	// 100 MiB, which is also the largest mail the mail server takes.
	ScanMaxFile = 100 << 20
	// ScanKeep is the largest content the quarantine keeps a copy of.
	ScanKeep = 50 << 20
	// ScanOld is when signatures are too old to trust: they come out daily.
	ScanOld = 4 * 24 * time.Hour
)

// The settings of the scanner.
const (
	// ScanAuto starts it once an app or the mail server uses it and a
	// machine has the room.
	ScanAuto = "auto"
	// ScanOn starts it without asking for the room.
	ScanOn = "on"
	// ScanOff keeps it off: files and mail pass unchecked.
	ScanOff = "off"
)

// What was checked.
const (
	ScanFile = "file"
	ScanMail = "mail"
)

// ScannedFile is a file malware was found in.
type ScannedFile struct {
	// Name is empty when the client gave none, and for the text of a mail.
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
	// Threat is the malware as ClamAV names it.
	Threat string `json:"threat"`
}

// ScanFind is what the scanner tells the platform API about a find.
type ScanFind struct {
	Kind string `json:"kind"`
	// Source is the address of the pod that asked.
	Source string `json:"source"`
	// Path is the file as the app named it, User whom it named with it.
	Path string `json:"path,omitempty"`
	User string `json:"user,omitempty"`
	// From, To and Subject are a mail's; Sent: someone of the cell sent it,
	// who was told, so nobody waits for it.
	From    string   `json:"from,omitempty"`
	To      []string `json:"to,omitempty"`
	Subject string   `json:"subject,omitempty"`
	Sent    bool     `json:"sent,omitempty"`

	Size   int64         `json:"size"`
	Files  []ScannedFile `json:"files"`
	Engine string        `json:"engine,omitempty"`
}

// ScanStatus is what the scanner says about itself.
type ScanStatus struct {
	// Down is why it does not check anything right now.
	Down   string `json:"down,omitempty"`
	Engine string `json:"engine,omitempty"`
	// Signatures is their version, SignaturesAt when they were made.
	Signatures   string    `json:"signatures,omitempty"`
	SignaturesAt time.Time `json:"signaturesAt,omitzero"`
	// Error is why the last update of them failed.
	Error string `json:"error,omitempty"`
}

// The phases of the scanner.
const (
	// ScanPhaseOff: an admin switched it off.
	ScanPhaseOff = "off"
	// ScanPhaseIdle: nothing uses it, so it does not run.
	ScanPhaseIdle = "idle"
	// ScanPhaseNoRoom: no machine has the memory it needs.
	ScanPhaseNoRoom = "noRoom"
	// ScanPhaseStarting: it starts for the first time; nothing waits for it.
	ScanPhaseStarting = "starting"
	ScanPhaseOn       = "on"
	// ScanPhaseDown: it ran and does not answer; uploads and mail wait.
	ScanPhaseDown = "down"
)

// ScanState is the scanner as the operator sees it.
type ScanState struct {
	Phase string `json:"phase"`
	// Since is when the phase began.
	Since time.Time `json:"since"`
	// Armed: apps and mail are pointed at the scanner, so while it does
	// not answer, nothing passes unchecked.
	Armed bool `json:"armed,omitempty"`
	// Apps are the apps whose files it checks, Mail is whether it checks
	// the cell's mail.
	Apps []string `json:"apps,omitempty"`
	Mail bool     `json:"mail,omitempty"`
	// Need and Free are bytes of memory, when there is no room; Machine is
	// the one with the most.
	Need    int64  `json:"need,omitempty"`
	Free    int64  `json:"free,omitempty"`
	Machine string `json:"machine,omitempty"`
	// Why is why it does not start or answer.
	Why string `json:"why,omitempty"`
	ScanStatus
}

// Old is whether the scanner's signatures are too old to trust.
func (s ScanState) Old(now time.Time) bool {
	return !s.SignaturesAt.IsZero() && now.Sub(s.SignaturesAt) > ScanOld
}

// ReadScanState reads the scanner's state; a zero one before the operator
// wrote it.
func ReadScanState(ctx context.Context, c client.Reader) (ScanState, error) {
	var st ScanState
	var cm corev1.ConfigMap
	if err := c.Get(ctx, client.ObjectKey{Namespace: SystemNamespace, Name: ScanStateMap}, &cm); err != nil {
		return st, client.IgnoreNotFound(err)
	}
	if raw := cm.Data[ScanStateKey]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &st); err != nil {
			return st, fmt.Errorf("ConfigMap %s: %w", ScanStateMap, err)
		}
	}
	return st, nil
}
