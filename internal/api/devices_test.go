package api

import (
	"context"
	"encoding/json"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// A computer joins with a person's code, as osquery 5.24.1 does it (the
// bodies are captured ones), and shows what it reports; off, nothing joins
// and nothing is taken in.
func TestDevices(t *testing.T) {
	h := newHarness(t, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: cell.Devices, Namespace: cell.SystemNamespace}})
	h.server.Now, h.server.Devices, h.server.APIHost = time.Now, &store.Memory{}, "api.x"

	list := func(path, token string) (bool, []any) {
		t.Helper()
		code, body := h.do("GET", path, token, nil)
		if code != 200 {
			t.Fatalf("%s: %d %v", path, code, body)
		}
		return field(body, "enabled").(bool), field(body, "devices").([]any)
	}
	enroll := func(code, host string) (int, any) {
		return h.do("POST", "/v0/devices/enroll", "", map[string]any{"enroll_secret": code, "host_identifier": host, "platform_type": "9",
			"host_details": map[string]any{"system_info": map[string]any{"hostname": "secret-name"}}})
	}
	row := map[string]any{"name": "mias\nlaptop", "vendor": "LENOVO", "model": "ThinkPad T14", "serial": "PF1", "os": "Ubuntu", "version": "24.04",
		"encrypted": "0", "updated": "1761696000", "restart": "1", "size": "1000", "free": "50", "users": "mia,tom"}
	report := func(key string) (int, any) {
		return h.do("POST", "/v0/devices/log", "", map[string]any{"node_key": key, "log_type": "result", "data": []any{map[string]any{
			"snapshot": []any{row}, "action": "snapshot", "name": "linux", "hostIdentifier": "u-1", "calendarTime": "Mon Dec 22 02:30:15 2026 UTC",
			"unixTime": 1797904215, "epoch": 0, "counter": 0, "numerics": false}}})
	}

	// Off until an admin says otherwise.
	if on, all := list("/v0/devices", "admin"); on || len(all) != 0 {
		t.Errorf("a new cell: %v %v", on, all)
	}
	if code, _ := h.do("POST", "/v0/me/devices/codes", "none", nil); code != 409 {
		t.Errorf("a code while off: %d", code)
	}
	if code, _ := enroll("x", "u-1"); code != 409 {
		t.Errorf("enroll while off: %d", code)
	}
	for _, token := range []string{"none", "viewer", "auditor", "agent", "assistant"} {
		if code, _ := h.do("PUT", "/v0/devices/switch", token, map[string]any{"enabled": true}); code != 403 {
			t.Errorf("%s switches devices on: %d", token, code)
		}
	}
	if code, body := h.do("PUT", "/v0/devices/switch", "admin", map[string]any{"enabled": true}); code != 200 || field(body, "enabled") != true {
		t.Fatalf("switch on: %d %v", code, body)
	}

	// Only the person gets a line, for themselves.
	if code, _ := h.do("POST", "/v0/me/devices/codes", "assistant", nil); code != 403 {
		t.Errorf("an assistant gets a code: %d", code)
	}
	code, body := h.do("POST", "/v0/me/devices/codes", "none", nil)
	m := regexp.MustCompile(`^curl -fsSL https://api\.x/v0/devices/join\.sh \| CELL_DEVICE_CODE=([a-z0-9]{20}) bash$`).FindStringSubmatch(field(body, "command").(string))
	if code != 200 || m == nil {
		t.Fatalf("code: %d %v", code, body)
	}
	if code, body := h.do("POST", "/v0/devices/enroll", "", map[string]any{"enroll_secret": m[1]}); code != 200 || field(body, "node_key") != nil {
		t.Errorf("the check of a code: %d %v", code, body)
	}
	// A computer's failed try is no 403: it repeats, and the cell bans an
	// address that collects them. Only the script's check is one.
	if code, body := enroll("nope", "u-1"); code != 200 || field(body, "node_invalid") != true || field(body, "node_key") != nil {
		t.Errorf("a wrong code: %d %v", code, body)
	}
	_, body = enroll(m[1], "U-1")
	key, _ := field(body, "node_key").(string)
	if len(key) < 20 {
		t.Fatalf("enroll: %v", body)
	}
	if code, body := enroll(m[1], "u-2"); code != 200 || field(body, "node_invalid") != true || field(body, "node_key") != nil {
		t.Errorf("the code a second time: %d %v", code, body)
	}
	if code, _ := h.do("POST", "/v0/devices/enroll", "", map[string]any{"enroll_secret": m[1]}); code != 403 {
		t.Errorf("the check of a used code: %d", code)
	}

	// It is there at once, waiting for its first report. Only
	// admins, auditors and agents see everyone's.
	if code, _ := h.do("GET", "/v0/devices", "viewer", nil); code != 403 {
		t.Errorf("a viewer sees everyone's: %d", code)
	}
	if _, all := list("/v0/devices", "auditor"); len(all) != 1 || field(all[0], "state") != "waiting" || field(all[0], "person") != "none-user" {
		t.Errorf("joined: %v", all)
	}
	if code, _ := report(key); code != 200 {
		t.Errorf("report: %d", code)
	}
	if _, body := report("wrong"); field(body, "node_invalid") != true {
		t.Errorf("a report with a wrong key: %v", body)
	}

	_, all := list("/v0/devices", "agent")
	d := all[0].(map[string]any)
	if d["name"] != "mias laptop" || d["state"] != "attention" || d["encrypted"] != false || d["free"] != float64(50) || d["users"] != nil {
		t.Errorf("reported: %v", d)
	}
	keys := []string{}
	for _, i := range d["issues"].([]any) {
		keys = append(keys, field(i, "key").(string))
	}
	if strings.Join(keys, " ") != "encryption updates restart room" {
		t.Errorf("issues: %v", keys)
	}

	// Own computers only, for reading and for removing.
	id := d["id"].(string)
	if _, all := list("/v0/me/devices", "none"); len(all) != 1 {
		t.Errorf("own: %v", all)
	}
	if _, all := list("/v0/me/devices", "viewer"); len(all) != 0 {
		t.Errorf("another person's own: %v", all)
	}
	if code, _ := h.do("DELETE", "/v0/me/devices/"+id, "viewer", nil); code != 404 {
		t.Errorf("another person removes it: %d", code)
	}
	if code, _ := h.do("DELETE", "/v0/devices/"+id, "viewer", nil); code != 403 {
		t.Errorf("a viewer removes it: %d", code)
	}

	// Off: the list stays, and what the computer still
	// says is thrown away.
	h.do("PUT", "/v0/devices/switch", "admin", map[string]any{"enabled": false})
	row["name"] = "later"
	if code, _ := report(key); code != 200 {
		t.Errorf("off: %d", code)
	}
	if on, all := list("/v0/devices", "admin"); on || len(all) != 1 || field(all[0], "name") != "mias laptop" {
		t.Errorf("off keeps the list as it was: %v %v", on, all)
	}
	h.do("PUT", "/v0/devices/switch", "admin", map[string]any{"enabled": true})
	if code, _ := h.do("DELETE", "/v0/devices/"+id, "admin", nil); code != 204 {
		t.Errorf("remove: %d", code)
	}
	if _, body := report(key); field(body, "node_invalid") != true {
		t.Error("a removed computer still gets questions")
	}
}

