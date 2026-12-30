package keycloak

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// What an admin changed in the identity outside the platform (E-264).
const (
	AdminJoined         = "adminJoined"   // added to the cell's admins
	AdminLeft           = "adminLeft"     // removed from them
	AdminCreated        = "adminCreated"  // a new account, made an admin at once
	RightsGranted       = "rightsGranted" // rights to administer the identity itself
	RightsRevoked       = "rightsRevoked"
	SecondFactorRemoved = "secondFactorRemoved"
	CredentialRemoved   = "credentialRemoved" // a password, second factor or passkey
	PasswordSet         = "passwordSet"
	Impersonated        = "impersonated"
	// AuditOff: the realm's admin events were found off and turned on again.
	AuditOff = "auditOff"
)

// AdminChange is a change to who may do what in the cell, made in the
// identity's own admin console or its admin API, not by the platform.
type AdminChange struct {
	// ID is the event's id, or its time and path when Keycloak gives none.
	ID string
	At time.Time
	// By is who made it; "" for an admin of another realm (Keycloak's own
	// master realm).
	By   string
	Kind string
	// User is the account it concerns, Group the group for rights granted
	// to a group.
	User, Group string
	// Roles are the rights granted or revoked.
	Roles []string
	// Key: it was made with the platform's own key (PlatformClient), and so
	// nobody's name is on it (E-1783).
	Key bool
}

// identityRights are the realm-management roles: whoever holds one
// administers the identity, and with it who is an admin of the cell.
var identityRights = []string{"realm-admin", "manage-users", "manage-realm", "manage-clients", "manage-authorization",
	"manage-identity-providers", "manage-events", "impersonation", "create-client"}

type kevent struct {
	ID          string `json:"id"`
	Time        int64  `json:"time"`
	AuthDetails struct {
		ClientID string `json:"clientId"`
		UserID   string `json:"userId"`
	} `json:"authDetails"`
	OperationType  string `json:"operationType"`
	ResourceType   string `json:"resourceType"`
	ResourcePath   string `json:"resourcePath"`
	Representation string `json:"representation"`
	Error          string `json:"error"`
}

// AdminChanges reads the changes to who may do what that were made in the
// identity since since, leaving out the platform's own (the action record
// holds those). What the platform never does stays in, also with its key:
// rights to administer the identity itself. Each call makes sure the realm
// records admin events: the first turns them on, a later one that finds them
// off turns them on again and tells so (AuditOff).
func (c *Client) AdminChanges(ctx context.Context, since time.Time) ([]AdminChange, error) {
	var out []AdminChange
	if wasOff, err := c.adminEventsOn(ctx); err != nil {
		return nil, err
	} else if wasOff {
		now := time.Now().UTC()
		out = append(out, AdminChange{ID: "audit-off-" + strconv.FormatInt(now.UnixMilli(), 10), At: now, Kind: AuditOff})
	}
	made, err := c.adminChanges(ctx, since, "", "USER", "GROUP_MEMBERSHIP", "CLIENT_ROLE_MAPPING")
	if err != nil {
		return nil, err
	}
	for _, ch := range made {
		if !ch.Key || ch.Kind == RightsGranted || ch.Kind == RightsRevoked {
			out = append(out, ch)
		}
	}
	slices.SortFunc(out, func(a, b AdminChange) int { return a.At.Compare(b.At) })
	return out, nil
}

// adminChanges are the changes to who may do what that the realm's events of
// these kinds hold, whoever made them, newest first; under path only, when one
// is given.
func (c *Client) adminChanges(ctx context.Context, since time.Time, path string, kinds ...string) ([]AdminChange, error) {
	events, names, err := c.adminEvents(ctx, since, path, kinds...)
	if err != nil || len(events) == 0 {
		return nil, err
	}
	groups, err := c.groups(ctx)
	if err != nil {
		return nil, err
	}
	paths := map[string]string{}
	for _, g := range groups {
		paths[g.ID] = g.Path
	}
	var out []AdminChange
	for _, e := range events {
		if ch, ok := adminChangeOf(e, names, paths); ok {
			out = append(out, ch)
		}
	}
	return out, nil
}

