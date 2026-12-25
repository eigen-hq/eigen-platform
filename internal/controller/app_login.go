package controller

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync/atomic"
	"time"

	corev1 "k8s.io/api/core/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// ensureLogin registers the app with the identity once per spec generation.
// hosts are the names people sign in at, the cell's first; launch is the
// app's address.
func (r *AppReconciler) ensureLogin(ctx context.Context, app *cellv1.App, cfg cell.Config, hosts []string, launch string, data map[string]any) error {
	ns := Namespace(app.Name)
	authURL := "https://" + cfg.Host("auth")
	issuer := keycloak.Issuer(authURL)
	mode := app.Spec.Access.Auth.Mode
	switch mode {
	case "oidc":
		idKey, secretKey, err := secretKeyNames(app)
		if err != nil {
			return err
		}
		creds, err := r.ensureSecret(ctx, ns, oidcSecret, corev1.SecretTypeOpaque,
			map[string]string{idKey: app.Name, secretKey: token()})
		if err != nil {
			return err
		}
		clientID, clientSecret := string(creds[idKey]), string(creds[secretKey])
		if clientID == "" || clientSecret == "" {
			return fmt.Errorf("secret %s/%s lacks keys %s and %s", ns, oidcSecret, idKey, secretKey)
		}
		authorize, tokenURL, userinfo := keycloak.Endpoints(issuer)
		auth := map[string]any{
			"issuer": issuer, "discoveryUrl": issuer + "/.well-known/openid-configuration",
			"authorizeUrl": authorize, "tokenUrl": tokenURL, "userinfoUrl": userinfo,
			"clientId": clientID, "secretName": oidcSecret,
			// The azp of the tokens the MCP gateway sends the app's tools
			// (E-445): the app pins it.
			"gatewayClientId": keycloak.GatewayClient,
		}
		if len(app.Spec.Access.PlatformAPI) > 0 {
			// What the app's client exchanges a person's token at and for,
			// and where it calls the platform with it (E-445).
			auth["platformApi"] = map[string]any{"url": "https://" + cfg.Host("api"), "audience": keycloak.PlatformClient, "scope": keycloak.PlatformScope}
		}
		// What the app's client exchanges a person's token for (no
		// audience: it would drop the person's app roles the gateway
		// checks), and where it then calls the other apps' tools (E-529).
		// Empty without a grant, so a manifest from a repository can read
		// them on every cell; a grant fills them in (#606).
		auth["appTools"] = map[string]any{"url": "", "scope": ""}
		if len(app.Spec.Access.AppTools) > 0 {
			auth["appTools"] = map[string]any{"url": "https://" + cfg.Host("mcp") + appToolsWay, "scope": keycloak.AppToolsScope}
		}
		if app.Spec.Access.PlatformEvents != nil {
			// The API reads the key from here at each event (E-495).
			if _, err := r.ensureSecret(ctx, ns, cell.AppEventsSecret, corev1.SecretTypeOpaque, map[string]string{cell.AppEventsKey: eventsKey()}); err != nil {
				return err
			}
			auth["platformEvents"] = map[string]any{"secretName": cell.AppEventsSecret}
		}
		data["auth"] = auth
		clients := map[string]any{}
		for _, c := range app.Spec.Access.Clients {
			clients[c.Name] = map[string]any{"clientId": nativeClient(app, c.Name)}
		}
		data["clients"] = clients
		if r.loginCurrent(app, launch) {
			return nil
		}
		var redirects []string
		for _, h := range hosts {
			for _, p := range app.Spec.Access.Auth.RedirectPaths {
				redirects = append(redirects, "https://"+h+p)
			}
		}
		// The identity posts logout tokens to the app's service inside the
		// cell (E-428): one address whatever names the app has, no
		// certificate to trust.
		var backchannel string
		sessionRequired := false
		if b := app.Spec.Access.Auth.BackchannelLogout; b != nil {
			if backchannel, err = serviceURL(app, data, b.Path); err != nil {
				return err
			}
			sessionRequired = b.SessionRequired
		}
		if err := r.Identity.EnsureOIDC(ctx, keycloak.OIDC{
			Slug: app.Name, Title: app.Spec.Title, LaunchURL: "https://" + launch, Origins: origins(hosts),
			ClientSecret: clientSecret, RedirectURIs: redirects,
			BackchannelLogoutURL: backchannel, BackchannelSessionRequired: sessionRequired,
			PlatformAPI: len(app.Spec.Access.PlatformAPI) > 0,
			AppTools:    appTools(app),
			Mailboxes:   app.Spec.Needs.Mailboxes,
		}); err != nil {
			return err
		}
		// The app's own clients on people's devices (E-331): public, their
		// tokens for the app; each restricted to the app's groups at once.
		for _, c := range app.Spec.Access.Clients {
			id := nativeClient(app, c.Name)
			if err := r.Identity.EnsureOIDC(ctx, keycloak.OIDC{
				Slug: id, Title: cmp.Or(app.Spec.Title, app.Name) + " (" + c.Name + ")",
				Public: true, RedirectURIs: clientRedirects(c, hosts), Audience: app.Name,
			}); err != nil {
				return err
			}
			if err := r.Identity.EnsureAccess(ctx, id, cell.OpensTo(&app.Spec), app.Spec.Owner, guestsOf(app)); err != nil {
				return fmt.Errorf("access groups of client %s: %w", c.Name, err)
			}
		}
	case "proxy":
		creds, err := r.ensureSecret(ctx, ns, loginProxy, corev1.SecretTypeOpaque,
			map[string]string{"client-secret": token(), "cookie-secret": token()[:32]})
		if err != nil {
			return err
		}
		if r.loginCurrent(app, launch) {
			return nil
		}
		var redirects []string
		for _, h := range hosts {
			redirects = append(redirects, "https://"+h+"/oauth2/callback")
		}
		if err := r.Identity.EnsureOIDC(ctx, keycloak.OIDC{
			Slug: app.Name, Title: app.Spec.Title, LaunchURL: "https://" + launch, Origins: origins(hosts),
			ClientSecret: string(creds["client-secret"]), RedirectURIs: redirects,
		}); err != nil {
			return err
		}
	}
	if proxied(app) && mode != "proxy" && (mode == "oidc" || !r.loginCurrent(app, launch)) {
		// The proxy in front while the app waits for its setup (E-420), or
		// while its reach is only people signed in to the cell (E-528).
		creds, err := r.ensureSecret(ctx, ns, loginProxy, corev1.SecretTypeOpaque,
			map[string]string{"client-secret": token(), "cookie-secret": token()[:32]})
		if err != nil {
			return err
		}
		var redirects []string
		for _, h := range hosts {
			redirects = append(redirects, "https://"+h+"/oauth2/callback")
		}
		title := cmp.Or(app.Spec.Title, app.Name) + " (sign-in)"
		if app.Spec.Guarded() {
			title = cmp.Or(app.Spec.Title, app.Name) + " (setup)"
		}
		if err := r.Identity.EnsureOIDC(ctx, keycloak.OIDC{
			Slug: setupClient(app), Title: title, LaunchURL: "https://" + launch, Origins: origins(hosts),
			ClientSecret: string(creds["client-secret"]), RedirectURIs: redirects,
		}); err != nil {
			return err
		}
		if err := r.Identity.EnsureAccess(ctx, setupClient(app), cell.OpensTo(&app.Spec), "", guestsOf(app)); err != nil {
			return fmt.Errorf("access through the cell login: %w", err)
		}
	}
	if mode != "none" {
		if err := r.Identity.EnsureAccess(ctx, app.Name, cell.OpensTo(&app.Spec), app.Spec.Owner, guestsOf(app)); err != nil {
			return fmt.Errorf("access groups: %w", err)
		}
		// The gateway opens a restricted app's tools by the access role in
		// the person's token.
		if app.Spec.MCP != nil && (len(cell.OpensTo(&app.Spec)) > 0 || app.Spec.Owner != "") {
			if err := r.Identity.ScopeAccess(ctx, app.Name); err != nil {
				return fmt.Errorf("gateway access: %w", err)
			}
		}
	}
	// Clients the app no longer declares go.
	var own []cellv1.ClientStatus
	for _, c := range app.Spec.Access.Clients {
		own = append(own, cellv1.ClientStatus{Name: c.Name, ClientID: nativeClient(app, c.Name), Issuer: issuer})
	}
	for _, c := range app.Status.Clients {
		if !slices.ContainsFunc(own, func(o cellv1.ClientStatus) bool { return o.ClientID == c.ClientID }) {
			if err := r.Identity.Delete(ctx, c.ClientID); err != nil {
				return fmt.Errorf("client %s: %w", c.Name, err)
			}
		}
	}
	app.Status.Clients = own
	r.loginSynced.Store(app.Name, loginSync{generation: app.Generation, launch: launch, at: r.now(), says: loginSays(app, launch)})
	r.condition(app, condLogin, true, "Ready", mode)
	return nil
}

