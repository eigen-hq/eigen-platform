package api

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/device"
	"github.com/eigen-hq/eigen-platform/internal/say"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// What the company set for its computers and what follows from it for each
// one (E-830). The rules are pure; the calls around them are in
// devicecalls.go.

// deviceGrace is, for each thing that makes a computer unsafe, how long its
// person has before the company's apps close on it. Encrypting a Linux
// computer means installing it again, so that takes longer.
var deviceGrace = map[string]time.Duration{"encryption": 30 * 24 * time.Hour, "updates": 14 * 24 * time.Hour}

// deviceSoon is how long before that its person hears of it once more.
const deviceSoon = 3 * 24 * time.Hour

// What a person was told about a computer that is not safe.
const (
	toldStart = iota + 1
	toldSoon
	toldShut
)

// DeviceSettings is what the company set for its computers.
type DeviceSettings struct {
	// Updates has every computer install its system's updates by itself.
	Updates bool `json:"updates"`
	// Screen is after how many idle minutes a screen locks; 0 for never.
	Screen int `json:"screen"`
	// KeepOut closes the company's apps on a computer that stays unsafe.
	KeepOut bool `json:"keepOut"`
	// WiFi is the name of the company's network, whose password is in
	// Secret cell.Devices.
	WiFi string      `json:"wifi,omitempty"`
	Apps []DeviceApp `json:"apps"`
}

// DeviceApp is an app every computer of these groups has.
type DeviceApp struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Groups whose people get it; none for everyone.
	Groups []string `json:"groups"`
}

// deviceDefaults hold until an admin sets something else.
var deviceDefaults = DeviceSettings{Updates: true, Screen: 10, KeepOut: true, Apps: []DeviceApp{}}

// deviceConfig is the switch and the settings.
func (s *Server) deviceConfig(ctx context.Context) (on bool, set DeviceSettings, err error) {
	set = deviceDefaults
	if s.Devices == nil {
		return false, set, errorf(http.StatusServiceUnavailable, "The cell's own database is missing | It keeps the company's computers. | Ask the Ops agent to check the installation.")
	}
	cm, err := s.systemConfig(ctx, cell.Devices)
	if err != nil || cm == nil {
		return false, set, err
	}
	if t := cm.Data[cell.DevicesSettings]; t != "" {
		if err := json.Unmarshal([]byte(t), &set); err != nil {
			return false, set, fmt.Errorf("ConfigMap %s: %w", cell.Devices, err)
		}
	}
	return cm.Data[cell.DevicesKey] == "true", set, nil
}

// deviceIssues are what to do on a computer.
func deviceIssues(r *device.Report, now time.Time) []DeviceIssue {
	out := []DeviceIssue{}
	if r == nil {
		return out
	}
	add := func(key, say, do string) { out = append(out, DeviceIssue{key, say, do}) }
	if r.Encrypted != nil && !*r.Encrypted {
		add("encryption", "The disk is not encrypted", "Linux encrypts the disk only while it is installed: save the files, then install it again with encryption switched on.")
	}
	if r.Updated != nil && now.Sub(*r.Updated) > deviceUpdates {
		add("updates", "No system update since "+r.Updated.Format("2 January 2006"), "Open the system's updates and install what is there.")
	}
	if r.Restart != nil && *r.Restart {
		add("restart", "An update waits for a restart", "Restart the computer.")
	}
	if r.Size > 0 && r.Free*10 < r.Size {
		add("room", "The disk is almost full", "Delete or move large files until a tenth of the disk is free.")
	}
	return out
}

// closesAt is when the company's apps close on d; zero while nothing is due.
func closesAt(c store.DeviceCare) time.Time {
	var first time.Time
	if c.Allowed != "" {
		return first
	}
	for _, t := range c.Due {
		if first.IsZero() || t.Before(first) {
			first = t
		}
	}
	return first
}

// isShut is whether they are closed now.
func isShut(c store.DeviceCare, now time.Time) bool {
	at := closesAt(c)
	return !at.IsZero() && !now.Before(at)
}

