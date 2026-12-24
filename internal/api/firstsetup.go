package api

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// The first setup of a new cell (E-652): what a cell needs from a person
// once. Whether a step is done is read from the cell itself, so one the
// installer or the host took care of never comes up, and one done on its own
// page counts as well. Kept is only what the cell cannot tell: that someone
// began, that they are through, and what they put off or leave out.

// cellSetup is the ConfigMap in cell-system that keeps it. It ships without
// data. Keys: startedAt and finishedAt (RFC 3339), and per step until when
// it is put off (RFC 3339) or "skipped".
const cellSetup = "cell-setup"

const (
	setupOpen    = "open"
	setupDone    = "done"
	setupLater   = "later"
	setupSkipped = "skipped"
)

// setupSteps are the steps in the order they help each other: with a model
// the agents answer questions from the second step on, the copies have a
// place before an app has data, and people come to a cell with apps in it.
var setupSteps = []string{"company", "models", "backups", "mail", "apps", "people"}

type setupStep struct {
	ID    string `json:"id"`
	State string `json:"state"`
	// Until is when a step that was put off comes up again.
	Until *time.Time `json:"until,omitempty"`
	// Suggestion is what the cell would answer itself: the company's name,
	// from the caller's mail address.
	Suggestion string `json:"suggestion,omitempty"`
	// Found is where the company's mail is today, by the caller's address
	// (E-680).
	Found *mailAt `json:"found,omitempty"`
}

type setupView struct {
	// Fresh: the cell is new, and the setup is what its console opens with.
	Fresh      bool        `json:"fresh"`
	StartedAt  *time.Time  `json:"startedAt,omitempty"`
	FinishedAt *time.Time  `json:"finishedAt,omitempty"`
	Steps      []setupStep `json:"steps"`
}

func (s *Server) getSetup(w http.ResponseWriter, r *http.Request, c *Caller) error {
	v, err := s.setup(r.Context(), c)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

func (s *Server) setup(ctx context.Context, c *Caller) (setupView, error) {
	var (
		cm    *corev1.ConfigMap
		name  string
		to    cell.BackupTarget
		mail  *keycloak.Mail
		model cell.ModelsView
		duty  *cell.Duty
		apps  cellv1.AppList
		users []keycloak.User
	)
	if err := sideBySide(ctx,
		func(ctx context.Context) (err error) { cm, err = s.systemConfig(ctx, cellSetup); return },
		func(ctx context.Context) (err error) { name, err = cell.ReadCompany(ctx, s.Kube); return },
		func(ctx context.Context) (err error) { to, err = s.backupTarget(ctx); return },
		func(ctx context.Context) (err error) { model, _, err = s.models(ctx); return },
		func(ctx context.Context) (err error) { duty, err = s.dutyHeld(ctx); return },
		func(ctx context.Context) error { return s.Kube.List(ctx, &apps) },
		func(ctx context.Context) (err error) {
			if mail, err = s.Identity.GetMail(ctx); err != nil {
				return identityError(err)
			}
			return nil
		},
		func(ctx context.Context) (err error) {
			if users, err = s.Identity.ListUsers(ctx); err != nil {
				return identityError(err)
			}
			return nil
		},
	); err != nil {
		return setupView{}, err
	}
	company := slices.ContainsFunc(apps.Items, func(a cellv1.App) bool { return a.Spec.Owner == "" })
	done := map[string]bool{
		"company": name != "",
		"models":  len(model.Providers) > 0 || duty != nil,
		"backups": to.Configured,
		"mail":    mail != nil,
		"apps":    company,
		"people":  len(slices.DeleteFunc(slices.Clone(users), func(u keycloak.User) bool { return !worksHere(u) })) > 1,
	}
	var kept map[string]string
	if cm != nil {
		kept = cm.Data
	}
	v := setupView{StartedAt: momentOf(kept["startedAt"]), FinishedAt: momentOf(kept["finishedAt"]), Steps: []setupStep{}}
	open := false
	for _, id := range setupSteps {
		st := setupStep{ID: id, State: setupOpen}
		switch until := momentOf(kept[id]); {
		case done[id]:
			st.State = setupDone
		case kept[id] == setupSkipped:
			st.State = setupSkipped
		case until != nil && until.After(s.now()):
			st.State, st.Until = setupLater, until
		default:
			open = true
		}
		// An agent never gets a person's mail address, nor what follows from it.
		if email := addressOf(users, c); email != "" && !done[id] {
			switch id {
			case "company":
				st.Suggestion = companyOf(email)
			case "mail":
				st.Found = s.mailAtOf(ctx, email)
			}
		}
		v.Steps = append(v.Steps, st)
	}
	// A cell with apps that nobody began to set up here is in use already.
	v.Fresh = v.FinishedAt == nil && (v.StartedAt != nil || !company && open)
	return v, nil
}

// addressOf is the mail address of the admin who calls, empty for others.
func addressOf(users []keycloak.User, c *Caller) string {
	if c.Role != RoleAdmin {
		return ""
	}
	i := slices.IndexFunc(users, func(u keycloak.User) bool { return u.UID == c.ID })
	if i < 0 {
		return ""
	}
	return users[i].Email
}

// worksHere is a person who can use the cell, not someone from outside.
func worksHere(u keycloak.User) bool { return canSignIn(u) && !isGuest(u.Groups) }

// canSignIn is a person who can sign in. The built-in admin account is
// nobody: whoever signs in with it is asked for an account of their own.
func canSignIn(u keycloak.User) bool {
	return u.Active && !u.Machine && u.Removed == nil && !slices.Contains(u.Groups, GroupSupport) && u.Username != "admin"
}

func momentOf(v string) *time.Time {
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return nil
	}
	return &t
}

