package api

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
	"github.com/eigen-hq/eigen-platform/internal/switchover"
)

// A company moves over from Microsoft 365 or Google Workspace (E-960): an
// admin lets the cell in there once, the platform looks at who and what is
// there and makes everyone their account and mailbox, internal/program/mover copies
// mail, calendars, contacts and files while people go on working in the old
// place, and on one yes the company works here. It only reads over there,
// and takes its own access away at the end.
//
// The whole move is one state every API pod reads (switchRun). One pod at a
// time drives it (driveSwitch); calls and the mover's reports change it
// under a lock of their own that is never held for long (alterSwitch).

// Where a move stands.
const (
	switchConnect = "connect" // the admin lets the cell in
	switchLook    = "look"    // the platform reads who is there
	switchChoose  = "choose"  // who comes along
	switchCopy    = "copy"    // everything comes over, people work in the old place
	switchDay     = "switch"  // the last of it comes over, then people get their way in
	switchTrail   = "trail"   // people work here, late mail still comes over
	switchDone    = "done"
)

const (
	// switchState names it in the shared state.
	switchState = "switchover"
	// connectFor is how long the way in stays open.
	connectFor = 2 * time.Hour
	// trailFor is how long late mail still comes over once mail reaches the
	// cell, trailMost how long at most.
	trailFor, trailMost = 7 * 24 * time.Hour, 60 * 24 * time.Hour
)

// switchRun is one move. What only the platform needs has no place in what
// a person reads (switchView).
type switchRun struct {
	ID       string    `json:"id"`
	Provider string    `json:"provider"`
	Stage    string    `json:"stage"`
	By       string    `json:"by"`
	ByID     string    `json:"byId"`
	Started  time.Time `json:"started"`
	// Way is how the admin lets the cell in: code, link or key.
	Way string `json:"way"`
	// Code is Microsoft's; Link and Verifier are the sign-in without one.
	Code     *switchover.Code `json:"code,omitempty"`
	Link     string           `json:"link,omitempty"`
	Verifier string           `json:"verifier,omitempty"`
	// Pass lets Google's script hand its key in, once.
	Pass string `json:"pass,omitempty"`
	// Allow is the page at Google where the admin allows the key.
	Allow string `json:"allow,omitempty"`
	// Trouble is what stands in the way now.
	Trouble *switchTrouble `json:"trouble,omitempty"`

	Company string         `json:"company,omitempty"`
	Domain  string         `json:"domain,omitempty"`
	Domains []string       `json:"domains,omitempty"`
	Rooms   []string       `json:"rooms,omitempty"`
	People  []switchPerson `json:"people,omitempty"`
	Teams   []switchTeam   `json:"teams,omitempty"`

	// Round counts how often everything is looked through (switchover.Work).
	Round int `json:"round"`
	// Seen is when the mover last asked; Stuck why no mail comes at all.
	Seen  *time.Time `json:"seen,omitempty"`
	Stuck string     `json:"stuck,omitempty"`
	// Copying, Here, Asked, Switched and Ended are when each began: the
	// copy, when all of it was here first, the yes to the switch, the
	// switch, and the end.
	Copying  *time.Time `json:"copying,omitempty"`
	Here     *time.Time `json:"here,omitempty"`
	Asked    *time.Time `json:"asked,omitempty"`
	Switched *time.Time `json:"switched,omitempty"`
	Ended    *time.Time `json:"ended,omitempty"`
	// Stopped: a person ended it before the switch.
	Stopped bool `json:"stopped,omitempty"`
	// App is the app that keeps files and calendars, Files how large its
	// volume has to be for them (0: it sets no size of its own), Grows the
	// change that makes it so.
	App   string `json:"app,omitempty"`
	Files int64  `json:"files,omitempty"`
	Grows string `json:"grows,omitempty"`
	// Elsewhere are addresses on the company's other domains, which the
	// cell takes no mail for.
	Elsewhere []string `json:"elsewhere,omitempty"`
	// Records are the DNS records of the company's domain, looked up at
	// Looked; Arrives is since when its mail comes here.
	Records []dnsRecord `json:"records,omitempty"`
	Looked  *time.Time  `json:"looked,omitempty"`
	Arrives *time.Time  `json:"arrives,omitempty"`
	// Left: the access at the old provider is gone. LeaveRaw is why not.
	Left     bool   `json:"left,omitempty"`
	LeaveRaw string `json:"leaveRaw,omitempty"`
}

