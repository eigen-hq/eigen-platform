package controller

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/names"
)

// zone is a DNS in memory, its keys "name type".
type zone map[string][]string

func (z zone) Get(_ context.Context, name, typ string) ([]string, error) { return z[name+" "+typ], nil }
func (z zone) Set(_ context.Context, _, name, typ string, v []string, _ int) error {
	z[name+" "+typ] = v
	return nil
}
func (z zone) Delete(_ context.Context, name, typ string) error {
	delete(z, name+" "+typ)
	return nil
}
func (z zone) Owned(_ context.Context, label, typ string) ([]string, error) {
	var out []string
	for k := range z {
		if n, t, _ := strings.Cut(k, " "); t == typ && (n == label || strings.HasSuffix(n, "."+label)) {
			out = append(out, n)
		}
	}
	return out, nil
}

// The naming service hears the cell's public addresses once a day, at once
// when they change, and again at the next tick after a failure, which the
// status keeps (E-449).
func TestNamesAddress(t *testing.T) {
	ctx := context.Background()
	const label = "acme-abc123"
	dns := zone{}
	service := &names.Server{Zone: "cells.test", Secret: []byte("s"), DNS: dns}
	calls, down := 0, false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if down {
			http.Error(w, "away", http.StatusServiceUnavailable)
			return
		}
		service.Handler().ServeHTTP(w, r)
	}))
	defer srv.Close()

	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	config := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-config"},
		Data: map[string]string{"domain": label + ".cells.test", "tls": "acme", "address": "10.0.0.5", "publicAddress": "192.0.2.5", "address6": "2001:db8::5"}}
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "cert-manager", Name: "cell-names"},
		Data: map[string][]byte{"url": []byte(srv.URL), "label": []byte(label), "token": []byte(service.Token(label))}}
	c := fake.NewClientBuilder().WithObjects(config, secret).Build()
	n := &NamesAddress{Client: c, HTTP: srv.Client(), Now: func() time.Time { return now }}
	run := func(wantCalls int, fails bool, why string) map[string]string {
		t.Helper()
		calls = 0
		if err := n.Run(ctx); (err != nil) != fails {
			t.Fatalf("%s: %v", why, err)
		}
		if calls != wantCalls {
			t.Fatalf("%s: %d calls, want %d", why, calls, wantCalls)
		}
		var status corev1.ConfigMap
		if err := c.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.NamesAddressStatus}, &status); client.IgnoreNotFound(err) != nil {
			t.Fatal(err)
		}
		return status.Data
	}
	set := func(k, v string) {
		t.Helper()
		config.Data[k] = v
		if err := c.Update(ctx, config); err != nil {
			t.Fatal(err)
		}
	}
	points := func(a, aaaa string) {
		t.Helper()
		for _, name := range []string{label, "*." + label} {
			if !slices.Equal(dns[name+" A"], []string{a}) || strings.Join(dns[name+" AAAA"], "") != aaaa {
				t.Errorf("%s: %v", name, dns)
			}
		}
	}

	run(0, false, "a cell on a domain of its own")
	set("tls", "names")
	run(1, false, "the first time")
	points("192.0.2.5", "2001:db8::5")
	now = now.Add(23 * time.Hour)
	run(0, false, "the same day")
	now = now.Add(time.Hour)
	clear(dns) // the zone was lost
	run(1, false, "the next day")
	points("192.0.2.5", "2001:db8::5")
	set("address6", "")
	run(1, false, "the IPv6 address went")
	points("192.0.2.5", "")

	down = true
	set("publicAddress", "192.0.2.6")
	if st := run(1, true, "the service is away"); !strings.Contains(st["error"], "503") || st["address"] != "192.0.2.5" {
		t.Errorf("status after a failure: %v", st)
	}
	down = false
	if st := run(1, false, "again at the next tick"); st["error"] != "" || st["address"] != "192.0.2.6" {
		t.Errorf("status after it worked again: %v", st)
	}
	points("192.0.2.6", "")
	run(0, false, "once it worked")

	secret.Data["token"] = []byte("wrong")
	if err := c.Update(ctx, secret); err != nil {
		t.Fatal(err)
	}
	now = now.Add(24 * time.Hour)
	if st := run(1, true, "a wrong token"); st["error"] != `the naming service answered 401 Unauthorized: "wrong token for this cell"` {
		t.Errorf("status after a refusal: %v", st)
	}
}
