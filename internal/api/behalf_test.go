package api

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// Whoever gave a task and went home still gets it done (E-1211). What ends it
// is what they or an admin would mean by it: a locked account, "sign out
// everywhere", a new password, an assistant they signed out, an access that
// was taken back, a week without a word. An app that speaks for them is not
// them, and neither is a task that only names them.
func TestWorkGoesOnForSomebodyWhoIsNotHere(t *testing.T) {
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC) // as the harness has it
	ident := func(h *harness) *fakeIdentity { return h.server.Identity.(*fakeIdentity) }
	person := func(change func(*keycloak.User)) func(*harness) {
		return func(h *harness) {
			h.lastSaid(now.Add(-time.Hour))
			u := ident(h).users["admin-user"]
			change(&u)
			ident(h).users["admin-user"] = u
		}
	}
	task := func(change func(*cellv1.Task)) func(*harness) {
		return func(h *harness) {
			h.t.Helper()
			var x cellv1.Task
			if err := h.kube.Get(context.Background(), client.ObjectKey{Name: agentWork}, &x); err != nil {
				h.t.Fatal(err)
			}
			change(&x)
			status := x.Status
			if err := h.kube.Update(context.Background(), &x); err != nil {
				h.t.Fatal(err)
			}
			x.Status = status
			if err := h.kube.Status().Update(context.Background(), &x); err != nil {
				h.t.Fatal(err)
			}
		}
	}
	said := func(ago time.Duration, via, with string) func(*harness) {
		return task(func(x *cellv1.Task) {
			x.Status.LastWord = &cellv1.TaskWord{At: metav1.NewTime(now.Add(-ago)), Via: via, With: with}
		})
	}
	// first is a task the agent's own came from.
	first := func(change func(*cellv1.Task)) func(*harness) {
		return func(h *harness) {
			p := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: "first", CreationTimestamp: metav1.NewTime(now.Add(-time.Hour)), Annotations: map[string]string{assistantAnnotation: "false"}},
				Spec: cellv1.TaskSpec{Kind: "ask", Input: "x", Requester: cellv1.Requester{Kind: "Human", Name: "admin-user", ID: "uid-admin-user"}}}
			change(p)
			if err := h.kube.Create(context.Background(), p); err != nil {
				h.t.Fatal(err)
			}
			task(func(x *cellv1.Task) { x.Spec.Parent = "first" })(h)
		}
	}
	const day = 24 * time.Hour
	const theirs = keycloak.AssistantPrefix + "a"
	for name, c := range map[string]struct {
		set  func(*harness)
		code int
		says string
	}{
		"they opened it and wrote no more":    {func(*harness) {}, 200, "word of 2026-11-19 11:00 UTC"},
		"they wrote six days ago":             {said(6*day, "", ""), 200, ""},
		"they wrote eight days ago":           {said(8*day, "", ""), 409, "more than a week"},
		"through their assistant":             {said(6*day, ViaAssistant, theirs), 200, ""},
		"through an assistant now signed out": {said(time.Minute, ViaAssistant, keycloak.AssistantPrefix+"gone"), 409, "signed out"},
		"through an outside agent":            {said(50*time.Minute, ViaA2A, theirs), 200, ""},
		"through an outside agent, hours ago": {said(2*time.Hour, ViaA2A, theirs), 409, "outside agent"},
		"an outside agent opened it yesterday": {task(func(x *cellv1.Task) {
			x.CreationTimestamp, x.Annotations[openedAnnotation] = metav1.NewTime(now.Add(-day)), ViaA2A
		}), 409, "outside agent"},
		"an app wrote in it": {func(h *harness) {
			said(0, "", "")(h)
			task(func(x *cellv1.Task) { x.Annotations[assistantAnnotation] = "true" })(h)
		}, 409, "an app"},
		"an agent opened it in one of theirs": {first(func(*cellv1.Task) {}), 200, ""},
		"an agent opened it in an app's":      {first(func(p *cellv1.Task) { p.Annotations[assistantAnnotation] = "true" }), 409, "an app"},
		"it came from somebody else's":        {first(func(p *cellv1.Task) { p.Spec.Requester.ID = "uid-else" }), 409, "no conversation"},
		"it came from a packer's":             {first(func(p *cellv1.Task) { p.Spec.Kind = "package" }), 409, "no conversation"},
		"it is about an alert":                {first(func(p *cellv1.Task) { p.Spec.Kind = cellv1.TaskAlert }), 409, "no conversation"},
		"signed out everywhere since":         {person(func(u *keycloak.User) { u.SignedOut = now.Add(-time.Minute) }), 409, "signed out everywhere"},
		"signed out everywhere before":        {person(func(u *keycloak.User) { u.SignedOut = now.Add(-day) }), 200, ""},
		"their account is locked":             {person(func(u *keycloak.User) { u.Active = false }), 403, ""},
		"it is a machine's account":           {person(func(u *keycloak.User) { u.Machine = true }), 403, ""},
		"they are from outside":               {person(func(u *keycloak.User) { u.Groups = []string{GroupGuests} }), 403, ""},
		"a new password since": {func(h *harness) {
			h.lastSaid(now.Add(-time.Hour))
			ident(h).passwordSet = map[string]time.Time{"admin-user": now.Add(-time.Minute)}
		}, 409, "new password"},
		"the app was taken from them": {func(h *harness) { delete(ident(h).access, [2]string{"admin-user", "tasks"}) }, 403, ""},
	} {
		// Whichever way the app knows people.
		for _, by := range []string{"token", "proxy", "key"} {
			t.Run(name+", by "+by, func(t *testing.T) {
				h, reqs, _ := appHarness(t, okJSON)
				h.agentTask = agentWork
				switch by {
				case "proxy":
					var app cellv1.App
					if err := h.kube.Get(context.Background(), client.ObjectKey{Name: "tasks"}, &app); err != nil {
						t.Fatal(err)
					}
					app.Spec.Access.Auth.Mode = "proxy"
					if err := h.kube.Update(context.Background(), &app); err != nil {
						t.Fatal(err)
					}
				case "key":
					var kept corev1.Secret
					if err := h.kube.Get(context.Background(), client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.AppKeys}, &kept); err != nil {
						t.Fatal(err)
					}
					kept.Data = map[string][]byte{cell.AppKeyName("tasks", "uid-admin-user"): []byte(`{"scheme":"Bearer","key":"k"}`)}
					if err := h.kube.Update(context.Background(), &kept); err != nil {
						t.Fatal(err)
					}
				}
				task(func(x *cellv1.Task) {
					x.Spec.App, x.Spec.Kind, x.CreationTimestamp, x.Annotations[assistantAnnotation] = "", "ask", metav1.NewTime(now.Add(-time.Hour)), "false"
				})(h)
				c.set(h)
				code, body := h.do("POST", "/v0/apps/tasks/api", "agent", map[string]any{"method": "GET", "path": "/api/v1/tasks"})
				if code != c.code || !strings.Contains(toJSON(body), c.says) || (len(*reqs) == 1) != (c.code == 200) {
					t.Errorf("%d %v, %d calls reached the app", code, body, len(*reqs))
				}
				// The record says on what word it went, and which way.
				if as, _ := field(body, "as").(string); code == 200 && (!strings.Contains(as, "admin-user's word of 2026-11-") || strings.Contains(as, "own key") != (by == "key")) {
					t.Errorf("as %q", as)
				}
			})
		}
	}
}

