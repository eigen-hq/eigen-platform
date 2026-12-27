package api

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// A sign-in that lasts for weeks (E-1141) is enough for a day's work, not for
// what does lasting harm: whoever finds a laptop open deletes nothing for good
// with it, gives nobody rights and reads no password (E-1142). For that the
// person signed in a short while ago, at the identity and nowhere else, or
// they do it now and the same call goes through.
const (
	// today is how long ago that was at most for what gives rights or reach,
	// takes or shows a secret, or lets a lot out at once: a working day, so
	// nobody is asked twice in one.
	today = 12 * time.Hour
	// lately is the same for what cannot be undone, costs money or makes
	// somebody an admin.
	lately = time.Hour
)

// within is how long ago whoever calls op signed in at most, 0 for however
// long. The contract's marks say it; x-fresh is for what they do not tell.
func (op *callable) within() time.Duration {
	switch {
	case op.Fresh != nil && !*op.Fresh:
		return 0
	case op.NeedsYes != "":
		return lately
	case op.Fresh != nil, op.Opens, len(op.enter) > 0, op.ForPerson && op.Method != http.MethodGet:
		return today
	}
	return 0
}

// routeWithin is within for the operation of rt.
func routeWithin(rt route) (time.Duration, error) {
	of, err := operationOf(rt)
	if err != nil || of.ID == "" {
		return 0, err
	}
	op, err := callableOf(of.ID)
	if err != nil {
		return 0, err
	}
	return op.within(), nil
}

// stricter is the shorter of two limits, of which 0 is none.
func stricter(a, b time.Duration) time.Duration {
	if a == 0 || b != 0 && b < a {
		return b
	}
	return a
}

// signedInFor is how long ago c signed in. It is 0 where that says nothing:
// an agent and a script sign in anew each time, the platform itself never, and
// the sign-in of a person's assistant or outside agent stands until they take
// it back (E-503).
func (c *Caller) signedInFor(now time.Time) time.Duration {
	if c.SignedIn.IsZero() || c.Role == RoleAgent || c.Via == ViaAssistant || c.Via == ViaA2A {
		return 0
	}
	return max(now.Sub(c.SignedIn), 0)
}

// recent refuses c what takes a sign-in no longer ago than within, 0 for any.
func (s *Server) recent(ctx context.Context, c *Caller, within time.Duration) error {
	if within == 0 || c.signedInFor(s.now()) <= within || s.sameSession(ctx, c, within) {
		return nil
	}
	e := errorf(http.StatusUnauthorized, "Please confirm that it is you | You signed in over twelve hours ago. Before somebody gets rights, a password goes out or something opens up, I ask once more, in case somebody else sits at your device. | Sign in once more, then it goes on.")
	if within <= lately {
		e = errorf(http.StatusUnauthorized, "Please confirm that it is you | You signed in over an hour ago. Before something is gone for good, costs money or makes somebody an admin, I ask once more, in case somebody else sits at your device. | Sign in once more, then it goes on.")
	}
	if link := s.startLink(againPage); c.Via == ViaApp && link != "" {
		// They are in an app, which has no sign-in of the platform's to renew.
		e.Next = []Step{{Text: "Confirm it on this page, then do it once more here.", Link: link}}
	}
	e.Code, e.SignedInFor = codeSignInAgain, within
	return e
}

// againPage is the page of the start page on which somebody confirms that it
// is them, for an app that was asked to.
const againPage = "/again"

// justSigned is for how long after a sign-in its session is noted, and
// againState where: under it the newest sign-in of each.
const (
	justSigned = 10 * time.Minute
	againState = "again/"
)

// noteSignIn keeps when c signed in last, for the apps of the same browser: an
// app keeps the token it traded for a few minutes, and that one still tells of
// the sign-in before.
func (s *Server) noteSignIn(ctx context.Context, c *Caller) {
	if c.Via != "" || c.Session == "" || c.SignedIn.IsZero() || s.now().Sub(c.SignedIn) > justSigned {
		return
	}
	raw, err := json.Marshal(c.SignedIn)
	if err == nil {
		err = s.shared().PutState(ctx, againState+c.Session, raw)
	}
	if err != nil {
		s.log().Warn("an app may ask for a sign-in that was made just now", "account", c.Username, "error", err)
	}
}

// sameSession tells whether somebody signed in within that time in the browser
// session an app's token c is from.
func (s *Server) sameSession(ctx context.Context, c *Caller, within time.Duration) bool {
	if c.Via != ViaApp || c.Session == "" {
		return false
	}
	raw, err := s.shared().State(ctx, againState+c.Session)
	var at time.Time
	return err == nil && json.Unmarshal(raw, &at) == nil && s.now().Sub(at) <= within
}

