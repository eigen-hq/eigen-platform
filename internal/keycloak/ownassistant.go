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
	"strconv"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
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

// inCell tells the client of an assistant that runs in the cell from one that
// registered from outside, whose id is letters and digits alone.
func inCell(clientID string) bool {
	return strings.HasPrefix(clientID, AssistantPrefix+cell.AssistantAccountPrefix)
}

// sessionAttr names, on the client of an assistant in the cell, the sign-in
// the assistant itself holds. Anybody who knows the password can sign in at
// that client from a browser of their own; theirs is another one.
const sessionAttr = "cell.session"

// KeepAssistant writes down that the assistant holds the sign-in of refresh,
// which RedeemAssistant returned.
func (c *Client) KeepAssistant(ctx context.Context, clientID, refresh string) error {
	var claims struct {
		Session string `json:"sid"`
	}
	parts := strings.Split(refresh, ".")
	if len(parts) != 3 {
		return fmt.Errorf("keycloak: the assistant's refresh token is no JWT")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || json.Unmarshal(raw, &claims) != nil || claims.Session == "" {
		return fmt.Errorf("keycloak: the assistant's refresh token names no session")
	}
	k, err := c.assistantRepOf(ctx, clientID)
	if err != nil {
		return err
	}
	if k == nil {
		return fmt.Errorf("assistant %q: %w", clientID, ErrNotFound)
	}
	return c.do(ctx, http.MethodPut, "clients/"+k.ID, map[string]any{"clientId": clientID, "attributes": map[string]string{sessionAttr: claims.Session}}, nil)
}

// lasting are the sign-ins of the account id at a client that outlast its
// browser.
func (c *Client) lasting(ctx context.Context, id, uuid string) ([]session, error) {
	var ss []session
	err := c.do(ctx, http.MethodGet, "users/"+id+"/offline-sessions/"+uuid, nil, &ss)
	if notFound(err) {
		err = nil
	}
	return ss, err
}

// SignedInAssistant tells whether the assistant clientID in the cell is signed
// in to the account id with access that still renews: used since its person
// was last signed out everywhere (User.SignedOut), which ends what was given
// before. That is kept to the second, so all of its second is before.
func (c *Client) SignedInAssistant(ctx context.Context, id, clientID string, signedOut time.Time) (bool, error) {
	k, err := c.assistantRepOf(ctx, clientID)
	if err != nil || k == nil {
		return false, err
	}
	ss, err := c.lasting(ctx, id, k.ID)
	return slices.ContainsFunc(ss, func(s session) bool {
		holds := k.Attributes[sessionAttr]
		return (holds == "" || s.ID == holds) && time.UnixMilli(s.LastAccess).After(signedOut)
	}), err
}

// EndOutsideAssistants signs people out of their assistants outside the cell
// where they gave themselves a new password or signed out their other devices
// since since: whoever knew the old one may have connected one (E-1600), also
// as the client of the assistant in the cell. What the one in the cell holds
// stays, and what they connected after that. It returns how many ended.
func (c *Client) EndOutsideAssistants(ctx context.Context, since time.Time) (int, error) {
	last := map[string]time.Time{}
	for page := 0; ; page += 1000 {
		q := url.Values{"type": {"UPDATE_PASSWORD", "LOGOUT"}, "dateFrom": {strconv.FormatInt(since.UnixMilli(), 10)}, "first": {strconv.Itoa(page)}, "max": {"1000"}}
		var part []struct {
			Time    int64             `json:"time"`
			Type    string            `json:"type"`
			UserID  string            `json:"userId"`
			Details map[string]string `json:"details"`
		}
		if err := c.do(ctx, http.MethodGet, "events?"+q.Encode(), nil, &part); err != nil {
			return 0, err
		}
		for _, e := range part {
			if e.Type == "LOGOUT" && e.Details["logout_triggered_by_required_action"] == "" && e.Details["logout_triggered_by_action_token"] == "" {
				continue
			}
			if at := time.UnixMilli(e.Time); e.UserID != "" && at.After(last[e.UserID]) {
				last[e.UserID] = at
			}
		}
		if len(part) < 1000 {
			break
		}
	}
	n := 0
	for id, at := range last {
		var cs []struct {
			ClientID string `json:"clientId"`
			Created  int64  `json:"createdDate"`
		}
		// An account removed since has none.
		if err := c.do(ctx, http.MethodGet, "users/"+id+"/consents", nil, &cs); err != nil && !notFound(err) {
			return n, err
		}
		for _, k := range cs {
			if !IsAssistant(k.ClientID) || time.UnixMilli(k.Created).After(at) {
				continue
			}
			ended, err := c.endBefore(ctx, id, k.ClientID, at)
			if err != nil {
				return n, err
			}
			if ended {
				n++
			}
		}
	}
	return n, nil
}

// endBefore ends the sign-ins of the account id at an assistant's client from
// before at, but the one an assistant in the cell holds: with the consent
// where none is left to keep.
func (c *Client) endBefore(ctx context.Context, id, clientID string, at time.Time) (bool, error) {
	k, err := c.assistantRepOf(ctx, clientID)
	if err != nil || k == nil {
		return false, err
	}
	ss, err := c.lasting(ctx, id, k.ID)
	if err != nil {
		return false, err
	}
	old := slices.DeleteFunc(slices.Clone(ss), func(s session) bool {
		return !time.UnixMilli(s.Start).Before(at) || inCell(clientID) && s.ID == k.Attributes[sessionAttr]
	})
	if len(old) == len(ss) {
		return true, c.deleteGone(ctx, "users/"+id+"/consents/"+esc(clientID))
	}
	for _, s := range old {
		if err := c.deleteGone(ctx, "sessions/"+esc(s.ID)+"?isOffline=true"); err != nil {
			return false, err
		}
	}
	return len(old) > 0, nil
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
	k, err := c.assistantRepOf(ctx, clientID)
	if err != nil || k == nil {
		return "", err
	}
	return k.ID, nil
}

// assistantRepOf is the client clientID, nil when there is none.
func (c *Client) assistantRepOf(ctx context.Context, clientID string) (*assistantRep, error) {
	var cs []assistantRep
	if err := c.do(ctx, http.MethodGet, "clients?clientId="+esc(clientID), nil, &cs); err != nil {
		return nil, err
	}
	if i := slices.IndexFunc(cs, func(x assistantRep) bool { return x.ClientID == clientID }); i >= 0 {
		return &cs[i], nil
	}
	return nil, nil
}