// judge moves what is due on a computer along: a new problem starts its
// time, a solved one ends it. It answers what its person should hear now, 0
// for nothing new.
func judge(c *store.DeviceCare, issues []DeviceIssue, set DeviceSettings, now time.Time) int {
	due := map[string]time.Time{}
	if set.KeepOut {
		for _, i := range issues {
			if grace, ok := deviceGrace[i.Key]; ok {
				due[i.Key] = now.Add(grace)
				if t, ok := c.Due[i.Key]; ok {
					due[i.Key] = t
				}
			}
		}
	}
	c.Due = due
	at, tell := closesAt(*c), 0
	switch {
	case at.IsZero():
		c.Told = 0
		return 0
	case !now.Before(at):
		tell = toldShut
	case at.Sub(now) <= deviceSoon:
		tell = toldSoon
	default:
		tell = toldStart
	}
	if tell == c.Told {
		return 0
	}
	news := tell > c.Told
	c.Told = tell // lower again when the older of two problems is solved
	if !news {
		return 0
	}
	return tell
}

func sameCare(a, b store.DeviceCare) bool { return a.Told == b.Told && maps.Equal(a.Due, b.Due) }

// deviceNews is what a computer's person hears, on its screen and by mail.
// It is empty while there is nothing to say.
func deviceNews(d store.Device, issues []DeviceIssue, page string) (*device.Notice, cell.Letter) {
	at := closesAt(d.Care)
	if at.IsZero() || d.Care.Told == 0 || d.Report == nil {
		return nil, cell.Letter{}
	}
	var what, do []string
	for _, i := range issues {
		if _, ok := deviceGrace[i.Key]; ok {
			what = append(what, i.Say+".")
			do = append(do, "- "+i.Say+". "+i.Do)
		}
	}
	day := at.Format("Monday, 2 January")
	n := &device.Notice{ID: fmt.Sprintf("%d %s", d.Care.Told, at.Format(time.DateOnly))}
	why, how, lead := strings.Join(what, " "), "What to do: "+page, ""
	if d.Care.Told == toldShut {
		n.Title = "Company apps are closed on this computer"
		n.Text = "They open again by themselves once it is safe. " + why + " " + how
		lead = fmt.Sprintf("Company apps are closed on your computer %s, because it is not safe for them right now. They open again by themselves within a minute once this is done:", d.Report.Name)
	} else {
		n.Title = "This computer needs a hand by " + day
		n.Text = "It is not safe yet. " + why + " After that day company apps stay closed on it. " + how
		lead = fmt.Sprintf("Your computer %s is not safe for company apps yet. You have until %s; after that they stay closed on it until this is done:", d.Report.Name, day)
	}
	return n, cell.Letter{Subject: n.Title, Feels: cell.Asks, Say: []string{lead, strings.Join(do, "\n")}, More: []string{"On every other computer and on your phone nothing changes.",
		"If you need more time, tell your admin: they can let the computer in with one click."},
		See: "See what helps", Link: page}
}

// deviceLocked is what a lost computer shows to whoever has it.
func deviceLocked(domain string) string {
	return "This computer was reported lost and is locked. If you found it, please tell its owner: " + domain
}

// deviceLeft is what the computer of someone who left shows. It does not
// say that somebody left: whoever finds it need not know.
func deviceLeft(domain string) string {
	return "This computer belongs to a company and is locked. Please bring it back: " + domain
}

// companyHosts are the addresses that stay closed on an unsafe computer:
// every app's and the mail server's. The sign-in and the console stay open,
// because that is where its person sees what to do.
func (s *Server) companyHosts(ctx context.Context) ([]string, error) {
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return nil, err
	}
	hosts := map[string]bool{"mail." + strings.TrimPrefix(s.APIHost, "api."): true}
	for _, a := range apps.Items {
		if u, err := url.Parse(a.Status.URL); err == nil && u.Hostname() != "" {
			hosts[u.Hostname()] = true
		}
		names := a.Status.Aliases
		if a.Status.Domain != nil {
			names = append(slices.Clone(names), *a.Status.Domain)
		}
		for _, n := range names {
			hosts[n.Name] = true
		}
	}
	return slices.Sorted(maps.Keys(hosts)), nil
}

// deviceWiFi is the company's network with its password, and the name of that
// password; nil when there is none.
//
// A computer that is lost, or whose person has no account any more, keeps
// the password it has, or it would not hear that it was found or has to be
// erased. A newer one it does not get: that is how the company locks it out.
func (s *Server) deviceWiFi(ctx context.Context, set DeviceSettings) (*device.WiFi, string, error) {
	if set.WiFi == "" {
		return nil, "", nil
	}
	var sec corev1.Secret
	if err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.Devices}, &sec); err != nil {
		return nil, "", client.IgnoreNotFound(err)
	}
	return &device.WiFi{Name: set.WiFi, Password: string(sec.Data[cell.DevicesWiFi])}, string(sec.Data[cell.DevicesWiFiID]), nil
}

