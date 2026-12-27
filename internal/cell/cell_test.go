package cell

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

// The cell CA is trusted for hosts in the cell's domains only: its own and the
// one of people's own apps.
func TestHTTPClientScopesCellCA(t *testing.T) {
	caKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	caTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test cell ca"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	ca, _ := x509.ParseCertificate(caDER)
	leafKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	leafDER, err := x509.CreateCertificate(rand.Reader, &x509.Certificate{
		SerialNumber: big.NewInt(2), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		DNSNames:    []string{"auth.cell.localhost", "tool.own.localhost", "evil.localhost"},
		IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)},
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}, ca, &leafKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{leafDER}, PrivateKey: leafKey}}}
	srv.StartTLS()
	defer srv.Close()
	port := mustURL(t, srv.URL).Port()

	for _, c := range []struct {
		second string
		trusts map[string]bool // an address without a name is never one
	}{
		{"", map[string]bool{"auth.cell.localhost": true, "tool.own.localhost": false, "evil.localhost": false, "127.0.0.1": false}},
		{"own.localhost", map[string]bool{"auth.cell.localhost": true, "tool.own.localhost": true, "evil.localhost": false, "127.0.0.1": false}},
	} {
		hc, err := Config{Domain: "cell.localhost", AppsDomain: c.second}.HTTPClient(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER}))
		if err != nil {
			t.Fatal(err)
		}
		for host, want := range c.trusts {
			resp, err := hc.Get("https://" + host + ":" + port + "/")
			if err == nil {
				_ = resp.Body.Close()
			}
			if (err == nil) != want {
				t.Errorf("second domain %q: the cell CA is trusted for %s: %v, want %v (%v)", c.second, host, err == nil, want, err)
			}
		}
	}
}

func TestInDomain(t *testing.T) {
	for host, want := range map[string]bool{
		"cell.localhost": true, "auth.cell.localhost": true, "AUTH.Cell.Localhost.": true,
		"xcell.localhost": false, "cell.localhost.evil": false, "localhost": false,
	} {
		if got := InDomain(host, "cell.localhost"); got != want {
			t.Errorf("InDomain(%q) = %v", host, got)
		}
	}
}

func mustURL(t *testing.T, s string) *url.URL {
	u, err := url.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}
