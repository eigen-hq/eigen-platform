package cell

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ProtectionConfig is the ConfigMap in SystemNamespace with how the cell
// protects itself at its edge (E-541). The API writes it; the operator and
// the API read it. A key left out is the default, so a new cell is
// protected without anyone setting anything.
const ProtectionConfig = "cell-protection"

// The defaults (E-541). An office of 40 people never meets them: a person
// sends a few dozen mails a day, an app reaches a handful of servers.
const (
	DefaultMailHour  = 100
	DefaultMailDay   = 500
	DefaultBandwidth = 50
	DefaultFanOut    = 1000
	// DefaultAIDay is the tokens an app's own key spends on models a day:
	// an AI feature 40 people use all day stays below it, a scripted abuse
	// of it stops there.
	DefaultAIDay = 10_000_000
)

// Protection is what the cell's admins set. A number 0 switches that
// protection off.
type Protection struct {
	// Bans: the ingress refuses addresses the cell's detection caught
	// (CrowdSec) for 4 hours. AppSec: it also checks each request against
	// known attacks on web apps (virtual patching).
	Bans, AppSec bool
	// CommunityBlocklist takes CrowdSec's list of addresses others saw
	// attack, and shares the cell's own catches with CrowdSec in turn.
	CommunityBlocklist bool
	// Office are the company's own addresses: never banned.
	Office []netip.Prefix
	// MailHour and MailDay: mails one sender sends out before the rest
	// waits in the queue.
	MailHour, MailDay int
	// MailHold: a sender who sends like a spammer is held for an admin.
	MailHold bool
	// Bandwidth is what an app sends out at most, in Mbit/s.
	Bandwidth int32
	// FanOut: an app that reaches more servers than this in a minute is
	// cut off.
	FanOut int
	// AIDay is the tokens each app spends on models a day with its own
	// key; the model gateway answers 429 past it.
	AIDay int64
	// Senders have limits of their own.
	Senders map[string]SenderLimit
	// Reputation are the reputation lists the cell asks (E-553), none by
	// default.
	Reputation []ReputationList
}

// SenderLimit is one sender's own limit, set for a newsletter or a shop.
type SenderLimit struct {
	Hour int       `json:"hour"`
	Day  int       `json:"day"`
	Why  string    `json:"why,omitempty"`
	By   string    `json:"by,omitempty"`
	At   time.Time `json:"at"`
}

// Ceilings are what the hosting profile allows at most (E-450, E-541): a
// protection with a ceiling can be raised up to it and never switched off,
// as one cell that floods or spams harms the addresses every cell of its
// host shares. A cell without a host has none.
type Ceilings struct {
	MailHour  int   `json:"mailHour,omitempty"`
	MailDay   int   `json:"mailDay,omitempty"`
	FanOut    int   `json:"fanOut,omitempty"`
	Bandwidth int32 `json:"bandwidth,omitempty"`
}

// Any says whether some ceiling is set.
func (c Ceilings) Any() bool { return c != Ceilings{} }

// ReadProtection reads ProtectionConfig's data.
func ReadProtection(data map[string]string) (Protection, error) {
	p := Protection{Bans: data["bans"] != "off", AppSec: data["appsec"] != "off", CommunityBlocklist: data["communityBlocklist"] == "on",
		MailHold: data["mailHold"] != "off", MailHour: DefaultMailHour, MailDay: DefaultMailDay, Bandwidth: DefaultBandwidth, FanOut: DefaultFanOut, AIDay: DefaultAIDay}
	for f := range strings.FieldsSeq(data["office"]) {
		pre, err := OfficeRange(f)
		if err != nil {
			return Protection{}, fmt.Errorf("configmap %s: office: %w", ProtectionConfig, err)
		}
		p.Office = append(p.Office, pre)
	}
	for key, to := range map[string]*int{"mailHour": &p.MailHour, "mailDay": &p.MailDay, "fanOut": &p.FanOut} {
		if v, ok := data[key]; ok {
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 {
				return Protection{}, fmt.Errorf("configmap %s: %s %q is no number", ProtectionConfig, key, v)
			}
			*to = n
		}
	}
	if v, ok := data["bandwidth"]; ok {
		n, err := strconv.ParseInt(v, 10, 32)
		if err != nil || n < 0 {
			return Protection{}, fmt.Errorf("configmap %s: bandwidth %q is no number", ProtectionConfig, v)
		}
		p.Bandwidth = int32(n)
	}
	if v, ok := data["aiDay"]; ok {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			return Protection{}, fmt.Errorf("configmap %s: aiDay %q is no number", ProtectionConfig, v)
		}
		p.AIDay = n
	}
	if v := data["senders"]; v != "" {
		if err := json.Unmarshal([]byte(v), &p.Senders); err != nil {
			return Protection{}, fmt.Errorf("configmap %s: senders: %w", ProtectionConfig, err)
		}
	}
	if v := data["reputation"]; v != "" {
		if err := json.Unmarshal([]byte(v), &p.Reputation); err != nil {
			return Protection{}, fmt.Errorf("configmap %s: reputation: %w", ProtectionConfig, err)
		}
	}
	return p, nil
}