// What a computer says of itself decides its state; what it could not tell
// is never read as good or bad.
func TestDeviceState(t *testing.T) {
	now := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	fresh, old, yes, no := now.AddDate(0, 0, -3), now.AddDate(0, 0, -60), true, false
	for name, c := range map[string]struct {
		seen   time.Time
		report *store.DeviceReport
		want   string
		issues int
	}{
		"good":       {now, &store.DeviceReport{Encrypted: &yes, Updated: &fresh, Restart: &no, Size: 100, Free: 50}, "good", 0},
		"not told":   {now, &store.DeviceReport{Updated: &fresh}, "unknown", 0},
		"old":        {now, &store.DeviceReport{Encrypted: &yes, Updated: &old}, "attention", 1},
		"quiet":      {old, &store.DeviceReport{Encrypted: &yes, Updated: &fresh}, "quiet", 0},
		"no report":  {now, nil, "waiting", 0},
		"never came": {old, nil, "quiet", 0},
	} {
		if v := deviceView(store.Device{Seen: c.seen, Report: c.report}, now); v.State != c.want || len(v.Issues) != c.issues {
			t.Errorf("%s: %s %v", name, v.State, v.Issues)
		}
	}
}

// The script is one bash can read, holds the cell's address and the question
// itself, and opens no more tables than that question reads.
func TestDeviceJoinScript(t *testing.T) {
	h := newHarness(t)
	h.server.APIHost = "api.x"
	code, body := h.do("GET", "/v0/devices/join.sh", "", nil)
	script, _ := body.(string)
	if code != 200 || !strings.Contains(script, "\nhost=api.x\n") || !strings.Contains(script, "\n--enable_tables="+deviceTables+"\n") ||
		regexp.MustCompile(`CELL_DEVICE_(HOST|TABLES|CONFIG)`).MatchString(script) {
		t.Errorf("script: %d %q", code, script)
	}
	var conf struct {
		Schedule map[string]struct{ Query string }
	}
	_, rest, _ := strings.Cut(script, "<<'CONFIG'\n")
	rest, _, _ = strings.Cut(rest, "\nCONFIG\n")
	if err := json.Unmarshal([]byte(rest), &conf); err != nil || conf.Schedule["linux"].Query != deviceQueries["linux"] {
		t.Errorf("the question on the computer: %v %q", err, rest)
	}
	bash := exec.CommandContext(context.Background(), "bash", "-n")
	bash.Stdin = strings.NewReader(script)
	if out, err := bash.CombinedOutput(); err != nil {
		t.Errorf("bash -n: %v %s", err, out)
	}
	for system, query := range deviceQueries {
		for _, m := range regexp.MustCompile(`(?:FROM|JOIN) ([a-z_]+)`).FindAllStringSubmatch(query, -1) {
			if !strings.Contains(","+deviceTables+",", ","+m[1]+",") {
				t.Errorf("%s asks %s, which the computer refuses", system, m[1])
			}
		}
	}
}