// adminEvents are the realm's admin events of these kinds since since, newest
// first, and the accounts' names by id. An event the platform's own key made
// has PlatformClient as its client.
func (c *Client) adminEvents(ctx context.Context, since time.Time, path string, kinds ...string) ([]kevent, map[string]string, error) {
	self, err := c.self(ctx)
	if err != nil {
		return nil, nil, err
	}
	var events []kevent
	for page := 0; ; page += 1000 {
		q := url.Values{"dateFrom": {strconv.FormatInt(since.UnixMilli(), 10)}, "first": {strconv.Itoa(page)}, "max": {"1000"}, "resourceTypes": kinds}
		if path != "" {
			q.Set("resourcePath", path)
		}
		var part []kevent
		if err := c.do(ctx, http.MethodGet, "admin-events?"+q.Encode(), nil, &part); err != nil {
			return nil, nil, err
		}
		events = append(events, part...)
		if len(part) < 1000 {
			break
		}
	}
	if len(events) == 0 {
		return nil, nil, nil
	}
	for i := range events {
		if events[i].AuthDetails.UserID == self {
			events[i].AuthDetails.ClientID = PlatformClient
		}
	}
	var users []kuser
	if err := c.do(ctx, http.MethodGet, "users?briefRepresentation=true&max=100000", nil, &users); err != nil {
		return nil, nil, err
	}
	names := map[string]string{}
	for _, u := range users {
		names[u.ID] = u.Username
	}
	return events, names, nil
}

// Admins are the ids of the accounts among the cell's admins by username, the
// ones ListUsers leaves out too: a client's own account can be one (E-1783).
func (c *Client) Admins(ctx context.Context) (map[string]string, error) {
	groups, err := c.groups(ctx)
	if err != nil {
		return nil, err
	}
	out, found := map[string]string{}, false
	for _, g := range groups {
		if !ofAdmins(g.Path) {
			continue
		}
		found = true
		var in []kuser
		if err := c.do(ctx, http.MethodGet, "groups/"+g.ID+"/members?briefRepresentation=true&max=100000", nil, &in); err != nil {
			return nil, err
		}
		for _, u := range in {
			out[u.Username] = u.ID
		}
	}
	if !found {
		return nil, fmt.Errorf("group %q: %w", cell.AdminGroup, ErrNotFound)
	}
	return out, nil
}

// ofAdmins tells whether the members of the group at path are admins of the
// cell. A token names its groups without where they are, so one of that name
// below another group counts too (E-1783).
func ofAdmins(path string) bool { return strings.HasSuffix(path, "/"+cell.AdminGroup) }

// AdminMade is how the account id last became one of the cell's admins,
// whoever did it; nil when the realm keeps no word of it any more (E-1783).
func (c *Client) AdminMade(ctx context.Context, id string) (*AdminChange, error) {
	made, err := c.adminChanges(ctx, time.Unix(0, 0), "users/"+id+"*", "USER", "GROUP_MEMBERSHIP")
	if err != nil {
		return nil, err
	}
	for _, ch := range made {
		if ch.Kind == AdminJoined || ch.Kind == AdminCreated {
			return &ch, nil
		}
	}
	return nil, nil
}

