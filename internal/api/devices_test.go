package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/device"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// deviceTest is a cell with devices, a clock and computers that report.
type deviceTest struct {
	*harness
	now   time.Time
	mails []string
	last  string // the last mail's text
}

func newDeviceTest(t *testing.T) *deviceTest {
	app := installed("notes", "oidc")
	app.Status.URL = "https://notes.x"
	d := &deviceTest{now: time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC), harness: newHarness(t, app,
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: cell.Devices, Namespace: cell.SystemNamespace}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "cell-config", Namespace: cell.SystemNamespace}, Data: map[string]string{"domain": "x"}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: cell.MailSettings, Namespace: cell.SystemNamespace}, Data: map[string][]byte{"host": []byte("smtp.x"), "port": []byte("587"), "from": []byte("cell@x")}})}
	mem := &store.Memory{}
	mem.DeviceClock(func() time.Time { return d.now })
	d.server.Now, d.server.Devices, d.server.APIHost = func() time.Time { return d.now }, mem, "api.x"
	d.server.Identity.(*fakeIdentity).users = map[string]keycloak.User{
		"admin-user":  {UID: "uid-admin-user", Username: "admin-user", Name: "Ada B", Email: "ada@x", Groups: []string{GroupAdmins}, Active: true},
		"none-user":   {UID: "uid-none-user", Username: "none-user", Active: true},
		"viewer-user": {UID: "uid-viewer-user", Username: "viewer-user", Active: true}}
	d.server.Send = func(_ context.Context, _ cell.Mail, to []string, subject, body string) error {
		d.mails, d.last = append(d.mails, strings.Join(to, ",")+": "+subject), body
		return nil
	}
	return d
}

func (d *deviceTest) ok(method, path, token string, body any) any {
	d.t.Helper()
	code, got := d.do(method, path, token, body)
	if code/100 != 2 {
		d.t.Fatalf("%s %s as %s: %d %v", method, path, token, code, got)
	}
	return got
}

func (d *deviceTest) refused(want int, method, path, token string, body any) {
	d.t.Helper()
	if code, got := d.do(method, path, token, body); code != want {
		d.t.Errorf("%s %s as %s: %d %v, want %d", method, path, token, code, got, want)
	}
}

// join adds a computer of token's person and answers its key.
func (d *deviceTest) join(token, host string) string {
	d.t.Helper()
	command := field(d.ok("POST", "/v0/me/devices/codes", token, nil), "command").(string)
	_, code, _ := strings.Cut(command, "CELL_DEVICE_CODE=")
	key, _ := field(d.ok("POST", "/v0/devices/join", "", device.Join{Code: strings.TrimSuffix(code, " bash"), Host: host}), "key").(string)
	if len(key) < 20 {
		d.t.Fatal("no key")
	}
	return key
}

func (d *deviceTest) report(key string, r device.Report) device.Wants {
	d.t.Helper()
	b, _ := json.Marshal(r)
	req := httptest.NewRequest(http.MethodPost, "/v0/devices/report", bytes.NewReader(b))
	req.Header.Set("Device-Key", key)
	req.Header.Set("Device-System", "linux-amd64")
	rec := httptest.NewRecorder()
	d.server.Handler().ServeHTTP(rec, req)
	var w device.Wants
	if err := json.Unmarshal(rec.Body.Bytes(), &w); rec.Code != 200 || err != nil {
		d.t.Fatalf("report: %d %s", rec.Code, rec.Body)
	}
	return w
}

func (d *deviceTest) only(path, token string) map[string]any {
	d.t.Helper()
	all := field(d.ok("GET", path, token, nil), "devices").([]any)
	if len(all) != 1 {
		d.t.Fatalf("%s: %v", path, all)
	}
	return all[0].(map[string]any)
}

func (d *deviceTest) good() device.Report {
	yes, no, fresh := true, false, d.now.Add(-time.Hour)
	return device.Report{Name: "mias\nlaptop", OS: "Ubuntu", Version: "24.04", Encrypted: &yes, Updated: &fresh, Restart: &no, Size: 1000, Free: 500}
}

