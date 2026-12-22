package cell

import (
	"fmt"
	"net/mail"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"k8s.io/apimachinery/pkg/api/resource"
)

// HostingProfile is the ConfigMap in SystemNamespace with what only a cell
// that somebody hosts for its company has (E-473): where its plan is
// managed and who supports it. The installer writes it from its settings;
// a cell without it has neither. Key HostingSupport is the API's: the
// support account it made, once.
const (
	HostingProfile = "cell-hosting"
	HostingSupport = "supportAccount"
	// HostingToken is the key in Secret HostingProfile with what the cell
	// shows its host when it asks for a machine (E-660).
	HostingToken = "bookingToken"
	// HostingOver marks a profile whose host handed the cell over (E-651):
	// it says nothing any more, and the API removes the support account and
	// then the rest of it.
	HostingOver = "over"
)

// BookingsConfig is the ConfigMap in SystemNamespace with the machines
// booked at the cell's host and how far each one is (E-660); the API
// writes it.
const BookingsConfig = "cell-bookings"

// Hosting is the hosting profile. Plans and payment are not in it: they
// are where PlanURL leads (E-450); the host may name what one more machine
// costs, for people to compare (E-564).
type Hosting struct {
	// PlanName is who manages the plan, PlanURL where; both or neither.
	PlanName, PlanURL string
	// BookingURL is where the cell asks its host for one more machine
	// (E-660); empty when the host takes no such call. Only with a plan.
	BookingURL string
	// SupportEmail gets a support account (E-393), SupportName is its name.
	SupportName, SupportEmail string
	// Ceilings bound the cell's outbound protections (E-541).
	Ceilings Ceilings
	// Machine is the host's offer of one more machine; zero without one.
	Machine MachineOffer
	// Files is how many bytes of files the plan includes (E-642); 0: the
	// host names none.
	Files int64
	// Backups is the backup target that is part of the plan, as endpoint and
	// bucket: it ends with the plan (E-651). Empty: the target is the
	// company's own.
	Backups string
}

// HostsTarget tells whether the target people see as where is the host's.
func (h Hosting) HostsTarget(where string) bool {
	return h.Backups != "" && (where == h.Backups || strings.HasPrefix(where, h.Backups+"/"))
}

// MachineOffer is what one more machine costs a month, and the disk it brings.
type MachineOffer struct {
	// Price in Currency (ISO 4217, such as EUR), a month.
	Price    float64
	Currency string
	// Disk in bytes.
	Disk int64
}

var currencyCode = regexp.MustCompile(`^[A-Z]{3}$`)

// ReadHosting reads HostingProfile's data. A wrong value is an error, never
// left out: a link that leads nowhere would show only once a customer
// needs it. The installer checks the same before it writes (settings_ok).
func ReadHosting(data map[string]string) (Hosting, error) {
	if data[HostingOver] != "" {
		return Hosting{}, nil
	}
	h := Hosting{Backups: strings.TrimSuffix(data["planBackups"], "/"), PlanName: data["planName"], PlanURL: data["planURL"], BookingURL: data["bookingURL"], SupportName: data["supportName"], SupportEmail: data["supportEmail"]}
	bad := func(format string, a ...any) (Hosting, error) {
		return Hosting{}, fmt.Errorf("configmap %s: "+format, append([]any{HostingProfile}, a...)...)
	}
	for k, v := range map[string]string{"planName": h.PlanName, "supportName": h.SupportName} {
		if !PlainName(v) {
			return bad("%s %q is no name", k, v)
		}
	}
	if (h.PlanName == "") != (h.PlanURL == "") {
		return bad("planName and planURL belong together")
	}
	if u, err := url.Parse(h.PlanURL); h.PlanURL != "" && (err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil) {
		return bad("planURL %q is no https address", h.PlanURL)
	}
	if u, err := url.Parse(h.BookingURL); h.BookingURL != "" && (h.PlanURL == "" || err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "") {
		return bad("bookingURL %q is no https address, or there is no plan", h.BookingURL)
	}
	if h.Backups != "" && h.PlanURL == "" {
		return bad("planBackups belongs to a plan")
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
	if v := data["fileStorage"]; v != "" {
		q, err := resource.ParseQuantity(v)
		if err != nil || q.Value() < FilesLimitMin {
			return bad("fileStorage %q is no size such as 500Gi", v)
		}
		h.Files = q.Value()
	}
	price, currency, disk := data["machinePrice"], data["machineCurrency"], data["machineDisk"]
	if price+currency+disk == "" {
		return h, nil
	}
	if price == "" || currency == "" || disk == "" || h.PlanURL == "" {
		return bad("machinePrice, machineCurrency and machineDisk belong together, and with a plan")
	}
	p, err := strconv.ParseFloat(price, 64)
	if err != nil || p <= 0 || p > 1_000_000 {
		return bad("machinePrice %q is no amount above 0", price)
	}
	if !currencyCode.MatchString(currency) {
		return bad("machineCurrency %q is no currency code such as EUR", currency)
	}
	q, err := resource.ParseQuantity(disk)
	if err != nil || q.Value() <= 0 {
		return bad("machineDisk %q is no size such as 160Gi", disk)
	}
	h.Machine = MachineOffer{Price: p, Currency: currency, Disk: q.Value()}
	return h, nil
}

// PlainName reports whether s can stand as a name in a mail and on a page.
func PlainName(s string) bool {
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

// FirstLink is the Secret in SystemNamespace behind the link a new cell's
// installation ends with (E-681): whoever holds it makes the first account
// of their own. The installer writes FirstLinkToken and link, the address
// with the token in it; the API adds FirstLinkMade and removes the Secret
// once someone runs the cell in their own name. The link works FirstLinkValid
// from the Secret's creation.
const (
	FirstLink      = "cell-first-link"
	FirstLinkToken = "token"
	// FirstLinkMade is the username of the account made with the link.
	FirstLinkMade  = "username"
	FirstLinkValid = 7 * 24 * time.Hour
)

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
	if !PlainAddress(f.Email) || !PlainName(f.Name) {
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