// switchPerson is one address of the company: a person, a shared mailbox or
// a mailing list.
type switchPerson struct {
	switchover.Account
	// Take: comes along.
	Take bool `json:"take"`
	// Username is who they are here, set once they have an account; for a
	// shared mailbox or a list it is the mailbox's name.
	Username string `json:"username,omitempty"`
	UID      string `json:"uid,omitempty"`
	// Made: the move made the account. Ready: account and mailbox are there.
	Made  bool `json:"made,omitempty"`
	Ready bool `json:"ready,omitempty"`
	// Trouble is why their account or mailbox is not there yet, Tried when
	// the platform last tried.
	Trouble *switchTrouble `json:"trouble,omitempty"`
	Tried   *time.Time     `json:"tried,omitempty"`
	// Barred may not open the app for files.
	Barred bool `json:"barred,omitempty"`
	// Given are the ids of who got this shared mailbox by the move.
	Given []string `json:"given,omitempty"`
	// Invited is when their invite went out, NoInvite that none could.
	Invited  *time.Time `json:"invited,omitempty"`
	NoInvite bool       `json:"noInvite,omitempty"`

	Progress switchover.Progress `json:"progress"`
}

// switchTeam is the files of a team.
type switchTeam struct {
	switchover.Drive
	Take bool `json:"take"`
	// Keeper is the username whose files hold the folder; Given are the
	// usernames of who can open it too, Unshared who cannot yet, and Shared
	// tells that everyone can.
	Keeper   string   `json:"keeper,omitempty"`
	Shared   bool     `json:"shared,omitempty"`
	Given    []string `json:"given,omitempty"`
	Unshared []string `json:"unshared,omitempty"`

	Files *switchover.Part `json:"files,omitempty"`
}

// switchTrouble is a failure as the API answers one.
type switchTrouble struct {
	Error  string `json:"error" said:"platform"`
	Code   string `json:"code"`
	Detail string `json:"detail,omitempty" said:"platform"`
	Next   []Step `json:"next,omitempty"`
	Raw    string `json:"raw,omitempty"`
}

func failedAs(err error) *switchTrouble {
	if err == nil {
		return nil
	}
	e := (*Error)(nil)
	if !errors.As(err, &e) {
		e = unexpected(err)
	}
	return &switchTrouble{Error: e.Msg, Code: codeOf(e), Detail: e.Detail, Next: e.Next, Raw: e.Raw}
}

// runs tells a move that still does something.
func (v *switchRun) runs() bool { return v != nil && v.ID != "" && v.Ended == nil }

// moves tells the stages the mover works in.
func (v *switchRun) moves() bool {
	return v.runs() && slices.Contains([]string{switchCopy, switchDay, switchTrail}, v.Stage)
}

// title is the provider as people call it.
func (v *switchRun) title() string { return providerTitle(v.Provider) }

func providerTitle(p string) string {
	if p == switchover.Google {
		return "Google Workspace"
	}
	return "Microsoft 365"
}

// folder is what the provider calls people's files, and so their folder here.
func (v *switchRun) folder() string {
	if v.Provider == switchover.Google {
		return "Google Drive"
	}
	return "OneDrive"
}

// lastSwitch is the move as last written, nil before the first.
func (s *Server) lastSwitch(ctx context.Context) (*switchRun, error) {
	raw, err := s.shared().State(ctx, switchState)
	if err != nil {
		return nil, dbDown(err)
	}
	if raw == nil {
		return nil, nil
	}
	var v switchRun
	if err := json.Unmarshal(raw, &v); err != nil || v.ID == "" {
		return nil, err
	}
	return &v, nil
}

// errSwitchGone: the move a change was for ended or is another one now.
var errSwitchGone = errors.New("the move is another one now")

// alterSwitch changes the move id; "" is a new one. Only this writes it.
func (s *Server) alterSwitch(ctx context.Context, id string, change func(v *switchRun) error) (*switchRun, error) {
	unlock, err := s.lock(ctx, lockSwitchover)
	if err != nil {
		return nil, err
	}
	defer unlock()
	v, err := s.lastSwitch(ctx)
	if err != nil {
		return nil, err
	}
	if v == nil {
		v = &switchRun{}
	}
	if id != "" && v.ID != id {
		return nil, errSwitchGone
	}
	if err := change(v); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(v)
	if err == nil {
		err = s.shared().PutState(ctx, switchState, raw)
	}
	if err != nil {
		return nil, dbDown(err)
	}
	return v, nil
}

