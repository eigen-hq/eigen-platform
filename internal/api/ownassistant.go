package api

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/inwords"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// A person's own assistant in the cell (E-502 to E-506): the switch and its
// sign-in, its settings and spend, and what admins see of everyone's.

const (
	// assistantEntry is the catalog's assistant, one copy per person.
	assistantEntry = "hermes"
	// calledAnnotation is what the catalog calls a person's copy until they
	// say otherwise: a name they can call, not that of the program.
	calledAnnotation = "cell.internal/called"
	// signinFor is how long a started sign-in waits for the browser: as long as
	// somebody may leave the sign-in page open before they come back to it. The
	// page takes their password hours later too, and the code it gives then is
	// good for a minute only, whatever stands here.
	signinFor = 12 * time.Hour
)

// assistantSignin is a sign-in the console started: its PKCE verifier
// stays in the platform, never in the browser. It is kept by its state for
// every API pod (E-620): the browser may bring the code back to another.
type assistantSignin struct {
	Username string    `json:"username"`
	Title    string    `json:"title,omitempty"`
	App      string    `json:"app"`
	Verifier string    `json:"verifier"`
	Until    time.Time `json:"until"`
}

// signinState names a started sign-in in the shared state.
const signinState = "signin/"

type myAssistant struct {
	// State: off, waiting (for room), starting, running, paused, stopped (an admin switched
	// assistants off), noAddress (its person reads mail nowhere), signedOut,
	// failed or removing.
	State string `json:"state"`
	// Why says in a sentence what the state means for the person.
	Why string `json:"why,omitempty" said:"platform"`
	// Unavailable says why it cannot be switched on now, "" when it can.
	Unavailable string `json:"unavailable,omitempty" said:"platform"`
	// NeedsAddress: it waits for its person to say where they read mail.
	NeedsAddress bool `json:"needsAddress,omitempty"`
	// Name is what its person calls it.
	Name    string     `json:"name,omitempty"`
	App     string     `json:"app,omitempty"`
	Address string     `json:"address,omitempty"`
	Since   *time.Time `json:"since,omitempty"`
	Paused  bool       `json:"paused"`
	// Limit is what it may spend a month, MaxLimit what an admin allows.
	Limit     float64 `json:"limit"`
	MaxLimit  float64 `json:"maxLimit"`
	Spent     float64 `json:"spent"`
	Reached   bool    `json:"reached"`
	Currency  string  `json:"currency"`
	QuietFrom string  `json:"quietFrom"`
	QuietTo   string  `json:"quietTo"`
	TimeZone  string  `json:"timeZone"`
	Software  string  `json:"software"`
	Memory    string  `json:"memory" said:"platform"`
	// Changing: a change of it is under way.
	Changing bool `json:"changing"`
	// Update is how far its next update is, "" while there is none.
	Update string `json:"update,omitempty"`
	// BackedUp is when its newest backup was made.
	BackedUp *time.Time `json:"backedUp,omitempty"`
	// Page is where its person switches it on and sets it up.
	Page string `json:"page"`
	// Desk is the address of its own page (E-1710), "" while the cell serves none.
	Desk string `json:"desk,omitempty"`
}

// assistantMoney is what assistants may spend and spent this month (E-506).
type assistantMoney struct {
	settings     cell.AssistantSettings
	limit, spent map[string]float64
}

// reached: the person's assistant gets no answers now.
func (m assistantMoney) reached(person string) bool {
	l := m.limit[person]
	return m.settings.Off || l <= 0 || over(m.spent[person], l)
}

// assistantLimit is what a's person set, at most what an admin allows.
func assistantLimit(a *cellv1.App, s cell.AssistantSettings) float64 {
	if v, err := strconv.ParseFloat(a.Spec.Assistant.Limit, 64); err == nil && a.Spec.Assistant.Limit != "" {
		return min(v, s.Limit)
	}
	return s.Limit
}

// assistantSpend reads the limits and this month's spend of every
// assistant, booked on assistant-<person> by the key meter.
func (s *Server) assistantSpend(ctx context.Context, b Budget) (assistantMoney, error) {
	m := assistantMoney{limit: map[string]float64{}, spent: map[string]float64{}}
	var err error
	if m.settings, err = cell.LoadAssistants(ctx, s.Kube); err != nil {
		return m, err
	}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return m, err
	}
	for i := range apps.Items {
		if a := &apps.Items[i]; a.Spec.IsAssistant() {
			m.limit[a.Spec.Owner] = assistantLimit(a, m.settings)
		}
	}
	if s.Usage == nil {
		return m, nil
	}
	since, err := s.monthStart(ctx)
	if err != nil {
		return m, err
	}
	rows, err := s.Usage.GatewaySpent(ctx, since)
	if err != nil {
		return m, err
	}
	for _, r := range rows {
		person, ok := cutAssistant(r.Account)
		if !ok {
			continue
		}
		p, _ := b.counts(r.Model, "")
		m.spent[person] += p.cost(r.Tokens)
	}
	return m, nil
}