// adminChangeOf says what an admin event changed of who may do what; false
// for anything else.
func adminChangeOf(e kevent, names, paths map[string]string) (AdminChange, bool) {
	if e.Error != "" {
		return AdminChange{}, false
	}
	parts := strings.Split(strings.Trim(e.ResourcePath, "/"), "/")
	if len(parts) < 2 || parts[0] != "users" && parts[0] != "groups" {
		return AdminChange{}, false
	}
	ch := AdminChange{ID: e.ID, At: time.UnixMilli(e.Time).UTC(), By: names[e.AuthDetails.UserID], Key: e.AuthDetails.ClientID == PlatformClient}
	if ch.ID == "" {
		ch.ID = fmt.Sprintf("%d-%s-%s", e.Time, e.OperationType, e.ResourcePath)
	}
	if parts[0] == "groups" {
		// Only rights granted to a group count: its members hold them.
		if e.ResourceType != "CLIENT_ROLE_MAPPING" {
			return AdminChange{}, false
		}
		ch.Group = strings.TrimPrefix(cmp.Or(paths[parts[1]], parts[1]), "/")
	} else {
		// An id for an account gone since; a new one is named below.
		ch.User = cmp.Or(names[parts[1]], parts[1])
	}
	switch {
	case e.ResourceType == "GROUP_MEMBERSHIP" && len(parts) == 4 && parts[2] == "groups" && ofAdmins(paths[parts[3]]):
		ch.Kind = map[string]string{"CREATE": AdminJoined, "DELETE": AdminLeft}[e.OperationType]
	case e.ResourceType == "CLIENT_ROLE_MAPPING":
		var roles []struct {
			Name string `json:"name"`
		}
		_ = json.Unmarshal([]byte(e.Representation), &roles) // without details: no roles, no change
		for _, r := range roles {
			if slices.Contains(identityRights, r.Name) {
				ch.Roles = append(ch.Roles, r.Name)
			}
		}
		if len(ch.Roles) > 0 {
			ch.Kind = map[string]string{"CREATE": RightsGranted, "DELETE": RightsRevoked}[e.OperationType]
		}
	case e.ResourceType != "USER":
	case e.OperationType == "CREATE" && len(parts) == 2:
		var u struct {
			Username string   `json:"username"`
			Groups   []string `json:"groups"`
		}
		if json.Unmarshal([]byte(e.Representation), &u) == nil && slices.ContainsFunc(u.Groups, ofAdmins) {
			ch.Kind, ch.User = AdminCreated, u.Username
		}
	case e.OperationType == "DELETE" && len(parts) == 4 && parts[2] == "credentials":
		ch.Kind = CredentialRemoved
	case e.OperationType == "ACTION" && len(parts) == 3:
		ch.Kind = map[string]string{"remove-totp": SecondFactorRemoved, "reset-password": PasswordSet, "impersonation": Impersonated}[parts[2]]
	}
	return ch, ch.Kind != ""
}

// adminEventsKept is how long the realm keeps its admin events, in seconds: as
// long as the sign-ins (deploy/base/identity.yaml). They hold names and
// addresses, of people whose account was deleted too (E-1078).
const adminEventsKept, adminEventsKeptIs = "adminEventsExpiration", "10368000"

// adminEventsOn makes sure the realm records admin events with their
// details, and not for ever. wasOff: they were off although this process had
// seen them on, so someone turned them off since.
func (c *Client) adminEventsOn(ctx context.Context) (wasOff bool, err error) {
	var realm struct {
		Admin      bool              `json:"adminEventsEnabled"`
		Details    bool              `json:"adminEventsDetailsEnabled"`
		Attributes map[string]string `json:"attributes"`
	}
	if err := c.do(ctx, http.MethodGet, "", nil, &realm); err != nil {
		return false, err
	}
	c.mu.Lock()
	seen := c.eventsOn
	c.mu.Unlock()
	if !realm.Admin || !realm.Details {
		if err := c.do(ctx, http.MethodPut, "", map[string]bool{"adminEventsEnabled": true, "adminEventsDetailsEnabled": true}, nil); err != nil {
			return false, err
		}
	}
	if v := realm.Attributes[adminEventsKept]; v == "" || v == "0" {
		// Attributes are written all at once: one that is left out goes.
		all := map[string]string{adminEventsKept: adminEventsKeptIs}
		for k, v := range realm.Attributes {
			if k != adminEventsKept {
				all[k] = v
			}
		}
		if err := c.do(ctx, http.MethodPut, "", map[string]any{"attributes": all}, nil); err != nil {
			return false, err
		}
	}
	c.mu.Lock()
	c.eventsOn = true
	c.mu.Unlock()
	return seen && (!realm.Admin || !realm.Details), nil
}