// inSwitch changes the move under way for a call; stages are where the call
// makes sense.
func (s *Server) inSwitch(ctx context.Context, change func(v *switchRun) error, stages ...string) (*switchRun, error) {
	return s.alterSwitch(ctx, "", func(v *switchRun) error {
		if !v.runs() {
			return errorf(http.StatusConflict, "No move is under way | It ended, or none was started yet. | Start one (startSwitchover)")
		}
		if !slices.Contains(stages, v.Stage) {
			return errorf(http.StatusConflict, "The move is past this step | Somebody went on with it meanwhile. | See where it stands (getSwitchover)")
		}
		return change(v)
	})
}

// What Secret cell.Switchover holds: the mover's key, the access at the old
// provider and the first passwords of the accounts the move made, by id.
const (
	switchKey       = "key"
	switchAccess    = "access"
	switchPasswords = "passwords"
)

func (s *Server) switchSecret(ctx context.Context) (map[string][]byte, error) {
	var sec corev1.Secret
	if err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.Switchover}, &sec); err != nil {
		return nil, fmt.Errorf("the keys of a move (secret %s): %w", cell.Switchover, err)
	}
	return sec.Data, nil
}

func (s *Server) access(ctx context.Context) (*switchover.Access, error) {
	data, err := s.switchSecret(ctx)
	if err != nil {
		return nil, err
	}
	var a switchover.Access
	if len(data[switchAccess]) == 0 {
		return nil, errorf(http.StatusConflict, "The cell is not let in there any more | Its access was removed. | Start the move again (startSwitchover)")
	}
	return &a, json.Unmarshal(data[switchAccess], &a)
}

func (s *Server) keepAccess(ctx context.Context, a *switchover.Access) error {
	raw, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return s.upsertSecret(ctx, cell.SystemNamespace, cell.Switchover, map[string][]byte{switchAccess: raw})
}

