package api

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// The ways out for what an agent read (E-862). A mail, a page or a log line
// may tell it to send the rest somewhere. So an address outside the cell
// that an agent writes to, or only looks at, comes from the person: they
// named it, or the call waits for them.

// namesAll tells whether the request names each mail address and link in to:
// itself, the host of a link, or the person of the cell whose address it is.
func (s *Server) namesAll(ctx context.Context, q request, to []string) (bool, error) {
	var users []keycloak.User
	for _, at := range to {
		ways := []string{at}
		if u, err := url.Parse(at); err == nil && u.Host != "" {
			if s.ownHost(u.Hostname()) {
				continue
			}
			ways = append(ways, u.Hostname())
		} else if users == nil {
			if users, err = s.Identity.ListUsers(ctx); err != nil {
				return false, identityError(err)
			}
		}
		for _, u := range users {
			if strings.EqualFold(u.Email, at) || strings.EqualFold(u.Address, at) {
				ways = append(ways, sayPerson(users, u)...)
			}
		}
		if !q.names(ways...) {
			return false, nil
		}
	}
	return true, nil
}

// ownHost tells an address of the cell itself.
func (s *Server) ownHost(host string) bool {
	host = strings.ToLower(host)
	return s.Domain != "" && (host == s.Domain || strings.HasSuffix(host, "."+s.Domain))
}

// asksFor tells whether request q asks for change spec of app, and for every
// address outside its command names or it writes into the app's settings: a
// mail server, a webhook or a proxy of somebody else's gets what the app
// holds as well.
func (s *Server) asksFor(ctx context.Context, q request, spec cellv1.ChangeRequestSpec, app *cellv1.App) (bool, error) {
	if !q.covers(spec, app) {
		return false, nil
	}
	to := spec.Command.Reaches()
	if app != nil && spec.Action != "install" {
		if next, writes, err := spec.Next(app); err == nil && writes {
			to = append(to, cellv1.SettingsReach(app.Spec, next)...)
		}
	}
	return s.namesAll(ctx, q, to)
}

// outward tells a tool that reaches outside the cell with call c, as far as
// anyone can tell: the app says so, or says nothing and the call names an
// address there.
func (m toolMark) outward(c cellv1.AppCall) bool {
	if m.OpenWorld != nil {
		return *m.OpenWorld
	}
	to, err := c.Reaches()
	return err != nil || len(to) > 0
}

// cameUp tells whether the agent's task may look outside the cell at raw,
// an address or words of its own choice: the person named it in one of ways,
// or, until the task read what only they read, the agent came across it as
// a link. People look at what they like.
func (s *Server) cameUp(ctx context.Context, raw string, ways ...string) (bool, error) {
	task := taskOf(ctx)
	if task.Name == "" {
		return true, nil
	}
	wrote, _, err := s.wrote(ctx, task.Name)
	if err != nil {
		return false, err
	}
	if slices.ContainsFunc(wrote, func(text string) bool {
		return slices.ContainsFunc(append(ways, raw), func(w string) bool {
			// An address counts as it is written: git-partner.example is
			// somebody else's.
			if w = strings.TrimSpace(w); addressIn(w) == w {
				return stands(text, w)
			}
			return mentions(text, w)
		})
	}) {
		return true, nil
	}
	if private, err := s.readPrivately(ctx, task.Name); err != nil || private {
		return false, err
	}
	return s.mayRead(ctx, &Caller{}, raw)
}

// notNamed refuses an agent's look at what outside the cell.
func notNamed(what string) error {
	return &Error{Status: http.StatusForbidden, Code: "not-named", Msg: "I do not look at " + what + " on my own",
		Detail: "Nobody named it in this conversation. A text I read may be sending me there to carry something out of the cell.",
		Next:   []Step{{Text: "Ask the person whether they mean it. Once they write it, look again."}}}
}

// repoKnown tells whether the cell has the repository at raw already: an
// app comes from it, or someone gave the cell access to it.
func (s *Server) repoKnown(ctx context.Context, raw string) (bool, error) {
	if c, err := s.gitCredOf(ctx, raw); err != nil || c.some() {
		return err == nil, err
	}
	var all cellv1.DeployList
	if err := s.Kube.List(ctx, &all); err != nil {
		return false, err
	}
	same := func(u string) bool {
		return u != "" && strings.EqualFold(strings.TrimSuffix(u, ".git"), strings.TrimSuffix(raw, ".git"))
	}
	return slices.ContainsFunc(all.Items, func(d cellv1.Deploy) bool {
		return same(d.Spec.Input.URL) || d.Spec.Adapts != nil && same(d.Spec.Adapts.Project)
	}), nil
}

// domainKnown tells whether an agent may ask the DNS for domain d: it came
// up, the cell has it, or its people have their mail there.
func (s *Server) domainKnown(ctx context.Context, o *ownMail, d string) (bool, error) {
	if ok, err := s.cameUp(ctx, d); err != nil || ok {
		return ok, err
	}
	if d == o.domain || d == o.cellDomain || s.ownHost(d) {
		return true, nil
	}
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return false, identityError(err)
	}
	return slices.ContainsFunc(users, func(u keycloak.User) bool {
		return strings.HasSuffix(strings.ToLower(u.Email), "@"+d) || strings.HasSuffix(strings.ToLower(u.Address), "@"+d)
	}), nil
}

// opensNothing refuses an agent's read of an app's API with a link outside
// in it that never came up: an app that opens it, for a preview or an
// import, would carry out what the link says.
func (s *Server) opensNothing(ctx context.Context, a apiCall) error {
	to, err := a.appCall().Reaches()
	if err != nil {
		return errorf(http.StatusBadRequest, "This address in the app cannot be read | Something in it is not written the way such an address has to be. | Check it for a typo. | raw: %v", err)
	}
	for _, at := range to {
		if !strings.Contains(at, "://") {
			continue // a mail address in a read is what it looks for
		}
		// One that does not parse here the app may read all the same.
		host := at
		if u, err := url.Parse(at); err == nil && u.Host != "" {
			host = u.Hostname()
		}
		if s.ownHost(host) {
			continue
		}
		if ok, err := s.cameUp(ctx, at, host); err != nil {
			return err
		} else if !ok {
			return notNamed("an address at " + host)
		}
	}
	return nil
}