// Data is p as ProtectionConfig holds it.
func (p Protection) Data() map[string]string {
	onOff := func(b bool) string {
		if b {
			return "on"
		}
		return "off"
	}
	var office []string
	for _, o := range p.Office {
		office = append(office, o.String())
	}
	out := map[string]string{"bans": onOff(p.Bans), "appsec": onOff(p.AppSec), "communityBlocklist": onOff(p.CommunityBlocklist),
		"mailHold": onOff(p.MailHold), "office": strings.Join(office, " "),
		"mailHour": strconv.Itoa(p.MailHour), "mailDay": strconv.Itoa(p.MailDay), "fanOut": strconv.Itoa(p.FanOut),
		"bandwidth": strconv.Itoa(int(p.Bandwidth)), "aiDay": strconv.FormatInt(p.AIDay, 10), "senders": "", "reputation": ""}
	if len(p.Senders) > 0 {
		b, _ := json.Marshal(p.Senders) // a map of plain values always encodes
		out["senders"] = string(b)
	}
	if len(p.Reputation) > 0 {
		b, _ := json.Marshal(p.Reputation) // plain values always encode
		out["reputation"] = string(b)
	}
	return out
}

// Within says in plain words what p asks past the ceilings, "" when it
// fits: a protection with a ceiling stays on and at most at it.
func (c Ceilings) Within(p Protection) string {
	var out []string
	check := func(what string, v, ceiling int) {
		switch {
		case ceiling <= 0:
		case v == 0:
			out = append(out, fmt.Sprintf("%s stays on: whoever hosts the cell allows at most %d", what, ceiling))
		case v > ceiling:
			out = append(out, fmt.Sprintf("%s is at most %d, as whoever hosts the cell allows", what, ceiling))
		}
	}
	check("mail a sender sends in an hour", p.MailHour, c.MailHour)
	check("mail a sender sends in a day", p.MailDay, c.MailDay)
	check("the bandwidth of an app (Mbit/s)", int(p.Bandwidth), int(c.Bandwidth))
	check("the servers an app reaches in a minute", p.FanOut, c.FanOut)
	if (c.MailHour > 0 || c.MailDay > 0) && !p.MailHold {
		out = append(out, "holding a sender who spams stays on, as whoever hosts the cell sets limits for mail")
	}
	for addr, s := range p.Senders {
		check("mail "+addr+" sends in an hour", s.Hour, c.MailHour)
		check("mail "+addr+" sends in a day", s.Day, c.MailDay)
	}
	slices.Sort(out)
	return strings.Join(out, "; ")
}

// OfficeRange reads an office's address or range: an internet address,
// never the cell's own network or a private one, which the cell's own
// pods share.
func OfficeRange(s string) (netip.Prefix, error) {
	p, err := netip.ParsePrefix(s)
	if a, aerr := netip.ParseAddr(s); aerr == nil {
		p, err = a.Prefix(a.BitLen())
	}
	switch {
	case err != nil:
		return p, Unfit("%s is no address | An office has an address such as 203.0.113.7, or a range such as 203.0.113.0/28. | Type it again.", s)
	case p != p.Masked():
		return p, Unfit("%s is no range | A range is named by its first address. | Enter %s instead.", s, p.Masked())
	case p.Addr().IsPrivate() || p.Addr().IsLoopback() || !p.Addr().IsGlobalUnicast():
		return p, Unfit("%s is no address on the internet | It is one inside a network, and others have it too. The cell needs the one your office reaches the internet from. | Open a \"what is my IP\" page in the office and copy what it shows.", s)
	case p.Addr().Is4() && p.Bits() < 16 || p.Addr().Is6() && p.Bits() < 32:
		return p, Unfit("%s is more than an office | So many addresses belong to others too. | Name a smaller range. | raw: /16 (IPv4) or /32 (IPv6) or narrower", s)
	}
	return p, nil
}

// UnderAttackConfig is the ConfigMap in SystemNamespace with the apps that
// check their visitors now (E-541): one key per app, an UnderAttack in
// JSON. The API writes it, the operator puts the check in front. It is the
// state of a flood, like a ban, not the app's manifest: it applies in
// seconds and ends by itself.
const UnderAttackConfig = "cell-under-attack"

// UnderAttack is when and where an app checks its visitors.
type UnderAttack struct {
	// Paths are checked with all below them; none: the whole app.
	Paths []string `json:"paths,omitempty"`
	// Until is when the check ends by itself.
	Until time.Time `json:"until"`
	// Since is when it began.
	Since time.Time `json:"since"`
	// By is who switched it on: a person, an agent or FloodRule.
	By  string `json:"by"`
	Why string `json:"why,omitempty" said:"platform"`
}

// FloodRule is the cell's own rule that switches the check on in a flood.
const FloodRule = "the cell's flood rule"

// UnderAttackOf is app's check at now in UnderAttackConfig's data, ok
// false when there is none or it ended.
func UnderAttackOf(data map[string]string, app string, now time.Time) (UnderAttack, bool) {
	var u UnderAttack
	raw := data[app]
	if raw == "" || json.Unmarshal([]byte(raw), &u) != nil || !u.Until.After(now) {
		return UnderAttack{}, false
	}
	return u, true
}

// Checks says whether path is behind u's check.
func (u UnderAttack) Checks(path string) bool {
	return len(u.Paths) == 0 || slices.ContainsFunc(u.Paths, func(p string) bool { return Below(path, p) })
}

// Below says whether path is p or under it: /api/x is below /api, /apix
// is not.
func Below(path, p string) bool {
	p = strings.TrimSuffix(p, "/")
	return p == "" || path == p || strings.HasPrefix(path, p+"/")
}