// startSwitchover opens the way in for the admin: a code or a link at
// Microsoft, a script at Google.
func (s *Server) startSwitchover(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		Provider string `json:"provider"`
		Way      string `json:"way"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if req.Provider != switchover.Microsoft && req.Provider != switchover.Google {
		return errorf(http.StatusBadRequest, "Where the company is today is missing | The cell brings it over from Microsoft 365 or Google Workspace. | Name one of the two (startSwitchover) | raw: provider is microsoft or google")
	}
	ctx := r.Context()
	last, err := s.lastSwitch(ctx)
	if err != nil {
		return err
	}
	if last.runs() && last.Stage != switchConnect {
		return errorf(http.StatusConflict, "A move is under way already | From %s, started by %s. | Go on with it (getSwitchover) | Or stop it first (stopSwitchover)", last.title(), last.By)
	}
	n := &switchRun{ID: strings.ToLower(rand.Text()), Provider: req.Provider, Stage: switchConnect, Way: "code", By: c.Username, ByID: c.ID, Started: s.now().UTC()}
	switch {
	case req.Provider == switchover.Google:
		n.Way, n.Pass = "script", rand.Text()
		if req.Way == "key" {
			n.Way = "key"
		}
	case req.Way == "link":
		n.Way = "link"
		n.Link, n.Verifier = switchover.MicrosoftLink()
	case req.Way == "key":
		n.Way = "key"
	default:
		code, err := s.provider().MicrosoftCode(ctx)
		if err != nil {
			return providerSaid(n.Provider, err)
		}
		n.Code = &code
	}
	if _, err := s.alterSwitch(ctx, "", func(v *switchRun) error {
		if v.runs() && v.Stage != switchConnect {
			return errorf(http.StatusConflict, "A move is under way already | Somebody started it a moment ago. | Go on with it (getSwitchover)")
		}
		*v = *n
		return nil
	}); err != nil {
		return err
	}
	affects(ctx, "switchover")
	actionDetail(ctx, "let the cell in at "+n.title())
	return s.getSwitchover(w, r, c)
}

// provider speaks with Microsoft and Google.
func (s *Server) provider() *switchover.Client {
	s.switching.mu.Lock()
	defer s.switching.mu.Unlock()
	if s.switching.provider == nil {
		s.switching.provider = &switchover.Client{HTTP: &http.Client{Timeout: 2 * time.Minute}}
	}
	return s.switching.provider
}

// providerSaid is a provider's no in words for the admin.
func providerSaid(p string, err error) error {
	there := providerTitle(p)
	switch switchover.KindOf(err) {
	case switchover.Expired:
		return errorf(http.StatusConflict, "The code ran out | It works for a few minutes only. | Get a new one (startSwitchover) | raw: %v", err)
	case switchover.Declined:
		return errorf(http.StatusConflict, "%s was told no | The sign-in there was cancelled, or your company allows it to nobody. | Try again, or sign in with the link instead (startSwitchover) | raw: %v", there, err)
	case switchover.NotAdmin:
		return errorf(http.StatusConflict, "This account may not let the cell in | Only a global administrator of your company at Microsoft can. | Sign in once more with that account (startSwitchover) | raw: %v", err)
	case switchover.NotAllowed:
		return errorf(http.StatusConflict, "Google does not let the cell in yet | The key is there, the permission for it is missing. It takes a few minutes to count once you gave it. | Press Authorize on the page the button opens. | raw: %v", err)
	case switchover.WrongAdmin:
		return errorf(http.StatusConflict, "This address is no super administrator at Google | The cell reads the list of people as that person. | Enter the address you manage Google Workspace with (giveSwitchoverAccess) | raw: %v", err)
	case switchover.WrongKey:
		return errorf(http.StatusConflict, "The key does not work any more | Somebody removed it at %s, or it ran out. | Let the cell in again (startSwitchover) | raw: %v", there, err)
	case switchover.SwitchedOff:
		return errorf(http.StatusConflict, "One part of Google is still switched off for the key | The script switches it on; that takes a minute or two to count. | Wait a little: the platform tries by itself. | raw: %v", err)
	case switchover.Unreachable, switchover.TooFast:
		return errorf(http.StatusBadGateway, "%s does not answer | Nothing is lost. | The platform tries again by itself. | raw: %v", there, err)
	case "":
		return err
	}
	return errorf(http.StatusBadGateway, "%s did not accept this | It gave a reason of its own. | Try again in a few minutes; if it stays so, let the assistant look at the details. | raw: %v", there, err)
}

// giveSwitchoverAccess takes what the admin brings back from the provider:
// the address their browser ended at, or a key made there by hand.
func (s *Server) giveSwitchoverAccess(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		Address      string `json:"address"`
		Tenant       string `json:"tenant"`
		ClientID     string `json:"clientId"`
		ClientSecret string `json:"clientSecret"`
		Key          string `json:"key"`
		Admin        string `json:"admin"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	v, err := s.lastSwitch(ctx)
	if err != nil {
		return err
	}
	if !v.runs() || v.Stage != switchConnect {
		return errorf(http.StatusConflict, "Nothing waits for this now | The move is past this step, or none was started. | See where it stands (getSwitchover)")
	}
	switch {
	case v.Provider == switchover.Google && req.Admin != "" && req.Key == "":
		// Only the address was wrong.
		a, err := s.access(ctx)
		if err != nil {
			return err
		}
		req.Key = a.Key
		fallthrough
	case v.Provider == switchover.Google:
		if err := s.takeGoogle(ctx, v.ID, req.Key, req.Admin); err != nil {
			return err
		}
	case req.Address != "":
		token, err := s.provider().MicrosoftCameBack(ctx, req.Address, v.Verifier)
		if err != nil {
			if switchover.KindOf(err) == switchover.Expired {
				return errorf(http.StatusBadRequest, "This address does not hold what is needed | It is the one your browser shows after the sign-in, on the page that does not load. It starts with http://localhost. | Copy all of it, or start again for a new link (startSwitchover) | raw: %v", err)
			}
			return providerSaid(v.Provider, err)
		}
		if err := s.registerMicrosoft(ctx, v, token); err != nil {
			return err
		}
	case req.Tenant != "" && req.ClientID != "" && req.ClientSecret != "":
		a := &switchover.Access{Provider: v.Provider, Tenant: strings.TrimSpace(req.Tenant), ClientID: strings.TrimSpace(req.ClientID), ClientSecret: strings.TrimSpace(req.ClientSecret)}
		if err := s.keepAccess(ctx, a); err != nil {
			return err
		}
		if err := s.lookSoon(ctx, v.ID); err != nil {
			return err
		}
	default:
		return errorf(http.StatusBadRequest, "Something is missing | All three are needed: the tenant, the client id and the secret. | Fill them in.")
	}
	affects(ctx, "switchover")
	return s.getSwitchover(w, r, c)
}

