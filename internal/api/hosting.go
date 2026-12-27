package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// What an installation nobody watches leaves to the cell: the hosting
// profile (E-473), where its plan is managed and who supports it, and the
// first person, who gets an account and the invite (E-474).

const (
	// firstInvites is how many invites the first person gets, a week apart,
	// while they have not come in: they alone can let anyone else in.
	firstInvites = 4
	// inviteTries is how long a failing invite is tried after the
	// installer asked for it; a new run asks again.
	inviteTries = time.Hour
)

type hostingView struct {
	Plan *planView `json:"plan,omitempty"`
}

type planView struct {
	Name    string        `json:"name"`
	URL     string        `json:"url"`
	Machine *machineOffer `json:"machine,omitempty"`
	// Books: the host takes the cell's call for one more machine (E-660).
	Books bool `json:"books"`
}

// machineOffer is what the host says one more machine costs (E-564).
type machineOffer struct {
	Price    float64 `json:"price"`
	Currency string  `json:"currency"`
	Disk     int64   `json:"disk"`
}

// hosting is where the cell's plan is managed; empty on a cell that
// nobody hosts for its company.
func (s *Server) hosting(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	cm, err := s.systemConfig(r.Context(), cell.HostingProfile)
	if err != nil {
		return err
	}
	v := hostingView{}
	if cm != nil {
		h, err := cell.ReadHosting(cm.Data)
		if err != nil {
			return err
		}
		if h.PlanURL != "" {
			v.Plan = &planView{Name: h.PlanName, URL: h.PlanURL, Books: h.BookingURL != ""}
			if m := h.Machine; m.Price > 0 {
				v.Plan.Machine = &machineOffer{Price: m.Price, Currency: m.Currency, Disk: m.Disk}
			}
		}
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// systemConfig is a ConfigMap of the cell's own; nil when there is none.
func (s *Server) systemConfig(ctx context.Context, name string) (*corev1.ConfigMap, error) {
	var cm corev1.ConfigMap
	err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: name}, &cm)
	if apierrors.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &cm, nil
}

// patchConfig merges data into the cell-system ConfigMap name; a nil value
// removes its key.
func (s *Server) patchConfig(ctx context.Context, name string, data any) error {
	patch, err := json.Marshal(map[string]any{"data": data})
	if err != nil {
		return err
	}
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: name}}
	if name == cell.Updates {
		defer s.zoned.Store(nil)
	}
	return s.Kube.Patch(ctx, cm, client.RawPatch(types.MergePatchType, patch))
}

// zoneRead is the cell's time zone and when it was read.
type zoneRead struct {
	loc *time.Location
	at  time.Time
}

// zone is the cell's time zone. Many answers name an hour or begin at a
// midnight, and it changes once in a cell's life: it is read once a minute,
// and anew after this API set it.
func (s *Server) zone(ctx context.Context) (*time.Location, error) {
	if z := s.zoned.Load(); z != nil && time.Since(z.at) < time.Minute {
		return z.loc, nil
	}
	loc, err := cell.Zone(ctx, s.Kube)
	if err == nil {
		s.zoned.Store(&zoneRead{loc, time.Now()})
	}
	return loc, err
}

// upsertSecret merges data into Secret ns/name and makes the Secret when it
// is missing; a nil value removes its key.
func (s *Server) upsertSecret(ctx context.Context, ns, name string, data map[string][]byte) error {
	patch, err := json.Marshal(map[string]any{"data": data})
	if err != nil {
		return err
	}
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name}}
	err = s.Kube.Patch(ctx, secret, client.RawPatch(types.MergePatchType, patch))
	if !apierrors.IsNotFound(err) {
		return err
	}
	secret.Type, secret.Data = corev1.SecretTypeOpaque, map[string][]byte{}
	for k, v := range data {
		if v != nil {
			secret.Data[k] = v
		}
	}
	if len(secret.Data) == 0 {
		return nil // nothing to remove
	}
	if err = s.Kube.Create(ctx, secret); apierrors.IsAlreadyExists(err) {
		err = s.Kube.Patch(ctx, secret, client.RawPatch(types.MergePatchType, patch))
	}
	return err
}

