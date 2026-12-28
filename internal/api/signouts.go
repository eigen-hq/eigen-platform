package api

import (
	"crypto/hmac"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
)

// sessionID is a session's id as the identity writes it.
var sessionID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)

// hearSignOut takes the identity's word that a sign-in ended, however it did
// (E-1146): on the console, on the start page, in an app or by an admin. A
// token of it that some tab still holds counts no more, on no API pod. Only the
// identity knows the key; the token's signature is not checked beside it, for
// all the word brings about is that the identity is asked again.
func (s *Server) hearSignOut(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	if s.SignOutsKey == "" || !hmac.Equal([]byte(r.URL.Query().Get("key")), []byte(s.SignOutsKey)) {
		return errorf(http.StatusForbidden, "Only the cell's own sign-in reports here | It says when somebody signed out. | Sign out on the console or on your start page instead.")
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	var said struct {
		Session string `json:"sid"`
	}
	if parts := strings.Split(r.PostFormValue("logout_token"), "."); len(parts) == 3 {
		if b, err := base64.RawURLEncoding.DecodeString(parts[1]); err == nil {
			_ = json.Unmarshal(b, &said)
		}
	}
	if !sessionID.MatchString(said.Session) {
		return errorf(http.StatusBadRequest, "This names no sign-in | The word that somebody signed out says of which sign-in. | Send it with a logout token that names the session. | raw: no logout_token with a sid")
	}
	if s.SignInEnded != nil {
		s.SignInEnded(said.Session) // here at once, whatever becomes of the word
	}
	s.tellPods(r.Context(), toldSignOut+" "+said.Session)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	return nil
}
