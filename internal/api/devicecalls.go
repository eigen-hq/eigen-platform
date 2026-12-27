package api

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/device"
	"github.com/eigen-hq/eigen-platform/internal/device/pack"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// What an admin sets for computers, what a person says about theirs, and
// the calls of the program on them (E-830).

//go:embed device-install.sh
var deviceScript string

// deviceWork is the computers' share of the Server.
type deviceWork struct {
	mu     sync.Mutex
	read   time.Time
	groups map[string][]string
	active map[string]bool
	// languages are what each of them reads.
	languages map[string]string

	files    sync.Mutex
	programs map[string]deviceBinary
}

type deviceBinary struct {
	body []byte
	sum  string
}

var deviceOff = &Error{Status: http.StatusConflict, Code: "devices-off", Msg: "Computers cannot join yet", Detail: "Your company has not switched devices on.",
	Next: []Step{{Text: "An admin switches them on, on the Devices page.", Operation: "switchDevices"}}}

func deviceError(err error) error {
	if errors.Is(err, store.ErrNoDevice) {
		return &Error{Status: http.StatusNotFound, Code: "no-such-device", Msg: "This computer is not on the list", Detail: "It was removed, or it belongs to somebody else.",
			Next: []Step{{Text: "Look at the list again.", Operation: "listDevices"}}}
	}
	return err
}

func deviceName(d store.Device) string {
	if d.Report == nil {
		return "a computer of " + d.Person
	}
	return d.Report.Name + " of " + d.Person
}

// changeDevices changes the settings and answers the list with them.
func (s *Server) changeDevices(w http.ResponseWriter, r *http.Request, did string, change func(*DeviceSettings) error) error {
	unlock, err := s.lock(r.Context(), "devices")
	if err != nil {
		return err
	}
	defer unlock()
	_, set, err := s.deviceConfig(r.Context())
	if err != nil {
		return err
	}
	set.Apps = slices.Clone(set.Apps)
	if err := change(&set); err != nil {
		return err
	}
	b, err := json.Marshal(set)
	if err != nil {
		return err
	}
	if err := s.patchConfig(r.Context(), cell.Devices, map[string]string{cell.DevicesSettings: string(b)}); err != nil {
		return err
	}
	affects(r.Context(), "devices")
	actionDetail(r.Context(), "devices: "+did)
	return s.answerDevices(w, r, "")
}

