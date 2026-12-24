// Command serve runs the company of movefake at Microsoft and at Google as
// one HTTPS server, for trying a move with the real tools. They reach it by
// host names that point here and by the authority it writes to -ca.
package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"flag"
	"fmt"
	"log"
	"math/big"
	"net/http"
	"os"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/movefake"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:443", "where to listen")
	ca := flag.String("ca", "movefake-ca.pem", "file for the authority's certificate")
	key := flag.String("key", "", "file for a Google service account's key; also allows it the scopes in -scopes")
	scopes := flag.String("scopes", "", "scopes the super admin has allowed")
	domain := flag.String("domain", "nordlicht.example", "the company's domain")
	mails := flag.Int("mails", 12, "mails per person")
	large := flag.Int("large", 0, "size in MB of one more file, for the first person")
	flag.Parse()
	c := movefake.Sample(*domain, *mails)
	if *large > 0 {
		d := c.People[0].Drive
		d.Files = append(d.Files, &movefake.File{ID: "f-large", Path: "Video.bin", Data: bytes.Repeat([]byte("0123456789abcdef"), *large<<16), Changed: d.Files[0].Changed})
	}
	p := movefake.New(c)
	p.Approve()
	if *key != "" {
		if err := os.WriteFile(*key, p.ServiceAccount(), 0o600); err != nil {
			log.Fatal(err)
		}
		p.Delegate(movefake.GoogleClientID, *scopes)
	}
	cert, root, err := authority()
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(*ca, root, 0o644); err != nil {
		log.Fatal(err)
	}
	http.Handle("/", p)
	http.HandleFunc("/_fake", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"writes": p.Writes(), "unknown": p.Unknown(), "apps": p.Apps()})
	})
	http.HandleFunc("/_fake/arrive", func(_ http.ResponseWriter, r *http.Request) { p.Arrive(r.FormValue("to")) })
	s := &http.Server{Addr: *addr, ReadHeaderTimeout: time.Minute, TLSConfig: &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12},
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.DefaultServeMux.ServeHTTP(w, r)
			fmt.Println(r.Host, r.Method, r.URL.RequestURI())
		})}
	log.Fatal(s.ListenAndServeTLS("", ""))
}

// authority signs one certificate for every host the providers have.
func authority() (tls.Certificate, []byte, error) {
	now := time.Now()
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	ca := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "movefake authority"}, NotBefore: now.Add(-time.Hour), NotAfter: now.AddDate(0, 0, 30),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	caDER, err := x509.CreateCertificate(rand.Reader, ca, ca, &caKey.PublicKey, caKey)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	leaf := &x509.Certificate{SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "movefake"}, NotBefore: ca.NotBefore, NotAfter: ca.NotAfter,
		DNSNames: append([]string{"localhost"}, movefake.Hosts...), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, leaf, ca, &key.PublicKey, caKey)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER}), err
}
