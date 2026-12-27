package api

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
)

// A person changes and takes away their own mail address (E-785): their
// mailbox on the cell at once, an address elsewhere once they typed the code
// mailed to it. Apps know people by their address, so nobody takes one they
// cannot read.

const (
	codeValid = 30 * time.Minute
	codeTries = 5
	// codeAgain is the least time between two codes, so nobody floods an
	// inbox that is not theirs.
	codeAgain = 30 * time.Second
	// backValid is how long the address before can be taken back as it was.
	backValid = time.Hour
)

// mailAddressView is where the platform writes the caller, and where it could.
type mailAddressView struct {
	Address string `json:"address"`
	// Mailbox is their mailbox on the cell; "" for none.
	Mailbox string `json:"mailbox,omitempty"`
	// Apps is the address apps know them by.
	Apps string `json:"apps,omitempty"`
	// Waiting is the address a code went to.
	Waiting *addressWaiting `json:"waiting,omitempty"`
	// Before is the address they may still take back without a code.
	Before string `json:"before,omitempty"`
	// SendsMail: the cell can write to anyone at all.
	SendsMail bool `json:"sendsMail"`
	// MakesMailboxes: the cell has a mail server of its own.
	MakesMailboxes bool `json:"makesMailboxes"`
	// Assistant: an assistant of their own talks to them by mail, and
	// sleeps while they read none (E-953).
	Assistant bool `json:"assistant,omitempty"`
}

type addressWaiting struct {
	Address string    `json:"address"`
	Until   time.Time `json:"until"`
}

// mailboxOf is the address of the mailbox made for the person of that name,
// "" for none.
func (s *Server) mailboxOf(ctx context.Context, name string) (string, error) {
	o, err := s.ownMail(ctx)
	if err != nil || o == nil || s.Mailboxes == nil {
		return "", err
	}
	boxes, err := s.Mailboxes.List(ctx)
	if err != nil {
		return "", mailboxError(err)
	}
	i := slices.IndexFunc(boxes, func(m stalwart.Mailbox) bool { return m.Name == name })
	if i < 0 {
		return "", nil
	}
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return "", identityError(err)
	}
	owners, err := s.mailboxOwners(ctx)
	if err != nil {
		return "", err
	}
	if _, ok := owner(users, owners, boxes[i]); !ok {
		return "", nil
	}
	return boxes[i].Address, nil
}

func (s *Server) viewMailAddress(ctx context.Context, u *keycloak.User) (mailAddressView, error) {
	v := mailAddressView{Address: u.Email, Apps: cmp.Or(u.Address, u.Email)}
	m, err := s.Identity.GetMail(ctx)
	if err != nil {
		return v, identityError(err)
	}
	v.SendsMail = m != nil
	o, err := s.ownMail(ctx)
	if err != nil {
		return v, err
	}
	v.MakesMailboxes = o != nil && s.Mailboxes != nil
	if v.Mailbox, err = s.mailboxOf(ctx, u.Username); err != nil {
		return v, err
	}
	a, err := s.assistantOf(ctx, u.Username)
	if err != nil {
		return v, err
	}
	v.Assistant = a != nil
	if n := u.NewAddress; n != nil && s.now().Before(n.Until) {
		if n.Code == "" {
			v.Before = n.Address
		} else {
			v.Waiting = &addressWaiting{n.Address, n.Until.UTC()}
		}
	}
	return v, nil
}