// A computer joins as the person who got the program, tells how it is, and
// everyone sees what they may; off, nothing joins and nothing is kept.
func TestDevices(t *testing.T) {
	d := newDeviceTest(t)
	d.refused(409, "POST", "/v0/me/devices/codes", "none", nil)
	for _, token := range []string{"none", "viewer", "auditor", "agent"} {
		d.refused(403, "PUT", "/v0/devices/switch", token, map[string]any{"enabled": true})
	}
	d.ok("PUT", "/v0/devices/switch", "admin", map[string]any{"enabled": true})
	key := d.join("none", "h1")
	if got := d.ok("POST", "/v0/devices/join", "", device.Join{Code: "nope", Host: "h2"}); field(got, "key") != nil {
		t.Errorf("a wrong code: %v", got)
	}
	d.refused(403, "GET", "/v0/devices", "viewer", nil)
	if c := d.only("/v0/devices", "auditor"); c["state"] != "waiting" || c["person"] != "none-user" {
		t.Errorf("joined: %v", c)
	}

	// What is off until somebody says otherwise is not what computers do.
	w := d.report(key, d.good())
	if w.Off || !w.Updates || w.Screen != 10 || w.Lock != "" || w.Erase || len(w.Shut) != 0 || len(w.Apps) != 0 || w.WiFi != nil || w.Tell != nil {
		t.Errorf("a sound computer: %+v", w)
	}
	if w := d.report("wrong", d.good()); !w.Off {
		t.Errorf("a wrong key: %+v", w)
	}
	c := d.only("/v0/devices", "agent")
	if c["name"] != "mias laptop" || c["state"] != "good" {
		t.Errorf("reported: %v", c)
	}

	id := c["id"].(string)
	d.only("/v0/me/devices", "none")
	for _, call := range [][2]string{{"DELETE", ""}, {"PUT", "/lost"}} {
		d.refused(404, call[0], "/v0/me/devices/"+id+call[1], "viewer", nil)
		d.refused(403, call[0], "/v0/devices/"+id+call[1], "viewer", nil)
	}

	d.ok("PUT", "/v0/devices/switch", "admin", map[string]any{"enabled": false})
	later := d.good()
	later.Name = "later"
	if w := d.report(key, later); !w.Off || w.Updates {
		t.Errorf("off: %+v", w)
	}
	if c := d.only("/v0/devices", "admin"); c["name"] != "mias laptop" {
		t.Errorf("off keeps the list as it was: %v", c)
	}
	d.ok("PUT", "/v0/devices/switch", "admin", map[string]any{"enabled": true})
	d.ok("DELETE", "/v0/devices/"+id, "admin", nil)
	if w := d.report(key, d.good()); !w.Off {
		t.Error("a removed computer still gets settings")
	}
}

// What the company sets reaches the computers it is for, and nobody reads
// the Wi-Fi's password again.
func TestDeviceSettings(t *testing.T) {
	d := newDeviceTest(t)
	d.ok("PUT", "/v0/devices/switch", "admin", map[string]any{"enabled": true})
	mine, other := d.join("admin", "h1"), d.join("viewer", "h2")
	d.ok("PUT", "/v0/devices/settings", "admin", map[string]any{"screen": 5, "updates": false})
	d.ok("PUT", "/v0/device-apps/org.videolan.VLC", "admin", map[string]any{"name": "VLC"})
	d.ok("PUT", "/v0/device-apps/org.gimp.GIMP", "admin", map[string]any{"name": "GIMP", "groups": []string{GroupAdmins}})
	list := d.ok("PUT", "/v0/devices/wifi", "admin", map[string]any{"name": "Office", "password": "correct horse"})
	if b, _ := json.Marshal(list); strings.Contains(string(b), "correct horse") || field(field(list, "settings"), "wifi") != "Office" || field(field(list, "settings"), "keepOut") != true {
		t.Errorf("the settings: %s", b)
	}
	if w := d.report(mine, d.good()); w.Updates || w.Screen != 5 || strings.Join(w.Apps, " ") != "org.videolan.VLC org.gimp.GIMP" || w.WiFi == nil || w.WiFi.Password != "correct horse" {
		t.Errorf("an admin's: %+v", w)
	}
	if w := d.report(other, d.good()); strings.Join(w.Apps, " ") != "org.videolan.VLC" {
		t.Errorf("one outside the group: %+v", w)
	}
	r := d.good()
	r.Done = device.Done{Apps: map[string]string{"org.videolan.VLC": "", "org.gimp.GIMP": "no space", "org.secret.App": ""}, Failed: map[string]string{"wifi": "x"}}
	d.report(mine, r)
	b, _ := json.Marshal(d.only("/v0/me/devices", "admin"))
	for _, want := range []string{`"state":"there"`, `"raw":"no space"`, `"take over the company's Wi-Fi"`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("without %s: %s", want, b)
		}
	}
	if strings.Contains(string(b), "org.secret") {
		t.Errorf("names a program that is not the company's: %s", b)
	}
	d.ok("DELETE", "/v0/device-apps/org.videolan.VLC", "admin", nil)
	d.ok("DELETE", "/v0/devices/wifi", "admin", nil)
	if w := d.report(other, d.good()); len(w.Apps) != 0 || w.WiFi != nil {
		t.Errorf("taken away: %+v", w)
	}
	d.refused(400, "PUT", "/v0/device-apps/vlc;rm", "admin", map[string]any{"name": "x"})
	d.refused(400, "PUT", "/v0/device-apps/org.a.B", "admin", map[string]any{"name": "x", "groups": []string{"nobody"}})
	d.refused(400, "PUT", "/v0/devices/wifi", "admin", map[string]any{"name": "Office", "password": "short"})
	d.refused(403, "PUT", "/v0/devices/settings", "auditor", map[string]any{"screen": 0})
}

