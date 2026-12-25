package keycloak

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"time"
)

// resetFlow is the way back in for someone who forgot their password
// (E-933): they name themselves, a link goes to the address on file, and
// behind it they choose a new one.
const resetFlow = "cell-reset"

// resetValid is how long the link works, as the page says
// (login.messages_en.properties).
const resetValid = time.Hour

// signInTime is how long each page of a sign-in waits for the person. They
// may have to find and install an app for the second factor, or type slowly:
// Keycloak's own five minutes for a new password or a second factor are too
// short for that (E-1091).
const signInTime = time.Hour

// resetRealm is what the realm says about it.
type resetRealm struct {
	Flow    string `json:"resetCredentialsFlow"`
	Allowed bool   `json:"resetPasswordAllowed"`
	Valid   int    `json:"actionTokenGeneratedByUserLifespan"`
	ByMail  bool   `json:"loginWithEmailAllowed"`
	SignIn  int    `json:"accessCodeLifespanLogin"`
	Action  int    `json:"accessCodeLifespanUserAction"`
	SMTP    smtp   `json:"smtpServer"`
}

// EnsureForgotten sets up the way back in, and the sign-in page offers it
// while the cell sends mail. It changes only what is missing.
//
// Keycloak's own flow does not do: it takes a mail for the second factor
// too, and it signs in whoever comes from the link, past the sign-in rules
// of the app they came for. Here the link opens nothing but a new password;
// then they sign in like everyone, second factor included.
//
// People also sign in with their mail address, which is what they remember.
func (c *Client) EnsureForgotten(ctx context.Context) error {
	var flows []struct {
		Alias string `json:"alias"`
	}
	if err := c.do(ctx, http.MethodGet, "authentication/flows", nil, &flows); err != nil {
		return err
	}
	if !slices.ContainsFunc(flows, func(f struct {
		Alias string `json:"alias"`
	}) bool {
		return f.Alias == resetFlow
	}) {
		if _, err := c.create(ctx, "authentication/flows", map[string]any{"alias": resetFlow, "providerId": "basic-flow", "topLevel": true, "builtIn": false,
			"description": "A forgotten password: a link to the address on file, then a new one (E-933)"}); err != nil {
			return err
		}
	}
	for _, s := range []struct {
		provider string
		config   map[string]string
	}{
		{"reset-credentials-choose-user", nil},
		{"reset-credential-email", map[string]string{"force-login": "true"}},
		{"reset-password", nil},
	} {
		if err := c.ensureStep(ctx, resetFlow, s.provider, "", s.config); err != nil {
			return err
		}
	}
	var r resetRealm
	if err := c.do(ctx, http.MethodGet, "", nil, &r); err != nil {
		return err
	}
	valid, wait := int(resetValid.Seconds()), int(signInTime.Seconds())
	if r.Flow != resetFlow || !r.ByMail || r.Valid != valid || r.SignIn != wait || r.Action != wait {
		if err := c.do(ctx, http.MethodPut, "", map[string]any{"resetCredentialsFlow": resetFlow, "loginWithEmailAllowed": true, "actionTokenGeneratedByUserLifespan": valid,
			"accessCodeLifespanLogin": wait, "accessCodeLifespanUserAction": wait}, nil); err != nil {
			return err
		}
		// The operator may have set the mail meanwhile.
		if err := c.do(ctx, http.MethodGet, "", nil, &r); err != nil {
			return err
		}
	}
	if sends := r.SMTP.Host != ""; r.Allowed != sends {
		return c.do(ctx, http.MethodPut, "", map[string]any{"resetPasswordAllowed": sends}, nil)
	}
	return nil
}

// ensureStep adds the required step provider with config to flow, unless
// it is there; as tells it from another step of the provider there.
func (c *Client) ensureStep(ctx context.Context, flow, provider, as string, config map[string]string) error {
	alias := flow + " " + provider
	if as != "" {
		alias += " " + as
	}
	step, err := c.flowProvider(ctx, flow, provider, alias)
	if err != nil {
		return err
	}
	if step == nil {
		if err := c.do(ctx, http.MethodPost, "authentication/flows/"+esc(flow)+"/executions/execution", map[string]string{"provider": provider}, nil); err != nil {
			return err
		}
		if step, err = c.flowProvider(ctx, flow, provider, alias); err != nil {
			return err
		}
		if step == nil {
			return fmt.Errorf("keycloak: step %q of %q is missing after its creation", provider, flow)
		}
	}
	if err := c.require(ctx, flow, step, "REQUIRED"); err != nil {
		return err
	}
	if config == nil {
		return nil
	}
	cfg, _ := step["authenticationConfig"].(string)
	if cfg == "" {
		id, _ := step["id"].(string)
		return c.do(ctx, http.MethodPost, "authentication/executions/"+id+"/config", map[string]any{"alias": alias, "config": config}, nil)
	}
	var has struct {
		Config map[string]string `json:"config"`
	}
	if err := c.do(ctx, http.MethodGet, "authentication/config/"+cfg, nil, &has); err != nil || maps.Equal(has.Config, config) {
		return err
	}
	return c.do(ctx, http.MethodPut, "authentication/config/"+cfg, map[string]any{"id": cfg, "alias": alias, "config": config}, nil)
}