func cutAssistant(account string) (string, bool) {
	if len(account) <= len(cell.AssistantAccountPrefix) || account[:len(cell.AssistantAccountPrefix)] != cell.AssistantAccountPrefix {
		return "", false
	}
	return account[len(cell.AssistantAccountPrefix):], true
}

// monthStart is local midnight on the 1st, in UTC (E-426), as spent counts.
func (s *Server) monthStart(ctx context.Context) (time.Time, error) {
	loc, err := s.zone(ctx)
	if err != nil {
		return time.Time{}, err
	}
	now := s.now().In(loc)
	return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc).UTC(), nil
}

// assistantOf is username's assistant app, nil without one.
func (s *Server) assistantOf(ctx context.Context, username string) (*cellv1.App, error) {
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return nil, err
	}
	for i := range apps.Items {
		if a := &apps.Items[i]; a.Spec.IsAssistant() && a.Spec.Owner == username {
			return a, nil
		}
	}
	return nil, nil
}

// installing is the name of the caller's assistant whose install is
// recorded and not done yet: until the operator made it, it starts.
func (s *Server) installing(ctx context.Context, username string) (string, error) {
	cr, err := s.lastInstall(ctx, username)
	return installingApp(cr), err
}

// installingApp is the app cr installs while it is not done yet, or "".
func installingApp(cr *cellv1.ChangeRequest) string {
	if cr == nil || cr.Status.Phase.Ended() || cr.Spec.Approval.Decision == "Rejected" {
		return ""
	}
	return cr.Spec.App
}

// lastInstall is the newest recorded install of the caller's assistant.
func (s *Server) lastInstall(ctx context.Context, username string) (*cellv1.ChangeRequest, error) {
	var crs cellv1.ChangeRequestList
	if err := s.Kube.List(ctx, &crs); err != nil {
		return nil, err
	}
	var last *cellv1.ChangeRequest
	for i, cr := range crs.Items {
		// One a move brings in is asked for by an admin, for somebody else.
		if cr.Spec.Action == "install" && cr.Labels[cellv1.LabelMovedIn] == "" && cr.Spec.Requester.Name == username && strings.HasPrefix(cr.Spec.App, cell.AssistantAccountPrefix) &&
			(last == nil || last.CreationTimestamp.Before(&cr.CreationTimestamp)) {
			last = &crs.Items[i]
		}
	}
	return last, nil
}

// waitsForRoom tells whether the install cr waits until a machine has room.
func waitsForRoom(cr *cellv1.ChangeRequest) bool {
	return cr.Status.Phase == cellv1.RunPending && cr.Status.Code == cellv1.CodeNoRoom
}

// letAssistantGo ends the installs of username's assistant that have not begun
// yet: one that waits for room would start on its own long after its person
// changed their mind, or left (E-1656).
func (s *Server) letAssistantGo(ctx context.Context, c *Caller, username string) error {
	var crs cellv1.ChangeRequestList
	if err := s.Kube.List(ctx, &crs); err != nil {
		return err
	}
	for i := range crs.Items {
		name := crs.Items[i].Name
		var app string
		err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
			cr := &cellv1.ChangeRequest{}
			if err := s.Kube.Get(ctx, client.ObjectKey{Name: name}, cr); err != nil {
				return client.IgnoreNotFound(err)
			}
			app = ""
			if cr.Spec.Action != "install" || cr.Labels[cellv1.LabelMovedIn] != "" || cr.Spec.Requester.Name != username || !strings.HasPrefix(cr.Spec.App, cell.AssistantAccountPrefix) ||
				cr.Spec.Approval.Decision == "Rejected" || cr.Status.Phase != "" && cr.Status.Phase != cellv1.RunPending {
				return nil
			}
			app = cr.Spec.App
			cr.Spec.Approval.Decision, cr.Spec.Approval.By, cr.Spec.Approval.ByID, cr.Spec.Approval.At = "Rejected", c.Username, c.ID, &metav1.Time{Time: s.now()}
			return s.Kube.Update(ctx, cr)
		})
		if err != nil {
			return err
		}
		if app == "" {
			continue
		}
		affects(ctx, "change/"+name)
		// It never ran, so nobody waits for its sign-in to go: on a full
		// machine that took most of a minute (E-1660).
		go func() {
			ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
			defer cancel()
			if err := s.Identity.RemoveOwnAssistant(ctx, keycloak.AssistantPrefix+app); err != nil && !errors.Is(err, keycloak.ErrNotFound) {
				s.log().Error("ending the sign-in of an assistant that never started", "app", app, "error", err)
			}
		}()
	}
	return nil
}

