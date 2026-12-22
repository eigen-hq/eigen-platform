package api

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// Devices keeps people's computers (E-623).
type Devices interface {
	AddDeviceCode(ctx context.Context, code, personID, person string, until time.Time) error
	CheckDeviceCode(ctx context.Context, code string) error
	JoinDevice(ctx context.Context, code, id, host, key string) (store.Device, error)
	SeenDevice(ctx context.Context, key string, report *store.DeviceReport) (store.Device, error)
	Devices(ctx context.Context, personID string) ([]store.Device, error)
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
	// deviceEvery is the seconds between two reports. Fixed on the computer
	// like the question, and short, so that joining and fixing something
	// show on the page while the person still looks at it.
	deviceEvery = 60
)

// deviceFacts is what a computer reports, in words. The Devices page and the
// guide show it as it is, so it changes together with deviceQueries.
var deviceFacts = []DeviceFact{
	{"The computer's name, maker, model and serial number", "to tell which one it is"},
	{"The system and its version", "to know what runs on it"},
	{"Whether the disk is encrypted", "so a lost computer gives nothing away"},
	{"When the system was last updated, and whether a restart waits", "so known holes are closed"},
	{"How much room the disk has left", "so updates still fit"},
}

// deviceTables are the tables deviceQueries reads. The computer opens no
// others.
const deviceTables = "system_info,os_version,mounts,disk_encryption,file,rpm_packages,kernel_info"

// deviceQueries is the one question a computer answers, per system: a row
// with the columns readDevice knows, and no others. It is written onto the
// computer as it joins; the cell cannot ask another one later (E-623).
var deviceQueries = map[string]string{
	"linux": `SELECT s.computer_name AS name, s.hardware_vendor AS vendor, s.hardware_model AS model, s.hardware_serial AS serial,
 o.name AS os, o.version AS version,
 (SELECT max(d.encrypted) FROM mounts m JOIN disk_encryption d ON d.name = m.device_alias WHERE m.path = '/') AS encrypted,
 (SELECT CAST(blocks * blocks_size AS TEXT) FROM mounts WHERE path = '/') AS size,
 (SELECT CAST(blocks_available * blocks_size AS TEXT) FROM mounts WHERE path = '/') AS free,
 max(coalesce((SELECT max(mtime) FROM file WHERE path LIKE '/var/lib/dpkg/info/linux-image-%.list' OR path LIKE '/var/lib/dpkg/info/libc6%.list'
   OR path = '/var/lib/dpkg/info/systemd.list' OR path = '/var/lib/apt/periodic/upgrade-stamp'), 0),
  coalesce((SELECT max(install_time) FROM rpm_packages WHERE name IN ('kernel-core', 'glibc', 'systemd', 'openssl-libs')), 0)) AS updated,
 (SELECT count(*) FROM file WHERE path = '/var/run/reboot-required') + (SELECT count(*) FROM kernel_info i,
   (SELECT version || '-' || release || '.' || arch AS newest, max(install_time) FROM rpm_packages WHERE name = 'kernel-core') WHERE newest <> i.version) AS restart
 FROM system_info s, os_version o`,
}

//go:embed device-join.sh
var deviceScript string

// DeviceFact is one thing a computer reports and what it is for.
type DeviceFact struct {
	What string `json:"what"`
	Why  string `json:"why"`
}

// DeviceIssue is something to do on a computer.
type DeviceIssue struct {
	// Key is encryption, updates, restart or room.
	Key string `json:"key"`
	Say string `json:"say"`
	Do  string `json:"do"`
}

// DeviceView is a computer as the API answers it.
type DeviceView struct {
	ID     string `json:"id"`
	Person string `json:"person"`
	// State is good, attention (Issues says what to do), unknown (it could
	// not tell everything), quiet (not seen for deviceQuiet) or waiting
	// (joined, no report yet).
	State  string        `json:"state"`
	Issues []DeviceIssue `json:"issues"`
	Joined time.Time     `json:"joined"`
	Seen   time.Time     `json:"seen"`
	*store.DeviceReport
}

