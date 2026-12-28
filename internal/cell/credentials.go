package cell

import (
	"crypto/sha256"
	"encoding/hex"
)

const (
	// CredentialsNamespace holds what people enter for their apps (E-199):
	// the API writes there and never reads, the operator reads and copies
	// into the app's namespace.
	CredentialsNamespace = "cell-credentials"
	// AppCredentialsSecret is the copy in the app's namespace; the cell-
	// prefix keeps it apart from a Secret of the app's own.
	AppCredentialsSecret = "cell-credentials"
	// AppAdminKeySecret holds the key the platform made for an app's own
	// admin account (E-596), key AppAdminKey: the operator writes it once,
	// the API reads it.
	AppAdminKeySecret = "cell-admin-key"
	AppAdminKey       = "key"
	// AssistantKeySecret holds the key a person's assistant takes what they
	// say with (E-1603), key AssistantKey: a copy of the key the cell made for
	// its API, under a name only assistants have, for the platform's API.
	AssistantKeySecret = "cell-assistant-key"
	AssistantKey       = "key"
	// MyTools starts the names of the sixteen Secrets with people's access to
	// their own tools outside the cell (E-1602); ToolLogins is the one with
	// the company's registrations at the makers that want one.
	MyTools    = "cell-my-tools"
	ToolLogins = "cell-tool-logins"
)

// CredentialStore names the Secret that holds app's credentials for owner
// ("" for a company app): an app of the same name for someone else never
// finds them.
func CredentialStore(app, owner string) string {
	h := sha256.Sum256([]byte(owner))
	return app + "." + hex.EncodeToString(h[:])[:12]
}
