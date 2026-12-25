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