// secretKeyNames returns the key names of the OIDC client secret. Equal
// names would store the client secret as the (public) client ID.
func secretKeyNames(app *cellv1.App) (id, secret string, err error) {
	id, secret = app.Spec.Access.Auth.SecretKeys.ClientID, app.Spec.Access.Auth.SecretKeys.ClientSecret
	if id == "" {
		id = "clientId"
	}
	if secret == "" {
		secret = "clientSecret"
	}
	if id == secret {
		return "", "", fmt.Errorf("access.auth.secretKeys: clientId and clientSecret are both %q", id)
	}
	return id, secret, nil
}

type loginSync struct {
	generation int64
	// launch is the address the client was written with: the app's own
	// domain going live rewrites it.
	launch string
	at     time.Time
	// says is what the app's spec said about its login then (loginSays).
	says string
}

// loginSays is all of the app's spec that its login in the identity follows.
func loginSays(app *cellv1.App, launch string) string {
	s := app.Spec
	b, _ := json.Marshal([]any{launch, s.Title, s.Owner, s.Access, s.Needs.Mailboxes, s.MCP != nil, s.Guarded(), s.RulesSignIn()})
	return string(b)
}

// loginStands tells whether the identity already holds the app's login as its
// spec wants it, so the app needs no word with an identity that is away
// (E-1056). Anything else about it, such as fewer people, waits: what an app
// shows as done is done.
func (r *AppReconciler) loginStands(app *cellv1.App, launch string) bool {
	c := apimeta.FindStatusCondition(app.Status.Conditions, condLogin)
	if c == nil || c.Status != metav1.ConditionTrue {
		return false
	}
	v, ok := r.loginSynced.Load(app.Name)
	return c.ObservedGeneration == app.Generation || ok && v.(loginSync).says == loginSays(app, launch)
}

