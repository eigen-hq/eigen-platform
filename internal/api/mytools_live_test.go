package api

import (
	"cmp"
	"context"
	"crypto/rand"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

// TestKnownToolsLetUsIn goes the whole way to the sign-in of every tool the
// page offers, as far as it goes without an account: the tool names its
// sign-in, takes our sign-up with our address, and its page opens for the
// client we got. Open the logged addresses in a browser too. It asks the makers themselves, so it runs by hand, before a
// tool is added and when one is said not to connect:
//
//	make tools-live
func TestKnownToolsLetUsIn(t *testing.T) {
	if os.Getenv("LIVE_TOOLS") == "" {
		t.Skip("asks the makers; LIVE_TOOLS=1 runs it")
	}
	was := webClient
	webClient = &http.Client{CheckRedirect: was.CheckRedirect} // by the machine's proxy, if it has one
	t.Cleanup(func() { webClient = was })
	const back = "https://console.cell.example.com/assistant"
	for _, k := range knownTools {
		if k.Login != "" {
			continue // the company registers there first
		}
		t.Run(k.Name, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer cancel()
			m, err := findSignin(ctx, k.URL)
			if err != nil || m == nil || m.Register == "" {
				t.Fatalf("no sign-in a program can use: %+v, %v", m, err)
			}
			one := myTool{toolSignin: m.toolSignin}
			if err := m.register(ctx, &one, "Assistants", back); err != nil {
				t.Fatal(err)
			}
			u, err := url.Parse(one.Authorize)
			if err != nil {
				t.Fatal(err)
			}
			q := u.Query()
			for x, v := range map[string]string{"client_id": one.Client, "redirect_uri": back, "response_type": "code", "state": myToolPrefix + rand.Text(),
				"code_challenge": "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM", "code_challenge_method": "S256", "resource": one.Resource, "scope": one.Scope} {
				if v != "" {
					q.Set(x, v)
				}
			}
			u.RawQuery = q.Encode()
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Accept", "text/html")
			req.Header.Set("User-Agent", "Mozilla/5.0")
			resp, err := webClient.Do(req)
			if err != nil {
				t.Fatal(withoutURL(err))
			}
			defer func() { _ = resp.Body.Close() }()
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 20000))
			to := resp.Header.Get("Location")
			// A page for browsers alone (403 of a bot check) says nothing about us.
			if resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusNotFound || resp.StatusCode >= 500 || strings.Contains(to, "error=") {
				t.Fatalf("its page refuses us: HTTP %d %s", resp.StatusCode, cmp.Or(to, string(body)))
			}
			t.Logf("HTTP %d at %s", resp.StatusCode, u)
		})
	}
}
