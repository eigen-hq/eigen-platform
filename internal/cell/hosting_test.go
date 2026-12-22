package cell

import (
	"testing"
	"time"
)

// A wrong profile is an error that names the setting, never a link or an
// account left out (E-473).
func TestReadHosting(t *testing.T) {
	good := map[string]string{"planName": "Example Hosting", "planURL": "https://hosting.example/account", "supportName": "Example support", "supportEmail": "support@hosting.example", HostingSupport: "support"}
	h, err := ReadHosting(good)
	if err != nil || h.PlanURL != good["planURL"] || h.SupportEmail != good["supportEmail"] {
		t.Fatalf("%+v %v", h, err)
	}
	good["machinePrice"], good["machineCurrency"], good["machineDisk"] = "9.50", "EUR", "160Gi"
	if h, err := ReadHosting(good); err != nil || h.Machine != (MachineOffer{Price: 9.5, Currency: "EUR", Disk: 160 << 30}) {
		t.Errorf("an offer of one more machine: %+v %v", h.Machine, err)
	}
	good["fileStorage"] = "500Gi"
	if h, err := ReadHosting(good); err != nil || h.Files != 500<<30 {
		t.Errorf("a plan with room for files: %+v %v", h, err)
	}
	good["planBackups"] = "https://s3.hosting.example/acme/"
	if h, err := ReadHosting(good); err != nil || !h.HostsTarget("https://s3.hosting.example/acme/acme.example") || h.HostsTarget("https://s3.hosting.example/acme-2/acme.example") || h.HostsTarget("") {
		t.Errorf("a plan with the backup target: %+v %v", h, err)
	}
	good[HostingOver] = "true"
	if h, err := ReadHosting(good); err != nil || h != (Hosting{}) {
		t.Errorf("a cell its host handed over: %+v %v", h, err)
	}
	if h, err := ReadHosting(nil); err != nil || h != (Hosting{}) {
		t.Errorf("an empty profile: %+v %v", h, err)
	}
	for name, data := range map[string]map[string]string{
		"a name without an address":  {"planName": "Example Hosting"},
		"an address without a name":  {"planURL": "https://hosting.example"},
		"backups without a plan":     {"planBackups": "https://s3.hosting.example/acme"},
		"plain http":                 {"planName": "x", "planURL": "http://hosting.example"},
		"a script":                   {"planName": "x", "planURL": "javascript:alert(1)"},
		"a password in the address":  {"planName": "x", "planURL": "https://a:b@hosting.example"},
		"markup in a name":           {"planName": "<b>x</b>", "planURL": "https://hosting.example"},
		"a name around the address":  {"supportEmail": "Support <support@hosting.example>"},
		"no mail address":            {"supportEmail": "support"},
		"a line break in a name":     {"supportName": "a\nb", "supportEmail": "support@hosting.example"},
		"a second address in a list": {"supportEmail": "a@hosting.example,b@hosting.example"},
		"a price without a plan":     {"machinePrice": "9", "machineCurrency": "EUR", "machineDisk": "160Gi"},
		"a price without a disk":     {"planName": "x", "planURL": "https://hosting.example", "machinePrice": "9", "machineCurrency": "EUR"},
		"a price in words":           {"planName": "x", "planURL": "https://hosting.example", "machinePrice": "nine", "machineCurrency": "EUR", "machineDisk": "160Gi"},
		"a currency sign":            {"planName": "x", "planURL": "https://hosting.example", "machinePrice": "9", "machineCurrency": "€", "machineDisk": "160Gi"},
		"files without a size":       {"fileStorage": "a lot"},
		"a disk without a size":      {"planName": "x", "planURL": "https://hosting.example", "machinePrice": "9", "machineCurrency": "EUR", "machineDisk": "big"},
	} {
		if _, err := ReadHosting(data); err == nil {
			t.Errorf("%s passes", name)
		}
	}
}

// What the API writes of the first person reads back the same (E-474).
func TestFirstAdminStatus(t *testing.T) {
	want := FirstAdmin{Email: "anna@example.com", Name: "Anna", Asked: "2026-12-11T10:00:00Z", Answered: "2026-12-11T10:00:00Z", Username: "anna",
		Expires: time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC), Invites: 2, Done: true, Error: "x"}
	data := want.Status()
	data["email"], data["name"], data["asked"] = want.Email, want.Name, want.Asked
	got, err := ReadFirstAdmin(data)
	if err != nil || got != want {
		t.Errorf("got %+v, want %+v (%v)", got, want, err)
	}
	for name, data := range map[string]map[string]string{
		"no address":      {"asked": "x"},
		"a wrong time":    {"email": "anna@example.com", "expires": "soon"},
		"a wrong counter": {"email": "anna@example.com", "invites": "many"},
	} {
		if _, err := ReadFirstAdmin(data); err == nil {
			t.Errorf("%s passes", name)
		}
	}
}