// assistantUnavailable says why nobody can switch an assistant on now.
func (s *Server) assistantUnavailable(ctx context.Context, set cell.AssistantSettings) (string, error) {
	if set.Off {
		return "An admin switched assistants off for this cell. Ask an admin to switch them on under Your assistant, Everyone's assistants.", nil
	}
	if o, err := s.ownMail(ctx); err != nil || o == nil {
		return "This cell has no mail server of its own, and the assistant talks to you by mail. An admin sets one up under Addresses and mail.", err
	}
	if v, _, err := s.models(ctx); err != nil || !v.Configured {
		return "The cell has no AI model yet: an admin adds one on the AI page.", err
	}
	if _, err := s.catalogEntry(assistantEntry); err != nil {
		return "This cell's catalog has no assistant.", nil
	}
	return "", nil
}

// readsMail tells whether mail reaches u: at an address outside the cell or in
// a mailbox of their own on it. Without either an assistant has nobody to
// talk to (E-953).
func (s *Server) readsMail(ctx context.Context, u *keycloak.User) (bool, error) {
	o, err := s.ownMail(ctx)
	if err != nil {
		return false, err
	}
	if u.AtMailbox {
		return true, nil
	}
	kept, err := s.keepsMail(ctx, o, u.Email)
	if err != nil || u.Email != "" && !kept {
		return err == nil, err
	}
	box, err := s.mailboxOf(ctx, u.Username)
	return box != "", err
}

// personReadsMail is readsMail for the person of that name, and their account;
// nil for one there is not.
func (s *Server) personReadsMail(ctx context.Context, username string) (bool, *keycloak.User, error) {
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return false, nil, identityError(err)
	}
	i := slices.IndexFunc(users, func(u keycloak.User) bool { return u.Username == username })
	if i < 0 {
		return false, nil, nil
	}
	reads, err := s.readsMail(ctx, &users[i])
	return reads, &users[i], err
}

// myAssistantView is the caller's assistant as the console shows it.
func (s *Server) myAssistantView(ctx context.Context, username string) (myAssistant, error) {
	set, err := cell.LoadAssistants(ctx, s.Kube)
	if err != nil {
		return myAssistant{}, err
	}
	b, err := s.budget(ctx)
	if err != nil {
		return myAssistant{}, err
	}
	loc, err := s.zone(ctx)
	if err != nil {
		return myAssistant{}, err
	}
	out := myAssistant{State: "off", MaxLimit: set.Limit, Limit: set.Limit, Currency: b.Currency, QuietFrom: set.QuietFrom, QuietTo: set.QuietTo,
		TimeZone: loc.String()}
	if e, err := s.catalogEntry(assistantEntry); err == nil {
		out.Software, out.Memory = e.Spec.Title+" "+e.Spec.Version, inwords.Size(asksFor(e))
	}
	a, err := s.assistantOf(ctx, username)
	if err != nil {
		return out, err
	}
	if a == nil {
		cr, err := s.lastInstall(ctx, username)
		if err != nil {
			return out, err
		}
		if out.App = installingApp(cr); out.App != "" {
			out.State, out.Why, out.Changing = "starting", "It starts, which takes a few minutes the first time. It writes you as soon as it runs.", true
			if waitsForRoom(cr) {
				var called struct {
					Title string `json:"title"`
				}
				if cr.Spec.Patch != nil {
					_ = json.Unmarshal(cr.Spec.Patch.Raw, &called)
				}
				out.Name = called.Title
				out.State, out.Why, out.Changing = "waiting", strings.TrimPrefix(cr.Status.Message, "Waits for room. ")+" An admin can make room under Machines.", false
			}
			return out, nil
		}
		// Its install failed before there was an app: say why.
		if cr != nil && (cr.Status.Phase == cellv1.RunFailed || cr.Status.Phase == cellv1.RunRolledBack) {
			out.State, out.App = "failed", cr.Spec.App
			out.Why = "It could not be installed: " + strings.TrimSuffix(cmp.Or(cr.Status.Message, "the change failed"), ".") + ". Try again, or ask an agent."
			return out, nil
		}
		if out.Unavailable, err = s.assistantUnavailable(ctx, set); err != nil || out.Unavailable != "" {
			return out, err
		}
		reads, _, err := s.personReadsMail(ctx, username)
		if err == nil && !reads {
			out.Unavailable, out.NeedsAddress = "It talks to you by mail, and I do not know yet where you read yours. Tell me, then switch it on.", true
		}
		return out, err
	}
	m, err := s.assistantSpend(ctx, b)
	if err != nil {
		return out, err
	}
	since := a.CreationTimestamp.UTC()
	out.App, out.Name, out.Since, out.Paused = a.Name, a.Spec.Title, &since, a.Spec.Assistant.Paused
	out.Limit, out.Spent = m.limit[username], m.spent[username]
	sp, err := s.spent(ctx, b)
	if err != nil {
		return out, err
	}
	out.Reached = sp.Reached || m.reached(username)
	out.QuietFrom, out.QuietTo = cmp.Or(a.Spec.Assistant.QuietFrom, set.QuietFrom), cmp.Or(a.Spec.Assistant.QuietTo, set.QuietTo)
	if a.Status.Mail != nil {
		out.Address = a.Status.Mail.Address
	}
	if b := a.Status.LastBackup; b != nil {
		out.BackedUp = &b.At.Time
	}
	if out.Changing, out.Update, err = s.assistantChanging(ctx, a); err != nil {
		return out, err
	}
	reads, u, err := s.personReadsMail(ctx, username)
	if err != nil {
		return out, err
	}
	signedIn := false
	if u != nil {
		if signedIn, err = s.Identity.SignedInAssistant(ctx, u.UID, keycloak.AssistantPrefix+a.Name, u.SignedOut); err != nil {
			return out, identityError(err)
		}
	}
	why := func(t string) string {
		if c := meta.FindStatusCondition(a.Status.Conditions, t); c != nil && c.Status != metav1.ConditionTrue {
			return c.Message
		}
		return ""
	}
	switch {
	case !a.DeletionTimestamp.IsZero() || a.Status.Phase == cellv1.PhaseRemoving:
		out.State, out.Why = "removing", "It is being removed with its memory."
	case set.Off:
		out.State, out.Why = "stopped", "An admin switched assistants off for this cell. Its memory stays; it starts again when they switch them on."
	case a.Spec.Assistant.Paused:
		out.State, out.Why = "paused", "It does nothing and answers no mail until you start it again. Its memory stays."
	case !reads:
		out.State, out.NeedsAddress = "noAddress", true
		out.Why = "It talks to you by mail, and I do not know where you read yours. Tell me, and it is back within a minute or two. Its memory stays."
	case !signedIn:
		out.State, out.Why = "signedOut", "It is signed out of your account, so it cannot work in your apps. Sign it in again."
	case a.Status.Phase == cellv1.PhaseReady:
		out.State = "running"
		if sp.Reached {
			out.Why = "The company's AI budget for this month is used up. It gets answers again next month, or as soon as an admin raises the budget."
		} else if out.Reached {
			out.Why = "It used this month's limit and gets no answers from the AI models until next month."
		}
	case out.Update == updateRunning:
		out.State, out.Why = "starting", "It is being updated and is back in a few minutes. Its memory stays."
	case a.Status.Phase == cellv1.PhaseNeedsAttention:
		out.State, out.Why = "failed", cmp.Or(why("Ready"), why("WorkloadReady"), "It does not start. Try switching it off and on, or ask an agent.")
	default:
		out.State, out.Why = "starting", "It starts, which takes a few minutes the first time. It writes you as soon as it runs."
	}
	if out.State == "running" && !out.Reached {
		s.talkFine.Store(string(a.UID), s.now())
	} else {
		s.talkFine.Delete(string(a.UID))
	}
	return out, nil
}

