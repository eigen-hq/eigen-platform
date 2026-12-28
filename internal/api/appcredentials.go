package api

import (
	"net/http"
	"slices"
	"sort"
	"strings"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

type appCredentialsRequest struct {
	Values map[string]string `json:"values"`
}

// setAppCredentials takes values for the credentials a running app reads
// (E-444), from its page: an optional key it went without, or a new value
// for any of them. An empty value takes an optional one away. Write-only as
// on a deploy (E-199); the app restarts with them at its next reconcile.
func (s *Server) setAppCredentials(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req appCredentialsRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	app, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	switch {
	case app.DeletionTimestamp != nil:
		// Its store goes with it, not to a later app of the name.
		return errorf(http.StatusConflict, "%s is just being removed | It cannot be changed any more. | If that was a mistake, restore it from its backup afterwards (listBackups)", app.Name)
	case app.Spec.CopyOf != nil:
		return errorf(http.StatusConflict, "This is only a copy | %s has the keys of %s from the day of its backup. | Enter new ones at the original.", app.Name, app.Spec.CopyOf.App)
	case app.Spec.Owner != "" && c.Username != app.Spec.Owner:
		return errorf(http.StatusForbidden, "This is someone's own app | %s belongs to %s, and only they enter its keys. | Ask them.", app.Name, app.Spec.Owner)
	case len(req.Values) == 0:
		return errorf(http.StatusBadRequest, "Nothing is entered yet | All fields are empty. | Fill in one, then save.")
	}
	data := map[string][]byte{}
	names := make([]string, 0, len(req.Values))
	for name, v := range req.Values {
		at := slices.IndexFunc(app.Spec.Needs.Credentials, func(c cellv1.Credential) bool { return c.Name == name })
		switch {
		case at < 0:
			return errorf(http.StatusBadRequest, "The app does not use this key any more | It changed since you opened the page. | Load the page again. | raw: %s, %q", app.Name, name)
		case v == "" && !app.Spec.Needs.Credentials[at].Optional:
			return errorf(http.StatusBadRequest, "This key is needed | %[2]s does not work without %[1]s. | Enter a new one instead. | raw: 1 to %[3]d bytes", name, app.Name, maxCredential)
		case len(v) > maxCredential:
			return errorf(http.StatusBadRequest, "The value for %s is empty or too long | It takes %d characters at most. | Enter it as you got it.", name, maxCredential)
		case v == "":
			data[name] = nil
		default:
			data[name] = []byte(v)
		}
		names = append(names, name)
	}
	if err := s.storeCredentials(r.Context(), app.Name, app.Spec.Owner, data); err != nil {
		return err
	}
	sort.Strings(names)
	actionDetail(r.Context(), strings.Join(names, ", "))
	w.WriteHeader(http.StatusNoContent)
	return nil
}