// changeWithin is within for a person's yes to change spec of app (nil for an
// install). An app as the catalog has it, a new version, a restart and older
// data back need none.
func (s *Server) changeWithin(spec cellv1.ChangeRequestSpec, app *cellv1.App) (time.Duration, error) {
	switch {
	case spec.DeleteData:
		return lately, nil
	case spec.Action == "install":
		if ok, err := s.fromCatalog(spec); err != nil || ok {
			return 0, err
		}
		return today, nil
	case spec.Delicate(app):
		return today, nil
	}
	return 0, nil
}

// recentForRoute is recent for a call of rt.
func (s *Server) recentForRoute(ctx context.Context, c *Caller, rt route) error {
	within, err := routeWithin(rt)
	if err != nil {
		return err
	}
	return s.recent(ctx, c, within)
}

// recentFor is recent for change spec, which c makes or says yes to.
func (s *Server) recentFor(ctx context.Context, c *Caller, spec cellv1.ChangeRequestSpec) error {
	app, err := s.appNow(ctx, spec.App)
	if err != nil {
		return err
	}
	within, err := s.changeWithin(spec, app)
	if err != nil {
		return err
	}
	return s.recent(ctx, c, within)
}

// planWithin is within for all of plan p: its most delicate step decides.
func (s *Server) planWithin(ctx context.Context, p *plan) (time.Duration, error) {
	var least time.Duration
	for i := range p.Steps {
		one, err := s.stepWithin(ctx, &p.Steps[i])
		if err != nil {
			return 0, err
		}
		least = stricter(least, one)
	}
	return least, nil
}

func (s *Server) stepWithin(ctx context.Context, st *planStep) (time.Duration, error) {
	switch {
	case st.Person != nil:
		return today, nil
	case st.Group != nil && st.Group.Remove:
		return lately, nil
	case st.Group != nil:
		return underWithin(st.Group.Parent), nil
	case st.Members != nil && len(st.Members.Add) > 0:
		return adminWithin(st.Members.Group), nil
	case st.Command != nil && st.Command.Effect == cellv1.EffectDelete:
		return today, nil
	case st.Access != nil:
		if p := st.Access.People; p != nil && len(p.Add) > 0 {
			return today, nil
		}
		app, err := s.app(ctx, st.Access.App)
		if err != nil {
			return 0, err
		}
		if named, kinds := st.Access.widens(app); len(named)+len(kinds) > 0 {
			return today, nil
		}
	case st.Operation != nil:
		return s.callWithin(ctx, st.Operation)
	}
	return 0, nil
}

// callWithin is within for call p of an operation that an agent makes for a
// person, with what the call holds.
func (s *Server) callWithin(ctx context.Context, p *planOperation) (time.Duration, error) {
	op, err := callableOf(p.Operation)
	if err != nil {
		return 0, err
	}
	switch op.ID {
	case "approveChange":
		cr, err := s.change(ctx, p.Path["name"])
		if err != nil {
			return 0, err
		}
		app, err := s.appNow(ctx, cr.Spec.App)
		if err != nil {
			return 0, err
		}
		return s.changeWithin(cr.Spec, app)
	case "createUser":
		var groups []string
		_ = json.Unmarshal(p.Body["groups"], &groups)
		return adminWithin(groups...), nil
	case "changeGroupMembers":
		return adminWithin(p.Path["name"]), nil
	case "setGroupStructure":
		var parent string
		_ = json.Unmarshal(p.Body["parent"], &parent)
		return underWithin(parent), nil
	case "removeApp":
		// With its data, which somebody's own app always takes along (E-189).
		app, err := s.appNow(ctx, p.Path["name"])
		if err != nil {
			return 0, err
		}
		if all, _ := strconv.ParseBool(p.Query["deleteData"]); all || app != nil && app.Spec.Owner != "" {
			return lately, nil
		}
	case "approveProposal":
		return today, nil // somebody else's plan, which nobody reads here
	}
	within := op.within()
	if op.changes {
		within = stricter(within, today)
	}
	return within, nil
}

// adminWithin is within for putting somebody into groups.
func adminWithin(groups ...string) time.Duration {
	if slices.ContainsFunc(groups, adminGroup) {
		return lately
	}
	return today
}

// underWithin is within for making a group part of department parent, "" for
// none: its people open what the department opens from then on.
func underWithin(parent string) time.Duration {
	if parent == "" {
		return 0
	}
	return today
}