// takeGoogle keeps the key of a service account at Google and names the
// page where the admin allows it.
func (s *Server) takeGoogle(ctx context.Context, id, key, admin string) error {
	a, err := switchover.GoogleAccess(key, strings.TrimSpace(admin))
	if err != nil {
		return errorf(http.StatusBadRequest, "This is not the key file | It is the file Google downloads when you make a key for the service account; its name ends in .json. | Choose that file, and enter the address you manage Google with. | raw: %v", err)
	}
	allow, err := switchover.GoogleAllow(a)
	if err != nil {
		return err
	}
	if err := s.keepAccess(ctx, a); err != nil {
		return err
	}
	_, err = s.alterSwitch(ctx, id, func(v *switchRun) error {
		v.Pass, v.Allow, v.Trouble = "", allow, nil
		return nil
	})
	return err
}

// registerMicrosoft makes the cell's own way in with the admin's sign-in,
// which is forgotten right after.
func (s *Server) registerMicrosoft(ctx context.Context, v *switchRun, token string) error {
	company, err := cell.ReadCompany(ctx, s.Kube)
	if err != nil {
		return err
	}
	name := "Moving over"
	if company != "" {
		name += " (" + company + ")"
	}
	a, err := s.provider().MicrosoftRegister(ctx, token, name)
	if err != nil {
		return providerSaid(v.Provider, err)
	}
	if err := s.keepAccess(ctx, a); err != nil {
		return err
	}
	return s.lookSoon(ctx, v.ID)
}

func (s *Server) lookSoon(ctx context.Context, id string) error {
	_, err := s.alterSwitch(ctx, id, func(v *switchRun) error {
		v.Stage, v.Trouble, v.Code, v.Link, v.Verifier, v.Pass, v.Allow = switchLook, nil, nil, "", "", "", ""
		return nil
	})
	return err
}

