// Package elsewhere says what a person has to do at another company's site:
// where their domain is kept, where their server is rented, where they have
// storage, a mailbox or an AI account (E-1870).
//
// It knows no company. Pages, menus and links there change and differ, so
// what stands here is what stays: what the thing is for, which of their
// companies it is at, the names it goes by, what to enter, and what others
// see of it now. The console, the agents and people's own assistants read the
// same; the installer says the same words at the terminal (deploy/lib.sh, a
// test holds them together).
package elsewhere

import (
	"context"
	"net"
	"net/netip"
	"strings"

	"golang.org/x/net/publicsuffix"
)

// Step is one thing to do at another company's site.
type Step struct {
	Step  string `json:"step"`
	Title string `json:"title" said:"platform"`
	// Why is what it is for, and Without what happens as long as it is missing.
	Why     string `json:"why" said:"platform"`
	Without string `json:"without,omitempty" said:"platform"`
	// Where tells which of their companies it is at.
	Where string `json:"where" said:"platform"`
	// Keeper is the domain of the name servers that answer for it: a hint at
	// the company for whoever does not know.
	Keeper string `json:"keeper,omitempty"`
	// Called are the words to look for there, Look is where they mostly stand.
	Called []string `json:"called" said:"platform"`
	Look   string   `json:"look" said:"platform"`
	// Entries are what to enter there, Bring what to bring back from there.
	Entries []Entry `json:"entries,omitempty"`
	Bring   []Bring `json:"bring,omitempty"`
	// Asks is the question others ask the internet about it.
	Asks *Asks `json:"asks,omitempty"`
	// State is how it stands now; empty: only using it shows.
	State string `json:"state,omitempty"`
	// Says is what was found, and what it most likely is when it is wrong.
	Says string `json:"says,omitempty" said:"platform"`
	// Takes is how long it takes to show.
	Takes string `json:"takes,omitempty" said:"platform"`
	Read  *Read  `json:"read,omitempty"`
}

// States of a step.
const (
	Done    = "done"
	Missing = "missing"
	Wrong   = "wrong"
	Unknown = "unknown"
)

// Entry is one thing to enter: a DNS record, a name for an address, a rule.
type Entry struct {
	For    string  `json:"for,omitempty" said:"platform"`
	Fields []Field `json:"fields"`
	State  string  `json:"state,omitempty"`
	// Note is what to mind with this one.
	Note string `json:"note,omitempty" said:"platform"`
	// Now is what is there instead.
	Now []string `json:"now,omitempty"`
}

// Field is one field of a form.
type Field struct {
	Label string `json:"label" said:"platform"`
	Value string `json:"value"`
	// Whole is the same with the domain: some forms add it, some want it.
	Whole string `json:"whole,omitempty"`
}

// Bring is something to copy there and paste here.
type Bring struct {
	Label string `json:"label" said:"platform"`
	Like  string `json:"like" said:"platform"`
}

// Asks is the question behind a step, as others ask it.
type Asks struct {
	Who      string   `json:"who" said:"platform"`
	Question string   `json:"question" said:"platform"`
	Should   string   `json:"should"`
	Now      []string `json:"now,omitempty"`
}

// Read is where it is explained at length, by nobody who sells it.
type Read struct {
	En string `json:"en"`
	De string `json:"de"`
}

// Names of the steps.
const (
	Address     = "address"
	MailRecords = "mail-records"
	ReverseDNS  = "reverse-dns"
	MailPort    = "mail-port"
	Ports       = "ports"
	Storage     = "backup-storage"
	FileServer  = "backup-server"
	Mailbox     = "mailbox"
	AIKey       = "ai-key"
)

// All are the steps there are.
var All = []string{Address, MailRecords, ReverseDNS, MailPort, Ports, Storage, FileServer, Mailbox, AIKey}