func deviceView(d store.Device, now time.Time) DeviceView {
	v := DeviceView{ID: d.ID, Person: d.Person, Issues: []DeviceIssue{}, Joined: d.Joined, Seen: d.Seen, DeviceReport: d.Report}
	r := d.Report
	if r == nil {
		v.State = "waiting"
		if now.Sub(d.Seen) > deviceQuiet {
			v.State = "quiet"
		}
		return v
	}
	add := func(key, say, do string) { v.Issues = append(v.Issues, DeviceIssue{key, say, do}) }
	if r.Encrypted != nil && !*r.Encrypted {
		add("encryption", "The disk is not encrypted", "Linux encrypts the disk only while it is installed: save the files, then install it again with encryption switched on.")
	}
	old := r.Updated != nil && now.Sub(*r.Updated) > deviceUpdates
	if old {
		add("updates", "No system update since "+r.Updated.Format("2 January 2006"), "Open the system's updates and install what is there.")
	}
	if r.Restart != nil && *r.Restart {
		add("restart", "An update waits for a restart", "Restart the computer.")
	}
	if r.Size > 0 && r.Free*10 < r.Size {
		add("room", "The disk is almost full", "Delete or move large files until a tenth of the disk is free.")
	}
	switch {
	case now.Sub(d.Seen) > deviceQuiet:
		v.State = "quiet"
	case len(v.Issues) > 0:
		v.State = "attention"
	case r.Encrypted == nil || r.Updated == nil:
		v.State = "unknown"
	default:
		v.State = "good"
	}
	return v
}

// devicesOn is the admin's switch; off until someone sets it.
func (s *Server) devicesOn(ctx context.Context) (bool, error) {
	if s.Devices == nil {
		return false, errorf(http.StatusServiceUnavailable, "The cell's own database is missing | It keeps what agents and people note down. | Ask the Ops agent to check the installation.")
	}
	cm, err := s.systemConfig(ctx, cell.Devices)
	return cm != nil && cm.Data[cell.DevicesKey] == "true", err
}

func (s *Server) answerDevices(w http.ResponseWriter, r *http.Request, personID string) error {
	on, err := s.devicesOn(r.Context())
	if err != nil {
		return err
	}
	all, err := s.Devices.Devices(r.Context(), personID)
	if err != nil {
		return err
	}
	views, now := make([]DeviceView, 0, len(all)), s.now()
	for _, d := range all {
		views = append(views, deviceView(d, now))
	}
	writeJSON(w, http.StatusOK, map[string]any{"enabled": on, "devices": views, "reports": deviceFacts, "removeCommand": s.deviceCommand("") + " remove"})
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

// createDeviceCode gives the caller the line that joins one computer as
// theirs. The code in it works once and for an hour, so it may stand on the
// command line, unlike a machine's join key (E-64).
func (s *Server) createDeviceCode(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if c.Via == ViaApp || c.Support != "" {
		return errorf(http.StatusForbidden, "Everyone adds their own computer | So it is sure whose it is. | Open Your account on that computer.")
	}
	on, err := s.devicesOn(r.Context())
	if err != nil {
		return err
	}
	if !on {
		return errorf(http.StatusConflict, "Computers are switched off for this cell | So none can be added. | An admin switches them on under Team, Computers.")
	}
	code, until := randomToken(20), s.now().UTC().Add(deviceCodeLasts)
	if err := s.Devices.AddDeviceCode(r.Context(), hashOf(code), c.ID, c.Username, until); err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"command": s.deviceCommand("CELL_DEVICE_CODE=" + code + " "), "expiresAt": until})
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
	d, err := s.Devices.RemoveDevice(r.Context(), r.PathValue("id"), personID)
	if errors.Is(err, store.ErrNoDevice) {
		return errorf(http.StatusNotFound, "This computer is not there any more | It was removed already. | See what is there under Team, Computers.")
	}
	if err != nil {
		return err
	}
	name := "a computer that never reported"
	if d.Report != nil {
		name = d.Report.Name
	}
	affects(r.Context(), "device/"+d.ID)
	actionDetail(r.Context(), fmt.Sprintf("removed %s of %s", name, d.Person))
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// deviceCommand is the line a person runs on their computer.
func (s *Server) deviceCommand(env string) string {
	if env == "" {
		return fmt.Sprintf("curl -fsSL https://%s/v0/devices/join.sh | bash -s", s.APIHost)
	}
	return fmt.Sprintf("curl -fsSL https://%s/v0/devices/join.sh | %sbash", s.APIHost, env)
}

// deviceJoinScript is what that line runs. It holds nothing secret.
func (s *Server) deviceJoinScript(w http.ResponseWriter, _ *http.Request, _ *Caller) error {
	w.Header().Set("Content-Type", "text/x-shellscript")
	w.Header().Set("Cache-Control", "no-store")
	_, err := io.WriteString(w, `#!/usr/bin/env bash
# Joins this computer to your company's cell (E-623); with "remove" it takes
# it off again. Read it first if you like: it asks for your password because
# it installs a system service.
set -euo pipefail
# Read as a whole before running: a download cut short runs nothing.
{
f=$(mktemp)
trap 'rm -f "$f"' EXIT
cat >"$f" <<'CELL_DEVICE_SCRIPT'
set -euo pipefail
`+strings.NewReplacer("CELL_DEVICE_HOST", s.APIHost, "CELL_DEVICE_TABLES", deviceTables, "CELL_DEVICE_CONFIG", deviceConfig()).Replace(deviceScript)+`CELL_DEVICE_SCRIPT
`+asRoot("CELL_DEVICE_CODE")+`
}
`)
	return err
}

