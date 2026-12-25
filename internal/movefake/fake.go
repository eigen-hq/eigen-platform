package movefake

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Provider is both old providers with one company at each.
type Provider struct {
	Company *Company
	// Page is how many entries a list answers at once.
	Page int
	// SlowDown makes every nth reading call answer 429 once; 0: none.
	SlowDown int

	// world guards the company, which goes on living (Arrive).
	world    sync.RWMutex
	mu       sync.Mutex
	calls    int
	writes   []string
	missing  []string
	approved bool
	apps     map[string]*app
	delegate map[string]string // Google: client id to the scopes an admin allowed
	keys     map[string]bool   // Google: the service account's keys that work
}

// app is a registration in the company's Microsoft directory.
type app struct {
	id, appID, name string
	secrets         []string
	roles           []string
	spID            string
	asked           int
}

// New is a provider for the company c.
func New(c *Company) *Provider {
	return &Provider{Company: c, Page: 3, apps: map[string]*app{}, delegate: map[string]string{}, keys: map[string]bool{}}
}

// Approve is the admin who typed the code at Microsoft and signed in.
func (p *Provider) Approve() { p.mu.Lock(); p.approved = true; p.mu.Unlock() }

// Forget makes that yes undone: the next move needs one of its own.
func (p *Provider) Forget() { p.mu.Lock(); p.approved = false; p.mu.Unlock() }

// Delegate is the super admin who pressed Authorize at Google.
func (p *Provider) Delegate(clientID, scopes string) {
	p.mu.Lock()
	p.delegate[clientID] = scopes
	p.mu.Unlock()
}

// Writes are the calls that changed something at the provider.
func (p *Provider) Writes() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string{}, p.writes...)
}

// Unknown are the calls the fake has no answer for.
func (p *Provider) Unknown() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string{}, p.missing...)
}

// Apps are the names of the registrations at Microsoft.
func (p *Provider) Apps() (names []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, a := range p.apps {
		names = append(names, a.name)
	}
	return names
}

// Arrive is one more mail for the person at address.
func (p *Provider) Arrive(address string) {
	p.world.Lock()
	defer p.world.Unlock()
	if x := p.Company.person(address); x != nil {
		x.Mail = append(x.Mail, NewMessage(x, len(x.Mail)+100, "Inbox", "kunde@partner.example", x.Address, false, false))
	}
}

// Hosts are the names both providers answer at.
var Hosts = []string{"login.microsoftonline.com", "graph.microsoft.com", "oauth2.googleapis.com", "admin.googleapis.com", "gmail.googleapis.com",
	"www.googleapis.com", "people.googleapis.com", "iam.googleapis.com", "download.microsoft.example"}

func (p *Provider) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host, _, _ := strings.Cut(r.Host, ":")
	token := strings.Contains(r.URL.Path, "token") || strings.Contains(r.URL.Path, "devicecode")
	p.mu.Lock()
	p.calls++
	slow := p.SlowDown > 0 && p.calls%p.SlowDown == 0 && r.Method == http.MethodGet
	if r.Method != http.MethodGet && !token {
		p.writes = append(p.writes, r.Method+" "+host+r.URL.Path)
	}
	p.mu.Unlock()
	if slow {
		w.Header().Set("Retry-After", "1")
		answer(w, http.StatusTooManyRequests, map[string]any{"error": map[string]any{"code": "TooManyRequests", "message": "slow down",
			"errors": []any{map[string]any{"reason": "rateLimitExceeded"}}}})
		return
	}
	p.world.RLock()
	defer p.world.RUnlock()
	switch host {
	case "login.microsoftonline.com":
		p.msLogin(w, r)
	case "graph.microsoft.com":
		p.graph(w, r)
	case "download.microsoft.example":
		p.msDownload(w, r)
	case "oauth2.googleapis.com":
		p.googleToken(w, r)
	default:
		p.google(w, r, host)
	}
}

func (p *Provider) unknown(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	p.missing = append(p.missing, r.Method+" "+r.Host+r.URL.RequestURI())
	p.mu.Unlock()
	answer(w, http.StatusNotFound, map[string]any{"error": map[string]any{"code": "NotFound", "message": "no such thing: " + r.URL.Path}})
}

func answer(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// jwt is an unsigned token with claims: the fake checks only what it wrote.
func jwt(claims map[string]any) string {
	claims["exp"] = time.Now().Add(time.Hour).Unix()
	raw, _ := json.Marshal(claims)
	return base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none"}`)) + "." + base64.RawURLEncoding.EncodeToString(raw) + ".x"
}

func claimsOf(r *http.Request) map[string]any {
	parts := strings.Split(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), ".")
	if len(parts) != 3 {
		return nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	var c map[string]any
	if err != nil || json.Unmarshal(raw, &c) != nil {
		return nil
	}
	return c
}

// slice is the page of all that starts at token, and the next page's token.
func slice[T any](all []T, token string, page int) ([]T, string) {
	var from int
	_, _ = fmt.Sscan(token, &from)
	from = min(from, len(all))
	to := min(from+page, len(all))
	if to < len(all) {
		return all[from:to], fmt.Sprint(to)
	}
	return all[from:to], ""
}
