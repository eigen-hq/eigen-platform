package api

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// teamFor is how old a person's name may be where it only stands beside
// something else: the author of a note, who decides on a request.
const teamFor = time.Minute

// teamKept keeps the names for a moment, so that a page which reads its
// requests again does not have the identity read out everybody each time.
type teamKept struct {
	mu    sync.Mutex
	last  team
	until time.Time
	seen  map[string]bool // whom greet had the names read anew for
}

// greet has the names read anew for somebody they do not hold, so that a new
// colleague goes by their name from the first moment (E-1288): once each, as
// an app's or an agent's account never gets one.
func (k *teamKept) greet(username string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.last.names[username] != "" || k.seen[username] {
		return
	}
	if k.seen == nil {
		k.seen = map[string]bool{}
	}
	k.seen[username], k.until = true, time.Time{}
}

// team is what people call each other, and who of them looks after the IT.
type team struct {
	names map[string]string // by username
	byID  map[string]string // by account id, which no later account gets
	// admins are the usernames of those who work here, in the order of their
	// names.
	admins []string
}

// team answers from up to teamFor ago. A name is never worth a failure:
// without the identity it is the last one known, else the username.
func (s *Server) team(ctx context.Context) team {
	c := &s.teamKept
	c.mu.Lock()
	last, fresh := c.last, s.now().Before(c.until)
	c.mu.Unlock()
	if fresh {
		return last
	}
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		if ctx.Err() == nil {
			s.log().Warn("people go by the names known before", "error", err)
		}
		return last
	}
	k := teamOf(users)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.last, c.until = k, s.now().Add(teamFor)
	return k
}

func teamOf(users []keycloak.User) team {
	k := team{names: map[string]string{}, byID: map[string]string{}}
	for _, u := range users {
		if u.Machine {
			continue
		}
		name := cmp.Or(u.Name, u.Username)
		k.names[u.Username] = name
		if u.UID != "" {
			k.byID[u.UID] = name
		}
		if worksHere(u) && slices.Contains(u.Groups, GroupAdmins) {
			k.admins = append(k.admins, u.Username)
		}
	}
	slices.SortFunc(k.admins, func(a, b string) int { return cmp.Or(cmp.Compare(k.names[a], k.names[b]), cmp.Compare(a, b)) })
	return k
}

// groupsKept are what people call the groups, as old as the people's names.
type groupsKept struct {
	mu    sync.Mutex
	last  map[string]string
	until time.Time
}

// groupTitles are what people call each group, by its name. Like a person's
// name a title is never worth a failure.
func (s *Server) groupTitles(ctx context.Context) map[string]string {
	c := &s.groupsKept
	c.mu.Lock()
	last, fresh := c.last, s.now().Before(c.until)
	c.mu.Unlock()
	if fresh {
		return last
	}
	groups, err := s.Identity.ListGroups(ctx)
	var users []keycloak.User
	if err == nil && slices.ContainsFunc(groups, func(g keycloak.Group) bool { return g.App != "" }) {
		users, err = s.Identity.ListUsers(ctx)
	}
	if err != nil {
		if ctx.Err() == nil {
			s.log().Warn("groups go by the titles known before", "error", err)
		}
		return last
	}
	titles := map[string]string{}
	for _, g := range groups {
		if titles[g.Name] = groupCalled(g); g.App != "" {
			titles[g.Name] = appGroupCalled(g, users)
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.last, c.until = titles, s.now().Add(teamFor)
	return titles
}

// titled gives the names of groups their titles. It asks for them only when
// it is called with one.
func (s *Server) titled(ctx context.Context) func([]string) []string {
	return func(names []string) []string {
		if len(names) == 0 {
			return nil
		}
		titles, out := s.groupTitles(ctx), make([]string, 0, len(names))
		for _, n := range names {
			out = append(out, cmp.Or(titles[n], n))
		}
		return out
	}
}

// platformGroups are the platform's own as people know them; the console has
// the same words (lib/team.ts).
var platformGroups = map[string]string{GroupAdmins: "Admins", GroupManagers: "Managers", GroupAuditors: "Auditors", GroupViewers: "Viewers",
	GroupAgents: "The agents", GroupGuests: "Everyone from outside", GroupSupport: "Support"}

// groupCalled is what people call a group.
func groupCalled(g keycloak.Group) string {
	if g.Title == "" || g.Title == g.Name {
		return cmp.Or(platformGroups[g.Name], g.Name)
	}
	return g.Title
}

// appGroupCalled is who an app opens to one by one (E-1137): the people in
// its own group, wherever that group is said.
func appGroupCalled(g keycloak.Group, users []keycloak.User) string {
	return cmp.Or(strings.Join(calledUsers(slices.Sorted(slices.Values(g.Members)), users), ", "), "Nobody yet")
}

// called is what people call username.
func (k team) called(username string) string { return cmp.Or(k.names[username], username) }

// others are the names of the admins besides username.
func (k team) others(username string) []string {
	var out []string
	for _, a := range k.admins {
		if a != username {
			out = append(out, k.called(a))
		}
	}
	return out
}

// anAdmin is one of the admins besides username, as a sentence names them,
// and the names of all of them.
func (k team) anAdmin(username string) (called string, names []string) {
	names = k.others(username)
	return cmp.Or(oneOf(names), "whoever looks after the IT here"), names
}

// oneOf says that one of names does something: Anna, Anna or Ben, and with
// more of them two and another admin.
func oneOf(names []string) string {
	if len(names) > 3 {
		names = append(slices.Clone(names[:2]), "another admin")
	}
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	last := len(names) - 1
	return strings.Join(names[:last], ", ") + " or " + names[last]
}