// mailboxHosts are domains where anyone gets an address: they name no company.
var mailboxHosts = []string{"gmail", "googlemail", "outlook", "hotmail", "live", "msn", "icloud", "me", "mac", "yahoo", "aol", "gmx", "web", "t-online", "freenet", "posteo", "mailbox", "proton", "protonmail", "pm", "tutanota", "tuta", "fastmail", "zoho", "orange", "laposte", "libero", "example"}

// companyOf guesses a company's name from an address in its domain:
// anna@mueller-bau.de is Mueller Bau. A person confirms it.
func companyOf(email string) string {
	label := ownDomain(email)
	if label == "" || strings.HasPrefix(label, "xn--") {
		return ""
	}
	words := strings.FieldsFunc(label, func(r rune) bool { return r == '-' || r == '_' })
	for j, w := range words {
		words[j] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}

// ownDomain is the name in a company's own mail domain, mueller-bau for
// anna@mueller-bau.de; "" for an address anyone can get.
func ownDomain(email string) string {
	_, domain, ok := strings.Cut(strings.ToLower(email), "@")
	labels := strings.Split(domain, ".")
	if !ok || len(labels) < 2 {
		return ""
	}
	// The label before the ending, and before a two-part one such as co.uk.
	i := len(labels) - 2
	if i > 0 && slices.Contains([]string{"co", "com", "org", "net", "gov", "ac"}, labels[i]) && len(labels[i+1]) == 2 {
		i--
	}
	if slices.Contains(mailboxHosts, labels[i]) {
		return ""
	}
	return labels[i]
}

// putOff is how long a step waits when someone puts it off: the copies a
// day, since every app without one is at risk, anything else a week.
func putOff(step string) time.Duration {
	if step == "backups" {
		return 24 * time.Hour
	}
	return 7 * 24 * time.Hour
}

// updateSetup keeps what the cell cannot tell itself: that someone began,
// that they are through, and which step waits or is left out.
func (s *Server) updateSetup(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		Started  bool   `json:"started"`
		Finished bool   `json:"finished"`
		Step     string `json:"step"`
		State    string `json:"state"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	ctx, now := r.Context(), s.now().UTC()
	data := map[string]any{}
	if req.Step != "" || req.State != "" {
		if !slices.Contains(setupSteps, req.Step) {
			return errorf(http.StatusBadRequest, "step: one of %s", strings.Join(setupSteps, ", "))
		}
		switch req.State {
		case setupOpen:
			data[req.Step] = nil
		case setupLater:
			data[req.Step] = now.Add(putOff(req.Step)).Format(time.RFC3339)
		case setupSkipped:
			data[req.Step] = setupSkipped
		default:
			return errorf(http.StatusBadRequest, "state: open, later or skipped; a step is done once the cell has what it asks for")
		}
	}
	if req.Started || req.Finished {
		cm, err := s.systemConfig(ctx, cellSetup)
		if err != nil {
			return err
		}
		if req.Started && (cm == nil || cm.Data["startedAt"] == "") {
			data["startedAt"] = now.Format(time.RFC3339)
		}
		if req.Finished {
			data["finishedAt"] = now.Format(time.RFC3339)
		}
	}
	if len(data) > 0 {
		if err := s.patchConfig(ctx, cellSetup, data); err != nil {
			return err
		}
	}
	return s.getSetup(w, r, c)
}