// signInAway is what an app waits for while the identity does not answer.
const signInAway = "the cell's sign-in does not answer right now, mostly because it restarts; the app goes on by itself once it does"

// lastSaid is the last answer the identity gave, which stands while it is away.
type lastSaid[T any] struct{ atomic.Pointer[T] }

func (l *lastSaid[T]) or(v T, err error) (T, error) {
	if err == nil {
		l.Store(&v)
	} else if was := l.Load(); was != nil && errors.Is(err, keycloak.ErrAway) {
		return *was, nil
	}
	return v, err
}

// origins are the https addresses of hosts.
func origins(hosts []string) []string {
	out := make([]string, len(hosts))
	for i, h := range hosts {
		out[i] = "https://" + h
	}
	return out
}

// loginResync is how often a login client is rewritten without spec changes.
const loginResync = 10 * time.Minute

func (r *AppReconciler) loginCurrent(app *cellv1.App, launch string) bool {
	v, ok := r.loginSynced.Load(app.Name)
	if !ok {
		return false
	}
	s := v.(loginSync)
	return s.generation == app.Generation && s.launch == launch && r.now().Sub(s.at) < loginResync
}

// appTools is the gateway's client when the app uses other apps' tools
// for people (E-529), else "".
func appTools(app *cellv1.App) string {
	if len(app.Spec.Access.AppTools) == 0 {
		return ""
	}
	return keycloak.GatewayClient
}

// guestsOf is the app whose people from outside may sign in to it (E-939):
// none while it waits for its setup, when only the cell's admins do (E-420).
func guestsOf(app *cellv1.App) string {
	if app.Spec.Guarded() {
		return ""
	}
	return app.Name
}
