package keycloak

import (
	"context"
	"net/http"
	"slices"
)

// People's mailboxes for apps (E-444). The login client of an app that
// reaches people's mailboxes has the client scope MailScope by default.
// The scope maps the realm role mailboxRole, which the platform gives
// exactly the people with a mailbox, so Keycloak leaves the scope and its
// audience out of everyone else's tokens (a scope with role mappings
// applies only to holders of one of them). The cell's mail server takes
// tokens with both only.
const (
	// MailScope is the scope of the OAuth profile for open public mail
	// clients; the mail server requires it on IMAP and SMTP.
	MailScope = "urn:ietf:params:oauth:scope:mail"
	// MailAudience is the audience the mail server accepts.
	MailAudience = "cell-mail"
	mailboxRole  = "cell-mailbox"
)

// realmRole returns the realm role name, made with description when there
// is none.
func (c *Client) realmRole(ctx context.Context, name, description string) (role, error) {
	var r role
	err := c.do(ctx, http.MethodGet, "roles/"+esc(name), nil, &r)
	if notFound(err) {
		if _, err = c.create(ctx, "roles", map[string]string{"name": name, "description": description}); err == nil {
			err = c.do(ctx, http.MethodGet, "roles/"+esc(name), nil, &r)
		}
	}
	return r, err
}

// ensureMailScope makes the role and the scope with its audience and role
// mapping, changing only what is missing; it returns the scope's id and
// the role.
func (c *Client) ensureMailScope(ctx context.Context) (string, role, error) {
	r, err := c.realmRole(ctx, mailboxRole, "Has a mailbox on the cell's mail server: the apps that reach people's mailboxes reach it (E-444)")
	if err != nil {
		return "", role{}, err
	}
	sid, err := c.ensureScope(ctx, MailScope, map[string]string{"include.in.token.scope": "true", "display.on.consent.screen": "false"})
	if err != nil {
		return "", role{}, err
	}
	if err := c.ensureMappers(ctx, "client-scopes/"+sid, mapper("mail audience", "oidc-audience-mapper", map[string]string{
		"included.custom.audience": MailAudience, "access.token.claim": "true", "introspection.token.claim": "true",
	})); err != nil {
		return "", role{}, err
	}
	path := "client-scopes/" + sid + "/scope-mappings/realm"
	var have []role
	if err := c.do(ctx, http.MethodGet, path, nil, &have); err != nil {
		return "", role{}, err
	}
	if !slices.ContainsFunc(have, func(h role) bool { return h.Name == mailboxRole }) {
		if err := c.do(ctx, http.MethodPost, path, []role{r}, nil); err != nil {
			return "", role{}, err
		}
	}
	return sid, r, nil
}

// mailboxScope adds MailScope to the default scopes of the client with id
// when on, and takes it away when not.
func (c *Client) mailboxScope(ctx context.Context, id string, on bool) error {
	var have []role
	if err := c.do(ctx, http.MethodGet, "clients/"+id+"/default-client-scopes", nil, &have); err != nil {
		return err
	}
	i := slices.IndexFunc(have, func(h role) bool { return h.Name == MailScope })
	switch {
	case on && i < 0:
		sid, _, err := c.ensureMailScope(ctx)
		if err != nil {
			return err
		}
		return c.do(ctx, http.MethodPut, "clients/"+id+"/default-client-scopes/"+sid, nil, nil)
	case !on && i >= 0:
		return c.deleteGone(ctx, "clients/"+id+"/default-client-scopes/"+have[i].ID)
	}
	return nil
}

// SetMailboxes gives the mailbox role to exactly the people named, the
// usernames of the mailboxes, and takes it from everyone else. A name
// without an account is left out.
func (c *Client) SetMailboxes(ctx context.Context, names []string) error {
	_, r, err := c.ensureMailScope(ctx)
	if err != nil {
		return err
	}
	var holders []kuser
	if err := c.do(ctx, http.MethodGet, "roles/"+esc(mailboxRole)+"/users?max=100000", nil, &holders); err != nil {
		return err
	}
	for _, h := range holders {
		if !slices.Contains(names, h.Username) {
			if err := c.do(ctx, http.MethodDelete, "users/"+h.ID+"/role-mappings/realm", []role{r}, nil); err != nil && !notFound(err) {
				return err
			}
		}
	}
	all, err := c.users(ctx)
	if err != nil {
		return err
	}
	for _, u := range all {
		if slices.Contains(names, u.Username) && !slices.ContainsFunc(holders, func(h kuser) bool { return h.ID == u.ID }) {
			if err := c.do(ctx, http.MethodPost, "users/"+u.ID+"/role-mappings/realm", []role{r}, nil); err != nil {
				return err
			}
		}
	}
	return nil
}