// takeSwitchoverKey is the script at Google handing in the key it made,
// with the pass of this one move instead of a sign-in.
func (s *Server) takeSwitchoverKey(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	pass, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	v, err := s.lastSwitch(r.Context())
	if err != nil {
		return err
	}
	if !v.runs() || v.Stage != switchConnect || v.Provider != switchover.Google || v.Pass == "" || !sameKey(v.Pass, pass) || s.now().Sub(v.Started) > connectFor {
		return errorf(http.StatusUnauthorized, "This command ran out | It works once, for two hours. | Start again in the console: it shows a new one.")
	}
	var req struct {
		Admin string          `json:"admin"`
		Key   json.RawMessage `json:"key"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		return errorf(http.StatusBadRequest, "The key did not arrive whole | It comes with the address of the administrator it belongs to. | Paste the command once more. | raw: the body is admin and key: %v", err)
	}
	key := string(req.Key)
	var text string
	if json.Unmarshal(req.Key, &text) == nil {
		key = text
	}
	if err := s.asOperator(r.Context(), "takeSwitchoverKey", "switchover", "The command "+v.By+" ran at Google handed in its key", func() error {
		return s.takeGoogle(r.Context(), v.ID, key, req.Admin)
	}); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// chooseSwitchover says who and which teams' files come along.
func (s *Server) chooseSwitchover(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		Take  []string `json:"take"`
		Leave []string `json:"leave"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	v, err := s.inSwitch(r.Context(), func(v *switchRun) error {
		for take, names := range map[bool][]string{true: req.Take, false: req.Leave} {
			for _, n := range names {
				i := slices.IndexFunc(v.People, func(p switchPerson) bool { return strings.EqualFold(p.Address, n) })
				j := slices.IndexFunc(v.Teams, func(t switchTeam) bool { return t.ID == n })
				switch {
				case i >= 0 && !take && v.People[i].Ready:
					return errorf(http.StatusConflict, "%s is here already | The account and the mailbox are made. | Remove the person under Team, if they should not be here.", v.People[i].Name)
				case i >= 0:
					v.People[i].Take = take
				case j >= 0:
					v.Teams[j].Take = take
				default:
					return errorf(http.StatusNotFound, "Nobody at the old place has this address | %q is not in the list. | See who is there (getSwitchover)", n)
				}
			}
		}
		// Somebody new has everything still to come.
		if len(req.Take) > 0 && v.Stage == switchCopy {
			v.Here = nil
		}
		return nil
	}, switchChoose, switchCopy)
	if err != nil {
		return err
	}
	if v.Stage == switchCopy {
		if err := s.runMover(r.Context(), v); err != nil {
			return err
		}
	}
	affects(r.Context(), "switchover")
	return s.getSwitchover(w, r, c)
}

// copySwitchover starts the copy: from now on everything comes over in the
// background, and nobody notices.
func (s *Server) copySwitchover(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	o, err := s.ownMail(ctx)
	if err != nil {
		return err
	}
	v, err := s.lastSwitch(ctx)
	if err != nil {
		return err
	}
	if v.runs() && !slices.ContainsFunc(v.People, func(p switchPerson) bool { return p.Take }) {
		return errorf(http.StatusBadRequest, "Nobody comes along yet | Everyone in the list is left out. | Pick who moves (chooseSwitchover)")
	}
	if o != nil && s.Mailboxes != nil {
		if err := s.mailRoom(ctx, o); err != nil {
			return err
		}
	}
	if v.runs() {
		if room, err := s.switchRoom(ctx, v); err != nil {
			return err
		} else if room != nil && !room.Fits {
			return errorf(http.StatusConflict, "All of it does not fit on this server | It needs about %s, and %s are free. | Connect or book another server first (createJoin) | Or leave out who has the most, or a team's files (chooseSwitchover)", health.Bytes(room.Needs), health.Bytes(room.Free))
		}
	}
	if err := s.Identity.EnsureSwitchClient(ctx); err != nil {
		return identityError(err)
	}
	// The admin's own files and calendars need their sign-in, and a team's
	// files may be kept with them.
	s.keepSignIn(ctx, c)
	sec, err := s.switchSecret(ctx)
	if err != nil {
		return err
	}
	if len(sec[switchKey]) == 0 {
		if err := s.upsertSecret(ctx, cell.SystemNamespace, cell.Switchover, map[string][]byte{switchKey: []byte(rand.Text() + rand.Text())}); err != nil {
			return err
		}
	}
	v, err = s.inSwitch(ctx, func(v *switchRun) error {
		now := s.now().UTC()
		v.Stage, v.Copying, v.Round, v.Trouble = switchCopy, &now, 1, nil
		return nil
	}, switchChoose)
	if err != nil {
		return err
	}
	if err := s.runMover(ctx, v); err != nil {
		return err
	}
	affects(ctx, "switchover")
	actionDetail(ctx, "copy everything from "+v.title())
	return s.getSwitchover(w, r, c)
}

// runMover tells the operator that the mover is needed, and how much room.
func (s *Server) runMover(ctx context.Context, v *switchRun) error {
	return s.patchConfig(ctx, cell.Switchover, map[string]any{cell.SwitchoverRuns: v.ID, cell.SwitchoverRoom: strconv.FormatInt(v.mailRoom(), 10)})
}

// mailRoom is the bytes of the mail that comes along, with a little for
// what arrives meanwhile. The mover keeps a copy of it while it works.
func (v *switchRun) mailRoom() int64 {
	var n int64
	for _, p := range v.People {
		if p.Take && v.mails(&p) {
			n += p.MailBytes
		}
	}
	return n + n/5
}

// fileRoom is the bytes of the files that come along, with a little more.
func (v *switchRun) fileRoom() int64 {
	var n int64
	for _, p := range v.People {
		if p.Take {
			n += p.FileBytes
		}
	}
	for _, t := range v.Teams {
		if t.Take {
			n += t.Bytes
		}
	}
	return n + n/10
}

// switchOver is the yes to the switch: the last of everything comes over,
// people get their way in, and the company's addresses are here.
func (s *Server) switchOver(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	v, err := s.lastSwitch(ctx)
	if err != nil {
		return err
	}
	if !v.runs() || v.Stage != switchCopy {
		return errorf(http.StatusConflict, "There is nothing to switch now | No move is copying. | See where it stands (getSwitchover)")
	}
	if v.Here == nil {
		return errorf(http.StatusConflict, "Not everything is here yet | People would miss mail and files on their first day. | Wait until the copy is complete: the page says when.")
	}
	if o, err := s.ownMail(ctx); err != nil {
		return err
	} else if o != nil && s.Mailboxes != nil && v.Domain != o.domain && hasMail(v) {
		lookup, cancel := context.WithTimeout(ctx, 10*time.Second)
		dns, err := s.publicDNS(lookup)
		if err != nil {
			cancel()
			return err
		}
		proven := o.on(v.Domain).view(lookup, dns).Proven
		cancel()
		if !proven {
			return errorf(http.StatusConflict, "One entry at your domain is missing | Without it nobody can tell that %s belongs to this cell, and your mail would land in spam. | Add the entry the page shows where you manage your domain. The platform sees it within a minute or two.", v.Domain)
		}
	}
	s.keepSignIn(ctx, c)
	if _, err := s.inSwitch(ctx, func(v *switchRun) error {
		now := s.now().UTC()
		v.Stage, v.Asked, v.Trouble = switchDay, &now, nil
		v.Round++
		return nil
	}, switchCopy); err != nil {
		return err
	}
	affects(ctx, "switchover", "mail")
	actionDetail(ctx, "everyone works here now, "+v.Domain+" included")
	return s.getSwitchover(w, r, c)
}

func hasMail(v *switchRun) bool {
	return slices.ContainsFunc(v.People, func(p switchPerson) bool { return p.Take && !p.NoMail })
}

// finishSwitchover ends the time after the switch now.
func (s *Server) finishSwitchover(w http.ResponseWriter, r *http.Request, c *Caller) error {
	v, err := s.lastSwitch(r.Context())
	if err != nil {
		return err
	}
	if !v.runs() || v.Stage != switchTrail {
		return errorf(http.StatusConflict, "There is nothing to finish yet | The company has not switched, or the move is over. | See where it stands (getSwitchover)")
	}
	if err := s.endSwitch(context.WithoutCancel(r.Context()), v, false); err != nil {
		return err
	}
	affects(r.Context(), "switchover")
	return s.getSwitchover(w, r, c)
}

// stopSwitchover ends a move before its switch. Who is here stays.
func (s *Server) stopSwitchover(w http.ResponseWriter, r *http.Request, c *Caller) error {
	v, err := s.lastSwitch(r.Context())
	if err != nil {
		return err
	}
	if !v.runs() {
		// What an ended one left to read goes from the page.
		if err := s.shared().PutState(r.Context(), switchState, nil); err != nil {
			return dbDown(err)
		}
		return s.getSwitchover(w, r, c)
	}
	if v.Stage == switchDay {
		return errorf(http.StatusConflict, "The switch is under way | People get their way in at this moment. | Wait until it is done, then finish the move (finishSwitchover)")
	}
	if err := s.endSwitch(context.WithoutCancel(r.Context()), v, true); err != nil {
		return err
	}
	affects(r.Context(), "switchover")
	actionDetail(r.Context(), "stop the move from "+v.title())
	return s.getSwitchover(w, r, c)
}

// endSwitch stops the mover, takes the cell's access at the old provider
// away and forgets every key of the move.
func (s *Server) endSwitch(ctx context.Context, v *switchRun, stopped bool) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	left, raw := true, ""
	if a, err := s.access(ctx); err == nil {
		if err := s.provider().Leave(ctx, a); err != nil {
			// The admin removes it by hand: the page says where. Nothing
			// here knows the key any more either way.
			left, raw = false, err.Error()
		}
	}
	if err := s.patchConfig(ctx, cell.Switchover, map[string]any{cell.SwitchoverRuns: nil, cell.SwitchoverRoom: nil}); err != nil {
		return err
	}
	if err := s.upsertSecret(ctx, cell.SystemNamespace, cell.Switchover, map[string][]byte{switchKey: nil, switchAccess: nil, switchPasswords: nil}); err != nil {
		return err
	}
	if err := s.Identity.RemoveSwitchClient(ctx); err != nil {
		s.log().Error("the sign-in of a move that ended is still there", "error", err)
	}
	s.switching.forget()
	_, err := s.alterSwitch(ctx, v.ID, func(v *switchRun) error {
		now := s.now().UTC()
		v.Ended, v.Stage, v.Stopped, v.Left, v.LeaveRaw, v.Trouble = &now, switchDone, stopped, left, raw, nil
		v.Code, v.Link, v.Verifier, v.Pass, v.Allow = nil, "", "", "", ""
		return nil
	})
	return err
}
