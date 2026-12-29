package main

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	cellapi "github.com/eigen-hq/eigen-platform/internal/api"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// people is the identity of the made-up company, in memory. What it does
// not implement answers with a panic, which the agent sees as a call that
// failed.
type people struct {
	cellapi.Identity
	mu     sync.Mutex
	users  []keycloak.User
	groups []keycloak.Group
	// signedOut and invited are who was signed out everywhere, and who got
	// a way to a new password.
	signedOut, invited map[string]bool
	// replaced are the passwords that open nothing any more.
	replaced map[string]bool
	// opens tells the groups an app is for: none is everyone.
	opens func(app string) []string
	// guests are the apps each person from outside was let in to (E-939).
	guests map[string][]string
}

// asker is the admin the tasks are from: not a technical person.
const asker = "sarah"

func newPeople(now time.Time) *people {
	p := &people{signedOut: map[string]bool{}, invited: map[string]bool{}, replaced: map[string]bool{}, guests: map[string][]string{}, groups: []keycloak.Group{
		{Name: cellapi.GroupGuests},
		{Name: cellapi.GroupAdmins, Members: []string{asker, "jonas"}},
		{Name: "marketing", Kind: keycloak.KindDepartment, Members: []string{"lena", "tom"}},
		{Name: "sales", Kind: keycloak.KindDepartment, Members: []string{"mia", "paul"}},
		{Name: "engineering", Kind: keycloak.KindDepartment, Members: []string{"jonas", "ada"}},
	}}
	for _, name := range []string{"Sarah Berger", "Jonas Keller", "Lena Vogt", "Tom Brandt", "Mia Schuster", "Paul Winter", "Ada Lorenz"} {
		first, _, _ := strings.Cut(name, " ")
		username := strings.ToLower(first)
		seen := now.Add(-20 * time.Hour)
		p.users = append(p.users, keycloak.User{Username: username, Name: name, Email: username + "@brightside.example", Address: username + "@brightside.example",
			UID: "uid-" + username, Active: true, LastLogin: &seen, Joined: now.AddDate(0, -5, 0), Preferences: cell.DefaultPreferences})
	}
	return p
}

// joins adds someone of a department, who signed in last at seen; nil is never.
func (p *people) joins(name, department string, joined time.Time, seen *time.Time) string {
	username := strings.ToLower(strings.ReplaceAll(name, " ", "."))
	p.users = append(p.users, keycloak.User{Username: username, Name: name, Email: username + "@brightside.example", Address: username + "@brightside.example",
		UID: "uid-" + username, Active: true, LastLogin: seen, Joined: joined, Preferences: cell.DefaultPreferences})
	i := slices.IndexFunc(p.groups, func(g keycloak.Group) bool { return g.Name == department })
	p.groups[i].Members = append(p.groups[i].Members, username)
	return username
}

func (p *people) ListUsers(context.Context) ([]keycloak.User, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := slices.Clone(p.users)
	for i := range out {
		out[i].Groups = nil
		for _, g := range p.groups {
			if slices.Contains(g.Members, out[i].Username) {
				out[i].Groups = append(out[i].Groups, g.Name)
			}
		}
	}
	return out, nil
}

func (p *people) Account(ctx context.Context, id string) (*keycloak.User, error) {
	all, err := p.ListUsers(ctx)
	for i := range all {
		if all[i].UID == id {
			return &all[i], err
		}
	}
	return nil, err
}

func (p *people) ListGroups(context.Context) ([]keycloak.Group, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := slices.Clone(p.groups)
	for i := range out {
		out[i].Members = slices.Clone(out[i].Members)
	}
	return out, nil
}

func (p *people) GroupParents(context.Context) (map[string]string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := map[string]string{}
	for _, g := range p.groups {
		out[g.Name] = g.Parent
	}
	return out, nil
}