// How far an update of someone's assistant is.
const (
	updateReady   = "ready"
	updateRunning = "running"
)

// assistantChanging is whether a change of assistant a is open, and how far
// its next update is, "" while there is none.
func (s *Server) assistantChanging(ctx context.Context, a *cellv1.App) (changing bool, update string, err error) {
	var crs cellv1.ChangeRequestList
	if err := s.Kube.List(ctx, &crs); err != nil {
		return false, "", err
	}
	for _, cr := range crs.Items {
		if cr.Spec.App == a.Name && !cr.Status.Phase.Ended() {
			changing = true
			if cr.Labels[cell.LabelUpdateForm] != "" || cr.Labels[cell.LabelUpdateTo] != "" {
				return true, updateRunning, nil
			}
		}
	}
	patch, _, err := s.assistantUpdate(ctx, a, crs.Items)
	if patch != nil {
		update = updateReady
	}
	return changing, update, err
}

// assistantUpdate is the change that brings assistant a what the next update
// window would, and its labels; nil for nothing.
func (s *Server) assistantUpdate(ctx context.Context, a *cellv1.App, changes []cellv1.ChangeRequest) ([]byte, map[string]string, error) {
	if a.Backed() {
		// It waits for a place for its backup, as at night (E-910).
		if t, err := s.backupTarget(ctx); err != nil || !t.Configured {
			return nil, nil, err
		}
	}
	shipped, err := s.catalog()
	if err != nil {
		return nil, nil, err
	}
	followed, _, err := s.updatesFrom(ctx, s.now())
	if err != nil {
		return nil, nil, err
	}
	var deploys cellv1.DeployList
	if err := s.Kube.List(ctx, &deploys); err != nil {
		return nil, nil, err
	}
	entry := cell.NextUpdate(a, deploys.Items, followed, shipped, changes)
	if entry == nil {
		return nil, nil, nil
	}
	form, name := cell.Form(a, entry, deploys.Items, changes)
	return cell.UpdatePatch(a, entry, form, name)
}

