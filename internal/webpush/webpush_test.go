package webpush

import (
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The example of RFC 8291, section 5.
var receiver = Browser{Endpoint: "https://push.example.net/push/JzLQ3raZJfFBR0aqvOMsLrt54w4rJUsV",
	Key:  "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4",
	Auth: "BTBZMqHH6r4Tts7J_aSIgg"}

func bytesOf(t *testing.T, s string) []byte {
	t.Helper()
	b, err := decode(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestTheStandardsExample(t *testing.T) {
	once, err := ecdh.P256().NewPrivateKey(bytesOf(t, "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := sealWith(receiver, []byte("When I grow up, I want to be a watermelon"), once, bytesOf(t, "DGv6ra1nlYgDCS1FRnbzlw"))
	if err != nil {
		t.Fatal(err)
	}
	const want = "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"
	if s := b64.EncodeToString(got); s != want {
		t.Errorf("sealed as\n%s, want\n%s", s, want)
	}
}

func TestSend(t *testing.T) {
	var got *http.Request
	var body []byte
	status := http.StatusCreated
	service := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		body, _ = io.ReadAll(r.Body)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, "no such subscription")
	}))
	defer service.Close()
	made, err := NewKey()
	if err != nil {
		t.Fatal(err)
	}
	kept, err := made.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	k, err := ReadKey(kept)
	if err != nil {
		t.Fatal(err)
	}
	to := receiver
	to.Endpoint = service.URL + "/push/1"
	now := time.Date(2026, 12, 25, 7, 0, 0, 0, time.UTC)
	m := Message{Text: []byte("Three things wait for you"), Keep: 4 * time.Hour, Urgent: true, Topic: "waiting"}
	if err := k.Send(context.Background(), service.Client(), to, m, "https://start.cell.example", now); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"TTL": "14400", "Urgency": "high", "Topic": "waiting", "Content-Encoding": "aes128gcm"} {
		if s := got.Header.Get(name); s != want {
			t.Errorf("%s is %q, want %q", name, s, want)
		}
	}
	if strings.Contains(string(body), "Three") || len(body) != 86+len(m.Text)+17 {
		t.Errorf("the service read %q", body)
	}
	// Whoever carries it can check who sent it, and to whom.
	signed, public, _ := strings.Cut(strings.TrimPrefix(got.Header.Get("Authorization"), "vapid t="), ", k=")
	if want, _ := made.Public(); public != want {
		t.Errorf("signed with %s, want %s", public, want)
	}
	parts := strings.Split(signed, ".")
	key, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), bytesOf(t, public))
	if err != nil {
		t.Fatal(err)
	}
	sum, sig := sha256.Sum256([]byte(parts[0]+"."+parts[1])), bytesOf(t, parts[2])
	if !ecdsa.Verify(key, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Error("its signature does not hold")
	}
	var claims struct {
		Aud, Sub string
		Exp      int64
	}
	if err := json.Unmarshal(bytesOf(t, parts[1]), &claims); err != nil || claims.Aud != service.URL || claims.Sub != "https://start.cell.example" || claims.Exp != now.Add(12*time.Hour).Unix() {
		t.Errorf("it says %+v (%v)", claims, err)
	}

	status = http.StatusGone
	if err := k.Send(context.Background(), service.Client(), to, m, "https://start.cell.example", now); !errors.Is(err, ErrGone) {
		t.Errorf("a browser that is gone: %v", err)
	}
	status = http.StatusForbidden
	if err := k.Send(context.Background(), service.Client(), to, m, "https://start.cell.example", now); err == nil || errors.Is(err, ErrGone) || !strings.Contains(err.Error(), "403") {
		t.Errorf("a service that refuses: %v", err)
	}
	m.Text = make([]byte, MaxText+1)
	if err := k.Send(context.Background(), service.Client(), to, m, "https://start.cell.example", now); err == nil {
		t.Error("took a message that is too long")
	}
}

func TestCheckABrowser(t *testing.T) {
	if err := receiver.Check(); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Browser){
		"no https":        func(b *Browser) { b.Endpoint = "http://push.example.net/1" },
		"a sign-in in it": func(b *Browser) { b.Endpoint = "https://me:word@push.example.net/1" },
		"no address":      func(b *Browser) { b.Endpoint = "" },
		"no point":        func(b *Browser) { b.Key = strings.Repeat("A", 87) },
		"a short secret":  func(b *Browser) { b.Auth = "BTBZMg" },
	} {
		b := receiver
		if change(&b); b.Check() == nil {
			t.Errorf("%s: taken", name)
		}
	}
}