// hasPerson is whether d's person still has an account they can use. While
// the identity does not say, nobody new gets anything.
func (s *Server) hasPerson(ctx context.Context, d store.Device) bool {
	s.devices.mu.Lock()
	defer s.devices.mu.Unlock()
	if err := s.readPeople(ctx); err != nil {
		s.log().Warn("whose computer it is", "person", d.Person, "error", err)
		return false
	}
	return s.devices.active[d.PersonID]
}

// deviceWants is everything d should be but its Wi-Fi, whole with every
// answer.
func (s *Server) deviceWants(ctx context.Context, d store.Device, set DeviceSettings, system string) (device.Wants, error) {
	w := device.Wants{Updates: set.Updates, Screen: set.Screen, Program: s.deviceProgram(system)}
	domain := strings.TrimPrefix(s.APIHost, "api.")
	switch {
	case d.Care.Lost != nil:
		w.Lock = deviceLocked(domain)
	case d.Care.Left != nil && !d.Care.Back:
		w.Lock = deviceLeft(domain)
	}
	w.Erase = w.Lock != "" && d.Care.Erase
	var err error
	if w.Lock != "" || set.KeepOut && isShut(d.Care, s.now()) {
		if w.Shut, err = s.companyHosts(ctx); err != nil {
			return w, err
		}
	}
	var groups []string
	if slices.ContainsFunc(set.Apps, func(a DeviceApp) bool { return len(a.Groups) > 0 }) {
		if groups, err = s.groupsOf(ctx, d.PersonID); err != nil {
			return w, err
		}
	}
	for _, a := range set.Apps {
		if a.isFor(groups) {
			w.Apps = append(w.Apps, a.ID)
		}
	}
	if d.Care.Told != 0 {
		if groups == nil {
			if groups, err = s.groupsOf(ctx, d.PersonID); err != nil {
				return w, err
			}
		}
		w.Tell, _ = deviceNews(d, deviceIssues(d.Report, s.now()), s.devicePage(groups, d.ID))
	}
	return w, s.inWords(ctx, &w, d.PersonID)
}

// inWords puts what a computer shows into the language of who reads it
// (E-1134): its person's, and on a locked one the company's, since anyone may
// have it in hand.
func (s *Server) inWords(ctx context.Context, w *device.Wants, personID string) error {
	if w.Lock == "" && w.Tell == nil {
		return nil
	}
	company, err := cell.ReadCompanyLanguage(ctx, s.Kube)
	if err != nil {
		return err
	}
	w.Lock = say.In(company, w.Lock)
	if t := w.Tell; t != nil {
		s.devices.mu.Lock()
		reads := cmp.Or(s.devices.languages[personID], company)
		s.devices.mu.Unlock()
		t.Title, t.Text = say.In(reads, t.Title), say.In(reads, t.Text)
	}
	return nil
}

func (a DeviceApp) isFor(groups []string) bool {
	return len(a.Groups) == 0 || slices.ContainsFunc(a.Groups, func(g string) bool { return slices.Contains(groups, g) })
}

// devicePage is where a person in these groups finds their computer id, ""
// for whichever is theirs: on the start page if they begin there (E-981),
// else in the console.
func (s *Server) devicePage(groups []string, id string) string {
	if p := s.start(); p != nil && RoleOf(groups) == RoleNone {
		return strings.TrimSuffix("https://"+p.Host+"/computer/"+id, "/")
	}
	return "https://console." + strings.TrimPrefix(s.APIHost, "api.") + "/devices"
}

// groupsOf are the groups of the person with this id.
func (s *Server) groupsOf(ctx context.Context, id string) ([]string, error) {
	s.devices.mu.Lock()
	defer s.devices.mu.Unlock()
	if err := s.readPeople(ctx); err != nil {
		return nil, err
	}
	return s.devices.groups[id], nil
}

// readPeople reads who is there for the computers' rules, at most once a
// minute: every computer asks once a minute. The caller holds the lock.
func (s *Server) readPeople(ctx context.Context) error {
	if s.now().Sub(s.devices.read) <= time.Minute {
		return nil
	}
	users, err := s.Identity.ListUsers(ctx)
	if err != nil {
		return identityError(err)
	}
	s.devices.groups, s.devices.active, s.devices.languages = map[string][]string{}, map[string]bool{}, map[string]string{}
	for _, u := range users {
		s.devices.groups[u.UID], s.devices.languages[u.UID] = u.Groups, u.Preferences.Language
		s.devices.active[u.UID] = u.Active && u.Removed == nil
	}
	s.devices.read = s.now()
	return nil
}