// keepHosting makes the support account of the hosting profile, invites the
// first person and brings in the cell an installation asked for. The
// installer waits for these, so a pass comes every few seconds; it reads
// three ConfigMaps and, with nothing to do, nothing else.
func (s *Server) keepHosting(ctx context.Context) error {
	return errors.Join(s.profileSupport(ctx), s.inviteFirst(ctx), s.askedMove(ctx))
}

// profileSupport makes the support account the hosting profile names, once
// and locked: only an admin lets it in (E-392). An account an admin
// removed does not come back.
func (s *Server) profileSupport(ctx context.Context) error {
	cm, err := s.systemConfig(ctx, cell.HostingProfile)
	if err != nil || cm == nil {
		return err
	}
	if cm.Data[cell.HostingOver] != "" {
		return s.endHosting(ctx, cm.Data)
	}
	h, err := cell.ReadHosting(cm.Data)
	if err != nil || h.SupportEmail == "" || cm.Data[cell.HostingSupport] != "" {
		return err
	}
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return err
	}
	u, ok := byEmail(users, h.SupportEmail)
	if !ok {
		name := h.SupportName
		if name == "" {
			name = "Support"
		}
		if u, err = s.createAs(ctx, keycloak.User{Username: usernameFor(h.SupportEmail, users), Name: name, Email: h.SupportEmail, Groups: []string{GroupSupport}},
			"support account of the hosting profile"); err != nil {
			return err
		}
		// Locked at once, not at the next sweep.
		if _, err := s.Identity.EndSupport(ctx, u.Username); err != nil {
			return err
		}
	}
	return s.patchConfig(ctx, cell.HostingProfile, map[string]string{cell.HostingSupport: u.Username})
}

// endHosting takes the host out of a cell it handed over (E-651): the
// support account it came with goes, then all of the profile.
func (s *Server) endHosting(ctx context.Context, data map[string]string) error {
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return err
	}
	name := data[cell.HostingSupport]
	// Only while it is the support account: an admin may have made the
	// person one of their own since.
	if slices.ContainsFunc(users, func(u keycloak.User) bool {
		return name != "" && u.Username == name && slices.Contains(u.Groups, GroupSupport)
	}) {
		if err := s.asOperator(ctx, "deleteUser", "user/"+name, "the host handed the cell over", func() error { return s.Identity.RemoveUser(ctx, name) }); err != nil {
			return err
		}
		s.accessChanged(ctx, name)
	}
	gone := map[string]any{}
	for k := range data {
		gone[k] = nil
	}
	return s.patchConfig(ctx, cell.HostingProfile, gone)
}

// inviteFirst gives the first person an admin account and mails them the
// invite: when the installer asks, and again when a link ended before they
// came in. Never a one-time password: nobody would see it.
func (s *Server) inviteFirst(ctx context.Context) error {
	cm, err := s.systemConfig(ctx, cell.FirstAdminConfig)
	if err != nil || cm == nil {
		return err
	}
	f, err := cell.ReadFirstAdmin(cm.Data)
	if err != nil {
		return err
	}
	now := s.now()
	asked := f.Asked != f.Answered
	if asked {
		if at, err := time.Parse(time.RFC3339, f.Asked); err != nil || now.Sub(at) > inviteTries {
			return err
		}
	} else if f.Done || f.Invites >= firstInvites || now.Before(f.Expires) {
		return nil
	}
	err = s.tryFirst(ctx, &f, asked)
	if f.Error = ""; err != nil {
		f.Error = err.Error()
		if !asked {
			f.Expires = now.Add(24 * time.Hour) // the next try
		}
	}
	return errors.Join(err, s.patchConfig(ctx, cell.FirstAdminConfig, f.Status()))
}

