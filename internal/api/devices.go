package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/device"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// Devices keeps people's computers (E-623).
type Devices interface {
	AddDeviceCode(ctx context.Context, code, personID, person string, until time.Time) error
	CheckDeviceCode(ctx context.Context, code string) error
	JoinDevice(ctx context.Context, code, id, host, key string) (store.Device, error)
	SeenDevice(ctx context.Context, key string, report *device.Report) (store.Device, error)
	Devices(ctx context.Context, personID string) ([]store.Device, error)
	ChangeDevice(ctx context.Context, id, personID string, change func(*store.Device) error) (store.Device, error)
	RemoveDevice(ctx context.Context, id, personID string) (store.Device, error)
}

const (
	// deviceCodeLasts is how long a code waits for its computer.
	deviceCodeLasts = time.Hour
	// deviceQuiet is how long a computer may stay silent: a holiday, not a
	// lost laptop.
	deviceQuiet = 14 * 24 * time.Hour
	// deviceUpdates is how old the last system update may be. The systems
	// bring theirs every month.
	deviceUpdates = 45 * 24 * time.Hour
)

// deviceFacts is what a computer reports, in words. The Devices page and the
// guide show it as it is, so it changes together with device.Report.
var deviceFacts = []DeviceFact{
	{"The computer's name, maker, model and serial number", "to tell which one it is"},
	{"The system and its version", "to know what runs on it"},
	{"Whether the disk is encrypted", "so a lost computer gives nothing away"},
	{"When the system was last updated, and whether a restart waits", "so known holes are closed"},
	{"How much room the disk has left", "so updates still fit"},
	{"Whether the company's own apps and settings are in place", "so you see what still comes"},
}

// deviceActs is what the company can do on a computer, in words and shown
// as they are; it changes together with device.Wants.
var deviceActs = []DeviceFact{
	{"Install the company's apps and the system's updates", "so everything is there and safe without anyone's work"},
	{"Lock the screen after a while and know the office Wi-Fi", "so nobody has to set that up"},
	{"Keep company apps closed on it while it is not safe", "after fair warning; everything else on it works on"},
	{"Lock it when it is reported lost or its person leaves, and erase it if it does not come back", "so nobody gets at what is on it"},
}

// deviceRemove takes the program off a computer; the software app does the
// same with a click.
const deviceRemove = "sudo apt remove cell-device || sudo dnf remove cell-device"

// DevicePackage is the program for one kind of computer.
type DevicePackage struct {
	// Kind is deb or rpm, Arch amd64 or arm64.
	Kind string `json:"kind"`
	Arch string `json:"arch"`
	URL  string `json:"url"`
}

// DeviceFact is one thing a computer reports and what it is for.
type DeviceFact struct {
	What string `json:"what" said:"platform"`
	Why  string `json:"why" said:"platform"`
}

// DeviceIssue is something to do on a computer.
type DeviceIssue struct {
	// Key is encryption, updates, restart or room.
	Key string `json:"key"`
	Say string `json:"say" said:"platform"`
	Do  string `json:"do" said:"platform"`
}

// DeviceView is a computer as the API answers it.
type DeviceView struct {
	ID     string `json:"id"`
	Person string `json:"person"`
	// State is erased, lost, left (its person's account is closed, so it is
	// locked until the company has it back), closed (company apps are closed on it),
	// attention (Issues says what to do), unknown (it could not tell
	// everything), quiet (not seen for deviceQuiet), waiting (joined, no
	// report yet) or good.
	State  string        `json:"state"`
	Issues []DeviceIssue `json:"issues"`
	Joined time.Time     `json:"joined"`
	Seen   time.Time     `json:"seen"`
	// Lost is since when it is reported lost, Locked whether it is locked
	// already: it hears of it the next time it is on.
	Lost    *time.Time `json:"lost,omitempty"`
	LostBy  string     `json:"lostBy,omitempty"`
	Locked  bool       `json:"locked,omitempty"`
	Left    *time.Time `json:"left,omitempty"`
	Back    bool       `json:"back,omitempty"`
	Erasing bool       `json:"erasing,omitempty"`
	Erased  *time.Time `json:"erased,omitempty"`
	// Closes is when company apps close on it unless its issues are solved.
	Closes  *time.Time `json:"closes,omitempty"`
	Allowed string     `json:"allowedBy,omitempty"`
	// Apps are the company's apps it should have.
	Apps []DeviceAppView `json:"apps"`
	// Failed says in words what of the settings it could not do.
	Failed []string `json:"failed"`

	Name      string     `json:"name,omitempty"`
	Vendor    string     `json:"vendor,omitempty"`
	Model     string     `json:"model,omitempty"`
	Serial    string     `json:"serial,omitempty"`
	OS        string     `json:"os,omitempty"`
	Version   string     `json:"version,omitempty"`
	Encrypted *bool      `json:"encrypted,omitempty"`
	Updated   *time.Time `json:"updated,omitempty"`
	Restart   *bool      `json:"restart,omitempty"`
	Size      int64      `json:"size,omitempty"`
	Free      int64      `json:"free,omitempty"`
}