// updateMyAssistantNow gives the caller's assistant at once what it would take
// in the next update window (E-1607): backed up first, back to how it was when
// it does not run well.
func (s *Server) updateMyAssistantNow(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	a, err := s.assistantOf(ctx, c.Username)
	if err != nil {
		return err
	}
	if a == nil {
		return errorf(http.StatusNotFound, "You have no assistant yet | It waits until you want one. | Switch it on under Your assistant.")
	}
	var crs cellv1.ChangeRequestList
	if err := s.Kube.List(ctx, &crs); err != nil {
		return err
	}
	patch, labels, err := s.assistantUpdate(ctx, a, crs.Items)
	if err != nil {
		return err
	}
	if patch != nil {
		if err := s.recordAssistant(ctx, c, cellv1.ChangeRequestSpec{App: a.Name, Action: "update", Risk: "medium", Patch: &apiextensionsv1.JSON{Raw: patch},
			Reason: "update " + c.Username + "'s assistant now instead of in the update window", Checks: []cellv1.Check{{Kind: "noRestarts", For: 120}}}, labels, a); err != nil {
			return err
		}
	} else if _, update, err := s.assistantChanging(ctx, a); err != nil {
		return err
	} else if update == "" {
		return errorf(http.StatusConflict, "There is no update for your assistant now | It is up to date, or it does not run at the moment. | Updates install by themselves in the update window.")
	}
	return s.getMyAssistant(w, r, c)
}

func (s *Server) getMyAssistant(w http.ResponseWriter, r *http.Request, c *Caller) error {
	v, err := s.myAssistantView(r.Context(), c.Username)
	if err != nil {
		return err
	}
	v.Page, v.Desk = "https://console."+s.Domain+"/assistant", s.assistantAt()
	writeJSON(w, http.StatusOK, v)
	return nil
}

// assistantRedirect is where the identity sends the person's browser back:
// the console's page of the assistant.
func assistantRedirect(cfg cell.Config) string {
	return "https://" + cfg.Host("console") + "/assistant"
}

