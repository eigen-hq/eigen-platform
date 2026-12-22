package api

import (
	"context"
	"crypto/subtle"
	"net/http"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// The link a new cell's installation ends with (E-681): whoever holds it
// says who they are, gets an account of their own that runs the cell, and
// goes on to choose its password. It works until someone runs the cell in
// their own name, so it can be opened again after a closed tab or a typo in
// the address, and never on a cell that is in use.

type firstAccountView struct {
	// Name and Email are of the account made with the link already, whose
	// password nobody chose yet.
	Name    string    `json:"name,omitempty"`
	Email   string    `json:"email,omitempty"`
	Expires time.Time `json:"expires"`
}

type firstAccountRequest struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

type firstAccountMade struct {
	Username string `json:"username"`
	// Password works once: the sign-in asks for one of their own.
	Password string `json:"password"`
}

// getFirstAccount tells the page behind the link whether it still works.
func (s *Server) getFirstAccount(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	link, users, err := s.firstLink(r)
	if err != nil {
		return err
	}
	v := firstAccountView{Expires: link.CreationTimestamp.Add(cell.FirstLinkValid).UTC()}
	if u, ok := madeWith(link, users); ok {
		v.Name, v.Email = u.Name, u.Email
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, v)
	return nil
}

// makeFirstAccount makes the account of the person who holds the link, or
// takes the one the link made before, and gives it a one-time password.
func (s *Server) makeFirstAccount(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	// One at a time: a second click must find the account of the first.
	s.firstAccount.Lock()
	defer s.firstAccount.Unlock()
	link, users, err := s.firstLink(r)
	if err != nil {
		return err
	}
	var req firstAccountRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	name, email := strings.Join(strings.Fields(req.Name), " "), strings.TrimSpace(req.Email)
	if name == "" || !cell.PlainName(name) {
		return errorf(http.StatusBadRequest, "Your name is missing | It goes without the signs < and >. | Type it as people know you.")
	}
	if !cell.PlainAddress(email) {
		return errorf(http.StatusBadRequest, "%q is no mail address | It needs an @ and a domain, like anna@example.com. | Check it for a typo.", email)
	}
	ctx := r.Context()
	if old, ok := madeWith(link, users); ok && (!strings.EqualFold(old.Email, email) || old.Name != name) {
		// They came back to correct what they typed. Nobody was ever in.
		if err := s.asOperator(ctx, "deleteUser", "user/"+old.Username, "made anew by the first person of the cell", func() error { return s.Identity.RemoveUser(ctx, old.Username) }); err != nil {
			return identityError(err)
		}
		users = slices.DeleteFunc(users, func(u keycloak.User) bool { return u.Username == old.Username })
	}
	u, ok := byEmail(users, email)
	switch {
	case !ok:
		if u, err = s.createAs(ctx, keycloak.User{Username: usernameFor(email, users), Name: name, Email: email, Groups: []string{GroupAdmins}, First: true},
			"first person of the cell, from the installation's link"); err != nil {
			return identityError(err)
		}
	case !slices.Contains(u.Groups, GroupAdmins) || !worksHere(u):
		// Someone a move or the built-in account brought in: who runs the
		// cell is not this link's to change.
		return &Error{Status: http.StatusConflict, Code: "address-taken", Msg: "Someone here has the address " + email + " already",
			Next: []Step{{Text: "Take another address of yours."}}}
	}
	before := link.DeepCopy()
	link.Data[cell.FirstLinkMade] = []byte(u.Username)
	if err := s.Kube.Patch(ctx, link, client.MergeFrom(before)); err != nil {
		return err
	}
	var inv keycloak.Invite
	if err := s.asOperator(ctx, "inviteUser", "user/"+u.Username, "one-time password for the first person", func() error {
		var err error
		inv, err = s.Identity.InviteUser(ctx, u.Username, cell.FirstLinkValid, false)
		return err
	}); err != nil {
		return identityError(err)
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, firstAccountMade{Username: u.Username, Password: inv.Password})
	return nil
}

// firstLink is the link the request shows, while it works, and who is here.
func (s *Server) firstLink(r *http.Request) (*corev1.Secret, []keycloak.User, error) {
	over := func(detail string) error {
		return &Error{Status: http.StatusNotFound, Code: "link-over", Msg: "This link does not work any more", Detail: detail,
			Next: []Step{{Text: "Sign in, if you have an account."}, {Text: "Else run the installation again on the server: it shows a new link as long as nobody runs the cell in their own name."}}}
	}
	var link corev1.Secret
	if err := s.Kube.Get(r.Context(), client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.FirstLink}, &link); apierrors.IsNotFound(err) {
		return nil, nil, over("Someone made their account with it.")
	} else if err != nil {
		return nil, nil, err
	}
	shown, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	token := link.Data[cell.FirstLinkToken]
	if len(token) == 0 || subtle.ConstantTimeCompare([]byte(shown), token) != 1 {
		return nil, nil, over("A newer one took its place, or a part of it is missing.")
	}
	if s.now().After(link.CreationTimestamp.Add(cell.FirstLinkValid)) {
		return nil, nil, over("It worked for seven days.")
	}
	users, err := s.Identity.ListUsers(r.Context())
	if err != nil {
		return nil, nil, identityError(err)
	}
	if runsAlready(users) {
		return nil, nil, over("Someone runs this cell already.")
	}
	return &link, users, nil
}

// madeWith is the account the link made, if it is still there.
func madeWith(link *corev1.Secret, users []keycloak.User) (keycloak.User, bool) {
	name := string(link.Data[cell.FirstLinkMade])
	i := slices.IndexFunc(users, func(u keycloak.User) bool { return name != "" && u.Username == name })
	if i < 0 {
		return keycloak.User{}, false
	}
	return users[i], true
}

// runsAlready tells whether someone signed in who runs the cell in their
// own name.
func runsAlready(users []keycloak.User) bool {
	return slices.ContainsFunc(users, func(u keycloak.User) bool {
		return worksHere(u) && u.LastLogin != nil && slices.Contains(u.Groups, GroupAdmins)
	})
}

// KeepFirstLink removes the link once someone runs the cell in their own
// name, looking every interval: from then on nothing makes an admin without
// one.
func (s *Server) KeepFirstLink(ctx context.Context, every time.Duration) {
	for {
		if err := s.endFirstLink(ctx); err != nil && ctx.Err() == nil {
			s.log().Error("the link for the first person was not closed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}

func (s *Server) endFirstLink(ctx context.Context) error {
	var link corev1.Secret
	if err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.FirstLink}, &link); err != nil {
		return client.IgnoreNotFound(err)
	}
	users, err := s.Identity.ListUsers(ctx)
	if err != nil || !runsAlready(users) {
		return err
	}
	return client.IgnoreNotFound(s.Kube.Delete(ctx, &link))
}