// DeviceAppView is one of the company's apps on a computer.
type DeviceAppView struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// State is there, coming or failed; Raw is then why, in the
	// installer's words.
	State string `json:"state"`
	Raw   string `json:"raw,omitempty"`
}

// deviceFailed are the settings in words, for one a computer could not do.
var deviceFailed = map[string]string{
	"updates": "install the system's updates",
	"screen":  "lock the screen by itself",
	"wifi":    "take over the company's Wi-Fi",
	"shut":    "keep company apps closed",
	"lock":    "lock itself",
	"program": "update the company program on it",
}

func deviceView(d store.Device, set DeviceSettings, now time.Time) DeviceView {
	v := DeviceView{ID: d.ID, Person: d.Person, Issues: deviceIssues(d.Report, now), Joined: d.Joined, Seen: d.Seen, Lost: d.Care.Lost, LostBy: d.Care.LostBy, Left: d.Care.Left, Back: d.Care.Back,
		Erasing: d.Care.Erase && d.Care.Erased == nil, Erased: d.Care.Erased, Allowed: d.Care.Allowed, Apps: []DeviceAppView{}, Failed: []string{}}
	if at := closesAt(d.Care); set.KeepOut && d.Care.Lost == nil && d.Care.Left == nil && !at.IsZero() {
		v.Closes = &at
	}
	r := d.Report
	if r != nil {
		v.Name, v.Vendor, v.Model, v.Serial, v.OS, v.Version = r.Name, r.Vendor, r.Model, r.Serial, r.OS, r.Version
		v.Encrypted, v.Updated, v.Restart, v.Size, v.Free = r.Encrypted, r.Updated, r.Restart, r.Size, r.Free
		v.Locked = r.Done.Locked
		for _, a := range set.Apps {
			why, ok := r.Done.Apps[a.ID]
			if !ok {
				continue
			}
			x := DeviceAppView{ID: a.ID, Name: a.Name, State: "there"}
			if why == device.Coming {
				x.State = "coming"
			} else if why != "" {
				x.State, x.Raw = "failed", why
			}
			v.Apps = append(v.Apps, x)
		}
		for _, k := range slices.Sorted(maps.Keys(r.Done.Failed)) {
			if say := deviceFailed[k]; say != "" {
				v.Failed = append(v.Failed, say)
			}
		}
	}
	switch {
	case d.Care.Erased != nil:
		v.State, v.Issues = "erased", []DeviceIssue{}
	case d.Care.Lost != nil:
		v.State = "lost"
	case d.Care.Left != nil:
		// What is wrong with it is the next person's, once it is back.
		v.State, v.Issues = "left", []DeviceIssue{}
	case set.KeepOut && isShut(d.Care, now):
		v.State = "closed"
	case now.Sub(d.Seen) > deviceQuiet:
		v.State = "quiet"
	case r == nil:
		v.State = "waiting"
	case len(v.Issues) > 0:
		v.State = "attention"
	case r.Encrypted == nil || r.Updated == nil:
		v.State = "unknown"
	default:
		v.State = "good"
	}
	return v
}

func (s *Server) answerDevices(w http.ResponseWriter, r *http.Request, personID string) error {
	on, set, err := s.deviceConfig(r.Context())
	if err != nil {
		return err
	}
	all, err := s.Devices.Devices(r.Context(), personID)
	if err != nil {
		return err
	}
	views, now := make([]DeviceView, 0, len(all)), s.now()
	for _, d := range all {
		views = append(views, deviceView(d, set, now))
	}
	writeJSON(w, http.StatusOK, map[string]any{"enabled": on, "devices": views, "reports": deviceFacts, "acts": deviceActs, "settings": set, "removeCommand": deviceRemove})
	return nil
}

func (s *Server) listDevices(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	return s.answerDevices(w, r, "")
}

func (s *Server) listMyDevices(w http.ResponseWriter, r *http.Request, c *Caller) error {
	return s.answerDevices(w, r, c.ID)
}

