package keycloak

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"time"
)

// The platform finishes what a person asked for when they are not signed in
// (E-1211): it signs that it acts for them, and the identity gives it a token
// of theirs for that (RFC 7523, the JWT authorization grant). The identity
// keeps no sign-in of it, and nothing of the person is kept here.

const (
	// Behalf is the platform as the identity's list of who may vouch for a
	// person names it. Nobody signs in with it.
	Behalf = "cell-behalf"
	// BehalfIssuer names the platform in what it signs. Nothing answers there.
	BehalfIssuer = "https://cell-api.cell-system"
	// behalfAttr and behalfFromAttr let a client use the grant, and with whose
	// word.
	behalfAttr     = "oauth2.jwt.authorization.grant.enabled"
	behalfFromAttr = "oauth2.jwt.authorization.grant.idp"
	// behalfSetAttr says how the list was last set up: the platform may write
	// it, but not read it.
	behalfSetAttr = "cell.behalf.set"

	// LongestSession is how long someone stays signed in at most, however
	// often they come by (ssoSessionMaxLifespan in deploy/base/identity.yaml).
	LongestSession = 7 * 24 * time.Hour
)

// TrustPlatform has the identity take the platform's word for whom it acts,
// signed with one of the keys at the address keys, from the gateway's client
// alone.
func (c *Client) TrustPlatform(ctx context.Context, keys string) error {
	config := map[string]string{"issuer": BehalfIssuer, "validateSignature": "true", "useJwksUrl": "true", "jwksUrl": keys,
		"jwtAuthorizationGrantEnabled": "true", "jwtAuthorizationGrantAssertionSignatureAlg": "ES256", "jwtAuthorizationGrantAssertionReuseAllowed": "false",
		"jwtAuthorizationGrantMaxAllowedAssertionExpiration": "60", "jwtAuthorizationGrantLimitAccessTokenExp": "true"}
	raw, err := json.Marshal(config)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(raw)
	set := hex.EncodeToString(sum[:8])
	id, err := c.clientID(ctx, GatewayClient)
	if err != nil {
		return err
	}
	if id != "" {
		var have struct {
			Attributes map[string]string `json:"attributes"`
		}
		if err := c.do(ctx, http.MethodGet, "clients/"+id, nil, &have); err != nil {
			return err
		}
		if have.Attributes[behalfSetAttr] == set && have.Attributes[behalfAttr] == "true" && have.Attributes[behalfFromAttr] == Behalf {
			return nil
		}
	}
	// As an import, which the platform's right to manage the realm covers: the
	// list itself takes a right it does not have (E-390). People's links to it
	// outlast that.
	if err := c.do(ctx, http.MethodPost, "partialImport", map[string]any{"ifResourceExists": "OVERWRITE", "identityProviders": []map[string]any{{
		"alias": Behalf, "displayName": "The platform", "providerId": "jwt-authorization-grant", "enabled": true, "hideOnLogin": true, "config": config,
	}}}, nil); err != nil {
		return err
	}
	return c.ensureClient(ctx, map[string]any{"clientId": GatewayClient,
		"attributes": map[string]string{behalfAttr: "true", behalfFromAttr: Behalf, behalfSetAttr: set}})
}

// KnowPerson lets the platform's word name the account id: the identity takes
// it only for somebody linked to it, by the id, which nobody else ever gets.
func (c *Client) KnowPerson(ctx context.Context, id string) error {
	err := c.do(ctx, http.MethodPost, "users/"+id+"/federated-identity/"+Behalf,
		map[string]string{"identityProvider": Behalf, "userId": id, "userName": id}, nil)
	var e *Error
	if errors.As(err, &e) && e.Status == http.StatusConflict {
		return nil // they were already
	}
	return err
}
