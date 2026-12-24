package keycloak

import (
	"context"
	"fmt"
	"net/http"
)

// SwitchClient is the client the platform signs in with as the people it
// makes accounts for while a company moves over from Microsoft or Google
// (E-960), to put their files and calendars into their apps. It works only
// with the password the platform gave the account, so it ends for each
// person with their own first password, and for all with the move.
const SwitchClient = "cell-switch"

// EnsureSwitchClient registers it. The cell's own password sign-in for
// programs wants a second factor from everyone, which nobody new has yet:
// this client asks for one only where a person set it up. So only the
// platform may use it, with a secret of the client's own.
func (c *Client) EnsureSwitchClient(ctx context.Context) error {
	const plain = "direct grant" // Keycloak's own
	flow, err := c.flowID(ctx, plain)
	if err != nil {
		return err
	}
	if flow == "" {
		return fmt.Errorf("keycloak: the sign-in flow %q is missing", plain)
	}
	return c.ensureClient(ctx, map[string]any{
		"clientId": SwitchClient, "name": "Moving over from Microsoft or Google", "publicClient": false,
		"standardFlowEnabled": false, "directAccessGrantsEnabled": true,
		"implicitFlowEnabled": false, "serviceAccountsEnabled": false,
		"redirectUris": []string{}, "webOrigins": []string{}, "attributes": map[string]string{},
		"authenticationFlowBindingOverrides": map[string]any{"direct_grant": flow},
	}, groupsMapper, audienceMapper("platform audience", PlatformClient))
}

// SwitchSecret is what the platform proves itself with as that client.
func (c *Client) SwitchSecret(ctx context.Context) (string, error) {
	id, err := c.clientID(ctx, SwitchClient)
	if err != nil {
		return "", err
	}
	if id == "" {
		return "", fmt.Errorf("client %q: %w", SwitchClient, ErrNotFound)
	}
	var cred struct {
		Value string `json:"value"`
	}
	err = c.do(ctx, http.MethodGet, "clients/"+id+"/client-secret", nil, &cred)
	return cred.Value, err
}

// SwitchPassword gives somebody who never signed in the password the
// platform signs in with as them. Their invite still sets their own.
func (c *Client) SwitchPassword(ctx context.Context, username, password string) error {
	u, err := c.person(ctx, username)
	if err != nil {
		return err
	}
	if fs, err := c.factors(ctx, u.ID); err != nil {
		return err
	} else if len(fs) > 0 {
		return fmt.Errorf("user %q has a second factor, so somebody uses the account", username)
	}
	return c.setPassword(ctx, u.ID, password, false)
}

// RemoveSwitchClient ends every sign-in made with it.
func (c *Client) RemoveSwitchClient(ctx context.Context) error {
	id, err := c.clientID(ctx, SwitchClient)
	if err != nil || id == "" {
		return err
	}
	return c.deleteGone(ctx, "clients/"+id)
}
