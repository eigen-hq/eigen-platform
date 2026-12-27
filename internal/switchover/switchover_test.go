package switchover

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/movefake"
)

// at is a client that reaches p whatever host it asks.
func at(p *movefake.Provider) *Client {
	return &Client{HTTP: &http.Client{Transport: direct{p}}, Pause: func(context.Context, time.Duration) error { return nil }}
}

type direct struct{ h http.Handler }

func (d direct) RoundTrip(r *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	r.Host = r.URL.Host
	d.h.ServeHTTP(w, r)
	resp := w.Result()
	resp.Request = r
	return resp, nil
}

func byAddress(t *testing.T, d *Directory, a string) Account {
	t.Helper()
	i := slices.IndexFunc(d.Accounts, func(x Account) bool { return x.Address == a })
	if i < 0 {
		t.Fatalf("no %s in %+v", a, d.Accounts)
	}
	return d.Accounts[i]
}

func TestMicrosoft(t *testing.T) {
	ctx := t.Context()
	p := movefake.New(movefake.Sample("nordlicht.example", 12))
	p.SlowDown = 7
	c := at(p)
	code, err := c.MicrosoftCode(ctx)
	if err != nil || code.Code == "" || !strings.HasPrefix(code.URL, "https://") {
		t.Fatal(code, err)
	}
	if _, err := c.MicrosoftSignedIn(ctx, code.Device); KindOf(err) != Pending {
		t.Fatal("before the admin confirmed:", err)
	}
	p.Approve()
	admin, err := c.MicrosoftSignedIn(ctx, code.Device)
	if err != nil {
		t.Fatal(err)
	}
	a, err := c.MicrosoftRegister(ctx, admin, "Move to Eigen")
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Apps(); !slices.Equal(got, []string{"Move to Eigen"}) {
		t.Fatal(got)
	}
	before := len(p.Writes())
	d, err := c.Look(ctx, a)
	if err != nil {
		t.Fatal(err)
	}
	look(t, d, p)
	if x := byAddress(t, d, "info@nordlicht.example"); x.Kind != Shared || x.Mails == 0 || x.Locked {
		t.Errorf("the shared mailbox: %+v", x)
	}
	if w := p.Writes(); len(w) != before {
		t.Error("looking wrote:", w[before:])
	}
	if err := c.Leave(ctx, a, true); err != nil || len(p.Apps()) != 0 {
		t.Error("the registration stays:", err, p.Apps())
	}
	// The admin tidied up there and removed it by hand: that is no fresh one, so nobody waits for it.
	c.Pause = func(context.Context, time.Duration) error { t.Error("waits for what is gone"); return nil }
	if err := c.Leave(ctx, a, true); err != nil {
		t.Error("the registration is gone:", err)
	}
	if u := p.Unknown(); len(u) != 0 {
		t.Error("the fake does not know:", u)
	}
}

// Where nobody may sign in with a code, the browser's address brings it.
func TestMicrosoftLink(t *testing.T) {
	c := at(movefake.New(movefake.Sample("nordlicht.example", 1)))
	link, verifier := MicrosoftLink()
	if !strings.Contains(link, "code_challenge=") {
		t.Error(link)
	}
	if _, err := c.MicrosoftCameBack(t.Context(), "http://localhost/", verifier); KindOf(err) != Expired {
		t.Error(err)
	}
	if _, err := c.MicrosoftCameBack(t.Context(), "http://localhost/?error=access_denied&error_description=no", verifier); KindOf(err) != Declined {
		t.Error(err)
	}
	if tok, err := c.MicrosoftCameBack(t.Context(), " http://localhost/?code=code-1&session_state=x ", verifier); err != nil || tok == "" {
		t.Error(err)
	}
}

func TestGoogle(t *testing.T) {
	ctx := t.Context()
	p := movefake.New(movefake.Sample("nordlicht.example", 12))
	p.SlowDown = 7
	c := at(p)
	if _, err := GoogleAccess(`{"type":"authorized_user"}`, "x"); KindOf(err) != WrongKey {
		t.Error(err)
	}
	a, err := GoogleAccess(string(p.ServiceAccount()), " Anna.Berger@nordlicht.example ")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.GoogleReady(ctx, a); KindOf(err) != NotAllowed {
		t.Fatal("before the super admin allowed it:", err)
	}
	page, err := GoogleAllow(a)
	if err != nil || !strings.Contains(page, "clientIdToAdd="+movefake.GoogleClientID) {
		t.Fatal(page, err)
	}
	p.Delegate(movefake.GoogleClientID, strings.Join(GoogleScopes, ","))
	if err := c.GoogleReady(ctx, a); err != nil {
		t.Fatal(err)
	}
	wrong := *a
	wrong.Admin = "ben.koch@nordlicht.example"
	if err := c.GoogleReady(ctx, &wrong); KindOf(err) != NotAdmin {
		t.Error("someone who is no admin:", err)
	}
	wrong.Admin = "nobody@nordlicht.example"
	if err := c.GoogleReady(ctx, &wrong); KindOf(err) != WrongAdmin {
		t.Error("someone who is not there:", err)
	}
	d, err := c.Look(ctx, a)
	if err != nil {
		t.Fatal(err)
	}
	look(t, d, p)
	if w := p.Writes(); len(w) != 0 {
		t.Error("looking wrote:", w)
	}
	if err := c.Leave(ctx, a, true); err != nil {
		t.Error(err)
	}
	if err := c.GoogleReady(ctx, a); KindOf(err) != WrongKey {
		t.Error("the key still works:", err)
	}
	if u := p.Unknown(); len(u) != 0 {
		t.Error("the fake does not know:", u)
	}
}

// look checks what both providers say of the same company.
func look(t *testing.T, d *Directory, p *movefake.Provider) {
	t.Helper()
	if d.Company == "" || !slices.Contains(d.Domains, "nordlicht.example") || len(d.Rooms) != 1 {
		t.Errorf("company %q, domains %v, rooms %v", d.Company, d.Domains, d.Rooms)
	}
	anna := byAddress(t, d, "anna.berger@nordlicht.example")
	if anna.Kind != Person || anna.Mails != 12 || anna.MailBytes == 0 || anna.FileBytes == 0 || anna.Drive == "" || len(anna.Aliases) != 2 {
		t.Errorf("%+v", anna)
	}
	if x := byAddress(t, d, "dirk.alt@nordlicht.example"); !x.Locked {
		t.Errorf("%+v", x)
	}
	if x := byAddress(t, d, "vertrieb@nordlicht.example"); x.Kind != Group || len(x.Members) == 0 || len(x.Outside) != 1 {
		t.Errorf("%+v", x)
	}
	if len(d.Drives) != 1 || d.Drives[0].Name != "Vertrieb" || len(d.Drives[0].Members) == 0 {
		t.Errorf("%+v", d.Drives)
	}
	_ = p
}

func TestGoogleScript(t *testing.T) {
	s := GoogleScript("Eigen", "https://console.cell.example/v0/x", `c0de'; rm -rf "$HOME`)
	if strings.Contains(s, "{{") || strings.Contains(s, `'; rm`) {
		t.Error(s)
	}
}