func (s *Server) setDeviceSettings(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var req struct {
		Updates *bool `json:"updates"`
		Screen  *int  `json:"screen"`
		KeepOut *bool `json:"keepOut"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if req.Screen != nil && (*req.Screen < 0 || *req.Screen > 120) {
		return errorf(http.StatusBadRequest, "A screen can lock after 1 to 120 minutes | 0 leaves it to each person. | Choose a time in between.")
	}
	return s.changeDevices(w, r, "settings", func(set *DeviceSettings) error {
		if req.Updates != nil {
			set.Updates = *req.Updates
		}
		if req.Screen != nil {
			set.Screen = *req.Screen
		}
		if req.KeepOut != nil {
			set.KeepOut = *req.KeepOut
		}
		return nil
	})
}

// setDeviceWiFi takes a network with a password; one with a login per
// person needs more than a password and is not in yet.
func (s *Server) setDeviceWiFi(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var req struct {
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if req.Name == "" || len(req.Name) > 32 || plain(req.Name) != req.Name {
		return errorf(http.StatusBadRequest, "The Wi-Fi's name is missing or too long | Computers look for exactly this name, and it has at most 32 characters. | Copy it from the list of networks on a computer.")
	}
	if len(req.Password) < 8 || len(req.Password) > 63 || strings.ContainsFunc(req.Password, func(r rune) bool { return r < ' ' || r > '~' }) || strings.TrimSpace(req.Password) != req.Password {
		return errorf(http.StatusBadRequest, "This cannot be the Wi-Fi's password | It has 8 to 63 letters, digits and signs, without a space at its start or end. | Look on the router or ask who set it up.")
	}
	if err := s.upsertSecret(r.Context(), cell.SystemNamespace, cell.Devices, map[string][]byte{cell.DevicesWiFi: []byte(req.Password), cell.DevicesWiFiID: []byte(rand.Text())}); err != nil {
		return err
	}
	return s.changeDevices(w, r, "Wi-Fi "+req.Name, func(set *DeviceSettings) error { set.WiFi = req.Name; return nil })
}

func (s *Server) removeDeviceWiFi(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	if err := s.upsertSecret(r.Context(), cell.SystemNamespace, cell.Devices, map[string][]byte{cell.DevicesWiFi: nil, cell.DevicesWiFiID: nil}); err != nil {
		return err
	}
	return s.changeDevices(w, r, "no Wi-Fi", func(set *DeviceSettings) error { set.WiFi = ""; return nil })
}

// deviceAppID is an app's id in the store, a reversed domain name.
var deviceAppID = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*(\.[A-Za-z0-9_-]+){2,}$`)

func (s *Server) setDeviceApp(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	app := DeviceApp{ID: r.PathValue("app")}
	var req struct {
		Name   string   `json:"name"`
		Groups []string `json:"groups"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if len(app.ID) > 255 || !deviceAppID.MatchString(app.ID) {
		return &Error{Status: http.StatusBadRequest, Code: "no-such-app", Msg: "No app in the store goes by " + plain(app.ID), Detail: "An app is named by its id, such as org.mozilla.firefox.",
			Next: []Step{{Text: "Look for it by its name.", Operation: "findDeviceApps"}}}
	}
	app.Name, app.Groups = cmp.Or(plain(req.Name), app.ID), slices.Compact(slices.Sorted(slices.Values(req.Groups)))
	if app.Groups == nil {
		app.Groups = []string{}
	}
	if len(app.Groups) > 0 {
		all, err := s.Identity.ListGroups(r.Context())
		if err != nil {
			return identityError(err)
		}
		for _, g := range app.Groups {
			if !slices.ContainsFunc(all, func(k keycloak.Group) bool { return k.Name == g }) {
				return errorf(http.StatusBadRequest, "There is no group %s | Groups say whose computers get the app. | Choose one that is there, or leave them out for everyone.", plain(g))
			}
		}
	}
	return s.changeDevices(w, r, app.Name, func(set *DeviceSettings) error {
		if i := slices.IndexFunc(set.Apps, func(a DeviceApp) bool { return a.ID == app.ID }); i >= 0 {
			set.Apps[i] = app
			return nil
		}
		if len(set.Apps) >= 100 {
			return errorf(http.StatusConflict, "Computers take at most 100 company apps | The list is full. | Take off one that nobody needs.")
		}
		set.Apps = append(set.Apps, app)
		return nil
	})
}

func (s *Server) removeDeviceApp(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	id := r.PathValue("app")
	return s.changeDevices(w, r, "without "+plain(id), func(set *DeviceSettings) error {
		n := len(set.Apps)
		if set.Apps = slices.DeleteFunc(set.Apps, func(a DeviceApp) bool { return a.ID == id }); len(set.Apps) == n {
			return errorf(http.StatusNotFound, "This app is not on the list any more | Computers do not get it from the company. | Nothing is left to do.")
		}
		return nil
	})
}

func (s *Server) loseDevice(w http.ResponseWriter, r *http.Request, c *Caller) error {
	return s.lose(w, r, c, "")
}

func (s *Server) loseMyDevice(w http.ResponseWriter, r *http.Request, c *Caller) error {
	return s.lose(w, r, c, c.ID)
}

// lose locks a computer the next time it is on, and at once ends what was
// signed in on it: the cell cannot tell one device's sessions from
// another's, so all of the person's end and they sign in again.
func (s *Server) lose(w http.ResponseWriter, r *http.Request, c *Caller, personID string) error {
	if s.Devices == nil {
		return errorf(http.StatusServiceUnavailable, "The cell's own database is missing | It keeps the company's computers. | Ask the Ops agent to check the installation.")
	}
	now := s.now().UTC()
	d, err := s.Devices.ChangeDevice(r.Context(), r.PathValue("id"), personID, func(d *store.Device) error {
		if d.Care.Lost == nil {
			d.Care.Lost, d.Care.LostBy = &now, c.Username
		}
		return nil
	})
	if err != nil {
		return deviceError(err)
	}
	affects(r.Context(), "device/"+d.ID)
	actionDetail(r.Context(), deviceName(d)+" is reported lost")
	if d.Care.Left != nil {
		return s.answerDevice(w, r, d) // its person is signed out everywhere already
	}
	if err := s.signOutEverywhere(r.Context(), d.Person); err != nil {
		who := d.Person
		if personID != "" {
			who = "you"
		}
		return upstream(http.StatusBadGateway, err, "The computer is locked as soon as it is on, but %s may still be signed in on it", who)
	}
	if err := s.answerDevice(w, r, d); err != nil {
		return err
	}
	ctx, cancel := detached(r.Context())
	defer cancel()
	if err := s.mailLost(ctx, d); err != nil {
		s.log().Error("the mail about a lost computer", "person", d.Person, "error", err)
	}
	return nil
}

// mailLost tells a lost computer's person why they are signed out
// everywhere: they may not be the one who reported it.
func (s *Server) mailLost(ctx context.Context, d store.Device) error {
	return s.mailOwner(ctx, d, func(p keycloak.User, users []keycloak.User) cell.Letter {
		name := ""
		if d.Report != nil {
			name = " " + d.Report.Name
		}
		by := fmt.Sprintf("Your computer%s was reported lost.", name)
		if d.Care.LostBy == d.Person {
			by = fmt.Sprintf("You reported your computer%s lost.", name)
		} else if i := slices.IndexFunc(users, func(u keycloak.User) bool { return u.Username == d.Care.LostBy }); i >= 0 {
			by = fmt.Sprintf("%s reported your computer%s lost.", cmp.Or(users[i].Name, d.Care.LostBy), name)
		}
		role := RoleOf(p.Groups)
		mail := "Give your mail programs a new password."
		if role != RoleAdmin {
			mail = "If you read mail in a mail program, it needs a new password. An admin makes one for you."
		}
		back, see := "If you have the computer, open Devices, click it and press It turned up. It unlocks within a minute of being on.", "Sign in and see your computers"
		if role == RoleNone && s.start() != nil {
			back, see = "If you have the computer, open its page and slide the lock back. It unlocks within a minute of being on.", "Sign in and see your computer"
		}
		return cell.Letter{Subject: "Your computer is reported lost, so you are signed out everywhere", Feels: cell.Worried, Say: []string{
			by + " It locks itself as soon as it is on and online.",
			"What to do now:\n- Sign in again on the devices you still have.\n- " + mail},
			More: []string{"You are signed out on your phone and other computers too, because nobody can tell which sign-in was on the lost one. Your account and your files on the cell are safe.", back},
			See:  see, Link: s.devicePage(p.Groups, d.ID), Domain: strings.TrimPrefix(s.APIHost, "api.")}
	})
}

// signOutEverywhere ends a person's sessions, mail passwords and
// assistants; the account itself stays as it is.
func (s *Server) signOutEverywhere(ctx context.Context, name string) error {
	unlock, err := s.lock(ctx, lockMail)
	if err != nil {
		return err
	}
	defer unlock()
	ctx, cancel := detached(ctx)
	defer cancel()
	if err := s.holdMail(ctx, name); err != nil {
		return err
	}
	_, err1 := s.Identity.EndSessions(ctx, name)
	_, err2 := s.Identity.SignOutAssistants(ctx, name)
	s.accessChanged(ctx, name)
	_, err3 := s.revokeMail(ctx, name, name+" is signed out")
	return errors.Join(err1, err2, err3)
}

func (s *Server) findDevice(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	return s.found(w, r, "")
}

func (s *Server) findMyDevice(w http.ResponseWriter, r *http.Request, c *Caller) error {
	return s.found(w, r, c.ID)
}

func (s *Server) found(w http.ResponseWriter, r *http.Request, personID string) error {
	return s.decideDevice(w, r, personID, "is back", func(d *store.Device) error {
		if d.Care.Erased != nil {
			return &Error{Status: http.StatusConflict, Code: "device-erased", Msg: "This computer is erased", Detail: "Everything on it is gone, the system too, so there is nothing left to unlock.",
				Next: []Step{{Text: "Install a system on it, then add it again."}, {Text: "Take it off the list.", Operation: "removeDevice"}}}
		}
		d.Care.Lost, d.Care.LostBy, d.Care.Erase, d.Care.EraseBy = nil, "", false, ""
		d.Care.Back = d.Care.Left != nil
		return nil
	})
}

// closeDevices locks the computers of a person whose account is closed, for
// a removal now or on its date (E-898): whoever has them in hand gets at
// what is on them no longer. It is safe to repeat, and names them.
func (s *Server) closeDevices(ctx context.Context, personID string) ([]string, error) {
	now := s.now().UTC()
	return s.eachDevice(ctx, personID, func(c *store.DeviceCare) bool {
		if c.Left != nil {
			return true
		}
		c.Left = &now
		return c.Erased == nil
	})
}

// openDevices unlocks them again: their person is back.
func (s *Server) openDevices(ctx context.Context, personID string) error {
	_, err := s.eachDevice(ctx, personID, func(c *store.DeviceCare) bool {
		c.Left, c.Back = nil, false
		return true
	})
	return err
}

// eachDevice changes every computer of a person and names those change is
// true for.
func (s *Server) eachDevice(ctx context.Context, personID string, change func(*store.DeviceCare) bool) ([]string, error) {
	if s.Devices == nil || personID == "" {
		return nil, nil
	}
	all, err := s.Devices.Devices(ctx, personID)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, d := range all {
		named := false
		if d, err = s.Devices.ChangeDevice(ctx, d.ID, personID, func(d *store.Device) error {
			named = change(&d.Care)
			return nil
		}); errors.Is(err, store.ErrNoDevice) {
			continue // removed meanwhile
		} else if err != nil {
			return nil, err
		}
		if named && d.Report != nil {
			names = append(names, d.Report.Name)
		} else if named {
			names = append(names, "a new computer")
		}
	}
	return names, nil
}

func (s *Server) decideDevice(w http.ResponseWriter, r *http.Request, personID, did string, change func(*store.Device) error) error {
	if s.Devices == nil {
		return errorf(http.StatusServiceUnavailable, "The cell's own database is missing | It keeps the company's computers. | Ask the Ops agent to check the installation.")
	}
	d, err := s.Devices.ChangeDevice(r.Context(), r.PathValue("id"), personID, change)
	if err != nil {
		return deviceError(err)
	}
	affects(r.Context(), "device/"+d.ID)
	actionDetail(r.Context(), deviceName(d)+" "+did)
	return s.answerDevice(w, r, d)
}

func (s *Server) answerDevice(w http.ResponseWriter, r *http.Request, d store.Device) error {
	_, set, err := s.deviceConfig(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, deviceView(d, set, s.now()))
	return nil
}

// eraseDevice deletes everything on a locked computer for good. It takes its
// name, so that nobody erases another one than they mean.
func (s *Server) eraseDevice(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		Name string `json:"name"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if err := byPerson(c); err != nil {
		return err
	}
	return s.decideDevice(w, r, "", "is to be erased", func(d *store.Device) error {
		switch {
		case d.Care.Lost == nil && (d.Care.Left == nil || d.Care.Back):
			return &Error{Status: http.StatusConflict, Code: "device-not-lost", Msg: "Only a locked computer can be erased", Detail: "Reporting it lost locks it first, which can be undone. Erasing cannot.",
				Next: []Step{{Text: "Report it lost.", Operation: "loseDevice"}}}
		case d.Report == nil || req.Name != d.Report.Name:
			return &Error{Status: http.StatusBadRequest, Code: "other-device", Msg: "That is not this computer's name", Detail: "Its name says that you mean this one and no other."}
		}
		d.Care.Erase, d.Care.EraseBy = true, c.Username
		return nil
	})
}

// allowDevice lets a computer into the company's apps although it is not
// safe, or takes that back.
func (s *Server) allowDevice(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		Allowed *bool `json:"allowed"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if req.Allowed == nil {
		return errorf(http.StatusBadRequest, "Nobody said whether to let it in | allowed is true or false. | Send it again with one of the two.")
	}
	if err := byPerson(c); err != nil {
		return err
	}
	did := map[bool]string{true: "may use company apps although it is not safe", false: "follows the rule for company apps again"}[*req.Allowed]
	return s.decideDevice(w, r, "", did, func(d *store.Device) error {
		d.Care.Allowed = ""
		// Its time starts anew when the exception ends.
		d.Care.Due, d.Care.Told = nil, 0
		if *req.Allowed {
			d.Care.Allowed = c.Username
		} else {
			_, set, err := s.deviceConfig(r.Context())
			if err != nil {
				return err
			}
			judge(&d.Care, deviceIssues(d.Report, s.now()), set, s.now().UTC())
		}
		return nil
	})
}

// deviceInstallScript is what the line for the terminal runs. It holds
// nothing secret.
func (s *Server) deviceInstallScript(w http.ResponseWriter, _ *http.Request, _ *Caller) error {
	w.Header().Set("Content-Type", "text/x-shellscript")
	w.Header().Set("Cache-Control", "no-store")
	_, err := io.WriteString(w, `#!/usr/bin/env bash
# Adds this computer to your company (E-830). Read it first if you like: it
# asks for your password because it installs a program.
set -euo pipefail
# Read as a whole before running: a download cut short runs nothing.
{
f=$(mktemp)
trap 'rm -f "$f"' EXIT
cat >"$f" <<'CELL_DEVICE_SCRIPT'
set -euo pipefail
`+strings.ReplaceAll(deviceScript, "CELL_DEVICE_HOST", s.APIHost)+`CELL_DEVICE_SCRIPT
`+asRoot("CELL_DEVICE_CODE")+`
}
`)
	return err
}

// binary is the program for a system ("linux-amd64"); none where the
// platform brings none.
func (s *Server) binary(system string) (deviceBinary, bool) {
	if s.DeviceDir == "" || !slices.Contains([]string{"linux-amd64", "linux-arm64"}, system) {
		return deviceBinary{}, false
	}
	s.devices.files.Lock()
	defer s.devices.files.Unlock()
	if b, ok := s.devices.programs[system]; ok {
		return b, true
	}
	body, err := os.ReadFile(filepath.Join(s.DeviceDir, system))
	if err != nil {
		s.log().Error("the program for computers", "error", err)
		return deviceBinary{}, false
	}
	b := deviceBinary{body, hashOf(string(body))}
	if s.devices.programs == nil {
		s.devices.programs = map[string]deviceBinary{}
	}
	s.devices.programs[system] = b
	return b, true
}

func (s *Server) deviceProgram(system string) string {
	b, _ := s.binary(system)
	return b.sum
}

func (s *Server) deviceProgramFile(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	b, ok := s.binary(r.PathValue("os") + "-" + r.PathValue("arch"))
	if !ok {
		return errorf(http.StatusNotFound, "This kind of computer cannot join yet | Ubuntu, Debian, Fedora and their relatives can, on Intel, AMD and ARM. | Take one of those.")
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	_, err := w.Write(b.body)
	return err
}

// devicePackage is the program as the package a computer installs with a
// click, made for the person whose code it holds. An address that no longer
// works leads back to the page that gives a new one.
func (s *Server) devicePackage(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	kind, arch, code := r.PathValue("kind"), r.PathValue("arch"), r.URL.Query().Get("code")
	b, ok := s.binary("linux-" + arch)
	if !ok || kind != "deb" && kind != "rpm" {
		return errorf(http.StatusNotFound, "This kind of computer cannot join yet | Ubuntu, Debian, Fedora and their relatives can, on Intel, AMD and ARM. | Take one of those.")
	}
	on, _, err := s.deviceConfig(r.Context())
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	if err = s.Devices.CheckDeviceCode(r.Context(), hashOf(code)); !on || errors.Is(err, store.ErrNoDeviceCode) {
		http.Redirect(w, r, s.devicePage(nil, ""), http.StatusSeeOther)
		return nil
	}
	if err != nil {
		return err
	}
	var out bytes.Buffer
	c := device.Config{Host: s.APIHost, Code: code}
	if kind == "deb" {
		err = pack.Deb(&out, b.body, arch, c, s.now())
	} else {
		err = pack.RPM(&out, b.body, arch, c, s.now())
	}
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", map[string]string{"deb": "application/vnd.debian.binary-package", "rpm": "application/x-rpm"}[kind])
	w.Header().Set("Content-Disposition", `attachment; filename="company-computer.`+kind+`"`)
	_, err = w.Write(out.Bytes())
	return err
}

// The two calls of the program. The code, then the key it got, says who
// asks. A no is no error status: a computer repeats itself, also one that
// somebody removed, and the cell bans an address that collects 403s, which
// would be the whole office.

func readDeviceCall(r *http.Request, v any) error {
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(v); err != nil {
		return errorf(http.StatusBadRequest, "This computer's report cannot be read | It is not in the form a cell expects. | Nothing to do: it tries again by itself. | raw: %v", err)
	}
	return nil
}

func (s *Server) joinDevice(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var req device.Join
	if err := readDeviceCall(r, &req); err != nil {
		return err
	}
	on, _, err := s.deviceConfig(r.Context())
	if err != nil {
		return err
	}
	host := plain(req.Host)
	if !on || host == "" {
		writeJSON(w, http.StatusOK, map[string]string{})
		return nil
	}
	key := rand.Text()
	_, err = s.Devices.JoinDevice(r.Context(), hashOf(req.Code), strings.ToLower(rand.Text()), host, hashOf(key))
	if errors.Is(err, store.ErrNoDeviceCode) {
		writeJSON(w, http.StatusOK, map[string]string{})
		return nil
	}
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]string{"key": key})
	return nil
}

// reportDevice takes what a computer says about itself and answers what it
// should be. Switched off, nothing is kept.
func (s *Server) reportDevice(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ctx, key := r.Context(), hashOf(r.Header.Get("Device-Key"))
	on, set, err := s.deviceConfig(ctx)
	if err != nil {
		return err
	}
	if !on {
		writeJSON(w, http.StatusOK, device.Wants{Off: true})
		return nil
	}
	var report *device.Report
	if r.URL.Query().Get("check") == "" {
		report = &device.Report{}
		if err := readDeviceCall(r, report); err != nil {
			return err
		}
		tidy(report)
	}
	d, err := s.Devices.SeenDevice(ctx, key, report)
	if errors.Is(err, store.ErrNoDevice) {
		writeJSON(w, http.StatusOK, device.Wants{Off: true})
		return nil
	}
	if err != nil {
		return err
	}
	if report == nil {
		writeJSON(w, http.StatusOK, device.Wants{})
		return nil
	}
	if d.Care.Back && !report.Done.Locked && report.Done.Failed["lock"] == "" {
		// It heard that it is back and is open; its next person adds it anew.
		if _, err := s.Devices.RemoveDevice(ctx, d.ID, ""); err != nil && !errors.Is(err, store.ErrNoDevice) {
			return err
		}
		writeJSON(w, http.StatusOK, device.Wants{Off: true})
		return nil
	}
	now, issues, tell := s.now().UTC(), deviceIssues(report, s.now()), 0
	begins := report.Done.Erasing && d.Care.Erase && d.Care.Erased == nil
	next := d.Care
	judge(&next, issues, set, now)
	if begins || !sameCare(next, d.Care) {
		if d, err = s.Devices.ChangeDevice(ctx, d.ID, "", func(d *store.Device) error {
			tell = judge(&d.Care, issues, set, now)
			if begins && d.Care.Erase {
				d.Care.Erased = &now
			}
			return nil
		}); err != nil {
			return err
		}
	}
	wifi, id, err := s.deviceWiFi(ctx, set)
	if err != nil {
		return err
	}
	if wifi != nil && d.Care.WiFi != id && d.Care.Lost == nil && s.hasPerson(ctx, d) {
		if d, err = s.Devices.ChangeDevice(ctx, d.ID, "", func(d *store.Device) error {
			if d.Care.Lost == nil {
				d.Care.WiFi = id
			}
			return nil
		}); err != nil {
			return err
		}
	}
	wants, err := s.deviceWants(ctx, d, set, r.Header.Get("Device-System"))
	if err != nil {
		return err
	}
	if d.Care.WiFi == id {
		wants.WiFi = wifi
	}
	writeJSON(w, http.StatusOK, wants)
	if tell != 0 && d.Care.Lost == nil {
		if err := s.mailDevice(ctx, d, issues, now); err != nil {
			s.log().Error("the mail about a computer", "person", d.Person, "error", err)
		}
	}
	return nil
}

// mailDevice tells a computer's person what its screen tells them too.
func (s *Server) mailDevice(ctx context.Context, d store.Device, issues []DeviceIssue, now time.Time) error {
	return s.mailOwner(ctx, d, func(p keycloak.User, _ []keycloak.User) cell.Letter {
		_, l := deviceNews(d, issues, s.devicePage(p.Groups, d.ID))
		return l
	})
}

// mailOwner writes to a computer's person, when the cell can send mail and
// knows where to. A mail without a subject stays unsent.
func (s *Server) mailOwner(ctx context.Context, d store.Device, write func(p keycloak.User, users []keycloak.User) cell.Letter) error {
	r, err := s.adminReach(ctx)
	if err != nil || r.mail == nil {
		return err
	}
	p := activePerson(r.users, d.PersonID)
	if p == nil || p.Email == "" {
		return nil
	}
	l := write(*p, r.users)
	if l.Subject == "" {
		return nil
	}
	l.Say = append([]string{hello(*p)}, l.Say...)
	return s.post(ctx, *r.mail, []cell.Reader{reader(*p)}, l)
}

// tidy makes a report safe to keep and show: whoever holds the computer
// writes it, people and agents read it.
func tidy(r *device.Report) {
	for _, t := range []*string{&r.Name, &r.Vendor, &r.Model, &r.Serial, &r.OS, &r.Version} {
		*t = plain(*t)
	}
	r.Name, r.OS = cmp.Or(r.Name, "Computer"), cmp.Or(r.OS, "Unknown system")
	r.Size, r.Free = max(r.Size, 0), max(r.Free, 0)
	if r.Updated != nil {
		t := r.Updated.UTC()
		r.Updated = &t
	}
	for _, m := range []map[string]string{r.Done.Apps, r.Done.Failed} {
		for k, v := range m {
			if len(m) > 200 || plain(k) != k {
				delete(m, k)
				continue
			}
			m[k] = plain(v)
		}
	}
}

// findDeviceApps looks in the store computers install from.
func (s *Server) findDeviceApps(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	// The words go to the store: from a task that read what only its person
	// reads, only theirs do (E-862).
	if task := taskOf(r.Context()); q != "" && task.Name != "" {
		if private, err := s.readPrivately(r.Context(), task.Name); err != nil {
			return err
		} else if private {
			if ok, err := s.cameUp(r.Context(), q); err != nil {
				return err
			} else if !ok {
				return notNamed("the app store for these words")
			}
		}
	}
	found, err := s.searchStore(r.Context(), q)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"apps": found})
	return nil
}
