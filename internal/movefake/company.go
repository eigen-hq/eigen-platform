// Package movefake plays Microsoft 365 and Google Workspace for the tests of
// a company's move into the cell (E-960): the sign-in, the directory, and
// each person's mail, calendars, contacts and files, in the shapes of
// Microsoft Graph and Google's APIs. It holds one made-up company, refuses
// what the real services refuse (a missing right, a wrong token), answers in
// pages, slows callers down now and then, and notes every call that would
// change something, so a test can prove that a move only reads. No binary of
// the platform imports it.
package movefake

import (
	"bytes"
	"fmt"
	"strings"
	"time"
)

// Company is what the made-up company keeps at its old provider.
type Company struct {
	Name, Domain string
	People       []*Person
	Groups       []*Group
	// Shared are the places files lie in that belong to nobody alone: a
	// shared drive at Google, a site at Microsoft.
	Shared []*Drive
}

// Person is one account with a mailbox. Purpose "shared" and "room" are
// mailboxes nobody signs in to.
type Person struct {
	ID, Name, Address string
	Aliases           []string
	Purpose           string // user, shared, room
	Admin, Locked     bool
	Mail              []*Message
	Events            []*Event
	Contacts          []*Contact
	Drive             *Drive
	// Away is the text of the automatic reply, "" while it is off.
	Away string
}

// Group is an address several people read.
type Group struct {
	ID, Name, Address string
	Members           []string
	// Outside are members who are not people of the company.
	Outside []string
}

// Message is one mail in one folder; nested folders are "A/B".
type Message struct {
	ID, Folder   string
	Subject      string
	From, To     string
	At           time.Time
	Read, Marked bool
	Raw          []byte
}

// Event is one entry of the calendar.
type Event struct {
	ID, UID, Title, Place string
	Start, End            time.Time
	AllDay                bool
	Weekly                int // how often it repeats, 0 for once
	Organizer             string
	Attendees             []string
	// Moved is the occurrence (0 is the first) that starts an hour later.
	Moved int
}

// Contact is one entry of the address book.
type Contact struct{ ID, First, Last, Mail, Phone, Firm string }

// Drive is a tree of files.
type Drive struct {
	ID, Name string
	Files    []*File
	Members  []string
}

// File is one file, its folders in Path. Native is the type of a document
// that exists only at Google (document, spreadsheet, form).
type File struct {
	ID, Path string
	Data     []byte
	Native   string
	Changed  time.Time
	// SharedWith are the people of the company and outside it who may open it.
	SharedWith []string
}

var base = time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)

// Sample is the company the tests move: each person has mails messages.
func Sample(domain string, mails int) *Company {
	c := &Company{Name: "Nordlicht Werbung GmbH", Domain: domain}
	at := func(n string) string { return n + "@" + domain }
	add := func(id, name string, p Person) *Person {
		p.ID, p.Name, p.Address = "u-"+id, name, at(id)
		if p.Purpose == "" {
			p.Purpose = "user"
		}
		c.People = append(c.People, &p)
		return &p
	}
	anna := add("anna.berger", "Anna Berger", Person{Admin: true, Aliases: []string{at("anna"), at("chefin")}, Away: "Ich bin bis Montag unterwegs."})
	ben := add("ben.koch", "Ben Koch", Person{})
	clara := add("clara.vogt", "Clara Vögt", Person{})
	add("dirk.alt", "Dirk Alt", Person{Locked: true})
	info := add("info", "Info", Person{Purpose: "shared"})
	add("raum-elbe", "Raum Elbe", Person{Purpose: "room"})
	c.Groups = []*Group{{ID: "g-vertrieb", Name: "Vertrieb", Address: at("vertrieb"), Members: []string{anna.Address, ben.Address}, Outside: []string{"agentur@partner.example"}}}

	folders := []string{"Inbox", "Inbox", "Inbox", "Sent", "Kunden/Müller & Söhne", "Archive"}
	for _, p := range []*Person{anna, ben, clara, info} {
		n := mails
		if p == info {
			n = min(mails, 4)
		}
		for i := range n {
			f := folders[i%len(folders)]
			from, to := "kunde"+fmt.Sprint(i%7)+"@kunde.example", p.Address
			if f == "Sent" {
				from, to = to, from
			}
			p.Mail = append(p.Mail, NewMessage(p, i, f, from, to, i%3 != 0, i%5 == 0))
		}
		p.Contacts = []*Contact{
			{ID: "c-1", First: "Jürgen", Last: "Müller", Mail: "mueller@kunde.example", Phone: "+49 40 1234567", Firm: "Müller & Söhne"},
			{ID: "c-2", First: "Eva", Last: "Lund", Mail: "eva@partner.example", Phone: "+45 1234", Firm: "Partner ApS"},
		}
		if p == info {
			p.Contacts = nil
		}
	}
	day := base.AddDate(0, 0, 7)
	anna.Events = []*Event{
		{ID: "e-1", UID: "ev1@" + domain, Title: "Termin mit Müller & Söhne", Place: "Hafenstraße 1", Start: day, End: day.Add(time.Hour), Organizer: anna.Address, Attendees: []string{"mueller@kunde.example", ben.Address}},
		{ID: "e-2", UID: "ev2@" + domain, Title: "Jour fixe", Start: day.AddDate(0, 0, 1), End: day.AddDate(0, 0, 1).Add(30 * time.Minute), Weekly: 6, Moved: 2, Organizer: anna.Address, Attendees: []string{ben.Address}},
		{ID: "e-3", UID: "ev3@" + domain, Title: "Betriebsausflug", Start: day.AddDate(0, 0, 3).Truncate(24 * time.Hour), End: day.AddDate(0, 0, 4).Truncate(24 * time.Hour), AllDay: true, Organizer: anna.Address},
	}
	ben.Events = []*Event{{ID: "e-1", UID: "ev1@" + domain, Title: "Termin mit Müller & Söhne", Place: "Hafenstraße 1", Start: day, End: day.Add(time.Hour), Organizer: anna.Address, Attendees: []string{"mueller@kunde.example", ben.Address}}}

	doc := func(id, path, text string, native string, with ...string) *File {
		return &File{ID: id, Path: path, Data: []byte(text), Native: native, Changed: base, SharedWith: with}
	}
	anna.Drive = &Drive{ID: "d-anna", Name: "OneDrive", Files: []*File{
		doc("f-a1", "Angebote/Müller & Söhne 2026.txt", "Angebot über 12 Anzeigen", "", ben.Address),
		doc("f-a2", "Angebote/Alt/Notiz.txt", "alt", ""),
		{ID: "f-a3", Path: "Fotos/Messe.bin", Data: bytes.Repeat([]byte("0123456789abcdef"), 40_000), Changed: base},
		doc("f-a4", "Budget", "Budget 2027", "spreadsheet"),
		doc("f-a5", "Umfrage", "", "form"),
	}}
	ben.Drive = &Drive{ID: "d-ben", Name: "OneDrive", Files: []*File{doc("f-b1", "Liste.csv", "a;b\n1;2\n", "")}}
	clara.Drive = &Drive{ID: "d-clara", Name: "OneDrive"}
	c.Shared = []*Drive{{ID: "s-vertrieb", Name: "Vertrieb", Members: []string{anna.Address, ben.Address}, Files: []*File{
		doc("f-s1", "Preise/Preisliste.txt", "Anzeige: 100 Euro", ""), doc("f-s2", "Vorlage.txt", "Sehr geehrte Damen und Herren", "")}}}
	return c
}

