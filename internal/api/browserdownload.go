package api

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// A browser saves a file of many gigabytes only when it fetches the file
// itself, and then it cannot send the bearer token along. So the person's
// console asks first, signed in, and gets a pass (E-843): a cookie no script
// reads, for this one export, this person, one download and one minute. The
// address carries nothing, so a copied link opens for nobody.
const (
	exportDownload = "/v0/exports/{folder}/download"
	// passCookie holds the pass in the browser; passState names it in the
	// state every API pod shares, by its digest.
	passCookie = "cell-download"
	passState  = "download/"
	passFor    = time.Minute
)

// pass is who may fetch one export, once.
type pass struct {
	Folder   string    `json:"folder"`
	ID       string    `json:"id"`
	Username string    `json:"username"`
	Role     string    `json:"role"`
	Support  string    `json:"support,omitempty"`
	Until    time.Time `json:"until"`
}

func passName(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return passState + hex.EncodeToString(sum[:])
}

// startExportDownload lets the caller's browser fetch the export itself. It
// refuses what the download would, so the page can say why.
func (s *Server) startExportDownload(w http.ResponseWriter, r *http.Request, c *Caller) error {
	folder := r.PathValue("folder")
	if _, err := s.finishedExport(r.Context(), folder); err != nil {
		return err
	}
	raw, err := json.Marshal(pass{Folder: folder, ID: c.ID, Username: c.Username, Role: c.Role, Support: c.Support, Until: s.now().Add(passFor)})
	if err != nil {
		return err
	}
	secret := randomToken(40)
	if err := s.shared().PutState(r.Context(), passName(secret), raw); err != nil {
		return dbDown(err)
	}
	http.SetCookie(w, passOf(folder, secret, int(passFor.Seconds())))
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// passOf is the cookie of a pass; the browser sends it to this export's
// download only, and never from another site.
func passOf(folder, secret string, seconds int) *http.Cookie {
	return &http.Cookie{Name: passCookie, Value: secret, Path: "/v0/exports/" + folder + "/download", MaxAge: seconds,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode}
}

// byPass is who a download without a token is for, by the pass its browser
// holds; nil without a good one. A pass opens once.
func (s *Server) byPass(w http.ResponseWriter, r *http.Request, rt route) (*Caller, error) {
	if rt.method != http.MethodGet || rt.path != exportDownload || r.Method != http.MethodGet || r.Header.Get("Authorization") != "" {
		return nil, nil
	}
	folder := r.PathValue("folder")
	held, err := r.Cookie(passCookie)
	if err != nil || !cell.ValidExportFolder(folder) {
		return nil, nil
	}
	raw, err := s.shared().TakeState(r.Context(), passName(held.Value))
	if err != nil {
		return nil, dbDown(err)
	}
	http.SetCookie(w, passOf(folder, "", -1))
	var p pass
	if len(raw) == 0 {
		return nil, nil
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	if p.Folder != folder || !s.now().Before(p.Until) {
		return nil, nil
	}
	return &Caller{ID: p.ID, Username: p.Username, Role: p.Role, Support: p.Support}, nil
}
