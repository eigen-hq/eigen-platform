package cell

import (
	"regexp"
	"slices"
	"strings"
)

// Reputation lists (E-553): DNS lists of addresses or domains that send
// spam, asked the standard way (RFC 5782), which the mail server's spam
// filter and the daily check of the cell's own address ask once an admin
// switches them on. None is on by default: most lists' terms allow only
// some uses, and every query leaves the cell.

// ReputationKey is the Secret in SystemNamespace with the key of the lists
// that take one in the query name (key "key"); the API writes it, the API
// and the operator read it. One key serves every keyed list: a provider's
// zones share their customer's key.
const ReputationKey = "cell-reputation"

// ReputationList is a list the cell asks.
type ReputationList struct {
	// Zone is where DNS asks it, such as zen.spamhaus.org.
	Zone string `json:"zone"`
	// Domains: it lists domains (as in links and senders), not addresses.
	Domains bool `json:"domains,omitempty"`
	// Keyed: the query name holds the key before the zone
	// (<subject>.<key>.<zone>).
	Keyed bool `json:"keyed,omitempty"`
}

// KnownList is what the cell knows of a list to show it: who runs it and
// its terms in plain words. A list it does not know works the same.
type KnownList struct {
	ReputationList
	Name     string `json:"name"`
	Terms    string `json:"terms" said:"platform"`
	TermsURL string `json:"termsUrl,omitempty"`
	// Lookup is the list's public page for one address or domain, with %s
	// for it; empty where the cell knows none.
	Lookup string `json:"-"`
}

const spamhausTerms = "https://www.spamhaus.org/organization/dnsblusage/"

// KnownLists are display data only (guardrail 9): every list is asked the
// same way, and a list missing here is chosen by its zone just the same.
var KnownLists = []KnownList{
	{ReputationList{Zone: "zen.spamhaus.org"}, "Spamhaus ZEN", "Free only for non-commercial use at modest volume, and never through a public DNS resolver such as 8.8.8.8, which Spamhaus refuses. A company's mail is commercial use: take Spamhaus's Data Query Service (zen.dq.spamhaus.net) with a key instead.",
		spamhausTerms, "https://check.spamhaus.org/results/?query=%s"},
	{ReputationList{Zone: "dbl.spamhaus.org", Domains: true}, "Spamhaus DBL", "Free only for non-commercial use at modest volume, and never through a public DNS resolver, which Spamhaus refuses. A company's mail is commercial use: take dbl.dq.spamhaus.net with a key instead.",
		spamhausTerms, "https://check.spamhaus.org/results/?query=%s"},
	{ReputationList{Zone: "zen.dq.spamhaus.net", Keyed: true}, "Spamhaus ZEN (Data Query Service)", "Needs the key of a Spamhaus Data Query Service account. The free account is for non-commercial use at modest volume; a company's mail needs a paid one.",
		spamhausTerms, "https://check.spamhaus.org/results/?query=%s"},
	{ReputationList{Zone: "dbl.dq.spamhaus.net", Domains: true, Keyed: true}, "Spamhaus DBL (Data Query Service)", "Needs the key of a Spamhaus Data Query Service account. The free account is for non-commercial use at modest volume; a company's mail needs a paid one.",
		spamhausTerms, "https://check.spamhaus.org/results/?query=%s"},
	{ReputationList{Zone: "bl.spamcop.net"}, "SpamCop", "SpamCop publishes no terms of use for its list. Read its page before you switch it on.",
		"https://www.spamcop.net/bl.shtml", "https://www.spamcop.net/bl.shtml?%s"},
	{ReputationList{Zone: "multi.surbl.org", Domains: true}, "SURBL", "Free for an organisation with fewer than 1,000 people or 250,000 mails a day, never for a provider that filters mail for others; past that, a paid data feed.",
		"https://www.surbl.org/usage-policy", ""},
	{ReputationList{Zone: "multi.uribl.com", Domains: true}, "URIBL", "Free only for non-commercial use at fewer than 100,000 queries a day; past that, a paid data feed.",
		"https://uribl.com/about.shtml", ""},
}

// unknownTerms is what the cell says of a list it does not know.
const unknownTerms = "The cell does not know this list's terms: read them at the list's site before you switch it on."

// Known is what the cell knows of l, its zone as the name where it knows
// nothing.
func (l ReputationList) Known() KnownList {
	if i := slices.IndexFunc(KnownLists, func(k KnownList) bool { return k.Zone == l.Zone }); i >= 0 {
		return KnownLists[i]
	}
	return KnownList{ReputationList: l, Name: l.Zone, Terms: unknownTerms}
}

// QueryName is the name DNS is asked for subject (a reversed address or a
// domain) on l.
func (l ReputationList) QueryName(subject, key string) string {
	if l.Keyed {
		return subject + "." + key + "." + l.Zone
	}
	return subject + "." + l.Zone
}

// ReputationListed says whether a list's answer lists the subject. A list
// answers 127.0.0.x for a listing; 127.0.0.1 never lists (RFC 5782, and
// URIBL's answer to a refused query), 127.255.255.x and 127.0.1.255 are
// Spamhaus refusing a query (a public resolver, past its limit, a wrong
// key). The mail server's spam filter tells them apart the same way
// (stalwart reputation objects).
func ReputationListed(code string) bool {
	return strings.HasPrefix(code, "127.") && !strings.HasPrefix(code, "127.255.255.") && code != "127.0.1.255" && code != "127.0.0.1"
}

var (
	zoneLabel = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	keyLabel  = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)
)

// MaxReputationLists bounds the lists: each one is a DNS query per mail.
const MaxReputationLists = 8

// CheckReputation checks lists as an admin sets them and fills in what the
// cell knows of each: a known list's kind wins over what was given.
func CheckReputation(lists []ReputationList) ([]ReputationList, error) {
	if len(lists) > MaxReputationLists {
		return nil, Unfit("%d lists are the most | The cell asks each one about every mail. | Take one out first.", MaxReputationLists)
	}
	out := make([]ReputationList, 0, len(lists))
	for _, l := range lists {
		l.Zone = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(l.Zone)), ".")
		labels := strings.Split(l.Zone, ".")
		if len(labels) < 2 || len(l.Zone) > 200 || slices.ContainsFunc(labels, func(s string) bool { return !zoneLabel.MatchString(s) }) {
			return nil, Unfit("%q is not the address of a list | It looks like zen.dq.spamhaus.net. | Copy it from the list's page. | raw: the zone DNS asks", l.Zone)
		}
		if k := l.Known(); k.Name != l.Zone {
			l.Domains, l.Keyed = k.Domains, k.Keyed
		}
		if slices.ContainsFunc(out, func(o ReputationList) bool { return o.Zone == l.Zone }) {
			return nil, Unfit("%s is in there twice | The cell asks each list once. | Take one of the two out.", l.Zone)
		}
		out = append(out, l)
	}
	return out, nil
}

// CheckReputationKey checks a list's key: it goes into DNS names, so it is
// one DNS label.
func CheckReputationKey(key string) error {
	if !keyLabel.MatchString(key) {
		return Unfit("This key does not work | A list's key has letters, digits and dashes, 63 at most. | Copy it from your account with the list.")
	}
	return nil
}
