package cell

import (
	"net/netip"
	"strings"
	"testing"
	"time"
)

// The settings start protected, read back as written, and a host's
// ceilings keep a protection on and at most at the ceiling (E-541).
func TestProtection(t *testing.T) {
	p, err := ReadProtection(nil)
	if err != nil || !p.Bans || !p.AppSec || p.CommunityBlocklist || !p.MailHold || p.MailHour != DefaultMailHour || p.Bandwidth != DefaultBandwidth || p.AIDay != DefaultAIDay {
		t.Fatalf("defaults %+v, %v", p, err)
	}
	office, _ := OfficeRange("203.0.113.0/28")
	p.Bans, p.MailHour, p.Office = false, 0, []netip.Prefix{office}
	p.Senders = map[string]SenderLimit{"news@example.com": {Hour: 300, Day: 3000, Why: "newsletter"}}
	back, err := ReadProtection(p.Data())
	if err != nil || back.Bans || back.MailHour != 0 || len(back.Office) != 1 || back.Senders["news@example.com"].Day != 3000 {
		t.Errorf("read back %+v, %v", back, err)
	}
	c := Ceilings{MailHour: 200, MailDay: 1000, Bandwidth: 100}
	if got := c.Within(back); !strings.Contains(got, "mail a sender sends in an hour stays on") || !strings.Contains(got, "news@example.com sends in a day is at most 1000") {
		t.Errorf("within: %q", got)
	}
	ok := back
	ok.MailHour, ok.Senders = 150, nil
	if got := c.Within(ok); got != "" {
		t.Errorf("within the ceilings: %q", got)
	}
	ok.MailHold = false
	if got := c.Within(ok); !strings.Contains(got, "holding a sender") {
		t.Errorf("a host with mail ceilings lets holding go off: %q", got)
	}
	if got := (Ceilings{}).Within(Protection{}); got != "" {
		t.Errorf("a cell without a host refuses %q", got)
	}
}

func TestOfficeRange(t *testing.T) {
	for in, ok := range map[string]bool{"203.0.113.7": true, "203.0.113.0/28": true, "2a01:4f8::/32": true,
		"10.0.0.0/8": false, "192.168.1.1": false, "203.0.113.1/28": false, "198.0.0.0/8": false, "office": false} {
		if _, err := OfficeRange(in); (err == nil) != ok {
			t.Errorf("%s: %v", in, err)
		}
	}
}

func TestUnderAttackOf(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	data := map[string]string{"site": `{"paths":["/login"],"until":"2026-12-13T13:00:00Z","since":"2026-12-13T11:00:00Z","by":"x"}`,
		"old": `{"until":"2026-12-13T11:00:00Z"}`}
	u, ok := UnderAttackOf(data, "site", now)
	if !ok || !u.Checks("/login/x") || u.Checks("/loginx") || u.Checks("/") {
		t.Errorf("site: %+v %v", u, ok)
	}
	if _, ok := UnderAttackOf(data, "old", now); ok {
		t.Error("an ended check holds")
	}
	if (UnderAttack{}).Checks("/anything") != true {
		t.Error("no paths: the whole app")
	}
}