// A resource keeps times to the second. What somebody asks within the second
// they got their password in counts all the same, and what was asked before it
// in the same second does not, whenever the platform wrote it down (E-1459).
func TestAskedInTheSecondOfANewPassword(t *testing.T) {
	second := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	for name, c := range map[string]struct {
		password, signedOut time.Time
		takes               time.Duration // until the platform knows who asks
		code                int
	}{
		"asked after it":                   {password: second.Add(100 * time.Millisecond), code: 200},
		"asked before it":                  {password: second.Add(900 * time.Millisecond), code: 409},
		"asked before, written down after": {password: second.Add(600 * time.Millisecond), takes: 300 * time.Millisecond, code: 409},
		"asked as they were signed out":    {signedOut: second, code: 409},
		"asked in the second after those":  {password: second.Add(-time.Millisecond), signedOut: second.Add(-time.Second), code: 200},
	} {
		for _, wrote := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, in a conversation of before %v", name, wrote), func(t *testing.T) {
				h, reqs, _ := appHarness(t, okJSON)
				asks, ctx := second.Add(500*time.Millisecond), context.Background()
				now, known := asks, h.server.Authenticate
				h.server.Now = func() time.Time { return now }
				h.server.Authenticate = func(ctx context.Context, token string) (*Caller, error) {
					now = now.Add(c.takes)
					return known(ctx, token)
				}
				if wrote {
					now = now.Add(-time.Hour)
				}
				code, body := h.do("POST", "/v0/tasks", "admin", map[string]any{"kind": "ask", "input": "How much leave is left?"})
				if code != 201 {
					t.Fatal(code, body)
				}
				var x cellv1.Task
				if err := h.kube.Get(ctx, client.ObjectKey{Name: field(body, "name").(string)}, &x); err != nil {
					t.Fatal(err)
				}
				x.CreationTimestamp = metav1.NewTime(now.Truncate(time.Second)) // as the cluster has it
				if err := h.kube.Update(ctx, &x); err != nil {
					t.Fatal(err)
				}
				x.Status.Phase, x.Status.Assignee = cellv1.RunRunning, opsAccount
				if err := h.kube.Status().Update(ctx, &x); err != nil {
					t.Fatal(err)
				}
				if wrote {
					now = asks
					if code, body := h.do("POST", "/v0/tasks/"+x.Name+"/reply", "admin", map[string]any{"text": "And now?"}); code != 200 {
						t.Fatal(code, body)
					}
				}
				who := h.server.Identity.(*fakeIdentity)
				if u := who.users["admin-user"]; !c.signedOut.IsZero() {
					u.SignedOut = c.signedOut
					who.users["admin-user"] = u
				}
				who.passwordSet = map[string]time.Time{"admin-user": c.password}
				h.agentTask = x.Name
				if code, body := h.do("POST", "/v0/apps/tasks/api", "agent", map[string]any{"method": "GET", "path": "/api/v1/tasks"}); code != c.code || (len(*reqs) == 1) != (c.code == 200) {
					t.Errorf("%d %v, want %d", code, body, c.code)
				}
			})
		}
	}
}