// person changes the account of username, and answers it with its groups.
func (p *people) person(username string, change func(*keycloak.User)) (keycloak.User, error) {
	p.mu.Lock()
	i := slices.IndexFunc(p.users, func(u keycloak.User) bool { return u.Username == username })
	if i >= 0 && change != nil {
		change(&p.users[i])
	}
	p.mu.Unlock()
	all, _ := p.ListUsers(context.Background())
	for _, u := range all {
		if u.Username == username {
			return u, nil
		}
	}
	return keycloak.User{}, fmt.Errorf("user %q: %w", username, keycloak.ErrNotFound)
}

func (p *people) CheckPerson(_ context.Context, username string) error {
	_, err := p.person(username, nil)
	return err
}

func (p *people) CreateUser(_ context.Context, u keycloak.User, _ string) (keycloak.User, error) {
	if _, err := p.person(u.Username, nil); err == nil {
		return u, &keycloak.Error{Status: 409, Body: `{"errorMessage":"User exists with same username"}`}
	}
	p.mu.Lock()
	u.Active, u.UID, u.Joined, u.Preferences = true, "uid-"+u.Username, time.Now(), cell.DefaultPreferences
	p.users = append(p.users, u)
	p.mu.Unlock()
	for _, g := range u.Groups {
		if _, err := p.ChangeGroupMembers(context.Background(), g, []string{u.Username}, nil); err != nil {
			return u, err
		}
	}
	return p.person(u.Username, nil)
}

func (p *people) UpdateUser(_ context.Context, username string, name, email *string) (keycloak.User, error) {
	return p.person(username, func(u *keycloak.User) {
		if name != nil {
			u.Name = *name
		}
		if email != nil {
			u.Email, u.Address = *email, *email
		}
	})
}

func (p *people) LockUser(_ context.Context, username string) (keycloak.User, error) {
	return p.person(username, func(u *keycloak.User) { u.Active, p.signedOut[username] = false, true })
}

func (p *people) UnlockUser(_ context.Context, username string) (keycloak.User, error) {
	return p.person(username, func(u *keycloak.User) { u.Active, u.Removed = true, nil })
}

func (p *people) RemoveLater(_ context.Context, username string, at time.Time, drop bool) (keycloak.User, error) {
	return p.person(username, func(u *keycloak.User) { u.Active, u.Removed, u.DropMailbox = false, &at, drop })
}

func (p *people) SetLeave(_ context.Context, username string, l *keycloak.Leave) (keycloak.User, error) {
	return p.person(username, func(u *keycloak.User) { u.Leave = l })
}

func (p *people) EndSessions(_ context.Context, username string) (int, error) {
	_, err := p.person(username, func(*keycloak.User) { p.signedOut[username] = true })
	return 1, err
}

func (p *people) ReplacePassword(_ context.Context, username string) error {
	_, err := p.person(username, func(*keycloak.User) { p.signedOut[username], p.replaced[username] = true, true })
	return err
}

func (p *people) Sessions(context.Context, string) ([]keycloak.Session, error) { return nil, nil }

func (p *people) SecondFactors(context.Context) (map[string]bool, error) {
	return map[string]bool{"uid-sarah": true, "uid-jonas": true, "uid-ada": true}, nil
}

func (p *people) LoginPolicy(context.Context) (keycloak.LoginPolicy, error) {
	return keycloak.LoginPolicy{PasswordMinLength: 12}, nil
}

func (p *people) CreateGroup(_ context.Context, g keycloak.Group) (keycloak.Group, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.groups = append(p.groups, g)
	return g, nil
}

func (p *people) ChangeGroupMembers(_ context.Context, group string, add, remove []string) (keycloak.Group, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range p.groups {
		g := &p.groups[i]
		if g.Name != group {
			continue
		}
		for _, u := range add {
			if !slices.Contains(g.Members, u) {
				g.Members = append(g.Members, u)
			}
		}
		g.Members = slices.DeleteFunc(g.Members, func(u string) bool { return slices.Contains(remove, u) })
		return *g, nil
	}
	return keycloak.Group{}, fmt.Errorf("group %q: %w", group, keycloak.ErrNotFound)
}