// switchDevices lets computers join and report, or stops both. Off keeps
// the list, so on again finds it as it was.
func (s *Server) switchDevices(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if err := byPerson(c); err != nil {
		return err
	}
	if req.Enabled == nil {
		return errorf(http.StatusBadRequest, "enabled must be true or false")
	}
	if err := s.patchConfig(r.Context(), cell.Devices, map[string]string{cell.DevicesKey: strconv.FormatBool(*req.Enabled)}); err != nil {
		return err
	}
	affects(r.Context(), "devices")
	actionDetail(r.Context(), "devices: "+map[bool]string{true: "on", false: "off"}[*req.Enabled])
	return s.answerDevices(w, r, "")
}

// createDeviceCode gives the caller the program for one computer of theirs.
// The code in it works once and for an hour, so it may stand in an address
// and on a command line, unlike a machine's join key (E-64).
func (s *Server) createDeviceCode(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if c.Via == ViaApp || c.Support != "" {
		return errorf(http.StatusForbidden, "Everyone adds their own computer | So it is sure whose it is. | Open Settings in the console on that computer.")
	}
	on, _, err := s.deviceConfig(r.Context())
	if err != nil {
		return err
	}
	if !on {
		return deviceOff
	}
	code, until := randomToken(20), s.now().UTC().Add(deviceCodeLasts)
	if err := s.Devices.AddDeviceCode(r.Context(), hashOf(code), c.ID, c.Username, until); err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	packages := []DevicePackage{}
	for _, p := range []DevicePackage{{Kind: "deb", Arch: "amd64"}, {Kind: "rpm", Arch: "amd64"}, {Kind: "deb", Arch: "arm64"}, {Kind: "rpm", Arch: "arm64"}} {
		p.URL = fmt.Sprintf("https://%s/v0/devices/packages/%s/%s?code=%s", s.APIHost, p.Kind, p.Arch, code)
		packages = append(packages, p)
	}
	writeJSON(w, http.StatusOK, map[string]any{"packages": packages, "command": fmt.Sprintf("curl -fsSL https://%s/v0/devices/install.sh | CELL_DEVICE_CODE=%s bash", s.APIHost, code), "expiresAt": until})
	return nil
}

func (s *Server) removeMyDevice(w http.ResponseWriter, r *http.Request, c *Caller) error {
	return s.dropDevice(w, r, c.ID)
}

func (s *Server) removeDevice(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	return s.dropDevice(w, r, "")
}

func (s *Server) dropDevice(w http.ResponseWriter, r *http.Request, personID string) error {
	if s.Devices == nil {
		return errorf(http.StatusServiceUnavailable, "The cell's own database is missing | It keeps what agents and people note down. | Ask the Ops agent to check the installation.")
	}
	// A locked one stays: off the list, nobody could unlock or erase it. One
	// that came back may go at once: whoever installs it anew never hears of it.
	d, err := s.Devices.ChangeDevice(r.Context(), r.PathValue("id"), personID, func(d *store.Device) error {
		if d.Care.Lost != nil && d.Care.Erased == nil {
			return &Error{Status: http.StatusConflict, Code: "device-lost", Msg: "This computer is reported lost, so it stays on the list",
				Detail: "Off the list, nobody could unlock or erase it any more.",
				Next:   []Step{{Text: "If it turned up, say so; then remove it.", Operation: "findDevice"}, {Text: "If it will not come back, erase it; then remove it.", Operation: "eraseDevice"}}}
		}
		if d.Care.Left != nil && !d.Care.Back && d.Care.Erased == nil {
			return &Error{Status: http.StatusConflict, Code: "device-left", Msg: "This computer is still locked, so it stays on the list",
				Detail: d.Person + " left, and nobody said yet that the computer is back. Off the list, nobody could unlock or erase it any more.",
				Next:   []Step{{Text: "If you have it back, say so: it unlocks and leaves the list by itself.", Operation: "findDevice"}, {Text: "If it will not come back, erase it; then remove it.", Operation: "eraseDevice"}}}
		}
		return nil
	})
	if err == nil {
		d, err = s.Devices.RemoveDevice(r.Context(), d.ID, personID)
	}
	if err != nil {
		return deviceError(err)
	}
	affects(r.Context(), "device/"+d.ID)
	actionDetail(r.Context(), "removed "+deviceName(d))
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// plain is a device's text as one short line: people and agents read it,
// and whoever holds the computer writes it.
func plain(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || !unicode.IsPrint(r) {
			return ' '
		}
		return r
	}, s)
	runes := []rune(strings.Join(strings.Fields(s), " "))
	return string(runes[:min(len(runes), 100)])
}

func hashOf(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