// deviceConfig is osquery's configuration: the question, fixed.
func deviceConfig() string {
	schedule := map[string]any{}
	for system, query := range deviceQueries {
		schedule[system] = map[string]any{"query": query, "platform": system, "interval": deviceEvery, "snapshot": true}
	}
	conf, _ := json.Marshal(map[string]any{"schedule": schedule}) // strings and numbers only
	return string(conf)
}

// The two calls below are osquery's remote API: its enrollment and its log.
// The code, then the key it got, says who asks. Its third call, for the
// configuration, is left out on purpose.

func readDeviceCall(r *http.Request, v any) error {
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(v); err != nil {
		return errorf(http.StatusBadRequest, "the call does not read: %v", err)
	}
	return nil
}

// enrollDevice trades a code for the computer's key. A call that names no
// computer only checks the code.
func (s *Server) enrollDevice(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	// host_details (the system's and the computer's name) come too; the
	// cell keeps none of them.
	var req struct {
		Secret string `json:"enroll_secret"`
		Host   string `json:"host_identifier"`
	}
	if err := readDeviceCall(r, &req); err != nil {
		return err
	}
	on, err := s.devicesOn(r.Context())
	if err != nil {
		return err
	}
	if !on {
		return errorf(http.StatusConflict, "Computers are switched off for this cell | So none can be added. | An admin switches them on under Team, Computers.")
	}
	code, host := hashOf(strings.TrimSpace(req.Secret)), strings.ToLower(plain(req.Host))
	answer := map[string]any{}
	if host == "" {
		err = s.Devices.CheckDeviceCode(r.Context(), code)
	} else {
		key := rand.Text()
		answer["node_key"] = key
		_, err = s.Devices.JoinDevice(r.Context(), code, strings.ToLower(rand.Text()), host, hashOf(key))
	}
	if errors.Is(err, store.ErrNoDeviceCode) && host != "" {
		// osquery's own no. It keeps asking, also on a computer somebody
		// removed, and repeated 403s would get its whole office banned.
		writeJSON(w, http.StatusOK, map[string]any{"node_invalid": true})
		return nil
	}
	if errors.Is(err, store.ErrNoDeviceCode) {
		return errorf(http.StatusForbidden, "This code does not work any more | It was used, or it ran out. | Ask for a new one.")
	}
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, answer)
	return nil
}

// reportDevice takes what a computer says about itself. Off, it is thrown
// away.
func (s *Server) reportDevice(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var req struct {
		Key  string `json:"node_key"`
		Type string `json:"log_type"`
		Data []struct {
			Name     string              `json:"name"`
			At       int64               `json:"unixTime"`
			Snapshot []map[string]string `json:"snapshot"`
		} `json:"data"`
	}
	if err := readDeviceCall(r, &req); err != nil {
		return err
	}
	on, err := s.devicesOn(r.Context())
	if err != nil {
		return err
	}
	if on {
		var report *store.DeviceReport
		var at int64
		for _, d := range req.Data {
			if _, asked := deviceQueries[d.Name]; asked && len(d.Snapshot) == 1 && d.At >= at {
				report, at = readDevice(d.Snapshot[0]), d.At
			}
		}
		_, err := s.Devices.SeenDevice(r.Context(), hashOf(req.Key), report)
		if errors.Is(err, store.ErrNoDevice) {
			writeJSON(w, http.StatusOK, map[string]any{"node_invalid": true})
			return nil
		}
		if err != nil {
			return err
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{})
	return nil
}

// readDevice keeps the columns the page shows and drops everything else. A
// value that does not read is one the computer could not tell.
func readDevice(row map[string]string) *store.DeviceReport {
	number := func(col string) int64 {
		n, err := strconv.ParseInt(row[col], 10, 64)
		if err != nil || n < 0 {
			return 0
		}
		return n
	}
	flag := func(col string) *bool {
		if row[col] != "0" && row[col] != "1" {
			return nil
		}
		b := row[col] == "1"
		return &b
	}
	r := &store.DeviceReport{
		Name: cmp.Or(plain(row["name"]), "Computer"), Vendor: plain(row["vendor"]), Model: plain(row["model"]), Serial: plain(row["serial"]),
		OS: cmp.Or(plain(row["os"]), "Unknown system"), Version: plain(row["version"]),
		Encrypted: flag("encrypted"), Restart: flag("restart"), Size: number("size"), Free: number("free"),
	}
	if n := number("updated"); n > 0 && n < 1<<40 {
		t := time.Unix(n, 0).UTC()
		r.Updated = &t
	}
	return r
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
