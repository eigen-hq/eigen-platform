package cell

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// How a copied source went onto its project's version (E-497): the build
// Jobs store it in the cell's registry under the deploy's name, the operator
// reads it into the deploy's status.
const (
	FitReports    = "sources/cell-fits"
	FitReportType = "application/vnd.cell.fit.v1"
)

// GitAccess is the Secret in the build namespace with how the cell signs in
// at private repositories (E-499): the API writes and reads it, the fetch
// Jobs get the keys of their own repositories alone.
const GitAccess = "cell-git-access"

// Keys of GitAccess for one repository, after its GitRepo name: a user and
// token for https, or a key of the cell's own and the host's keys for ssh.
const (
	GitUser  = ".user"
	GitToken = ".token"
	GitKey   = ".key"
	GitHosts = ".hosts"
)

// GitRepo names the repository at url in GitAccess: the same with and
// without .git and a slash at its end.
func GitRepo(url string) string {
	url = strings.TrimSuffix(strings.TrimSuffix(strings.ToLower(url), "/"), ".git")
	h := sha256.Sum256([]byte(url))
	return hex.EncodeToString(h[:])[:16]
}
