package switchover

import "time"

// Work is what internal/program/mover does now, as the platform API tells it: the whole
// of it each time, so a mover that restarts goes on where it was.
type Work struct {
	// ID names the move; another one starts from nothing.
	ID     string `json:"id"`
	Access Access `json:"access"`
	// Domain is the mail domain the mailboxes here have now.
	Domain string `json:"domain"`
	// Round counts the times the platform asked for everything once more:
	// a part that ended in an earlier one starts again now.
	Round   int      `json:"round"`
	Errands []Errand `json:"errands"`
}

// Errand is what the mover copies of one account or one team's files.
type Errand struct {
	// Key names it in the report: the address, or the drive's id.
	Key string `json:"key"`
	// Mailbox is the name of the mailbox here, "" for none.
	Mailbox string `json:"mailbox,omitempty"`
	// Files is the person's WebDAV folder in the app that keeps files, ""
	// while there is none to fill; Folder is the new folder in it.
	Files  string `json:"files,omitempty"`
	Folder string `json:"folder,omitempty"`
	// Vendor is the app's own kind of WebDAV, as rclone names it, "" for
	// none.
	Vendor string `json:"vendor,omitempty"`
	// Reader is whom Google reads the files as, Drive the id of what is
	// read: a person's at Microsoft, a team's at both.
	Reader string `json:"reader,omitempty"`
	Drive  string `json:"drive,omitempty"`
	Team   bool   `json:"team,omitempty"`
	// Dates tells that an app of the person takes calendars and contacts.
	Dates bool `json:"dates,omitempty"`
	// Quiet is the header ("Name: value") that keeps that app from writing
	// to the guests of an event it is handed; "" where it has none.
	Quiet string `json:"quiet,omitempty"`
}

// What a part is up to.
const (
	Waiting = "waiting"
	Running = "running"
	Done    = "done"
	Failed  = "failed"
)

// Part is how far the mail, the files or the calendars of one errand are.
type Part struct {
	State string `json:"state"`
	// Read and Here count what was read at the provider and what arrived.
	Read int64 `json:"read"`
	Here int64 `json:"here"`
	// Bytes is what arrived, for files.
	Bytes int64 `json:"bytes,omitempty"`
	// Events and Contacts come with the mail.
	Events   int64 `json:"events,omitempty"`
	Contacts int64 `json:"contacts,omitempty"`
	// Left names what does not come along, at most a few, LeftOver how many
	// there are.
	Left     []string `json:"left,omitempty"`
	LeftOver int      `json:"leftOver,omitempty"`
	// Raw is why it failed, as the tool said it.
	Raw string `json:"raw,omitempty"`
	// Short: the last time it came to an end, not all of it had come. It
	// stays while the next try runs. The API knows it, not the mover.
	Short bool `json:"short,omitempty"`
	// Round is the round it last came to its end in, At when.
	Round int        `json:"round"`
	At    *time.Time `json:"at,omitempty"`
}

// Progress is one errand's parts; nil: nothing of it to copy.
type Progress struct {
	Mail  *Part `json:"mail,omitempty"`
	Files *Part `json:"files,omitempty"`
	Dates *Part `json:"dates,omitempty"`
}

// Report is what the mover tells with each question for work.
type Report struct {
	ID       string              `json:"id"`
	Progress map[string]Progress `json:"progress"`
	// Trouble is why the mail tool does not run at all.
	Trouble string `json:"trouble,omitempty"`
}

// How the mover asks the API for a request to a person's app: the request
// itself, sent as a POST with these headers, and the app's answer comes
// back as it is.
const (
	MethodHeader = "Cell-App-Method"
	PathHeader   = "Cell-App-Path"
	ErrandHeader = "Cell-Errand"
)