// Only what the task's person says counts as their word.
func TestWhoseWordCounts(t *testing.T) {
	now := time.Now()
	work := &cellv1.Task{Spec: cellv1.TaskSpec{Kind: "ask", Requester: cellv1.Requester{Kind: "Human", Name: "lea", ID: "uid-lea"}}}
	say := func(c Caller) *cellv1.TaskWord {
		work.Status.LastWord = nil
		keepSaid(context.Background(), work, &c, "Go on.", now)
		return work.Status.LastWord
	}
	if say(Caller{ID: "uid-ben", Username: "ben", Role: RoleAdmin}) != nil || say(Caller{ID: "uid-lea", Username: "lea", Via: ViaApp}) != nil {
		t.Error("somebody else's word, or an app's, counts as hers")
	}
	if w := say(Caller{ID: "uid-lea", Username: "lea"}); w == nil || !w.At.Time.Equal(now) || w.With != "" {
		t.Errorf("her own: %+v", w)
	}
	if w := say(Caller{ID: "uid-lea", Username: "lea", Via: ViaAssistant, Client: "cell-assistant-a"}); w == nil || w.With != "cell-assistant-a" {
		t.Errorf("through her assistant: %+v", w)
	}
}

// The private halves stay in each process's memory, the identity finds the
// public ones, and those of a process that ended go (RFC 7517).
func TestTheKeysForSomebody(t *testing.T) {
	h := newHarness(t)
	now := h.server.now()
	h.server.Now = func() time.Time { return now }
	other := &Server{Kube: h.server.Kube, Now: h.server.Now}
	shown := func() map[string]map[string]string {
		var set struct{ Keys []map[string]string }
		resp, err := http.Get(h.srv.URL + cell.BehalfKeysPath)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		if err := json.NewDecoder(resp.Body).Decode(&set); err != nil || resp.StatusCode != 200 {
			t.Fatal(resp.StatusCode, err)
		}
		out := map[string]map[string]string{}
		for _, k := range set.Keys {
			out[k["kid"]] = k
		}
		return out
	}
	id, key, err := h.server.BehalfKey(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	gone, _, err := other.BehalfKey(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	set := shown()
	if len(set) != 2 || set[gone] == nil {
		t.Fatalf("%v", set)
	}
	x, _ := base64.RawURLEncoding.DecodeString(set[id]["x"])
	y, _ := base64.RawURLEncoding.DecodeString(set[id]["y"])
	if pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), append(append([]byte{4}, x...), y...)); err != nil || !pub.Equal(&key.PublicKey) {
		t.Errorf("another key than its own: %v %v", set[id], err)
	}
	for range 4 {
		now = now.Add(behalfAgain)
		if again, same, err := h.server.BehalfKey(t.Context()); err != nil || again != id || !same.Equal(key) {
			t.Fatal("another key within one process", again, err)
		}
	}
	if set := shown(); len(set) != 1 || set[id] == nil {
		t.Errorf("after a process ended: %v", set)
	}
	var cm corev1.ConfigMap
	if err := h.kube.Get(t.Context(), client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.Behalf}, &cm); err != nil || len(cm.Data) != 1 {
		t.Errorf("%v %v", cm.Data, err)
	}
	if secret, err := key.Bytes(); err != nil || strings.Contains(toJSON(cm), base64.RawURLEncoding.EncodeToString(secret)) {
		t.Error("the private half is written down", err)
	}
}

