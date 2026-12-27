package mover

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/passon"
)

// front stands before the cell's mail server on this pod's own address, for
// Vandelay, which expects to set up a whole server. It does three things:
//   - the server names its own https address in what it answers, which
//     nothing inside the cell reaches: front puts itself there;
//   - the server's password stays here, Vandelay gets one for front alone;
//   - what Vandelay would change in the server's settings is answered as
//     done and goes nowhere (settle): the platform makes the mailboxes, and
//     the company's domain must not exist here before the switch, or the
//     cell would keep mail to people who still read theirs elsewhere.
type front struct {
	// server is the mail server's management address.
	server *url.URL
	// password is the mail server's, own the one Vandelay gets.
	password, own string

	here string
	s    *http.Server
}

// open serves it at an address of this pod until close; here is its URL then.
func (f *front) open(at string) error {
	l, err := net.Listen("tcp", at)
	if err != nil {
		return err
	}
	f.here = "http://" + l.Addr().String()
	p := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(f.server)
			r.Out.SetBasicAuth("admin", f.password)
			// The session is read here, so it must come as it is.
			r.Out.Header.Del("Accept-Encoding")
		},
		ModifyResponse: f.session,
	}
	f.s = &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, pw, _ := r.BasicAuth(); subtle.ConstantTimeCompare([]byte(pw), []byte(f.own)) != 1 {
			http.Error(w, "not for you", http.StatusUnauthorized)
			return
		}
		if r.Method == http.MethodPost && r.URL.Path == "/jmap/" {
			raw, err := io.ReadAll(r.Body)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if answer := settle(raw); answer != nil {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write(answer)
				return
			}
			r.Body, r.ContentLength = io.NopCloser(bytes.NewReader(raw)), int64(len(raw))
		}
		passon.Whole(p, w, r)
	})}
	go func() { _ = f.s.Serve(l) }()
	return nil
}

func (f *front) close() { _ = f.s.Close() }

// session puts front's address into the JMAP session (RFC 8620).
func (f *front) session(resp *http.Response) error {
	if at := resp.Request.URL.Path; at != "/jmap/session" && at != "/.well-known/jmap" || resp.StatusCode != http.StatusOK {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	var v struct {
		API string `json:"apiUrl"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return fmt.Errorf("the mail server's session: %w", err)
	}
	if origin, _, ok := strings.Cut(v.API, "/jmap"); ok && origin != "" {
		raw = bytes.ReplaceAll(raw, []byte(origin+"/"), []byte(f.here+"/"))
	}
	resp.Body, resp.ContentLength = io.NopCloser(bytes.NewReader(raw)), int64(len(raw))
	resp.Header.Set("Content-Length", fmt.Sprint(len(raw)))
	return nil
}

// settle answers a request that changes the server's settings (Stalwart's
// own methods, x:<thing>/set) as if it were done; nil for any other.
func settle(raw []byte) []byte {
	if !bytes.Contains(raw, []byte(`"x:`)) {
		return nil // mail itself, up to many megabytes
	}
	var req struct {
		Calls [][3]json.RawMessage `json:"methodCalls"`
	}
	if json.Unmarshal(raw, &req) != nil {
		return nil
	}
	var out []any
	for _, c := range req.Calls {
		var name string
		_ = json.Unmarshal(c[0], &name)
		if !strings.HasPrefix(name, "x:") || !strings.HasSuffix(name, "/set") {
			continue
		}
		var args struct {
			Account string                     `json:"accountId"`
			Create  map[string]json.RawMessage `json:"create"`
			Update  map[string]json.RawMessage `json:"update"`
			Destroy []string                   `json:"destroy"`
		}
		_ = json.Unmarshal(c[1], &args)
		created, updated := map[string]any{}, map[string]any{}
		for k := range args.Create {
			created[k] = map[string]string{"id": "settled-" + strings.ToLower(rand.Text()[:8])}
		}
		for k := range args.Update {
			updated[k] = nil
		}
		out = append(out, [3]any{name, map[string]any{"accountId": args.Account, "created": created, "updated": updated, "destroyed": args.Destroy}, c[2]})
	}
	if len(out) == 0 {
		return nil
	}
	answer, _ := json.Marshal(map[string]any{"methodResponses": out, "sessionState": "settled"})
	return answer
}