// Of is what stays the same of a step, whoever does it; nil for one there is
// not. What to enter and how it stands comes from the cell.
func Of(step string) *Step {
	atHost := "At the company you rent the server from. Not where you bought the domain. If the server stands in your office, at your internet provider."
	atDomain := "Where you manage your domain. That is mostly where you bought it; the yearly bill for the domain names the company."
	dnsWords := []string{"DNS", "DNS settings", "DNS records", "Zone", "Name server settings"}
	dnsLook := "Open your domain there, then its DNS settings. You see a list of entries with a type, a name and a value. Add one, and leave the others as they are."
	dnsTakes := "Mostly a few minutes, at worst a day."
	dnsRead := &Read{En: "https://en.wikipedia.org/wiki/Domain_Name_System", De: "https://de.wikipedia.org/wiki/Domain_Name_System"}
	var s Step
	switch step {
	case Address:
		s = Step{Title: "Lead your domain to your server",
			Why:     "A browser only knows the name. The internet has to tell it which server that is, like a phone book tells a number. One entry with a star does it for every app at once.",
			Without: "Nobody can open the apps, and there are no certificates.",
			Where:   atDomain, Called: dnsWords, Look: dnsLook, Takes: dnsTakes, Read: dnsRead}
	case MailRecords:
		s = Step{Title: "Tell the internet who sends your mail",
			Why:     "Anyone can write your address on a mail. These entries say which server really sends for you, and where mail to you goes.",
			Without: "Your mail lands in spam, and mail to you does not arrive here.",
			Where:   atDomain, Called: dnsWords, Look: dnsLook, Takes: dnsTakes,
			Read: &Read{En: "https://en.wikipedia.org/wiki/Email_authentication", De: "https://de.wikipedia.org/wiki/Sender_Policy_Framework"}}
	case ReverseDNS:
		s = Step{Title: "Give your server's address its name",
			Why:     "Anyone can rent a server and send mail in your name. So before Gmail or Outlook take a mail, they look up which name belongs to the address it comes from. It has to be the name of your mail server.",
			Without: "Your mail lands in spam or is refused. Everything else works.",
			Where:   atHost, Called: []string{"Reverse DNS", "rDNS", "PTR", "PTR record"},
			Look:  "Open your server there and find its IPv4 address, mostly under network or IP addresses. The name stands beside it and can be changed. If you find nothing, support sets it for you.",
			Takes: "Mostly a few minutes, at worst a day.",
			Read:  &Read{En: "https://en.wikipedia.org/wiki/Reverse_DNS_lookup", De: "https://de.wikipedia.org/wiki/Reverse_DNS"}}
	case MailPort:
		s = Step{Title: "Let your server send mail",
			Why:     "Mail servers hand each other mail on port 25. Many companies keep it closed on new servers, so that nobody sends spam from them.",
			Without: "Mail from your own server does not leave it. Until then the platform can send through a mailbox you have.",
			Where:   atHost, Called: []string{"Port 25", "Outgoing mail", "SMTP", "Firewall"},
			Look:  "Look at the server's firewall first: is there a rule that blocks outgoing mail? Remove it. If there is none, write to support and ask them to open port 25. Some do it only after the first paid bill.",
			Takes: "At once with a rule of the firewall, up to a few days with support.",
			Read:  &Read{En: "https://en.wikipedia.org/wiki/Simple_Mail_Transfer_Protocol", De: "https://de.wikipedia.org/wiki/Simple_Mail_Transfer_Protocol"}}
	case Ports:
		s = Step{Title: "Open the way to your server",
			Why:     "A firewall lets in only what a rule allows. Each service has a number of its own there, the port.",
			Without: "What comes through a closed port does not arrive.",
			Where:   atHost, Called: []string{"Firewall", "Security group", "Port forwarding", "Inbound rules"},
			Look:  "Open your server there, then its firewall. Add a rule for incoming traffic for each line below, from anywhere. In an office, the router forwards the ports to the server.",
			Takes: "At once.",
			Read:  &Read{En: "https://en.wikipedia.org/wiki/Firewall_(computing)", De: "https://de.wikipedia.org/wiki/Firewall"}}
	case Storage:
		s = Step{Title: "Get storage for the backups",
			Why:     "If the server breaks, its backups must not be gone with it. So they go to another place, encrypted before they leave.",
			Without: "Without a second place there is no way back after a lost server.",
			Where:   "At any company that offers cloud storage with an S3 interface. Most that rent out servers do. Best is another company or at least another city than your server's.",
			Called:  []string{"Object storage", "S3", "S3 credentials", "Access keys"},
			Look:    "Switch object storage on. Then make keys for it, mostly under access keys or S3 credentials. The secret key shows only once, so leave the page open until it is here.",
			Bring: []Bring{
				{Label: "Address (Endpoint)", Like: "looks like https://s3.example.com, without the folder's name"},
				{Label: "Access key", Like: "like a user name"},
				{Label: "Secret key", Like: "like a password"}},
			Read: &Read{En: "https://en.wikipedia.org/wiki/Object_storage", De: "https://de.wikipedia.org/wiki/Objektspeicher"}}
	case FileServer:
		s = Step{Title: "Get storage for the backups",
			Why:     "If the server breaks, its backups must not be gone with it. So they go to another place, encrypted before they leave.",
			Without: "Without a second place there is no way back after a lost server.",
			Where:   "At the company you rent the storage from, or in the settings of your own storage device.",
			Called:  []string{"Storage box", "Backup space", "SFTP", "SSH access"},
			Look:    "Open the storage there. Its page names the server and the user. Allow access with SFTP or SSH, also from outside. If you can add a second user with a folder of its own, take that one: then the backups see nothing else.",
			Bring: []Bring{
				{Label: "Host", Like: "looks like backup.example.com"},
				{Label: "User", Like: "often a letter and numbers"},
				{Label: "Password", Like: "the one of this user, not of your account there"},
				{Label: "Port", Like: "22, unless the page names another"}},
			Read: &Read{En: "https://en.wikipedia.org/wiki/SSH_File_Transfer_Protocol", De: "https://de.wikipedia.org/wiki/SSH_File_Transfer_Protocol"}}
	case Mailbox:
		s = Step{Title: "Lend a mailbox to send from",
			Why:     "Invites, new passwords and warnings go out by mail. The platform sends them through a mailbox you have, like a mail program does.",
			Without: "You hand over each invite yourself, and warnings stay in the console.",
			Where:   "Where your mail is today.",
			Called:  []string{"SMTP", "Outgoing server", "Mail program settings", "App password"},
			Look:    "Look for the settings for mail programs such as Outlook or Thunderbird. You need those of the outgoing server. If you sign in there with a second step, make an app password and take that instead of your own.",
			Bring: []Bring{
				{Label: "Server", Like: "looks like smtp.example.com"},
				{Label: "Port", Like: "465 or 587"},
				{Label: "Login", Like: "mostly the mail address"},
				{Label: "Password", Like: "of the mailbox, or an app password"}},
			Read: &Read{En: "https://en.wikipedia.org/wiki/Simple_Mail_Transfer_Protocol", De: "https://de.wikipedia.org/wiki/Simple_Mail_Transfer_Protocol"}}
	case AIKey:
		s = Step{Title: "Get a key for the AI",
			Why:     "The agents think with an AI model of a provider you choose. The key lets them in, and you pay the provider for what they use.",
			Without: "The platform runs, but no agent answers.",
			Where:   "At the AI provider, in the part for developers. That is mostly another page than the chat, and a chat subscription does not count there.",
			Called:  []string{"API keys", "API", "Developer platform", "Console"},
			Look:    "Add some credit first, under billing. Then make a key under API keys. It shows only once, so copy it right away.",
			Bring:   []Bring{{Label: "Key", Like: "a long row of letters and numbers"}},
			Read:    &Read{En: "https://en.wikipedia.org/wiki/API_key", De: "https://de.wikipedia.org/wiki/Programmierschnittstelle"}}
	default:
		return nil
	}
	s.Step = step
	return &s
}

