package mover

import (
	"crypto/subtle"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/passon"
	"github.com/eigen-hq/eigen-platform/internal/switchover"
)

// apps is the way into people's apps for the tools here: rclone and the
// calendar copy speak WebDAV with it, naming the errand as the login, and
// it hands each request to the platform API, which signs it as the person.
// No sign-in of anyone's ever is in this pod.
type apps struct {
	api      *url.URL
	key, own string

	here string
	s    *http.Server
}

func (a *apps) open() error {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	a.here = "http://" + l.Addr().String()
	at := *a.api
	at.Path = strings.TrimSuffix(at.Path, "/") + "/v0/switchover/app"
	p := &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) {
		person, _, _ := r.In.BasicAuth()
		h := r.Out.Header
		h.Set(switchover.MethodHeader, r.In.Method)
		h.Set(switchover.PathHeader, r.In.URL.RequestURI())
		h.Set(switchover.ErrandHeader, person)
		h.Set("Authorization", "Bearer "+a.key)
		r.Out.Method = http.MethodPost
		to := at
		r.Out.URL = &to
		r.Out.Host = ""
	}}
	a.s = &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, pw, _ := r.BasicAuth(); subtle.ConstantTimeCompare([]byte(pw), []byte(a.own)) != 1 {
			http.Error(w, "not for you", http.StatusUnauthorized)
			return
		}
		passon.Whole(p, w, r)
	})}
	go func() { _ = a.s.Serve(l) }()
	return nil
}

func (a *apps) close() { _ = a.s.Close() }