// A new Wi-Fi password locks out a computer that is lost, or whose person
// left (E-861); the one it has stays, or it would hear nothing any more.
func TestDeviceWiFiChanged(t *testing.T) {
	d := newDeviceTest(t)
	d.ok("PUT", "/v0/devices/switch", "admin", map[string]any{"enabled": true})
	set := func(password string) {
		t.Helper()
		d.ok("PUT", "/v0/devices/wifi", "admin", map[string]any{"name": "Office", "password": password})
	}
	key := d.join("none", "h1")
	knows := func(want string) {
		t.Helper()
		got := ""
		if w := d.report(key, d.good()); w.WiFi != nil {
			got = w.WiFi.Password
		}
		if got != want {
			t.Errorf("it gets %q, want %q", got, want)
		}
	}
	set("first password")
	knows("first password")
	id := d.only("/v0/devices", "admin")["id"].(string)
	d.ok("PUT", "/v0/devices/"+id+"/lost", "admin", nil)
	knows("first password")
	set("second password")
	knows("")
	d.ok("DELETE", "/v0/devices/"+id+"/lost", "admin", nil)
	knows("second password")

	users := d.server.Identity.(*fakeIdentity).users
	mia := users["none-user"]
	mia.Active = false
	users["none-user"] = mia
	d.now = d.now.Add(2 * time.Minute)
	knows("second password")
	set("third password")
	knows("")
	mia.Active = true
	users["none-user"] = mia
	d.now = d.now.Add(2 * time.Minute)
	knows("third password")
}