func (s *Server) tryFirst(ctx context.Context, f *cell.FirstAdmin, asked bool) error {
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return err
	}
	u, ok := byEmail(users, f.Email)
	if i := slices.IndexFunc(users, func(x keycloak.User) bool { return f.Username != "" && x.Username == f.Username }); i >= 0 {
		// The installer named another address, as the first one was wrong: the
		// account nobody used goes, and with it the link sent there.
		if old := users[i]; !strings.EqualFold(old.Email, f.Email) && old.LastLogin == nil && asked {
			if err := s.asOperator(ctx, "deleteUser", "user/"+old.Username, "invited at another address instead", func() error { return s.Identity.RemoveUser(ctx, old.Username) }); err != nil {
				return err
			}
			users = slices.Delete(users, i, i+1)
		} else {
			u, ok = old, true
		}
	}
	if ok && u.LastLogin != nil || !asked && (!ok || !u.Active) {
		f.Done, f.Answered = true, f.Asked // in already, or an admin took the account away
		return nil
	}
	if !ok {
		name := f.Name
		if name == "" {
			name, _, _ = strings.Cut(f.Email, "@")
		}
		if u, err = s.createAs(ctx, keycloak.User{Username: usernameFor(f.Email, users), Name: name, Email: f.Email, Groups: []string{GroupAdmins}, First: true},
			"first person of the cell"); err != nil {
			return err
		}
	}
	f.Username = u.Username
	if ok && asked && !slices.Contains(u.Groups, GroupAdmins) {
		// Here from a move (E-650), and named the first admin.
		if err := s.asOperator(ctx, "changeGroupMembers", "user/"+u.Username, "first person of the cell", func() error {
			_, err := s.Identity.ChangeGroupMembers(ctx, GroupAdmins, []string{u.Username}, nil)
			return err
		}); err != nil {
			return err
		}
	}
	m, err := s.Identity.GetMail(ctx)
	if err != nil {
		return err
	}
	if m == nil {
		return errors.New("the cell has no mail server yet")
	}
	o, err := s.ownMail(ctx)
	if err != nil {
		return err
	}
	if kept, err := s.keepsMail(ctx, o, f.Email); err != nil {
		return err
	} else if kept {
		// The invite would lie in a mailbox that opens only after it.
		return fmt.Errorf("%s is an address on the cell's own mail server, which they open only once signed in: name one elsewhere", f.Email)
	}
	var inv keycloak.Invite
	if err := s.asOperator(ctx, "inviteUser", "user/"+u.Username, "invite to the first person", func() error {
		var err error
		if inv, err = s.invite(ctx, u.Username, inviteValid); err == nil && !inv.Mailed {
			err = errors.New("the cell stopped sending mail")
		}
		return err
	}); err != nil {
		return err
	}
	if asked {
		f.Invites = 0
	}
	f.Invites, f.Expires, f.Answered, f.Done = f.Invites+1, inv.Expires, f.Asked, false
	return nil
}

// createAs makes an account for the platform itself, recorded.
func (s *Server) createAs(ctx context.Context, u keycloak.User, why string) (keycloak.User, error) {
	var out keycloak.User
	err := s.asOperator(ctx, "createUser", "user/"+u.Username, why, func() error {
		err := s.nameFree(ctx, u.Username, u.Email)
		if err == nil {
			out, err = s.Identity.CreateUser(ctx, u, "")
		}
		return err
	})
	return out, err
}

func byEmail(users []keycloak.User, address string) (keycloak.User, bool) {
	i := slices.IndexFunc(users, func(u keycloak.User) bool { return strings.EqualFold(u.Email, address) })
	if i < 0 {
		return keycloak.User{}, false
	}
	return users[i], true
}

var notInUsername = regexp.MustCompile(`[^a-z0-9._-]+`)

// usernameFor is a free username for the person at address: the part
// before the @, else with the company's name behind it (admin@example.com
// becomes admin.example, as admin is the cell's own account).
func usernameFor(address string, users []keycloak.User) string {
	local, domain, _ := strings.Cut(strings.ToLower(address), "@")
	local, _, _ = strings.Cut(local, "+")
	label, _, _ := strings.Cut(domain, ".")
	clean := func(v string) string {
		v = notInUsername.ReplaceAllString(v, "-")
		return strings.Trim(v[:min(len(v), 25)], "._-")
	}
	base := clean(local)
	if base == "" {
		base = "person"
	}
	for i, name := 1, base; ; i++ {
		// Three characters are the identity's least.
		if len(name) >= 3 && !slices.ContainsFunc(users, func(u keycloak.User) bool { return strings.EqualFold(u.Username, name) }) {
			return name
		}
		if name = base + "." + clean(label); i > 1 {
			name = fmt.Sprintf("%s-%d", name, i)
		}
	}
}