// switchOnAssistant starts the sign-in that switches the caller's assistant
// on, or signs it in again: the console sends the browser to the address.
func (s *Server) switchOnAssistant(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	var req struct {
		Name string `json:"name"`
	}
	if r.ContentLength != 0 {
		if err := readJSON(r, &req); err != nil {
			return err
		}
	}
	title := ""
	if req.Name != "" {
		var err error
		if title, err = calledAssistant(req.Name); err != nil {
			return err
		}
	}
	set, err := cell.LoadAssistants(ctx, s.Kube)
	if err != nil {
		return err
	}
	a, err := s.assistantOf(ctx, c.Username)
	if err != nil {
		return err
	}
	name := ""
	if a != nil {
		if !a.DeletionTimestamp.IsZero() {
			return errorf(http.StatusConflict, "Your assistant is just being removed | That takes a minute or two. | Switch it on again once it is gone.")
		}
		name = a.Name
	} else if name, err = s.installing(ctx, c.Username); err != nil {
		return err
	} else if name == "" {
		why, err := s.assistantUnavailable(ctx, set)
		if err != nil {
			return err
		}
		if why != "" {
			return errorf(http.StatusConflict, "Your assistant cannot start yet | %s", why)
		}
		if reads, _, err := s.personReadsMail(ctx, c.Username); err != nil {
			return err
		} else if !reads {
			return &Error{Status: http.StatusConflict, Code: "nowhere-to-write", Msg: "Your assistant does not know where to write you",
				Detail: "It talks to you by mail, and you have no mailbox and no mail address here yet.",
				Next:   []Step{{Text: "Say where you read your mail, then switch it on.", Operation: "setMyMailAddress"}, {Text: "Or ask an admin for a mailbox of your own here."}}}
		}
		var apps cellv1.AppList
		if err := s.Kube.List(ctx, &apps); err != nil {
			return err
		}
		name = cell.AssistantApp(c.Username, func(n string) bool {
			return slices.ContainsFunc(apps.Items, func(x cellv1.App) bool { return x.Name == n || x.Spec.Access.Subdomain == n })
		})
	}
	cfg, err := cell.LoadConfig(ctx, s.Kube)
	if err != nil {
		return err
	}
	// The page that asks for their yes calls it what they call it.
	consents := title
	if a != nil {
		consents = cmp.Or(title, a.Spec.Title)
	}
	consents = cmp.Or(consents, "Your assistant")
	client := keycloak.AssistantPrefix + name
	if err := s.Identity.OwnAssistant(ctx, client, consents, assistantRedirect(cfg)); err != nil {
		return identityError(err)
	}
	state, verifier := rand.Text(), rand.Text()+rand.Text()
	sum := sha256.Sum256([]byte(verifier))
	raw, err := json.Marshal(assistantSignin{Username: c.Username, App: name, Title: title, Verifier: verifier, Until: s.now().Add(signinFor)})
	if err != nil {
		return err
	}
	if err := s.shared().PutState(ctx, signinState+state, raw); err != nil {
		return dbDown(err)
	}
	authorize, _, _ := keycloak.Endpoints(keycloak.Issuer("https://" + cfg.Host("auth")))
	q := url.Values{"client_id": {client}, "redirect_uri": {assistantRedirect(cfg)}, "response_type": {"code"}, "scope": {"openid offline_access"},
		"state": {state}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"}, "login_hint": {c.Username}}
	writeJSON(w, http.StatusOK, map[string]string{"authorizeUrl": authorize + "?" + q.Encode()})
	return nil
}

// finishAssistantSignin takes the code the browser brought back: the
// sign-in goes into the credentials of the assistant (E-504), and an
// assistant that does not exist yet is installed, decided by its person.
func (s *Server) finishAssistantSignin(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	var req struct {
		Code  string `json:"code"`
		State string `json:"state"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	var p assistantSignin
	raw, err := s.shared().TakeState(ctx, signinState+req.State)
	if err != nil {
		return dbDown(err)
	}
	if raw != nil {
		if err := json.Unmarshal(raw, &p); err != nil {
			return err
		}
	}
	a, err := s.assistantOf(ctx, c.Username)
	if err != nil {
		return err
	}
	// What stands on the button they press.
	again := "Press Turn on once more."
	if a != nil {
		again = "Press Sign it in again."
	}
	if raw == nil || p.Username != c.Username || p.Until.Before(s.now()) || req.Code == "" {
		return errorf(http.StatusConflict, "This sign-in is over | It works once, and waits half a day. | %s", again)
	}
	cfg, err := cell.LoadConfig(ctx, s.Kube)
	if err != nil {
		return err
	}
	refresh, who, err := s.Identity.RedeemAssistant(ctx, keycloak.AssistantPrefix+p.App, req.Code, p.Verifier, assistantRedirect(cfg))
	if err != nil {
		return errorf(http.StatusBadGateway, "The sign-in did not come through | The sign-in page did not pass it on. | %s | raw: %v", again, err)
	}
	if who != c.Username {
		return errorf(http.StatusForbidden, "That was someone else's sign-in | It was %s's. | Sign in as yourself.", who)
	}
	if err := s.Identity.KeepAssistant(ctx, keycloak.AssistantPrefix+p.App, refresh); err != nil {
		return identityError(err)
	}
	if err := s.storeCredentials(ctx, p.App, c.Username, map[string][]byte{"CELL_SIGNIN": []byte(refresh)}); err != nil {
		return err
	}
	affects(ctx, "user/"+c.Username)
	pending, err := s.installing(ctx, c.Username)
	if err != nil {
		return err
	}
	program, called, err := s.assistantTitles()
	if err != nil {
		return err
	}
	switch {
	case a == nil && pending == "":
		err = s.installAssistant(ctx, c, p.App, cmp.Or(p.Title, called))
	case a != nil && (p.Title != "" && p.Title != a.Spec.Title || a.Spec.Title == program && program != called):
		// It starts anew with its name, and with that the sign-in.
		err = s.changeAssistant(ctx, c, a, "update", map[string]any{"title": cmp.Or(p.Title, called)}, "sign "+a.Name+" in again as its person")
	case a != nil:
		// A new sign-in reaches its copy at its next start.
		err = s.changeAssistant(ctx, c, a, "restart", nil, "sign "+a.Name+" in again as its person")
	}
	if err != nil {
		return err
	}
	return s.getMyAssistant(w, r, c)
}

// assistantTitles are the title of the catalog's assistant, which one that was
// never given a name still has, and what one is called at first.
func (s *Server) assistantTitles() (program, called string, err error) {
	e, err := s.catalogEntry(assistantEntry)
	if err != nil {
		return "", "", err
	}
	return e.Spec.Title, cmp.Or(e.Annotations[calledAnnotation], e.Spec.Title), nil
}

// calledAssistant is the name somebody gives their assistant.
func calledAssistant(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 60 || strings.ContainsFunc(name, unicode.IsControl) {
		return "", errorf(http.StatusBadRequest, "This name does not work | A name has 1 to 60 characters on one line. | Pick a shorter one, such as Ada.")
	}
	return name, nil
}

// installAssistant records the install of the caller's assistant from the
// catalog, decided by its person (E-190, E-503).
func (s *Server) installAssistant(ctx context.Context, c *Caller, name, title string) error {
	entry, err := s.catalogEntry(assistantEntry)
	if err != nil {
		return err
	}
	spec := entry.Spec
	spec.Words = nil // they stay in the catalog (E-1135)
	spec.Title = title
	spec.Owner, spec.Assistant = c.Username, &cellv1.AssistantSettings{}
	spec.Access.Subdomain = name
	raw, err := json.Marshal(spec)
	if err != nil {
		return err
	}
	if err := s.Kube.Create(ctx, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: spec}, client.DryRunAll); err != nil {
		if apierrors.IsAlreadyExists(err) {
			return errorf(http.StatusConflict, "There is already an app of this name | It is called %s, and each app needs a name of its own. | Pick another name.", name)
		}
		return err
	}
	return s.recordAssistant(ctx, c, cellv1.ChangeRequestSpec{App: name, Action: "install", Risk: "low",
		Reason: "switch on " + c.Username + "'s own assistant", Patch: &apiextensionsv1.JSON{Raw: raw}}, nil, nil)
}

// changeAssistant records a change of a, decided by its person.
func (s *Server) changeAssistant(ctx context.Context, c *Caller, a *cellv1.App, action string, patch map[string]any, reason string) error {
	spec := cellv1.ChangeRequestSpec{App: a.Name, Action: action, Risk: "low", Reason: reason}
	if action == "remove" {
		spec.DeleteData = true
	}
	if patch != nil {
		raw, err := json.Marshal(patch)
		if err != nil {
			return err
		}
		spec.Patch = &apiextensionsv1.JSON{Raw: raw}
	}
	return s.recordAssistant(ctx, c, spec, nil, nil)
}

// recordAssistant records what the caller decided about their own assistant;
// pin, when set, is the app it was made for.
func (s *Server) recordAssistant(ctx context.Context, c *Caller, spec cellv1.ChangeRequestSpec, labels map[string]string, pin *cellv1.App) error {
	spec.Requester = cellv1.Requester{Kind: "Human", Name: c.Username, ID: c.ID}
	spec.Approval = cellv1.Approval{Required: true, Decision: "Approved", By: cellv1.PolicyPersonal, At: &metav1.Time{Time: s.now()}}
	cr := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{GenerateName: spec.App + "-" + spec.Action + "-", Labels: labels}, Spec: spec}
	if pin != nil {
		cr.Annotations = map[string]string{cellv1.AnnotationAppGeneration: strconv.FormatInt(pin.Generation, 10), cellv1.AnnotationAppUID: string(pin.UID)}
	}
	affects(ctx, "app/"+spec.App)
	if err := s.Kube.Create(ctx, cr); err != nil {
		if apierrors.IsInvalid(err) {
			return notTaken(err)
		}
		return err
	}
	affects(ctx, "change/"+cr.Name)
	return nil
}

// updateMyAssistant names, pauses or starts the caller's assistant and sets
// its limit and quiet hours.
func (s *Server) updateMyAssistant(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	var req struct {
		Name      *string  `json:"name"`
		Paused    *bool    `json:"paused"`
		Limit     *float64 `json:"limit"`
		QuietFrom *string  `json:"quietFrom"`
		QuietTo   *string  `json:"quietTo"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	a, err := s.assistantOf(ctx, c.Username)
	if err != nil {
		return err
	}
	if a == nil {
		return errorf(http.StatusNotFound, "You have no assistant yet | It waits until you want one. | Switch it on under Your assistant.")
	}
	set, err := cell.LoadAssistants(ctx, s.Kube)
	if err != nil {
		return err
	}
	patch, change := map[string]any{}, map[string]any{}
	var did []string
	if req.Name != nil {
		name, err := calledAssistant(*req.Name)
		if err != nil {
			return err
		}
		if name != a.Spec.Title {
			change["title"] = name
			did = append(did, "call it "+name)
		}
	}
	if req.Paused != nil && *req.Paused != a.Spec.Assistant.Paused {
		patch["paused"] = *req.Paused
		did = append(did, map[bool]string{true: "pause", false: "start"}[*req.Paused])
	}
	if req.Limit != nil {
		switch {
		case *req.Limit < 0 || *req.Limit > set.Limit:
			return errorf(http.StatusBadRequest, "This is more than you may set | Between 0 and %s is possible. | Pick less, or ask an admin for more.", strconv.FormatFloat(set.Limit, 'f', -1, 64))
		case *req.Limit == set.Limit:
			patch["limit"] = nil
		default:
			patch["limit"] = strconv.FormatFloat(*req.Limit, 'f', 2, 64)
		}
		did = append(did, "set the monthly limit")
	}
	if req.QuietFrom != nil || req.QuietTo != nil {
		q := cell.AssistantSettings{QuietFrom: cmp.Or(deref(req.QuietFrom), a.Spec.Assistant.QuietFrom, set.QuietFrom), QuietTo: cmp.Or(deref(req.QuietTo), a.Spec.Assistant.QuietTo, set.QuietTo)}
		if err := q.Check(); err != nil {
			return unfit(err)
		}
		patch["quietFrom"], patch["quietTo"] = q.QuietFrom, q.QuietTo
		did = append(did, "set quiet hours")
	}
	if len(patch) > 0 {
		change["assistant"] = patch
	}
	if len(change) > 0 {
		reason := "set " + c.Username + "'s assistant: "
		for i, d := range did {
			if i > 0 {
				reason += ", "
			}
			reason += d
		}
		if err := s.changeAssistant(ctx, c, a, "update", change, reason); err != nil {
			return err
		}
	}
	return s.getMyAssistant(w, r, c)
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// removeMyAssistant removes the caller's assistant with its memory and
// mailbox, and signs it out at once.
func (s *Server) removeMyAssistant(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	a, err := s.assistantOf(ctx, c.Username)
	if err != nil {
		return err
	}
	if a == nil {
		if err := s.letAssistantGo(ctx, c, c.Username); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
	if err := s.Identity.RemoveOwnAssistant(ctx, keycloak.AssistantPrefix+a.Name); err != nil && !errors.Is(err, keycloak.ErrNotFound) {
		return identityError(err)
	}
	if a.DeletionTimestamp.IsZero() {
		if err := s.changeAssistant(ctx, c, a, "remove", nil, "remove "+c.Username+"'s own assistant with its memory"); err != nil {
			return err
		}
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// assistantRow is one person's assistant as admins see it: state and cost,
// never what it holds (E-505).
type assistantRow struct {
	Person  string     `json:"person"`
	Name    string     `json:"name"`
	App     string     `json:"app"`
	State   string     `json:"state"`
	Since   *time.Time `json:"since,omitempty"`
	Spent   float64    `json:"spent"`
	Limit   float64    `json:"limit"`
	Reached bool       `json:"reached"`
}

type assistantsView struct {
	Settings cell.AssistantSettings `json:"settings"`
	Currency string                 `json:"currency"`
	TimeZone string                 `json:"timeZone"`
	People   []assistantRow         `json:"people"`
	// Unavailable says why nobody can switch one on, "" when they can.
	Unavailable string `json:"unavailable,omitempty" said:"platform"`
}

func (s *Server) assistantsOverview(ctx context.Context) (assistantsView, error) {
	b, err := s.budget(ctx)
	if err != nil {
		return assistantsView{}, err
	}
	m, err := s.assistantSpend(ctx, b)
	if err != nil {
		return assistantsView{}, err
	}
	loc, err := s.zone(ctx)
	if err != nil {
		return assistantsView{}, err
	}
	out := assistantsView{Settings: m.settings, Currency: b.Currency, TimeZone: loc.String(), People: []assistantRow{}}
	if out.Unavailable, err = s.assistantUnavailable(ctx, cell.AssistantSettings{}); err != nil {
		return out, err
	}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return out, err
	}
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return out, identityError(err)
	}
	for i := range apps.Items {
		a := &apps.Items[i]
		if !a.Spec.IsAssistant() {
			continue
		}
		since := a.CreationTimestamp.UTC()
		row := assistantRow{Person: a.Spec.Owner, Name: a.Spec.Owner, App: a.Name, Since: &since, Spent: m.spent[a.Spec.Owner],
			Limit: m.limit[a.Spec.Owner], Reached: m.reached(a.Spec.Owner)}
		reads, signedIn := false, false
		if j := slices.IndexFunc(users, func(u keycloak.User) bool { return u.Username == a.Spec.Owner }); j >= 0 {
			if users[j].Name != "" {
				row.Name = users[j].Name
			}
			if reads, err = s.readsMail(ctx, &users[j]); err != nil {
				return out, err
			}
			if signedIn, err = s.Identity.SignedInAssistant(ctx, users[j].UID, keycloak.AssistantPrefix+a.Name, users[j].SignedOut); err != nil {
				return out, identityError(err)
			}
		}
		switch {
		case !a.DeletionTimestamp.IsZero():
			row.State = "removing"
		case m.settings.Off:
			row.State = "stopped"
		case a.Spec.Assistant.Paused:
			row.State = "paused"
		case !reads:
			row.State = "noAddress"
		case !signedIn:
			row.State = "signedOut"
		case a.Status.Phase == cellv1.PhaseReady:
			row.State = "running"
		case a.Status.Phase == cellv1.PhaseNeedsAttention:
			row.State = "failed"
		default:
			row.State = "starting"
		}
		out.People = append(out.People, row)
	}
	slices.SortFunc(out.People, func(x, y assistantRow) int { return cmp.Compare(x.Name, y.Name) })
	return out, nil
}

func (s *Server) listAssistants(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	v, err := s.assistantsOverview(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// setAssistantSettings switches everyone's assistants on or off and sets
// their monthly limit and quiet hours (E-506).
func (s *Server) setAssistantSettings(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ctx := r.Context()
	var set cell.AssistantSettings
	if err := readJSON(r, &set); err != nil {
		return err
	}
	if err := set.Check(); err != nil {
		return unfit(err)
	}
	if err := s.patchConfig(ctx, cell.Assistants, set.Data()); err != nil {
		return err
	}
	affects(ctx, "assistants")
	return s.listAssistants(w, r, nil)
}