// A computer that is not safe has its time, its person hears of it three
// times, then company apps close on it; made safe it opens by itself.
func TestDeviceKeepOut(t *testing.T) {
	d := newDeviceTest(t)
	d.ok("PUT", "/v0/devices/switch", "admin", map[string]any{"enabled": true})
	key := d.join("admin", "h1")
	open := d.good()
	no := false
	open.Encrypted = &no
	step := func(days int, state string, shut bool, mails int) device.Wants {
		t.Helper()
		d.now = d.now.AddDate(0, 0, days)
		fresh := d.now.Add(-time.Hour)
		open.Updated = &fresh
		d.report(key, open)
		w := d.report(key, open) // a second report says nothing new
		if c := d.only("/v0/devices", "admin"); c["state"] != state || len(w.Shut) > 0 != shut || len(d.mails) != mails {
			t.Errorf("after %d days: %v, shut %v, mails %q", days, c["state"], w.Shut, d.mails)
		}
		return w
	}
	if w := step(0, "attention", false, 1); w.Tell == nil || !strings.Contains(w.Tell.Title, "Thursday, 21 January") {
		t.Errorf("the first word: %+v", w.Tell)
	}
	step(20, "attention", false, 1)
	d.server.Console = &Console{Host: "console.x", Start: &StartPage{Host: "start.x"}}
	if w := step(8, "attention", false, 2); w.Tell == nil || !strings.Contains(w.Tell.Text, "https://console.x/devices") || !strings.Contains(d.last, "https://console.x/devices") {
		t.Errorf("where an admin looks: %+v %s", w.Tell, d.last)
	}
	// The screen and the mail lead a person without a role to the start page.
	ada := d.server.Identity.(*fakeIdentity).users["admin-user"]
	ada.Groups = nil
	d.server.Identity.(*fakeIdentity).users["admin-user"] = ada
	w := step(2, "closed", true, 3)
	if strings.Join(w.Shut, " ") != "mail.x notes.x" || w.Lock != "" {
		t.Errorf("closed: %+v", w)
	}
	if w.Tell == nil || !strings.Contains(w.Tell.Text, "https://start.x/computer/") || !strings.Contains(d.last, "https://start.x/computer/") {
		t.Errorf("where everyone else looks: %+v %s", w.Tell, d.last)
	}

	id := d.only("/v0/devices", "admin")["id"].(string)
	d.ok("PUT", "/v0/devices/"+id+"/allowed", "admin", map[string]any{"allowed": true})
	step(1, "attention", false, 3)
	d.ok("PUT", "/v0/devices/"+id+"/allowed", "admin", map[string]any{"allowed": false})
	step(1, "attention", false, 3)
	step(40, "closed", true, 4)
	if w := d.report(key, d.good()); len(w.Shut) != 0 || w.Tell != nil {
		t.Errorf("made safe: %+v", w)
	}
	d.ok("PUT", "/v0/devices/settings", "admin", map[string]any{"keepOut": false})
	step(0, "attention", false, 4)
	step(100, "attention", false, 4)
}

// A lost computer locks and its person is signed out everywhere; found, it
// opens. Erasing takes an admin, a lost computer and its name.
func TestDeviceLost(t *testing.T) {
	d := newDeviceTest(t)
	d.ok("PUT", "/v0/devices/switch", "admin", map[string]any{"enabled": true})
	key := d.join("none", "h1")
	d.report(key, d.good())
	id := d.only("/v0/devices", "admin")["id"].(string)
	users := d.server.Identity.(*fakeIdentity).users
	mia := users["none-user"]
	mia.Name, mia.Email = "Mia C", "mia@x"
	users["none-user"] = mia
	d.refused(409, "POST", "/v0/devices/"+id+"/erase", "admin", map[string]any{"name": "mias laptop"})

	if got := d.ok("PUT", "/v0/me/devices/"+id+"/lost", "none", nil); field(got, "state") != "lost" || field(got, "lostBy") != "none-user" {
		t.Errorf("lost: %v", got)
	}
	if len(d.mails) != 1 || !strings.HasPrefix(d.mails[0], "mia@x: ") || !strings.Contains(d.last, "You reported your computer mias laptop lost.") || !strings.Contains(d.last, "https://console.x/devices") {
		t.Errorf("the mail: %q %s", d.mails, d.last)
	}
	if !strings.Contains(d.last, "An admin makes one for you") {
		t.Errorf("who makes the mail password: %s", d.last)
	}
	if w := d.report(key, d.good()); !strings.Contains(w.Lock, "lost") || len(w.Shut) == 0 || w.Erase {
		t.Errorf("a lost one: %+v", w)
	}
	d.refused(409, "DELETE", "/v0/devices/"+id, "admin", nil)
	if got := d.ok("DELETE", "/v0/me/devices/"+id+"/lost", "none", nil); field(got, "state") != "good" {
		t.Errorf("found: %v", got)
	}
	if w := d.report(key, d.good()); w.Lock != "" {
		t.Errorf("found: %+v", w)
	}

	// Who has no role begins at the start page, and finds the computer there (E-981).
	d.server.Console = &Console{Host: "console.x", Start: &StartPage{Host: "start.x"}}
	d.ok("PUT", "/v0/devices/"+id+"/lost", "admin", nil)
	if !strings.Contains(d.last, "https://start.x/computer/"+id) || !strings.Contains(d.last, "slide the lock back") || strings.Contains(d.last, "console.x") || strings.Contains(d.last, "open Devices") {
		t.Errorf("the mail to who begins at the start page: %s", d.last)
	}
	if len(d.mails) != 2 || !strings.Contains(d.last, "Ada B reported your computer mias laptop lost.") {
		t.Errorf("the mail when an admin reports it: %q %s", d.mails, d.last)
	}
	d.refused(400, "POST", "/v0/devices/"+id+"/erase", "admin", map[string]any{"name": "another"})
	d.refused(403, "POST", "/v0/devices/"+id+"/erase", "auditor", map[string]any{"name": "mias laptop"})
	d.ok("POST", "/v0/devices/"+id+"/erase", "admin", map[string]any{"name": "mias laptop"})
	d.ok("DELETE", "/v0/devices/"+id+"/lost", "admin", nil)
	if w := d.report(key, d.good()); w.Erase || w.Lock != "" {
		t.Errorf("called off: %+v", w)
	}
	d.ok("PUT", "/v0/devices/"+id+"/lost", "admin", nil)
	d.ok("POST", "/v0/devices/"+id+"/erase", "admin", map[string]any{"name": "mias laptop"})
	if w := d.report(key, d.good()); !w.Erase {
		t.Errorf("erase: %+v", w)
	}
	last := d.good()
	last.Done.Erasing = true
	if w := d.report(key, last); !w.Erase {
		t.Errorf("the last word is not heard: %+v", w)
	}
	if c := d.only("/v0/devices", "admin"); c["state"] != "erased" {
		t.Errorf("erased: %v", c)
	}
	d.refused(409, "DELETE", "/v0/devices/"+id+"/lost", "admin", nil)
	d.ok("DELETE", "/v0/devices/"+id, "admin", nil)
}

