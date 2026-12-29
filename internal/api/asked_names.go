package api

import (
	"context"
	"slices"
	"strings"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/capability"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// People say "the wiki", "Paul" and "Mia's laptop", not BookStack,
// paul.winter and a number (E-931). What only one thing here can mean names
// it as well as its own name does.

// sayPerson are the ways to say u among users: the user name, the full name,
// the address, and a first or last name nobody else here has.
func sayPerson(users []keycloak.User, u keycloak.User) []string {
	ways := []string{u.Username, u.Name, u.Email}
	if parts := strings.Fields(u.Name); len(parts) > 1 {
		for _, part := range []string{parts[0], parts[len(parts)-1]} {
			if !slices.ContainsFunc(users, func(o keycloak.User) bool {
				return o.Username != u.Username && !o.Machine && (mentions(o.Name, part) || mentions(o.Username, part))
			}) {
				ways = append(ways, part)
			}
		}
	}
	for _, w := range slices.Clone(ways) {
		if w != "" && w != u.Email && !strings.HasSuffix(w, "s") {
			ways = append(ways, w+"s") // "Pauls Laptop"
		}
	}
	return ways
}

// calledApps are the apps text means by what they are for: the only one here
// that does a job it names. None when it calls an app by its name: then it
// means that one.
func (s *Server) calledApps(ctx context.Context, text string) ([]string, error) {
	var all cellv1.AppList
	if err := s.Kube.List(ctx, &all); err != nil {
		return nil, err
	}
	apps := slices.DeleteFunc(all.Items, func(a cellv1.App) bool { return !mapped(&a) })
	if slices.ContainsFunc(apps, func(a cellv1.App) bool { return mentions(text, a.Name) || mentions(text, a.Spec.Title) }) {
		return nil, nil
	}
	return s.jobsNamed(ctx, apps, text, true)
}

// jobsNamed are those of apps that text names by what they do; with alone only
// where no other does the same.
func (s *Server) jobsNamed(ctx context.Context, apps []cellv1.App, text string, alone bool) ([]string, error) {
	does, err := s.jobs(ctx)
	if err != nil {
		return nil, err
	}
	entries, err := s.catalog()
	if err != nil {
		return nil, err
	}
	words := appWords(entries)
	of := map[string][]string{} // job to the apps that do it
	for i := range apps {
		a := &apps[i]
		for _, j := range does(a).Capabilities {
			of[j.Capability] = append(of[j.Capability], a.Name)
		}
		for _, w := range words.all(a) {
			if mentions(text, w) {
				of["used for "+w] = append(of["used for "+w], a.Name)
			}
		}
	}
	var out []string
	for job, names := range of {
		if (len(names) == 1 || !alone) && (strings.HasPrefix(job, "used for ") || slices.Contains(capability.For(text), job)) {
			out = append(out, names...)
		}
	}
	slices.Sort(out)
	out = slices.Compact(out)
	return out, nil
}

// onlyNamed is the one app message is about, by its name or by what it does,
// "" when that is none or several: what a sentence of it calls "it" (E-1702).
func (s *Server) onlyNamed(ctx context.Context, message string) (string, error) {
	var all cellv1.AppList
	if err := s.Kube.List(ctx, &all); err != nil {
		return "", err
	}
	// Somebody's own app counts too: "Diary is slow. Change its command".
	named := slices.DeleteFunc(slices.Clone(all.Items), func(a cellv1.App) bool { return !mentions(message, a.Name) && !mentions(message, a.Spec.Title) })
	if len(named) != 1 || !mapped(&named[0]) {
		return "", nil
	}
	only := named[0].Name
	others, err := s.jobsNamed(ctx, slices.DeleteFunc(all.Items, func(a cellv1.App) bool { return a.Name == only || !mapped(&a) }), message, false)
	if err != nil || len(others) > 0 {
		return "", err
	}
	return only, nil
}

// sayComputers are the ways to say each computer on the company's list: by its
// name, and by its person's when they have only one.
func (s *Server) sayComputers(ctx context.Context, users []keycloak.User) (map[string][]string, error) {
	out := map[string][]string{}
	if s.Devices == nil {
		return out, nil
	}
	all, err := s.Devices.Devices(ctx, "")
	if err != nil {
		return nil, err
	}
	count := map[string]int{}
	for _, d := range all {
		count[d.PersonID]++
	}
	for _, d := range all {
		out[d.ID] = []string{}
		if d.Report != nil {
			out[d.ID] = append(out[d.ID], d.Report.Name)
		}
		if i := slices.IndexFunc(users, func(u keycloak.User) bool { return u.UID == d.PersonID }); i >= 0 && count[d.PersonID] == 1 {
			out[d.ID] = append(out[d.ID], sayPerson(users, users[i])...)
		}
	}
	return out, nil
}
