package cell

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
)

// KnowledgeSearch is the ConfigMap in SystemNamespace that says what makes
// the search of the cell's knowledge understand meaning (E-483), in key
// KnowledgeSearchBy: nothing while no one chose, so the platform does,
// SearchOff, SearchInCell, or <provider>/<model> of a provider set. It
// ships without data, so an update keeps what an admin set.
const (
	KnowledgeSearch   = "cell-knowledge-search"
	KnowledgeSearchBy = "by"
	SearchOff         = "off"
	SearchInCell      = "cell"
)

// The embedding model the cell runs for its search (E-482): a Model like any
// other, so the gateway serves it as LocalModelPrefix and its name. MIT,
// pinned to a commit of its maker's repository; 137 MB, 24.9 million active
// parameters, more than 100 languages, the same form for a search and a
// text. Measured with the pinned server: 263 MiB.
const (
	SearchModel       = "bekko-embedding-v1-a25m"
	SearchModelFile   = "https://huggingface.co/hotchpotch/bekko-embedding-v1-a25m-GGUF/resolve/e66a79ccc629ecce20a9c54c55bf3d5a8d7a4b13/bekko-embedding-v1-a25m-Q8_0.gguf"
	SearchModelMemory = "288Mi"
	SearchModelLimit  = "512Mi"
	SearchModelDisk   = "1Gi"
)

// PlatformAccount is the API's own account at the model gateway: what the
// platform itself asks a model, today the vectors of the knowledge.
const PlatformAccount = "cell-api"

// PlatformModelKey is the API's key to the model gateway. The API and the
// operator both hold the platform's secret, so neither has to hand it over.
func PlatformModelKey(secret string) string {
	h := hmac.New(sha256.New, []byte(secret))
	h.Write([]byte("model gateway"))
	return hex.EncodeToString(h.Sum(nil))
}
