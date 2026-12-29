package main

import (
	"cmp"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// apps answers for every app that is only played. A program is told that all
// is well. A person in a browser signs in with the cell first, over the way
// back the app's manifest names, and then reads who the app takes them for.
// So who may open an app and who may not is up to the cell's real identity,
// at every visit: a played app remembers nobody.
type apps struct {
	n      *network
	kube   client.Client
	issuer string
	web    *http.Client
	mu     sync.Mutex
	things map[string]thing // what people keep in a played app, by the app
	drives drives
}

// thing is something people keep in a played app, such as a price list: its
// search finds it by its title, and its page shows what stands in it.
type thing struct{ Title, Text string }

// keep puts one thing into a played app, in place of the one before; without
// a title the app is empty again.
func (a *apps) keep(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if r.FormValue("title") == "" {
		delete(a.things, r.FormValue("app"))
		return
	}
	a.things[r.FormValue("app")] = thing{r.FormValue("title"), r.FormValue("text")}
}

func (a *apps) kept(app string) (thing, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	t, ok := a.things[app]
	return t, ok
}

// thingPath is where a played app shows what people keep in it.
const thingPath = "/kept"

func newApps(n *network, cfg *rest.Config, domain, ca string) (*apps, error) {
	kube, err := client.New(cfg, client.Options{})
	if err != nil {
		return nil, err
	}
	if err := cellv1.AddToScheme(kube.Scheme()); err != nil {
		return nil, err
	}
	pem, err := os.ReadFile(ca)
	if err != nil {
		return nil, err
	}
	trust := x509.NewCertPool()
	if !trust.AppendCertsFromPEM(pem) {
		return nil, errors.New("no certificate in " + ca)
	}
	entry := func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", n.service("kube-system", "traefik", "websecure").String())
	}
	return &apps{n: n, things: map[string]thing{}, kube: kube, issuer: keycloak.Issuer("https://auth." + domain),
		web: &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{DialContext: entry, TLSClientConfig: &tls.Config{RootCAs: trust, MinVersion: tls.VersionTLS12}}}}, nil
}

func (a *apps) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	at, _ := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
	ns := a.n.whose(at.AddrPort())
	if ns == "" {
		// The pod is gone since the connection was made: it ends with it.
		panic(http.ErrAbortHandler)
	}
	// What the ingress asks the cell's sign-in in front of an app is no visit
	// to the app: here it lets everyone in, once the app is real it asks.
	gate := strings.HasPrefix(r.Host, "login-proxy.")
	if name, ok := strings.CutPrefix(ns, "app-"); ok && !gate && r.Header.Get("Sec-Fetch-Mode") == "navigate" {
		title, who, to, err := a.visit(r, name)
		switch {
		case to != "":
			http.Redirect(w, r, to, http.StatusFound)
		case err != nil:
			page(w, title, "The sign-in did not work: "+err.Error())
		case who != "":
			if t, ok := a.kept(name); ok && r.URL.Query().Get("state") == thingPath {
				page(w, t.Title, t.Text)
				return
			}
			page(w, title, "Signed in as "+who)
		default:
			page(w, title, "Open to everyone")
		}
		return
	}
	if name, ok := strings.CutPrefix(ns, "app-"); ok && (a.files(w, r, name) || r.Method == http.MethodPost && a.tools(w, r, name)) {
		return
	}
	var says any = map[string]any{"status": "ok", "installed": true, "maintenance": false}
	switch host, _, _ := strings.Cut(r.Host, "."); { // the detection fetches its rules from the internet when it starts, so it is played: it has caught nobody
	case host == "cell-crowdsec" && r.URL.Path == "/v1/watchers/login":
		says = map[string]any{"token": "world", "expire": time.Now().Add(time.Hour)}
	case host == "cell-crowdsec":
		says = nil
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(says)
}

func page(w http.ResponseWriter, title, says string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = fmt.Fprintf(w, "<!doctype html><title>%[1]s</title><h1>%[1]s</h1><p>%s</p>", html.EscapeString(title), html.EscapeString(says)) //nolint:gosec // escaped
}

// visit is one visit to an app: where the browser has to go to sign in, or
// who came back from there.
func (a *apps) visit(r *http.Request, name string) (title, who, to string, err error) {
	var app cellv1.App
	if err := a.kube.Get(r.Context(), client.ObjectKey{Name: name}, &app); err != nil {
		return name, "", "", err
	}
	title = cmp.Or(app.Spec.Title, name)
	auth := app.Spec.Access.Auth
	if auth.Mode != "oidc" || len(auth.RedirectPaths) == 0 {
		return title, "", "", nil
	}
	id, secret, err := a.login(r.Context(), &app)
	if err != nil {
		return title, "", "", err
	}
	path := strings.TrimSuffix(auth.RedirectPaths[0], "*")
	back := "https://" + r.Host + path
	authorize, token, _ := keycloak.Endpoints(a.issuer)
	switch q := r.URL.Query(); {
	case r.URL.Path == path && q.Get("error") != "":
		return title, "", "", errors.New(cmp.Or(q.Get("error_description"), q.Get("error")))
	case r.URL.Path == path && q.Get("code") != "":
		who, username, err := a.who(r.Context(), token, url.Values{"grant_type": {"authorization_code"}, "code": {q.Get("code")}, "redirect_uri": {back}, "client_id": {id}, "client_secret": {secret}})
		if d := a.drives.at(&app, false); d != nil {
			who += d.shows(username)
		}
		return title, who, "", err
	}
	state := "world"
	if r.URL.Path == thingPath {
		state = thingPath
	}
	return title, "", authorize + "?" + url.Values{"response_type": {"code"}, "scope": {"openid profile email"}, "client_id": {id}, "redirect_uri": {back}, "state": {state}}.Encode(), nil
}

// login is the app's client at the cell's identity, and its secret.
func (a *apps) login(ctx context.Context, app *cellv1.App) (id, secret string, err error) {
	var keys corev1.Secret
	if err := a.kube.Get(ctx, client.ObjectKey{Namespace: "app-" + app.Name, Name: "oidc"}, &keys); err != nil {
		return "", "", err
	}
	of := app.Spec.Access.Auth.SecretKeys
	return string(keys.Data[cmp.Or(of.ClientID, "clientId")]), string(keys.Data[cmp.Or(of.ClientSecret, "clientSecret")]), nil
}

// who trades the code a browser brought for the person's name, and the one
// they sign in with.
func (a *apps) who(ctx context.Context, token string, form url.Values) (name, username string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, token, strings.NewReader(form.Encode()))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := a.web.Do(req)
	if err != nil {
		return "", "", err
	}
	defer func() { _ = resp.Body.Close() }()
	var got struct {
		ID    string `json:"id_token"`
		Error string `json:"error_description"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		return "", "", err
	}
	parts := strings.Split(got.ID, ".")
	if len(parts) != 3 {
		return "", "", fmt.Errorf("%s %s", resp.Status, got.Error)
	}
	// It comes straight from the identity: nothing to check.
	data, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", "", err
	}
	var person struct {
		Name     string `json:"name"`
		Username string `json:"preferred_username"`
	}
	err = json.Unmarshal(data, &person)
	return person.Name, person.Username, err
}