// NewMessage is mail number i of p in folder.
func NewMessage(p *Person, i int, folder, from, to string, read, marked bool) *Message {
	m := &Message{ID: fmt.Sprintf("%s-m%04d", p.ID, i), Folder: folder, Subject: fmt.Sprintf("Anfrage %d für die Anzeige", i), From: from, To: to,
		At: base.Add(time.Duration(i) * time.Hour), Read: read, Marked: marked}
	var b strings.Builder
	fmt.Fprintf(&b, "From: %s\r\nTo: %s\r\nSubject: =?utf-8?q?Anfrage_%d_f=C3=BCr_die_Anzeige?=\r\nDate: %s\r\nMessage-ID: <%s@old.example>\r\nMIME-Version: 1.0\r\n",
		from, to, i, m.At.Format(time.RFC1123Z), m.ID)
	if i%4 == 0 {
		fmt.Fprintf(&b, "Content-Type: multipart/mixed; boundary=\"b%d\"\r\n\r\n--b%d\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nAnbei die Datei.\r\n--b%d\r\nContent-Type: application/pdf; name=\"Anzeige.pdf\"\r\nContent-Disposition: attachment; filename=\"Anzeige.pdf\"\r\nContent-Transfer-Encoding: base64\r\n\r\nJVBERi0xLjQK\r\n--b%d--\r\n", i, i, i, i)
	} else {
		fmt.Fprintf(&b, "Content-Type: text/plain; charset=utf-8\r\n\r\nGuten Tag, wir hätten gern Anzeige Nummer %d.\r\n", i)
	}
	m.Raw = []byte(b.String())
	return m
}

func (c *Company) person(key string) *Person {
	for _, p := range c.People {
		if p.ID == key || strings.EqualFold(p.Address, key) {
			return p
		}
	}
	return nil
}

func (c *Company) drive(id string) *Drive {
	for _, p := range c.People {
		if p.Drive != nil && p.Drive.ID == id {
			return p.Drive
		}
	}
	for _, d := range c.Shared {
		if d.ID == id {
			return d
		}
	}
	return nil
}

// node is a file or a folder of a drive as the providers list them.
type node struct {
	id, name, parent string
	file             *File
	children         int
}

// tree is the drive's nodes, folders made from the files' paths; the root's
// id is "root-<drive>".
func (d *Drive) tree() []*node {
	root := "root-" + d.ID
	seen := map[string]*node{}
	var out []*node
	put := func(n *node) {
		out = append(out, n)
		if p := seen[n.parent]; p != nil {
			p.children++
		}
	}
	for _, f := range d.Files {
		parent, path := root, ""
		parts := strings.Split(f.Path, "/")
		for _, dir := range parts[:len(parts)-1] {
			path += "/" + dir
			id := fmt.Sprintf("dir-%s-%x", d.ID, path)
			if seen[id] == nil {
				seen[id] = &node{id: id, name: dir, parent: parent}
				put(seen[id])
			}
			parent = id
		}
		put(&node{id: f.ID, name: parts[len(parts)-1], parent: parent, file: f})
	}
	return out
}

func (d *Drive) size() (n int64) {
	for _, f := range d.Files {
		n += int64(len(f.Data))
	}
	return n
}
