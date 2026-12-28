package cell

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
)

// Behalf is the ConfigMap in SystemNamespace with what the identity checks the
// platform's word by, when it acts for somebody who is not signed in (E-1211):
// the public half of a key per process of the API. The private halves are in
// those processes' memory and nowhere else.
const Behalf = "cell-behalf"

// BehalfKeysPath is where the API serves them, as a JSON Web Key Set.
const BehalfKeysPath = "/.well-known/jwks.json"

// SignOutsPath is where the identity tells the API that a sign-in ended
// (OpenID Connect Back-Channel Logout, E-1146).
const SignOutsPath = "/sign-outs"

// SignOutsKey is what the identity shows there, so that nobody else is heard:
// it follows from the platform's secret.
func SignOutsKey(secret string) string {
	h := hmac.New(sha256.New, []byte(secret))
	h.Write([]byte("sign-outs"))
	return hex.EncodeToString(h.Sum(nil))
}

// SignOutsURL is the way there inside the cell, with that key.
func SignOutsURL(secret string) string {
	return "http://cell-api." + SystemNamespace + ".svc.cluster.local:80" + SignOutsPath + "?key=" + SignOutsKey(secret)
}
