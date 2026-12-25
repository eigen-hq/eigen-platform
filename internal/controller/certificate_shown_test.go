package controller

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"math/big"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

// An app is ready once the ingress shows its certificate, not when it was
// issued: whoever opens it at once meets no warning.
func TestAppWaitsUntilItsCertificateIsShown(t *testing.T) {
	certificate := func(name string) *tls.Certificate {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		of := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: []string{name}, NotAfter: time.Now().Add(time.Hour)}
		der, err := x509.CreateCertificate(rand.Reader, of, of, &key.PublicKey, key)
		if err != nil {
			t.Fatal(err)
		}
		return &tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
	}
	var asked atomic.Int32
	before, after := certificate("traefik.default"), certificate("app.cell.example")
	l, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{GetCertificate: func(h *tls.ClientHelloInfo) (*tls.Certificate, error) {
		if asked.Add(1) < 3 || h.ServerName != "app.cell.example" {
			return before, nil
		}
		return after, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) { _ = c.(*tls.Conn).Handshake(); _ = c.Close() }(c)
		}
	}()
	defer func(a string) { ingressAddr = a }(ingressAddr)
	ingressAddr = l.Addr().String()

	r := &AppReconciler{}
	r.shown(t.Context(), []string{"app.cell.example"})
	if n := asked.Load(); n != 3 {
		t.Errorf("went on after %d looks, want the third, which shows it", n)
	}
	// One that never comes, or an ingress that is away, holds no app up.
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	r.shown(ctx, []string{"never.cell.example"})
	_ = l.Close()
	if !shows(t.Context(), "app.cell.example") {
		t.Error("an ingress that does not answer counts as one without the certificate")
	}
}