// CredentialsOf: everyone has a password since they joined, and one phone.
func (p *people) CredentialsOf(_ context.Context, username string) (keycloak.Credentials, error) {
	users, _ := p.ListUsers(context.Background())
	i := slices.IndexFunc(users, func(u keycloak.User) bool { return u.Username == username })
	if i < 0 {
		return keycloak.Credentials{}, keycloak.ErrNotFound
	}
	return keycloak.Credentials{PasswordSet: users[i].Joined, Factors: []keycloak.Factor{{ID: "phone-" + username, Name: "Phone", Added: users[i].Joined}}}, nil
}

// GetMail is set: invites go by mail, as on most cells.
func (p *people) GetMail(context.Context) (*keycloak.Mail, error) {
	return &keycloak.Mail{Host: "smtp.brightside.example", Port: 465, TLS: true, From: "cell@brightside.example", Username: "cell"}, nil
}

func (p *people) InviteUser(_ context.Context, username string, valid time.Duration, _ bool) (keycloak.Invite, error) {
	_, err := p.person(username, func(*keycloak.User) { p.invited[username] = true })
	return keycloak.Invite{Mailed: true, Expires: time.Now().Add(valid)}, err
}

func (p *people) Invitation(context.Context, string) (keycloak.Invitation, error) {
	return keycloak.Invitation{}, keycloak.ErrNoInvite
}

func (p *people) OpenInvitation(context.Context, string) (string, string, error) {
	return "", "", keycloak.ErrNoInvite
}

func (p *people) EndSession(context.Context, string, string) error { return keycloak.ErrNotFound }

func (p *people) CheckAccess(_ context.Context, app, username string) (bool, error) {
	u, err := p.person(username, nil)
	if err != nil || p.opens == nil {
		return err == nil, err
	}
	groups := p.opens(app)
	if slices.Contains(u.Groups, cellapi.GroupGuests) {
		p.mu.Lock()
		defer p.mu.Unlock()
		if slices.Contains(p.guests[username], app) {
			return true, nil
		} else if len(groups) == 0 {
			return false, nil
		}
	}
	return len(groups) == 0 || slices.ContainsFunc(groups, func(g string) bool { return slices.Contains(u.Groups, g) }), nil
}

func (p *people) LetIn(_ context.Context, app string, _, _ []string, username string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.guests[username] = append(p.guests[username], app)
	return nil
}

func (p *people) ShutOut(_ context.Context, app, username string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.guests[username] = slices.DeleteFunc(p.guests[username], func(a string) bool { return a == app })
	return nil
}

func (p *people) GuestApps(_ context.Context, username string) ([]string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.guests[username]), nil
}

func (p *people) SignedIn(context.Context, []string, time.Time) (map[string][]string, error) {
	return map[string][]string{}, nil
}

func (p *people) SignIns(context.Context, []string, time.Time) ([]keycloak.SignIn, error) {
	return nil, nil
}

// evalPassword is the app password of every program in the made-up company.
const evalPassword = "eval-app-password-4711"

func (p *people) CreateAppPassword(context.Context, string) (string, error) { return evalPassword, nil }

func (p *people) SetMailboxes(context.Context, []string) error { return nil }

func (p *people) GiveAddresses(context.Context, string, []string, []string) error { return nil }

func (p *people) ListSSO(context.Context) ([]keycloak.SSOClient, error) { return nil, nil }

func (p *people) Assistants(context.Context, string) ([]keycloak.Assistant, error) { return nil, nil }

func (p *people) AssistantsOf(_ context.Context, ids []string) ([][]keycloak.Assistant, error) {
	return make([][]keycloak.Assistant, len(ids)), nil
}

func (p *people) SignOutAssistants(context.Context, string) (int, error) { return 0, nil }

func (p *people) Support(context.Context, string) (*keycloak.SupportGrant, error) { return nil, nil }

func (p *people) AdminChanges(context.Context, time.Time) ([]keycloak.AdminChange, error) {
	return nil, nil
}