// The program comes as what the person's system installs, with the code in
// it; an address that ran out leads back to the page.
func TestDevicePackage(t *testing.T) {
	d := newDeviceTest(t)
	d.ok("PUT", "/v0/devices/switch", "admin", map[string]any{"enabled": true})
	d.server.DeviceDir = t.TempDir()
	if err := os.WriteFile(filepath.Join(d.server.DeviceDir, "linux-amd64"), []byte("#!/bin/true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		d.server.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}
	for _, p := range field(d.ok("POST", "/v0/me/devices/codes", "none", nil), "packages").([]any) {
		url, _ := strings.CutPrefix(field(p, "url").(string), "https://api.x")
		rec := get(url)
		if field(p, "arch") == "arm64" {
			if rec.Code != 404 {
				t.Errorf("one the cell does not have: %d", rec.Code)
			}
			continue
		}
		head := map[any]string{"deb": "!<arch>\ndebian-binary", "rpm": "\xed\xab\xee\xdb"}[field(p, "kind")]
		if rec.Code != 200 || !strings.HasPrefix(rec.Body.String(), head) || !strings.Contains(rec.Header().Get("Content-Disposition"), "company-computer.") {
			t.Errorf("%s: %d %v", url, rec.Code, rec.Header())
		}
	}
	if rec := get("/v0/devices/packages/deb/amd64?code=old"); rec.Code != 303 || rec.Header().Get("Location") != "https://console.x/devices" {
		t.Errorf("an old address: %d %v", rec.Code, rec.Header())
	}
	if w := d.report(d.join("none", "h1"), d.good()); w.Program != hashOf("#!/bin/true\n") {
		t.Errorf("the program it should be: %q", w.Program)
	}
	if got := get("/v0/devices/program/linux/amd64").Body.String(); got != "#!/bin/true\n" {
		t.Errorf("the program: %q", got)
	}
	script := get("/v0/devices/install.sh").Body.String()
	bash := exec.CommandContext(context.Background(), "bash", "-n")
	bash.Stdin = strings.NewReader(script)
	if out, err := bash.CombinedOutput(); err != nil || !strings.Contains(script, "\nhost=api.x\n") {
		t.Errorf("the script: %v %s", err, out)
	}
}

// What a computer could not tell is never read as good or bad.
func TestDeviceState(t *testing.T) {
	now := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	fresh, old, yes, no := now.AddDate(0, 0, -3), now.AddDate(0, 0, -60), true, false
	for name, c := range map[string]struct {
		seen   time.Time
		report *device.Report
		want   string
		issues int
	}{
		"good":       {now, &device.Report{Encrypted: &yes, Updated: &fresh, Restart: &no, Size: 100, Free: 50}, "good", 0},
		"not told":   {now, &device.Report{Updated: &fresh}, "unknown", 0},
		"old":        {now, &device.Report{Encrypted: &yes, Updated: &old}, "attention", 1},
		"quiet":      {old, &device.Report{Encrypted: &yes, Updated: &fresh}, "quiet", 0},
		"no report":  {now, nil, "waiting", 0},
		"never came": {old, nil, "quiet", 0},
	} {
		if v := deviceView(store.Device{Seen: c.seen, Report: c.report}, deviceDefaults, now); v.State != c.want || len(v.Issues) != c.issues {
			t.Errorf("%s: %s %v", name, v.State, v.Issues)
		}
	}
}

// Whoever leaves takes no company computer along (E-898): it locks with
// their account, opens when they come back, and leaves the list by itself
// once the company has it.
func TestDeviceLeft(t *testing.T) {
	d := newDeviceTest(t)
	d.ok("PUT", "/v0/devices/switch", "admin", map[string]any{"enabled": true})
	key, other := d.join("none", "h1"), d.join("viewer", "h2")
	d.report(key, d.good())
	d.report(other, d.good())
	state := func() map[string]any {
		t.Helper()
		for _, x := range field(d.ok("GET", "/v0/devices", "admin", nil), "devices").([]any) {
			if x := x.(map[string]any); x["person"] == "none-user" {
				return x
			}
		}
		return nil
	}
	id := state()["id"].(string)

	if got := d.ok("DELETE", "/v0/users/none-user", "admin", nil); len(field(got, "lockedComputers").([]any)) != 1 {
		t.Errorf("the removal does not say what it locked: %v", got)
	}
	if w := d.report(key, d.good()); w.Lock == "" || strings.Contains(w.Lock, "lost") || strings.Contains(w.Lock, "left") || len(w.Shut) == 0 || w.Erase {
		t.Errorf("after the removal: %+v", w)
	}
	if w := d.report(other, d.good()); w.Lock != "" {
		t.Errorf("somebody else's: %+v", w)
	}
	if x := state(); x["state"] != "left" {
		t.Errorf("on the list: %v", x)
	}
	d.refused(409, "DELETE", "/v0/devices/"+id, "admin", nil)

	d.ok("POST", "/v0/users/none-user/unlock", "admin", nil)
	if w := d.report(key, d.good()); w.Lock != "" || state()["state"] != "good" {
		t.Errorf("back again: %+v, %v", w, state())
	}

	d.ok("PUT", "/v0/users/none-user/leave", "admin", map[string]any{"at": d.now.Add(time.Hour).Format(time.RFC3339)})
	if w := d.report(key, d.good()); w.Lock != "" {
		t.Errorf("before the date: %+v", w)
	}
	d.now = d.now.Add(2 * time.Hour)
	if err := d.server.runLeaves(context.Background()); err != nil {
		t.Fatal(err)
	}
	if w := d.report(key, d.good()); w.Lock == "" {
		t.Errorf("on the date: %+v", w)
	}

	d.ok("POST", "/v0/devices/"+id+"/erase", "admin", map[string]any{"name": "mias laptop"})
	if w := d.report(key, d.good()); !w.Erase {
		t.Errorf("to be erased: %+v", w)
	}
	if got := d.ok("DELETE", "/v0/devices/"+id+"/lost", "admin", nil); field(got, "state") != "left" || field(got, "back") != true {
		t.Errorf("the company has it: %v", got)
	}
	d.refused(409, "POST", "/v0/devices/"+id+"/erase", "admin", map[string]any{"name": "mias laptop"})
	locked, stuck := d.good(), d.good()
	locked.Done.Locked, stuck.Done.Failed = true, map[string]string{"lock": "x"}
	for _, r := range []device.Report{locked, stuck} {
		if w := d.report(key, r); w.Lock != "" || w.Erase || w.Off {
			t.Errorf("told to open: %+v", w)
		}
	}
	if w := d.report(key, d.good()); !w.Off || state() != nil {
		t.Errorf("open and off the list: %+v, %v", w, state())
	}

	// Deleted at once, it locks all the same.
	if got := d.ok("DELETE", "/v0/users/viewer-user?now=true", "admin", nil); len(field(got, "lockedComputers").([]any)) != 1 {
		t.Errorf("deleted at once: %v", got)
	}
	if w := d.report(other, d.good()); w.Lock == "" {
		t.Errorf("deleted at once: %+v", w)
	}
}
