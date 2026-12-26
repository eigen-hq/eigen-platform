package api

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/inwords"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// What stands out though no warning tells it (E-936): slow things a rule can
// see and people overlook. A round starts from them, so its letter does not
// depend on where a model happens to look.

const (
	// climbDays is how far back an app's memory is read, a day's mean at
	// each end and one in between: it climbs when both halves rose.
	climbDays = 6
	// climbLeast is the least it rose in that time, climbWithin how soon it
	// reaches its limit at that pace to be worth a word.
	climbLeast  = 64 << 20
	climbWithin = 45 * 24 * time.Hour
	// waitsLong is how long something waits for an admin before the round
	// brings it up again.
	waitsLong = 7 * 24 * time.Hour
)

// noticed is one of them, Says in a sentence with the numbers in it.
type noticed struct {
	// Kind is memory, account, waiting or unread, for what could not be
	// looked at.
	Kind   string `json:"kind"`
	Says   string `json:"says" said:"platform"`
	App    string `json:"app,omitempty"`
	Person string `json:"person,omitempty"`
	// By is when it becomes a problem, where that can be told.
	By *time.Time `json:"by,omitempty"`
	// Open is the read that shows more.
	Open *inboxRef `json:"open,omitempty"`
}

func (s *Server) listNoticed(w http.ResponseWriter, r *http.Request, c *Caller) error {
	parts := make([][]noticed, 3)
	if err := sideBySide(r.Context(),
		func(ctx context.Context) (err error) { parts[0], err = s.climbing(ctx); return },
		func(ctx context.Context) (err error) { parts[1], err = s.unusedAccounts(ctx); return },
		func(ctx context.Context) (err error) { parts[2], err = s.waitingLong(ctx, c); return },
	); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, append([]noticed{}, slices.Concat(parts...)...))
	return nil
}

// climbing are the apps whose memory rises steadily and meets its limit
// soon: they are killed there, mostly at the worst moment.
func (s *Server) climbing(ctx context.Context) ([]noticed, error) {
	day := 24 * time.Hour
	query := usage("sum by (namespace)", "container", `{namespace=~"app-.+"}`)(day)[1].query
	at := [3]map[string]float64{}
	reads := make([]func(context.Context) error, len(at))
	for i := range at {
		when := s.now().Add(-time.Duration(i) * climbDays / 2 * day)
		reads[i] = func(ctx context.Context) error {
			got, err := s.query(ctx, "/api/v1/query", url.Values{"query": {query}, "time": {strconv.FormatInt(when.Unix(), 10)}})
			at[i] = map[string]float64{}
			for _, ser := range got {
				if _, v, ok := cell.Sample(ser.Value); ok {
					at[i][strings.TrimPrefix(ser.Metric["namespace"], "app-")] = v
				}
			}
			return err
		}
	}
	if err := sideBySide(ctx, reads...); err != nil {
		// The rest is worth telling all the same.
		s.log().Warn("reading the apps' memory for a round", "error", err)
		return []noticed{{Kind: "unread", Says: "How much memory the apps use could not be read, so nobody knows whether it climbs."}}, nil
	}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return nil, err
	}
	var out []noticed
	for i := range apps.Items {
		a := &apps.Items[i]
		now, mid, before := at[0][a.Name], at[1][a.Name], at[2][a.Name]
		rose := now - before
		// A good part of it in each half: a jump after an update or a restart
		// is no climb. A person's own app is theirs.
		if a.Spec.Owner != "" || before <= 0 || rose < climbLeast || now-mid < rose/4 || mid-before < rose/4 {
			continue
		}
		var pods corev1.PodList
		if err := s.Kube.List(ctx, &pods, client.InNamespace("app-"+a.Name)); err != nil {
			return nil, err
		}
		limit, ok := reservations(pods.Items)["memoryLimit"].(int64)
		if !ok {
			continue
		}
		left := time.Duration(max(float64(limit)-now, 0) / rose * float64(climbDays*day))
		if left > climbWithin {
			continue
		}
		by := s.now().Add(left)
		out = append(out, noticed{Kind: "memory", App: a.Name, By: &by, Open: refp("appUsage", "name", a.Name),
			Says: fmt.Sprintf("%s needs more memory every day: %s six days ago, %s now. At this pace it reaches its limit of %s around %s, and then it is stopped and starts anew.",
				cmp.Or(a.Spec.Title, a.Name), inwords.Size(int64(before)), inwords.Size(int64(now)), inwords.Size(limit), by.Format("2 January"))})
	}
	slices.SortFunc(out, func(a, b noticed) int { return a.By.Compare(*b.By) })
	return out, nil
}

// unusedAccounts are the people who could sign in and have not for
// dormantAfter: often someone who left, and a door nobody watches.
func (s *Server) unusedAccounts(ctx context.Context) ([]noticed, error) {
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return nil, identityError(err)
	}
	var out []noticed
	for _, u := range users {
		last, long := s.dormant(u)
		if !long || !canSignIn(u) {
			continue
		}
		name, said := cmp.Or(u.Name, u.Username), "has not signed in since "+last.Format("2 January 2006")
		if u.LastLogin == nil {
			said = "never signed in since the account was made on " + last.Format("2 January 2006")
		}
		if isGuest(u.Groups) {
			name += " from outside"
		}
		out = append(out, noticed{Kind: "account", Person: u.Username, Open: refp("listUsers"),
			Says: fmt.Sprintf("%s %s, and the account is open. If they left, lock it.", name, said)})
	}
	slices.SortFunc(out, func(a, b noticed) int { return strings.Compare(a.Person, b.Person) })
	return out, nil
}

// dormant tells when u was last here, and whether that is too long ago.
func (s *Server) dormant(u keycloak.User) (last time.Time, long bool) {
	last = u.Joined
	if u.LastLogin != nil && u.LastLogin.After(last) {
		last = *u.LastLogin
	}
	return last, s.now().Sub(last) > dormantAfter
}

// waitingLong is what waits for the admins for more than waitsLong.
func (s *Server) waitingLong(ctx context.Context, c *Caller) ([]noticed, error) {
	items, _, err := s.waiting(ctx, c, &Caller{Role: RoleAdmin})
	if err != nil {
		return nil, err
	}
	var out []noticed
	for _, it := range items {
		if days := int(s.now().Sub(it.At).Hours() / 24); s.now().Sub(it.At) > waitsLong {
			out = append(out, noticed{Kind: "waiting", App: it.App, Open: it.Open, Says: fmt.Sprintf("“%s” has waited for an admin for %d days.", it.Title, days)})
		}
	}
	return out, nil
}
