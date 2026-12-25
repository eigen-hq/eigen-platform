package keycloak

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// The client of a person's assistant in the cell (E-504): an assistant's
// client like any other (createAssistant), made by the platform for the
// console's switch, with the console's page as its one redirect.

// OwnAssistant makes sure the client clientID exists with name and redirect.
func (c *Client) OwnAssistant(ctx context.Context, clientID, name, redirect string) error {
	if !IsAssistant(clientID) {
		return fmt.Errorf("assistant %q: %w", clientID, ErrNotFound)
	}
	id, err := c.clientUUID(ctx, clientID)
	if err != nil {
		return err
	}
	if id == "" {
		return c.createAssistant(ctx, clientID, name, []string{redirect}, nil)
	}
	return c.do(ctx, http.MethodPut, "clients/"+id, map[string]any{"clientId": clientID, "name": name, "redirectUris": []string{redirect}}, nil)
}

// RemoveOwnAssistant deletes the client, and with it every sign-in of it.
func (c *Client) RemoveOwnAssistant(ctx context.Context, clientID string) error {
	if !IsAssistant(clientID) {
		return fmt.Errorf("assistant %q: %w", clientID, ErrNotFound)
	}
	id, err := c.clientUUID(ctx, clientID)
	if err != nil || id == "" {
		return err
	}
	return c.deleteGone(ctx, "clients/"+id)
}

// RedeemAssistant trades the code the person's browser brought back for
// the client's tokens and returns the refresh token (an offline one, as
// the code asked for offline_access) and whose it is.
func (c *Client) RedeemAssistant(ctx context.Context, clientID, code, verifier, redirect string) (refresh, username string, err error) {
	form := url.Values{"grant_type": {"authorization_code"}, "client_id": {clientID}, "code": {code},
		"redirect_uri": {redirect}, "code_verifier": {verifier}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, Issuer(c.BaseURL)+"/protocol/openid-connect/token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("%w: %w", ErrAway, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return "", "", &Error{Method: http.MethodPost, Path: "token", Status: resp.StatusCode, Body: string(body)}
	}
	var tok struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	if err := json.Unmarshal(body, &tok); err != nil || tok.RefreshToken == "" {
		return "", "", fmt.Errorf("keycloak: the assistant's sign-in came without a refresh token")
	}
	// The token comes straight from the identity: its claims need no
	// check of the signature here.
	parts := strings.Split(tok.AccessToken, ".")
	var claims struct {
		Username string `json:"preferred_username"`
	}
	if len(parts) != 3 {
		return "", "", fmt.Errorf("keycloak: the assistant's access token is no JWT")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || json.Unmarshal(raw, &claims) != nil || claims.Username == "" {
		return "", "", fmt.Errorf("keycloak: the assistant's access token names nobody")
	}
	return tok.RefreshToken, claims.Username, nil
}

// clientUUID is the id of the client clientID, "" when there is none.
func (c *Client) clientUUID(ctx context.Context, clientID string) (string, error) {
	var cs []assistantRep
	if err := c.do(ctx, http.MethodGet, "clients?clientId="+esc(clientID), nil, &cs); err != nil {
		return "", err
	}
	if i := slices.IndexFunc(cs, func(x assistantRep) bool { return x.ClientID == clientID }); i >= 0 {
		return cs[i].ID, nil
	}
	return "", nil
}