// NameServers looks up who answers for a name; *net.Resolver.
type NameServers interface {
	LookupNS(ctx context.Context, name string) ([]*net.NS, error)
}

// Keeper finds the zone a name lies in and the domain of the servers that
// answer for it. A company often runs them under its own name, so it tells
// people, and even more an AI, where to go. Empty where nobody answers.
func Keeper(ctx context.Context, dns any, name string) (zone, keeper string) {
	ns, ok := dns.(NameServers)
	if !ok {
		return "", ""
	}
	name = strings.TrimPrefix(strings.TrimSuffix(name, "."), "*.")
	for strings.Contains(name, ".") {
		// The servers of a whole ending such as co.uk are nobody's company.
		if end, icann := publicsuffix.PublicSuffix(name); icann && end == name {
			return "", ""
		}
		if all, err := ns.LookupNS(ctx, name); err == nil && len(all) > 0 {
			host := strings.ToLower(strings.TrimSuffix(all[0].Host, "."))
			if d, err := publicsuffix.EffectiveTLDPlusOne(host); err == nil {
				host = d
			}
			return name, host
		}
		_, name, _ = strings.Cut(name, ".")
	}
	return "", ""
}

// Reverse is the name under which the internet looks up whose an address is.
func Reverse(address string) string {
	a, err := netip.ParseAddr(address)
	if err != nil || !a.Is4() {
		return ""
	}
	b := a.As4()
	return net.IPv4(b[3], b[2], b[1], b[0]).String() + ".in-addr.arpa"
}

// Record is a DNS record as a provider's form asks for it: zone is the domain
// it is about there, which many forms add to the name by themselves.
func Record(kind, name, value, zone string) Entry {
	n := Field{Label: "Name", Value: name}
	switch {
	case zone == "":
	case name == zone:
		n.Value, n.Whole = "@", name
	case strings.HasSuffix(name, "."+zone):
		n.Value, n.Whole = strings.TrimSuffix(name, "."+zone), name
	}
	e := Entry{Fields: []Field{{Label: "Type", Value: kind}, n}}
	if prio, host, ok := strings.Cut(value, " "); ok && kind == "MX" {
		e.Fields = append(e.Fields, Field{Label: "Value", Value: host}, Field{Label: "Priority", Value: prio})
		return e
	}
	e.Fields = append(e.Fields, Field{Label: "Value", Value: value})
	return e
}
