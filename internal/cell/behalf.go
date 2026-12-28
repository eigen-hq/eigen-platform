package cell

// Behalf is the ConfigMap in SystemNamespace with what the identity checks the
// platform's word by, when it acts for somebody who is not signed in (E-1211):
// the public half of a key per process of the API. The private halves are in
// those processes' memory and nowhere else.
const Behalf = "cell-behalf"

// BehalfKeysPath is where the API serves them, as a JSON Web Key Set.
const BehalfKeysPath = "/.well-known/jwks.json"

// SignOutsPath is where the identity tells the API that a sign-in ended
// (OpenID Connect Back-Channel Logout, E-1146), and SignOutsURL the way there
// inside the cell.
const (
	SignOutsPath = "/sign-outs"
	SignOutsURL  = "http://cell-api." + SystemNamespace + ".svc.cluster.local:80" + SignOutsPath
)