// The platform signs that it acts for one person, for the identity alone, for
// half a minute and once, checks whom the answer is for, and passes on only a
// token for the one app (RFC 7523, then RFC 8693).
func TestTheWordForSomebody(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	token := func(sub, azp string) string {
		raw, _ := json.Marshal(map[string]string{"sub": sub, "azp": azp})
		return "h." + base64.RawURLEncoding.EncodeToString(raw) + ".s"
	}
	var words []string
	answer := token("uid-lea", keycloak.GatewayClient)
	idp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("client_id") != keycloak.GatewayClient || r.FormValue("client_secret") != "theirs" {
			t.Error("asked as", r.FormValue("client_id"))
		}
		switch r.FormValue("grant_type") {
		case "urn:ietf:params:oauth:grant-type:jwt-bearer":
			words = append(words, r.FormValue("assertion"))
			_ = json.NewEncoder(w).Encode(map[string]string{"access_token": answer})
		case exchangeGrant:
			if r.FormValue("subject_token") != answer {
				t.Error("traded", r.FormValue("subject_token"))
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "for-" + r.FormValue("audience")})
		default:
			t.Error("asked for", r.FormValue("grant_type"))
		}
	}))
	defer idp.Close()
	tokens := &Tokens{Introspect: idp.URL + "/token/introspect", Gateway: "theirs", HTTP: http.DefaultClient, Issuer: "https://auth.example.org/realms/cell",
		Key: func(context.Context) (string, *ecdsa.PrivateKey, error) { return "K1", key, nil }}
	for range 2 {
		if got, err := tokens.ForPerson(t.Context(), "uid-lea", "crm"); err != nil || got != "for-crm" {
			t.Fatal(got, err)
		}
	}
	ids := map[string]bool{}
	for _, word := range words {
		parts := strings.Split(word, ".")
		if head, _ := base64.RawURLEncoding.DecodeString(parts[0]); string(head) != `{"alg":"ES256","typ":"JWT","kid":"K1"}` {
			t.Errorf("%s", head)
		}
		sig, err := base64.RawURLEncoding.DecodeString(parts[2])
		if err != nil || len(sig) != 64 {
			t.Fatalf("signature of %d bytes: %v", len(sig), err)
		}
		sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
		if !ecdsa.Verify(&key.PublicKey, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
			t.Error("the signature does not hold")
		}
		var claims struct {
			Iss, Sub, Aud, Jti string
			Iat, Exp           int64
		}
		claimsOf(word, &claims)
		ids[claims.Jti] = true
		if claims.Iss != keycloak.BehalfIssuer || claims.Sub != "uid-lea" || claims.Aud != tokens.Issuer || claims.Exp-claims.Iat != 30 || time.Since(time.Unix(claims.Iat, 0)) > time.Minute {
			t.Errorf("%+v", claims)
		}
	}
	if len(ids) != 2 {
		t.Error("two words of the same name")
	}
	for _, wrong := range []string{token("uid-ben", keycloak.GatewayClient), token("uid-lea", "crm"), "opaque"} {
		answer = wrong
		if got, err := tokens.ForPerson(t.Context(), "uid-lea", "crm"); err == nil {
			t.Errorf("%s passes as hers: %s", wrong, got)
		}
	}
}
