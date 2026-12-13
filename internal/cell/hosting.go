package cell

import (
	"fmt"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// HostingProfile is the ConfigMap in SystemNamespace with what only a cell
// that somebody hosts for its company has (E-473): where its plan is
// managed and who supports it. The installer writes it from its settings;
// a cell without it has neither. Key HostingSupport is the API's: the
// support account it made, once.
const (
	HostingProfile = "cell-hosting"
	HostingSupport = "supportAccount"
)

// Hosting is the hosting profile. Prices, plans and payment are not in it:
// they are where PlanURL leads (E-450).
type Hosting struct {
	// PlanName is who manages the plan, PlanURL where; both or neither.
	PlanName, PlanURL string
	// SupportEmail gets a support account (E-393), SupportName is its name.
	SupportName, SupportEmail string
	// Ceilings bound the cell's outbound protections (E-541).
	Ceilings Ceilings
}

// ReadHosting reads HostingProfile's data. A wrong value is an error, never
// left out: a link that leads nowhere would show only once a customer
// needs it. The installer checks the same before it writes (settings_ok).
func ReadHosting(data map[string]string) (Hosting, error) {
	h := Hosting{PlanName: data["planName"], PlanURL: data["planURL"], SupportName: data["supportName"], SupportEmail: data["supportEmail"]}
	bad := func(format string, a ...any) (Hosting, error) {
		return Hosting{}, fmt.Errorf("configmap %s: "+format, append([]any{HostingProfile}, a...)...)
	}
	for k, v := range map[string]string{"planName": h.PlanName, "supportName": h.SupportName} {
		if !plainName(v) {
			return bad("%s %q is no name", k, v)
		}
	}
	if (h.PlanName == "") != (h.PlanURL == "") {
		return bad("planName and planURL belong together")
	}
	if u, err := url.Parse(h.PlanURL); h.PlanURL != "" && (err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil) {
		return bad("planURL %q is no https address", h.PlanURL)
	}
	if h.SupportEmail != "" && !PlainAddress(h.SupportEmail) {
		return bad("supportEmail %q is no mail address", h.SupportEmail)
	}
	var bandwidth int
	for k, to := range map[string]*int{"mailHourMax": &h.Ceilings.MailHour, "mailDayMax": &h.Ceilings.MailDay, "bandwidthMax": &bandwidth, "fanOutMax": &h.Ceilings.FanOut} {
		if v := data[k]; v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n <= 0 || n > 10_000_000 {
				return bad("%s %q is no number above 0", k, v)
			}
			*to = n
		}
	}
	h.Ceilings.Bandwidth = int32(bandwidth)
	return h, nil
}

func plainName(s string) bool {
	return len(s) <= 320 && !strings.ContainsAny(s, "<>") && strings.IndexFunc(s, unicode.IsControl) < 0
}

// PlainAddress reports whether s is a mail address and nothing around it.
func PlainAddress(s string) bool {
	a, err := mail.ParseAddress(s)
	return err == nil && a.Address == s
}

// FirstAdminConfig is the ConfigMap in SystemNamespace with the person who
// gets the first invite (E-474). The installer writes email, name and
// asked, the API the rest.
const FirstAdminConfig = "cell-first-admin"

// FirstAdmin is the cell's first person: who, and how their invite goes.
type FirstAdmin struct {
	Email, Name string
	// Asked is the installer's request as it wrote it; Answered is the last
	// one whose invite went out.
	Asked, Answered string
	// Username is their account, once made.
	Username string
	// Expires is when their last link ends. Invites counts the mails.
	Expires time.Time
	Invites int
	// Done: they came in, or their account is gone; nothing is left to do.
	Done bool
	// Error is why the last try failed.
	Error string
}

// ReadFirstAdmin reads FirstAdminConfig's data.
func ReadFirstAdmin(data map[string]string) (FirstAdmin, error) {
	f := FirstAdmin{Email: data["email"], Name: data["name"], Asked: data["asked"], Answered: data["answered"], Username: data["username"],
		Done: data["done"] == "true", Error: data["error"]}
	if !PlainAddress(f.Email) || !plainName(f.Name) {
		return FirstAdmin{}, fmt.Errorf("configmap %s: email needs a mail address, name a name", FirstAdminConfig)
	}
	if v := data["expires"]; v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			return FirstAdmin{}, fmt.Errorf("configmap %s: expires: %w", FirstAdminConfig, err)
		}
		f.Expires = t
	}
	if v := data["invites"]; v != "" {
		if _, err := fmt.Sscanf(v, "%d", &f.Invites); err != nil {
			return FirstAdmin{}, fmt.Errorf("configmap %s: invites: %w", FirstAdminConfig, err)
		}
	}
	return f, nil
}

// Status is what the API writes of f.
func (f FirstAdmin) Status() map[string]string {
	out := map[string]string{"answered": f.Answered, "username": f.Username, "invites": fmt.Sprint(f.Invites), "done": fmt.Sprint(f.Done), "error": f.Error, "expires": ""}
	if !f.Expires.IsZero() {
		out["expires"] = f.Expires.UTC().Format(time.RFC3339)
	}
	return out
}
