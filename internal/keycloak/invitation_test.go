package keycloak

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// One link opens an account at a time: the next invite ends the one before
// at once, a corrected address and a chosen password end it too, and a mail
// that did not go out changes nothing (E-1132).
func TestInvitationLinks(t *testing.T) {
	const id = "0b9c5d1e-0000-4000-8000-000000000001"
	user := map[string]any{"id": id, "username": "lea", "firstName": "Lea", "enabled": true, "email": "lea@example.com", "emailVerified": false}
	password, mailed, mailFails, set := int64(0), "", false, ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path[strings.Index(r.URL.Path, "/realms/")+1:]
		path = path[strings.Index(path[7:], "/")+8:]
		var out any = []any{}
		switch {
		case strings.HasSuffix(r.URL.Path, "/execute-actions-email"):
			if mailFails {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			attrs, _ := user["attributes"].(map[string]any)
			link, _ := attrs[inviteLinkAttr].([]any)
			mailed, _ = link[0].(string)
			return
		case strings.HasSuffix(r.URL.Path, "/reset-password"):
			password++
			var in struct{ Value string }
			_ = json.NewDecoder(r.Body).Decode(&in)
			set = in.Value
			user["requiredActions"] = []string{"UPDATE_PASSWORD"}
			return
		case strings.HasSuffix(r.URL.Path, "/credentials"):
			if password > 0 {
				out = []any{map[string]any{"id": "p", "type": "password", "createdDate": password}}
			}
		case strings.HasSuffix(r.URL.Path, "/users/"+id) && r.Method == http.MethodPut:
			user = map[string]any{}
			_ = json.NewDecoder(r.Body).Decode(&user)
			return
		case strings.HasSuffix(r.URL.Path, "/users/"+id):
			out = user
		case strings.HasSuffix(r.URL.Path, "/users") && r.URL.Query().Get("username") == "lea":
			out = []any{user}
		case strings.HasSuffix(r.URL.Path, "/clients"):
			out = []any{map[string]any{"id": "rm", "clientId": r.URL.Query().Get("clientId")}}
		case path == "":
			out = map[string]any{"passwordPolicy": "length(30)", "smtpServer": map[string]string{"host": "smtp.example.com", "from": "cell@example.com", "port": "465"}}
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, HTTP: srv.Client(), token: "t", expires: time.Now().Add(time.Hour), ConsoleURL: "https://console.cell.test"}
	invite := func() string {
		t.Helper()
		if inv, err := c.InviteUser(t.Context(), "lea", time.Hour, true); err != nil || !inv.Mailed {
			t.Fatalf("%+v %v", inv, err)
		}
		if raw, _ := json.Marshal(user); strings.Contains(string(raw), mailed) {
			t.Errorf("the account keeps the link itself: %s", raw)
		}
		at, shown, _ := strings.Cut(mailed, "#")
		if at != "https://console.cell.test/invite" {
			t.Errorf("the link leads to %s", at)
		}
		return shown
	}
	opens := func(shown string, want error) {
		t.Helper()
		if inv, err := c.Invitation(t.Context(), shown); !errors.Is(err, want) || want == nil && inv.Username != "lea" {
			t.Errorf("%s: %+v %v, want %v", shown, inv, err, want)
		}
	}
	first := invite()
	opens(first, nil)
	opens(first[:len(first)-1], ErrNoInvite)
	opens("../"+first, ErrNoInvite)
	second := invite()
	opens(first, ErrNoInvite)
	opens(second, nil)
	mailFails = true
	if _, err := c.InviteUser(t.Context(), "lea", time.Hour, true); err == nil {
		t.Error("a mail that failed went out")
	}
	mailFails = false
	opens(second, nil)

	user["email"] = "lea.kurz@example.com"
	opens(second, ErrNoInvite)
	user["email"] = "lea@example.com"
	user["enabled"] = false
	opens(second, ErrLocked)
	user["enabled"] = true

	// It works until they chose a password of their own.
	for range 2 {
		if name, once, err := c.OpenInvitation(t.Context(), second); err != nil || name != "lea" || len(once) < 30 {
			t.Fatalf("%s %v", name, err)
		}
		opens(second, nil)
	}
	// What it gave out ends with it: at the next invite, and with a corrected address.
	_, once, _ := c.OpenInvitation(t.Context(), second)
	second = invite()
	if set == once {
		t.Error("the one-time password of the older link still signs in")
	}
	_, once, _ = c.OpenInvitation(t.Context(), second)
	right := "lea@example.org"
	if _, err := c.UpdateUser(t.Context(), "lea", nil, &right); err != nil || set == once {
		t.Errorf("the one-time password mailed to the wrong address still signs in: %v", err)
	}
	second = invite()
	password, user["requiredActions"] = password+1, []string{}
	own := password
	opens(second, ErrInviteUsed)
	third := invite()
	if password != own {
		t.Error("an invite ended the password they chose")
	}
	opens(third, nil)
	// A one-time password handed over ends the link as well.
	if inv, err := c.InviteUser(t.Context(), "lea", time.Hour, false); err != nil || inv.Mailed {
		t.Fatalf("%+v %v", inv, err)
	}
	opens(third, ErrNoInvite)
	if inv, err := c.InviteUser(t.Context(), "lea", -time.Minute, true); err != nil || !inv.Mailed {
		t.Fatalf("%+v %v", inv, err)
	}
	_, shown, _ := strings.Cut(mailed, "#")
	opens(shown, ErrInviteExpired)
}
