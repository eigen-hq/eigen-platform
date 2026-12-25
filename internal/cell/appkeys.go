package cell

// AppKeys is the Secret (in the system namespace) that holds people's keys for
// apps whose API takes only keys it makes itself (E-535), one entry per app
// and account: AppKeyName.
const AppKeys = "cell-app-keys"

// AppKeyName names the entry of the account id for app.
func AppKeyName(app, id string) string { return app + "." + id }

// AppKey is a person's key for an app.
type AppKey struct {
	// Scheme is how the app takes it: Bearer, token, Token or Basic.
	Scheme string `json:"scheme"`
	Key    string `json:"key"`
	At     string `json:"at"`
	// For is set on a key the app makes for the person when the platform
	// first needs one (E-1196), not on one they gave: the API asks with it,
	// the operator has the app make the key and writes it beside.
	For *AppKeyFor `json:"for,omitempty"`
	// Problem is why there is no key.
	Problem string `json:"problem,omitempty"`
	// Unknown: the app has not seen the person yet.
	Unknown bool `json:"unknown,omitempty"`
}

// AppKeyFor is whom a key is made for, as the app knows them from their
// sign-in.
type AppKeyFor struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Name     string `json:"name"`
}