// self is the id of the platform's own account, the service account of
// PlatformClient.
func (c *Client) self(ctx context.Context) (string, error) {
	c.mu.Lock()
	id := c.selfID
	c.mu.Unlock()
	if id != "" {
		return id, nil
	}
	var clients []struct {
		ID string `json:"id"`
	}
	if err := c.do(ctx, http.MethodGet, "clients?clientId="+PlatformClient, nil, &clients); err != nil {
		return "", err
	}
	if len(clients) != 1 {
		return "", fmt.Errorf("keycloak: %d clients named %s", len(clients), PlatformClient)
	}
	var u kuser
	if err := c.do(ctx, http.MethodGet, "clients/"+esc(clients[0].ID)+"/service-account-user", nil, &u); err != nil {
		return "", err
	}
	c.mu.Lock()
	c.selfID = u.ID
	c.mu.Unlock()
	return u.ID, nil
}

// SignIn is one sign-in of a person to a client, or a failed try (E-533).
type SignIn struct {
	At time.Time
	// Client is the client's id: an app's name for an app.
	Client string
	// UserID is "" for a failed try with a name the realm does not know.
	UserID string
	Failed bool
	// Address is where the sign-in came from, as the ingress saw it.
	Address string
}

// SignIns are the people's sign-ins to the clients and the failed tries
// since since, as far as the realm keeps its events (eventsExpiration, 120
// days). Asked per client: the agents' own sign-ins, a password grant
// through the API's client for each token, fill the log and are never
// read; a sign-in under an agent's name elsewhere is left out too. A
// failed try counts whatever name was typed: anyone can type an agent's.
//
// ponytail: stops at 100 000 events per client; page by day if a client
// ever comes near.
func (c *Client) SignIns(ctx context.Context, clients []string, since time.Time) ([]SignIn, error) {
	parts, err := each(ctx, clients, func(ctx context.Context, client string) ([]SignIn, error) {
		var out []SignIn
		for page := 0; page < 100_000; page += 1000 {
			q := url.Values{"type": {"LOGIN", "LOGIN_ERROR"}, "client": {client}, "dateFrom": {strconv.FormatInt(since.UnixMilli(), 10)},
				"first": {strconv.Itoa(page)}, "max": {"1000"}}
			var part []struct {
				Time      int64  `json:"time"`
				Type      string `json:"type"`
				UserID    string `json:"userId"`
				IPAddress string `json:"ipAddress"`
				Details   struct {
					Username string `json:"username"`
				} `json:"details"`
			}
			if err := c.do(ctx, http.MethodGet, "events?"+q.Encode(), nil, &part); err != nil {
				return nil, err
			}
			for _, e := range part {
				failed := e.Type == "LOGIN_ERROR"
				if !failed && (strings.HasPrefix(e.Details.Username, cell.AgentPrefix) || hiddenUser(e.Details.Username)) {
					continue
				}
				out = append(out, SignIn{At: time.UnixMilli(e.Time).UTC(), Client: client, UserID: e.UserID, Failed: failed, Address: e.IPAddress})
			}
			if len(part) < 1000 {
				break
			}
		}
		return out, nil
	})
	return slices.Concat(parts...), err
}

// SignInsOf are the sign-ins of the account id and the failed tries with its
// name, everywhere and as far as the realm keeps its events, newest first
// (E-1261).
func (c *Client) SignInsOf(ctx context.Context, id string) ([]SignIn, error) {
	out := []SignIn{}
	if id == "" { // the realm would answer with everybody's
		return out, nil
	}
	for page := 0; page < 100_000; page += 1000 {
		q := url.Values{"type": {"LOGIN", "LOGIN_ERROR"}, "user": {id}, "first": {strconv.Itoa(page)}, "max": {"1000"}}
		var part []struct {
			Time      int64  `json:"time"`
			Type      string `json:"type"`
			ClientID  string `json:"clientId"`
			UserID    string `json:"userId"`
			IPAddress string `json:"ipAddress"`
		}
		if err := c.do(ctx, http.MethodGet, "events?"+q.Encode(), nil, &part); err != nil {
			return nil, err
		}
		for _, e := range part {
			if e.UserID == id {
				out = append(out, SignIn{At: time.UnixMilli(e.Time).UTC(), Client: e.ClientID, UserID: e.UserID, Failed: e.Type == "LOGIN_ERROR", Address: e.IPAddress})
			}
		}
		if len(part) < 1000 {
			break
		}
	}
	return out, nil
}
