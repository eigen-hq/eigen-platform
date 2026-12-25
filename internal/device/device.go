// Package device is the one program on a person's computer (E-830): it
// tells the cell how the computer is, carries out what the company set for
// it and keeps itself up to date. What it can do is this file: whatever is
// not a field of Report it never tells, and whatever is not a field of
// Wants the cell cannot ask of it.
//
// This file is the same on every system. A system joins by implementing
// System (linux.go).
package device

import "time"

// Report is everything a computer tells. A nil value is one it could not
// tell.
type Report struct {
	Name      string     `json:"name"`
	Vendor    string     `json:"vendor,omitempty"`
	Model     string     `json:"model,omitempty"`
	Serial    string     `json:"serial,omitempty"`
	OS        string     `json:"os"`
	Version   string     `json:"version,omitempty"`
	Encrypted *bool      `json:"encrypted,omitempty"`
	Updated   *time.Time `json:"updated,omitempty"`
	Restart   *bool      `json:"restart,omitempty"`
	Size      int64      `json:"size,omitempty"`
	Free      int64      `json:"free,omitempty"`
	// Done is how far it is with what the company set.
	Done Done `json:"done"`
}

// Done is how far a computer is with its Wants.
type Done struct {
	// Apps are the company's apps it was told to have: "" when it is there,
	// "coming" while it installs, else why it did not work. Other programs
	// are never named.
	Apps map[string]string `json:"apps,omitempty"`
	// Failed says of a setting (updates, screen, wifi, shut, lock, program)
	// why it did not work.
	Failed map[string]string `json:"failed,omitempty"`
	// Locked and Shut are whether it is locked, and whether it keeps the
	// company's apps closed.
	Locked bool `json:"locked,omitempty"`
	Shut   bool `json:"shut,omitempty"`
	// Erasing is the last thing a computer says.
	Erasing bool `json:"erasing,omitempty"`
}

// Coming is an app on its way.
const Coming = "coming"

// Wants is everything the cell can ask of a computer. It comes whole with
// every answer, so a computer that was away catches up with one.
type Wants struct {
	// Off is true when the cell knows no such computer or devices are
	// switched off: the computer then lets go of what the company set. A
	// lock stays.
	Off bool `json:"off,omitempty"`
	// Apps are ids of apps in the store the system installs from.
	Apps []string `json:"apps,omitempty"`
	// Updates has it install the system's updates by itself, once a day.
	Updates bool `json:"updates,omitempty"`
	// Screen is after how many idle minutes the screen locks; 0 leaves it
	// to the person.
	Screen int   `json:"screen,omitempty"`
	WiFi   *WiFi `json:"wifi,omitempty"`
	// Shut are the addresses of the company it must not open.
	Shut []string `json:"shut,omitempty"`
	// Lock is the message on a locked computer.
	Lock  string `json:"lock,omitempty" said:"platform"`
	Erase bool   `json:"erase,omitempty"`
	// Tell is a notice for the person in front of it, shown once per ID.
	Tell *Notice `json:"tell,omitempty"`
	// Program is the SHA-256 of the program it should be.
	Program string `json:"program,omitempty"`
}

// WiFi is the company's wireless network.
type WiFi struct {
	Name     string `json:"name"`
	Password string `json:"password"`
}

// Notice is one message on the computer's screen.
type Notice struct {
	ID    string `json:"id"`
	Title string `json:"title" said:"platform"`
	Text  string `json:"text" said:"platform"`
}

// Join is what a computer sends to join, with the code its person got.
type Join struct {
	Code string `json:"code"`
	// Host is the hardware's id: the same computer joining again is the
	// same device.
	Host string `json:"host"`
}

// Config is what the package puts on the computer.
type Config struct {
	// Host is the cell's API.
	Host string `json:"host"`
	Code string `json:"code"`
}

// System is one operating system. Every call is safe to repeat, and asks
// for the whole of what should be.
type System interface {
	Facts() Report
	// ID names the hardware.
	ID() string
	// Lock ends every session and lets nobody but root sign in; "" undoes it.
	Lock(message string) error
	// Shut keeps these addresses closed; none opens them all.
	Shut(hosts []string) error
	// Screen locks the screen after idle minutes; 0 undoes it.
	Screen(minutes int) error
	// WiFi knows the network; nil forgets it.
	WiFi(*WiFi) error
	// Tell shows a notice to whoever is signed in; an error when nobody is.
	Tell(Notice) error
	// Apps are the installed ones of the store.
	Apps() (map[string]bool, error)
	Install(app string) error
	Remove(app string) error
	// Update installs the system's updates and those of the store's apps.
	Update() error
	// Erase makes everything on the computer unreadable, for good. It does
	// not come back.
	Erase() error
}
