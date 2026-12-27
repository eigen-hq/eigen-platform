//go:build linux

package device

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func tree(t *testing.T, files map[string]string) *Linux {
	t.Helper()
	l := &Linux{Root: t.TempDir(), Do: func(time.Duration, string, ...string) (string, error) { return "", exec.ErrNotFound }}
	for p, text := range files {
		if err := errors.Join(os.MkdirAll(filepath.Dir(l.path(p)), 0o755), os.WriteFile(l.path(p), []byte(text), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	return l
}

// A disk counts as encrypted only when everything of it is: LVM on LUKS is,
// LVM over one encrypted and one open disk is not.
func TestLinuxFacts(t *testing.T) {
	files := map[string]string{
		"/etc/os-release":                     "NAME=\"Ubuntu\"\nVERSION=\"24.04.3 LTS (Noble Numbat)\"\n",
		"/proc/sys/kernel/hostname":           "laptop\n",
		"/sys/class/dmi/id/sys_vendor":        "LENOVO",
		"/sys/class/dmi/id/product_name":      "21HMCTO1WW",
		"/sys/class/dmi/id/product_version":   "ThinkPad X1 Carbon Gen 11",
		"/sys/class/dmi/id/product_serial":    "To be filled by O.E.M.",
		"/proc/self/mountinfo":                "22 1 252:1 / / rw,relatime shared:1 - ext4 /dev/dm-1 rw\n",
		"/dev/dm-1":                           "",
		"/sys/class/block/dm-1/dm/uuid":       "LVM-abc",
		"/sys/class/block/dm-0/dm/uuid":       "CRYPT-LUKS2-abc",
		"/sys/class/block/dm-1/slaves/dm-0/x": "",
		"/var/lib/dpkg/status":                "",
		"/var/lib/dpkg/info/systemd.list":     "",
		"/run/reboot-required":                "",
	}
	l := tree(t, files)
	r := l.Facts()
	if r.OS != "Ubuntu" || r.Name != "laptop" || r.Model != "ThinkPad X1 Carbon Gen 11" || r.Serial != "" || r.Encrypted == nil || !*r.Encrypted || r.Updated == nil || r.Restart == nil || !*r.Restart || r.Size == 0 {
		t.Errorf("%+v", r)
	}
	files["/sys/class/block/dm-1/slaves/sdb1/x"], files["/sys/class/block/sdb1/partition"] = "", "1"
	if r := tree(t, files).Facts(); r.Encrypted == nil || *r.Encrypted {
		t.Error("half encrypted counts as encrypted")
	}
	files["/proc/self/mountinfo"] = "22 1 0:1 / / rw - overlay overlay rw\n"
	if r := tree(t, files).Facts(); r.Encrypted != nil {
		t.Error("tells what it cannot know")
	}
}

// What it writes on a computer goes again without a trace, and leaves what
// the person wrote there.
func TestLinuxUndo(t *testing.T) {
	const hosts = "127.0.0.1 localhost\n192.168.1.9 printer"
	l := tree(t, map[string]string{"/etc/hosts": hosts, "/etc/dconf/profile/user": "user-db:user\n"})
	for range 2 {
		if err := errors.Join(l.Shut([]string{"notes.x", "bad host"}), l.Screen(10)); err != nil {
			t.Fatal(err)
		}
	}
	if got := l.read("/etc/hosts"); strings.Count(got, "0.0.0.0 notes.x\n") != 1 || strings.Contains(got, "bad") || !strings.HasPrefix(got, hosts+"\n") {
		t.Errorf("hosts: %q", got)
	}
	if got := l.read("/etc/dconf/db/local.d/90-cell-device"); !strings.Contains(got, "idle-delay=uint32 600") {
		t.Errorf("screen: %q", got)
	}
	if err := l.WiFi(&WiFi{Name: `Büro; 5\GHz`, Password: `a\b;c=d "e"`}); err == nil {
		t.Error("a Wi-Fi nothing takes is no error")
	}
	if got := l.read("/etc/NetworkManager/system-connections/cell-device.nmconnection"); !strings.Contains(got, "id=Büro; 5\\\\GHz\n") || !strings.Contains(got, "ssid=66;195;188;114;111;59;32;53;92;71;72;122;\n") || !strings.Contains(got, `psk=a\\b;c=d "e"`+"\n") {
		t.Errorf("wifi: %q", got)
	}
	_ = l.WiFi(nil)
	if err := errors.Join(l.Shut(nil), l.Screen(0)); err != nil {
		t.Fatal(err)
	}
	if got := l.read("/etc/hosts"); got != hosts {
		t.Errorf("hosts after: %q", got)
	}
	for _, p := range []string{"/etc/dconf/db/local.d/90-cell-device", "/etc/xdg/kscreenlockerrc", "/etc/NetworkManager/system-connections/cell-device.nmconnection"} {
		if _, err := os.Stat(l.path(p)); err == nil {
			t.Errorf("%s stays", p)
		}
	}
}

// Only built-in disks are erased: no stick, nothing on USB, nothing virtual.
func TestLinuxDisks(t *testing.T) {
	l := tree(t, map[string]string{
		"/sys/devices/pci0/nvme0n1/removable": "0", "/sys/devices/pci0/nvme0n1/size": "100", "/sys/devices/pci0/nvme0n1/ro": "0",
		"/sys/devices/pci0/nvme0n1/nvme0n1p1/partition": "1", "/sys/devices/pci0/nvme0n1/nvme0n1p2/partition": "2",
		"/sys/devices/pci0/usb1/sda/removable": "0", "/sys/devices/pci0/usb1/sda/size": "100",
		"/sys/devices/pci0/sdb/removable": "1", "/sys/devices/pci0/sdb/size": "100",
		"/sys/devices/virtual/block/dm-0/removable": "0", "/sys/devices/virtual/block/dm-0/size": "100",
	})
	if err := os.MkdirAll(l.path("/sys/block"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, at := range map[string]string{"nvme0n1": "pci0/nvme0n1", "sda": "pci0/usb1/sda", "sdb": "pci0/sdb", "dm-0": "virtual/block/dm-0"} {
		if err := os.Symlink(l.path("/sys/devices/"+at), l.path("/sys/block/"+name)); err != nil {
			t.Fatal(err)
		}
	}
	disks, parts, err := l.disks()
	if err != nil || strings.Join(disks, " ") != "nvme0n1" || strings.Join(parts, " ") != "nvme0n1p1 nvme0n1p2" {
		t.Errorf("%v %v %v", disks, parts, err)
	}
}

// The machine's own updates may be reading apt's lists: apt-get does not wait
// for them by itself, so the computer does. Any other failure says so at once.
func TestLinuxWaitsForTheLists(t *testing.T) {
	for _, c := range []struct {
		says  string
		tries int
		fails bool
	}{
		{"E: Unable to lock directory /var/lib/apt/lists/", 3, false},
		{"E: The repository does not have a Release file.", 1, true},
	} {
		synctest.Test(t, func(t *testing.T) {
			l := tree(t, map[string]string{"/var/lib/dpkg/status": ""})
			tries := 0
			l.Do = func(_ time.Duration, _ string, args ...string) (string, error) {
				if args[len(args)-1] != "update" {
					return "", nil
				}
				if tries++; tries < 3 {
					return "", errors.New(c.says)
				}
				return "", nil
			}
			if err := l.Update(); (err != nil) != c.fails || tries != c.tries {
				t.Errorf("%q: %d tries, %v", c.says, tries, err)
			}
			tries = 0
			if err := l.add("flatpak"); (err != nil) != c.fails || tries != c.tries {
				t.Errorf("%q, a package: %d tries, %v", c.says, tries, err)
			}
		})
	}
}
