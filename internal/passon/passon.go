// Package passon hands a request on to another server and its answer back.
package passon

import (
	"net/http"
	"net/http/httputil"
)

// Whole answers r with all of what proxy gets for it.
//
// Go's server closes a request's body the moment its answer begins. A proxy
// may still look for that body's end then, takes the closed body for a
// broken one and drops the connection the answer comes on: now and then, and
// more often on a busy machine, an answer broke off in the middle
// (https://go.dev/issue/40747). So the server is told that this handler reads
// and writes at once.
func Whole(proxy *httputil.ReverseProxy, w http.ResponseWriter, r *http.Request) {
	// HTTP/2 does so anyway; whoever cannot, such as a recorder in a test,
	// closes no body either.
	_ = http.NewResponseController(w).EnableFullDuplex()
	proxy.ServeHTTP(w, r)
}
