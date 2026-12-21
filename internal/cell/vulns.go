package cell

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/vulns"
)

// Where the scan for known vulnerabilities keeps what it knows, in the
// cell's registry (E-606): the copy of the database, the SBOM of each image
// (made once, with its package list, E-463) and the report of each image's
// last scan, all by the image's digest.
const (
	VulnDB          = "sources/cell-vulndb"
	VulnDBType      = "application/vnd.cell.vulndb.v1"
	SBOMs           = "sources/cell-sboms"
	SBOMType        = "application/vnd.cell.sbom.v1"
	VulnReports     = "sources/cell-vulns"
	VulnReportType  = "application/vnd.cell.vulns.v1"
	VulnStatus      = "cell-vulns"
	VulnStatusKey   = "status.json"
	VulnDBSource    = "ghcr.io/aquasecurity/trivy-db:2"
	VulnDBLayerType = "application/vnd.aquasec.trivy.db.layer.v1.tar+gzip"
)

// VulnState is how current the cell's vulnerability database is.
type VulnState struct {
	// Database is when the copy in the cell was built upstream, zero
	// without one.
	Database time.Time `json:"database,omitzero"`
	// Error is why the last refresh failed, since the last that worked.
	Error string `json:"error,omitempty"`
	// Tried is when a refresh last started.
	Tried time.Time `json:"tried,omitzero"`
	// Scanned is when the last scan of the apps' images ended.
	Scanned time.Time `json:"scanned,omitzero"`
	// ScanError is why the last scan failed, since the last that worked.
	ScanError string `json:"scanError,omitempty"`
}

// Stale is whether the database is missing or older than it may be.
func (s VulnState) Stale(now time.Time) bool { return now.Sub(s.Database) > vulns.StaleAfter }

// ReadVulnState reads the state; a zero one while nothing ran yet.
func ReadVulnState(ctx context.Context, c client.Reader) (VulnState, error) {
	var st VulnState
	var cm corev1.ConfigMap
	if err := c.Get(ctx, client.ObjectKey{Namespace: SystemNamespace, Name: VulnStatus}, &cm); err != nil {
		return st, client.IgnoreNotFound(err)
	}
	if raw := cm.Data[VulnStatusKey]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &st); err != nil {
			return st, fmt.Errorf("ConfigMap %s: %w", VulnStatus, err)
		}
	}
	return st, nil
}
