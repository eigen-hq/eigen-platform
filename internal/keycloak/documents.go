package keycloak

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Assistants known by their client ID metadata document (E-438, the OAuth
// draft "Client ID Metadata Document"): the client ID is an https address
// where the assistant's maker publishes its name and redirect addresses.
// The cell keeps a client of that ID, made from the document, so the
// sign-in and token endpoints stay Keycloak's own.

// fetchedAttr is when the cell last read an assistant's document, in Unix
// seconds.
const fetchedAttr = "cell.fetched"

// ErrDocument is a client ID metadata document the cell refuses.
var ErrDocument = errors.New("client document refused")

// Document is what the cell keeps of an assistant's document.
type Document struct {
	// URL is the document's address and the client's ID.
	URL string
	// Name is what the consent page shows: the name its maker gives, with
	// the host that vouches for it.
	Name      string
	Redirects []string
}

// DocumentURL tells whether a client ID is the address of a document: https,
// a path, no user, fragment or dot segment, ASCII host.
func DocumentURL(clientID string) bool {
	u, err := url.Parse(clientID)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" ||
		strings.ContainsFunc(u.Host, func(r rune) bool { return r > unicode.MaxASCII }) {
		return false
	}
	segs := strings.Split(u.Path, "/")
	return u.Path != "" && u.Path != "/" && !slices.Contains(segs, ".") && !slices.Contains(segs, "..")
}

// ParseDocument checks an assistant's document as fetched from its address.
func ParseDocument(address string, body []byte) (Document, error) {
	var d struct {
		ClientID     string   `json:"client_id"`
		ClientName   string   `json:"client_name"`
		RedirectURIs []string `json:"redirect_uris"`
		AuthMethod   string   `json:"token_endpoint_auth_method"`
		AuthMethods  []string `json:"token_endpoint_auth_methods_supported"`
		GrantTypes   []string `json:"grant_types"`
		Secret       *string  `json:"client_secret"`
	}
	if err := json.Unmarshal(body, &d); err != nil {
		return Document{}, fmt.Errorf("%w: it is no JSON object: %v", ErrDocument, err)
	}
	switch methods := d.AuthMethods; {
	case d.ClientID != address:
		return Document{}, fmt.Errorf("%w: its client_id %q is not its address", ErrDocument, d.ClientID)
	case d.Secret != nil:
		return Document{}, fmt.Errorf("%w: it carries a client_secret, which a published document must not", ErrDocument)
	case len(methods) == 0 && d.AuthMethod != "" && d.AuthMethod != "none",
		len(methods) > 0 && !slices.Contains(methods, "none"):
		// The draft's default is none; a key (private_key_jwt) the cell
		// does not check for assistants yet.
		return Document{}, fmt.Errorf("%w: it signs in only with a key or a secret, and the cell takes assistants without one (token_endpoint_auth_method none)", ErrDocument)
	case len(d.GrantTypes) > 0 && !slices.Contains(d.GrantTypes, "authorization_code"):
		return Document{}, fmt.Errorf("%w: its grant_types lack authorization_code, the sign-in through the browser", ErrDocument)
	}
	keep, hosts, _, err := redirectsOf(d.RedirectURIs)
	if err != nil {
		return Document{}, fmt.Errorf("%w: %w", ErrDocument, err)
	}
	u, _ := url.Parse(address)
	host := u.Hostname()
	// Where the sign-in returns shows too when it is not the document's
	// host: a document on a shared host (a code site, a bucket) vouches
	// for nobody.
	at := host
	if other := slices.DeleteFunc(hosts, func(h string) bool { return h == host }); len(other) > 0 {
		at += ", signs in at " + strings.Join(other, " and ")
	}
	name := at
	if n := assistantName(d.ClientName); n != "" {
		name = n + " (" + at + ")"
	}
	if len(name) > 160 {
		return Document{}, fmt.Errorf("%w: its redirect_uris name too many hosts", ErrDocument)
	}
	return Document{URL: address, Name: name, Redirects: keep}, nil
}

// DocumentFetched says when the cell last read the document of the
// assistant whose client ID is address; false when it keeps no client.
func (c *Client) DocumentFetched(ctx context.Context, address string) (time.Time, bool, error) {
	k, err := c.documentClient(ctx, address)
	if err != nil || k == nil {
		return time.Time{}, false, err
	}
	at, _ := strconv.ParseInt(k.Attributes[fetchedAttr], 10, 64)
	return time.Unix(at, 0), true, nil
}

// EnsureDocument makes or updates the client of an assistant's document.
func (c *Client) EnsureDocument(ctx context.Context, d Document) error {
	now := map[string]string{fetchedAttr: strconv.FormatInt(time.Now().Unix(), 10)}
	k, err := c.documentClient(ctx, d.URL)
	if err != nil {
		return err
	}
	if k == nil {
		err := c.createAssistant(ctx, d.URL, d.Name, d.Redirects, now)
		// Another sign-in made it a moment ago: update that one.
		var e *Error
		if err == nil || !errors.As(err, &e) || e.Status != http.StatusConflict {
			return err
		}
		if k, err = c.documentClient(ctx, d.URL); err != nil || k == nil {
			return errors.Join(err, fmt.Errorf("client %q: %w", d.URL, ErrNotFound))
		}
	}
	// The attributes go whole, so the client's own (PKCE, token life,
	// registration time) come along.
	attrs := maps.Clone(k.Attributes)
	if attrs == nil {
		attrs = map[string]string{}
	}
	maps.Copy(attrs, now)
	return c.do(ctx, http.MethodPut, "clients/"+k.ID, map[string]any{"name": d.Name, "redirectUris": d.Redirects, "attributes": attrs}, nil)
}

func (c *Client) documentClient(ctx context.Context, address string) (*assistantRep, error) {
	var cs []assistantRep
	if err := c.do(ctx, http.MethodGet, "clients?clientId="+esc(address), nil, &cs); err != nil {
		return nil, err
	}
	if i := slices.IndexFunc(cs, func(x assistantRep) bool { return x.ClientID == address }); i >= 0 {
		return &cs[i], nil
	}
	return nil, nil
}

// Discovery is the realm's OpenID Connect metadata, with its public
// addresses.
func (c *Client) Discovery(ctx context.Context) (map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/realms/"+Realm+"/.well-known/openid-configuration", nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrAway, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<10))
		return nil, &Error{Method: http.MethodGet, Path: "the identity's metadata", Status: resp.StatusCode, Body: string(body)}
	}
	var m map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		return nil, fmt.Errorf("identity metadata: %w", err)
	}
	return m, nil
}
