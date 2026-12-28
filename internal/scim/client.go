// Package scim pushes people to an app's SCIM 2.0 Users endpoint (RFC 7643,
// RFC 7644, E-428): the one place the platform speaks the protocol.
package scim

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const (
	userSchema  = "urn:ietf:params:scim:schemas:core:2.0:User"
	contentType = "application/scim+json"
	pageSize    = 200
	// maxUsers ends a list that never does: an app that was taken over could
	// keep the operator reading (E-1075).
	maxUsers = 50_000
)

// User is a person as the app keeps them: ID is the app's, ExternalID the
// identity's subject.
type User struct {
	ID          string  `json:"id,omitempty"`
	ExternalID  string  `json:"externalId"`
	UserName    string  `json:"userName"`
	DisplayName string  `json:"displayName,omitempty"`
	Name        *Name   `json:"name,omitempty"`
	Emails      []Email `json:"emails,omitempty"`
	// Language is the one they read, as an Accept-Language value (E-1130).
	Language string `json:"preferredLanguage,omitempty"`
	Active   bool   `json:"active"`
}

type Name struct {
	Formatted string `json:"formatted,omitempty"`
}

type Email struct {
	Value   string `json:"value"`
	Primary bool   `json:"primary,omitempty"`
}

// Person builds the User the identity says someone is.
func Person(externalID, email, name, language string, active bool) User {
	u := User{ExternalID: externalID, UserName: email, Emails: []Email{{Value: email, Primary: true}}, Language: language, Active: active}
	if name != "" {
		u.DisplayName, u.Name = name, &Name{Formatted: name}
	}
	return u
}

// Email is the person's address: the primary one, else the first, else
// the userName.
func (u User) Email() string {
	for _, e := range u.Emails {
		if e.Primary {
			return e.Value
		}
	}
	if len(u.Emails) > 0 {
		return u.Emails[0].Value
	}
	return u.UserName
}

// Same tells whether the app keeps u as the identity has p. An app that
// answers with no language keeps none: that is no difference to send again.
func (u User) Same(p User) bool {
	return strings.EqualFold(u.Email(), p.Email()) && strings.EqualFold(u.UserName, p.UserName) &&
		u.Active == p.Active && (p.DisplayName == "" || u.DisplayName == p.DisplayName) &&
		(p.Language == "" || u.Language == "" || u.Language == p.Language)
}

// Client talks to one app's SCIM base (without /Users) with its bearer
// token.
type Client struct {
	Base, Token string
	HTTP        *http.Client
}

// Error is an answer that is not a success, with SCIM's detail when the
// app gave one.
type Error struct {
	Status int
	Detail string
}

func (e *Error) Error() string {
	if e.Detail != "" {
		return fmt.Sprintf("HTTP %d: %s", e.Status, e.Detail)
	}
	return fmt.Sprintf("HTTP %d", e.Status)
}

// IsNotFound reports a 404.
func IsNotFound(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Status == http.StatusNotFound
}

func (c *Client) do(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimSuffix(c.Base, "/")+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Accept", contentType)
	if in != nil {
		req.Header.Set("Content-Type", contentType)
	}
	h := c.HTTP
	if h == nil {
		h = http.DefaultClient
	}
	resp, err := h.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var e struct {
			Detail string `json:"detail"`
		}
		_ = json.Unmarshal(raw, &e)
		return &Error{Status: resp.StatusCode, Detail: e.Detail}
	}
	if out == nil || len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, out)
}

type list struct {
	TotalResults int    `json:"totalResults"`
	Resources    []User `json:"Resources"`
}

// List reads every user the app has, page by page.
func (c *Client) List(ctx context.Context) ([]User, error) {
	var all []User
	for start := 1; ; {
		var l list
		if err := c.do(ctx, http.MethodGet, "/Users?startIndex="+strconv.Itoa(start)+"&count="+strconv.Itoa(pageSize), nil, &l); err != nil {
			return nil, err
		}
		all = append(all, l.Resources...)
		start += len(l.Resources)
		if len(l.Resources) == 0 || len(all) >= l.TotalResults {
			return all, nil
		}
		if len(all) >= maxUsers {
			return nil, fmt.Errorf("the app names more than %d people", maxUsers)
		}
	}
}

// Find is the user of the subject externalID; nil when the app has none.
func (c *Client) Find(ctx context.Context, externalID string) (*User, error) {
	filter := `externalId eq "` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(externalID) + `"`
	var l list
	if err := c.do(ctx, http.MethodGet, "/Users?filter="+url.QueryEscape(filter), nil, &l); err != nil {
		return nil, err
	}
	for _, u := range l.Resources {
		if u.ExternalID == externalID {
			return &u, nil
		}
	}
	return nil, nil
}

type resource struct {
	Schemas []string `json:"schemas"`
	User
}

// Create adds u.
func (c *Client) Create(ctx context.Context, u User) error {
	u.ID = ""
	return c.do(ctx, http.MethodPost, "/Users", resource{Schemas: []string{userSchema}, User: u}, nil)
}

// Replace writes u over the app's user id.
func (c *Client) Replace(ctx context.Context, id string, u User) error {
	u.ID = id
	return c.do(ctx, http.MethodPut, "/Users/"+url.PathEscape(id), resource{Schemas: []string{userSchema}, User: u}, nil)
}

// Delete removes the app's user id; one already gone counts as deleted.
func (c *Client) Delete(ctx context.Context, id string) error {
	if err := c.do(ctx, http.MethodDelete, "/Users/"+url.PathEscape(id), nil, nil); err != nil && !IsNotFound(err) {
		return err
	}
	return nil
}

// Sync makes the app's users what the identity says: want is everyone the
// identity has for the app, active or not, and known tells whether the
// identity still has a subject at all. An entry whose subject is gone is
// deleted (first, so a person made again with the same address meets no
// leftover), one that differs is written over, a wanted active person the
// app lacks is created, and an inactive one it lacks is left out. Entries
// without an externalId are not the identity's and stay. One person the
// app refuses does not hold up the others: their errors come back
// together. Only a failed read of the app stops it.
func (c *Client) Sync(ctx context.Context, known func(externalID string) bool, want []User) error {
	have, err := c.List(ctx)
	if err != nil {
		return fmt.Errorf("reading the app's people: %w", err)
	}
	var errs []error
	byID := map[string]User{}
	for _, h := range have {
		if h.ExternalID == "" {
			continue
		}
		if !known(h.ExternalID) {
			if err := c.Delete(ctx, h.ID); err != nil {
				errs = append(errs, fmt.Errorf("deleting %s: %w", h.UserName, err))
			}
			continue
		}
		byID[h.ExternalID] = h
	}
	for _, w := range want {
		if err := ctx.Err(); err != nil { // each of the rest would say the same
			return errors.Join(append(errs, fmt.Errorf("stopped before %s: %w", w.UserName, err))...)
		}
		h, exists := byID[w.ExternalID]
		switch {
		case exists && h.Same(w):
		case exists:
			if err := c.Replace(ctx, h.ID, w); err != nil {
				errs = append(errs, fmt.Errorf("changing %s: %w", w.UserName, err))
			}
		case w.Active:
			// Matched by subject once more: one who signed in since the
			// list is in the app now and is written over.
			found, err := c.Find(ctx, w.ExternalID)
			if err == nil && found != nil {
				err = c.Replace(ctx, found.ID, w)
			} else if err == nil {
				err = c.Create(ctx, w)
			}
			if err != nil {
				errs = append(errs, fmt.Errorf("creating %s: %w", w.UserName, err))
			}
		}
	}
	return errors.Join(errs...)
}