func (s *Server) getMyMailAddress(w http.ResponseWriter, r *http.Request, c *Caller) error {
	u, err := s.self(r, c)
	if err != nil {
		return err
	}
	v, err := s.viewMailAddress(r.Context(), u)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

func (s *Server) setMyMailAddress(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if c.Via == ViaApp {
		return errorf(http.StatusForbidden, "Only you change your mail address | An app asked for it in your name. | Change it in Settings.")
	}
	var req struct {
		Address *string `json:"address"`
		Code    string  `json:"code"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if req.Address == nil {
		return errorf(http.StatusBadRequest, "No address came with this | An empty one takes yours out. | Say which address I should write to. | raw: address is missing")
	}
	unlock, err := s.lock(r.Context(), lockMail)
	if err != nil {
		return err
	}
	defer unlock()
	u, err := s.self(r, c)
	if err != nil {
		return err
	}
	waits, err := s.changeAddress(r.Context(), c, u, strings.TrimSpace(*req.Address), strings.Join(strings.Fields(req.Code), ""))
	if err != nil {
		return err
	}
	if u, err = s.self(r, c); err != nil {
		return err
	}
	v, err := s.viewMailAddress(r.Context(), u)
	if err != nil {
		return err
	}
	code := http.StatusOK
	if waits {
		code = http.StatusAccepted
	}
	writeJSON(w, code, v)
	return nil
}

// changeAddress moves u's mail to address, or mails a code to it and says
// that it waits. Under lockMail.
func (s *Server) changeAddress(ctx context.Context, c *Caller, u *keycloak.User, address, code string) (waits bool, err error) {
	box, err := s.mailboxOf(ctx, u.Username)
	if err != nil {
		return false, err
	}
	now := s.now().UTC()
	set := func(to string, mailbox bool) error {
		// Where their mail went until now, to take back for a while.
		var back *keycloak.NewAddress
		if u.Email != "" && !u.AtMailbox {
			back = &keycloak.NewAddress{Address: u.Email, Sent: now, Until: now.Add(backValid)}
		}
		_, err := s.Identity.SetAddress(ctx, u.Username, to, mailbox, back)
		var ke *keycloak.Error
		if errors.As(err, &ke) && ke.Status == http.StatusConflict {
			return addressTaken(to)
		}
		return identityErrorOr(err)
	}
	switch {
	case box != "" && (address == "" || strings.EqualFold(address, box)):
		if u.AtMailbox {
			return false, nil
		}
		actionDetail(ctx, "mail goes to their mailbox on the cell")
		return false, set(box, true)
	case strings.EqualFold(address, u.Email):
		return false, nil
	case address == "":
		actionDetail(ctx, "mail address taken away")
		if err := set("", false); err != nil {
			return false, err
		}
		if err := s.giveAddresses(ctx); err != nil {
			s.log().Info("a person without an address gets one for the apps with the next pass", "error", err)
		}
		return false, nil
	}
	if !cell.PlainAddress(address) {
		return false, &Error{Status: http.StatusBadRequest, Code: "no-mail-address", Msg: "That does not look like a mail address",
			Detail: "It needs a name, an @ and where the mail is, such as anna@example.com.", Next: []Step{{Text: "Check it for a typo and try again."}}}
	}
	o, err := s.ownMail(ctx)
	if err != nil {
		return false, err
	}
	kept, err := s.keepsMail(ctx, o, address)
	if err != nil {
		return false, err
	}
	if kept {
		e := &Error{Status: http.StatusConflict, Code: "not-your-mailbox", Msg: address + " is not your mailbox",
			Detail: "Mail to it would reach somebody else here, or nobody.",
			Next:   []Step{{Text: "Take an address outside this cell."}, {Text: "Or ask an admin for a mailbox of your own here."}}}
		if box != "" {
			e.Next = []Step{{Text: "Take your own mailbox, " + box + "."}, {Text: "Or an address outside this cell."}}
		}
		return false, e
	}
	if err := s.notAPersons(ctx, address); err != nil {
		return false, err
	}
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return false, identityError(err)
	}
	if slices.ContainsFunc(users, func(x keycloak.User) bool {
		return x.UID != u.UID && (strings.EqualFold(x.Email, address) || strings.EqualFold(x.Address, address))
	}) {
		return false, addressTaken(address)
	}

	n := u.NewAddress
	if n != nil && (!strings.EqualFold(n.Address, address) || !now.Before(n.Until)) {
		n = nil
	}
	if n != nil && n.Code == "" {
		actionDetail(ctx, "back to the mail address before")
		return false, set(address, false)
	}
	if code != "" {
		if err := s.checkCode(ctx, u.Username, n, address, code); err != nil {
			return false, err
		}
		actionDetail(ctx, "new mail address, confirmed with a code")
		return false, set(address, false)
	}
	m, err := s.Identity.GetMail(ctx)
	if err != nil {
		return false, identityError(err)
	}
	if m == nil {
		// Nothing can be mailed: an admin may set any address (updateUser),
		// their own too.
		if c.Role == RoleAdmin {
			actionDetail(ctx, "new mail address, not confirmed: the cell sends no mail")
			return false, set(address, false)
		}
		return false, &Error{Status: http.StatusConflict, Code: "cannot-check-address", Msg: "I cannot check that this address is yours yet",
			Detail: "I would send you a code, but this cell sends no mail so far.", Next: []Step{{Text: "Ask an admin to change your address under Team."}}}
	}
	if n != nil && now.Sub(n.Sent) < codeAgain {
		return false, &Error{Status: http.StatusTooManyRequests, Code: "code-just-sent", Msg: "A code is on its way to " + address,
			Detail: "Mail can take a minute.", Next: []Step{{Text: "Look into your spam folder, then ask for a new code."}}, Retry: codeAgain - now.Sub(n.Sent)}
	}
	return true, s.mailCode(ctx, *m, u, address, now)
}

// mailCode sends a new code to address and keeps its hash on the account.
func (s *Server) mailCode(ctx context.Context, m cell.Mail, u *keycloak.User, address string, now time.Time) error {
	k, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return err
	}
	code := fmt.Sprintf("%06d", k)
	n := &keycloak.NewAddress{Address: address, Code: codeHash(address, code), Sent: now, Until: now.Add(codeValid)}
	if _, err := s.Identity.SetNewAddress(ctx, u.Username, n); err != nil {
		return identityError(err)
	}
	shown := code[:3] + " " + code[3:]
	l := cell.Letter{Subject: "Your code: " + shown, Code: shown, Say: []string{hello(*u), "Your code is " + shown + ".",
		fmt.Sprintf("Type it where you changed your mail address. From then on the platform writes to you here. The code works for %s.", cell.Took(codeValid))},
		More: []string{"You did not ask for this? Then ignore this mail: without the code nothing changes."}}
	if err := s.post(ctx, m, []cell.Reader{{Address: address, Language: u.Preferences.Language}}, l); err != nil {
		if _, uerr := s.Identity.SetNewAddress(ctx, u.Username, nil); uerr != nil {
			s.log().Error("a code nobody got stays until it runs out", "error", uerr)
		}
		e := upstream(http.StatusBadGateway, err, "The code did not reach %s", address)
		e.Code, e.Detail = "code-not-sent", "Your address stays as it was."
		e.Next = []Step{{Text: "Check the address for a typo and try again."}, {Text: "If it fails again, ask an admin whether the cell's mail works.", Operation: "getMail"}}
		return e
	}
	actionDetail(ctx, "code sent to a new mail address")
	return nil
}

// checkCode takes the code mailed to address; a wrong one counts.
func (s *Server) checkCode(ctx context.Context, username string, n *keycloak.NewAddress, address, code string) error {
	again := []Step{{Text: "Send a new code.", Operation: "setMyMailAddress"}}
	if n == nil || n.Tries >= codeTries {
		return &Error{Status: http.StatusConflict, Code: "code-expired", Msg: "This code no longer works", Detail: fmt.Sprintf("A code works for %d minutes and %d tries. Your address stays as it was.", int(codeValid.Minutes()), codeTries), Next: again}
	}
	if subtle.ConstantTimeCompare([]byte(n.Code), []byte(codeHash(address, code))) == 1 {
		return nil
	}
	n.Tries++
	if _, err := s.Identity.SetNewAddress(ctx, username, n); err != nil {
		return identityError(err)
	}
	return &Error{Status: http.StatusBadRequest, Code: "wrong-code", Msg: "That is not the code I sent", Detail: "It has six digits and is in the newest mail to " + address + ".",
		Next: append([]Step{{Text: "Compare it with the mail and type it again."}}, again...)}
}

func codeHash(address, code string) string {
	h := sha256.Sum256([]byte(strings.ToLower(address) + " " + code))
	return hex.EncodeToString(h[:])
}

func addressTaken(address string) error {
	return &Error{Status: http.StatusConflict, Code: "address-in-use", Msg: address + " belongs to another account here",
		Detail: "Apps tell people apart by their address, so two accounts cannot share one.",
		Next:   []Step{{Text: "Take another address."}, {Text: "If the other account is yours too, ask an admin to change its address first."}}}
}

func identityErrorOr(err error) error {
	if err == nil {
		return nil
	}
	return identityError(err)
}
