package api

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
	"github.com/eigen-hq/eigen-platform/internal/switchover"
)

// What people, agents and people's own assistants read of a move (E-960):
// what it says about itself in plain words, one thing to do, and then who
// and what comes along, down to each mailbox.

type switchView struct {
	// Mail: the cell runs its own mail server, so mailboxes can come along.
	Mail bool `json:"mail"`
	// Page is the console's page for it, for whoever is not looking at it.
	Page string `json:"page"`
	// Move is the one under way, or the last; nil before the first.
	Move *moveOver `json:"move"`
	// Found is the provider that keeps the caller's company mail today, by
	// the mail servers its domain names; only while no move is known. A
	// private mailbox there has nothing to move.
	Found string `json:"found,omitempty"`
}

type moveOver struct {
	Provider string `json:"provider"`
	// Title is what people call the provider, Folder what it calls files.
	Title  string `json:"title"`
	Folder string `json:"folder"`
	Stage  string `json:"stage"`
	// Says is where it stands, What what that means, Next the one thing to
	// do now; nil while the platform works alone.
	Says string `json:"says" said:"platform"`
	What string `json:"what" said:"platform"`
	Next *Step  `json:"next,omitempty"`
	// Steps is all the administrator does to let the cell in, in order:
	// what a conversation hands them.
	Steps []string `json:"steps,omitempty" said:"platform"`
	// Trouble is what stands in the way, as failures are answered.
	Trouble *switchTrouble `json:"trouble,omitempty"`

	By      string    `json:"by"`
	Started time.Time `json:"started"`
	// Connect is the way in while the admin has not opened it.
	Connect *switchConnectView `json:"connect,omitempty"`

	Company string `json:"company,omitempty"`
	Domain  string `json:"domain,omitempty"`
	// Percent is how much of everything is here.
	Percent int             `json:"percent"`
	Totals  switchTotals    `json:"totals"`
	Room    *switchRoomView `json:"room,omitempty"`
	People  []moverPerson   `json:"people"`
	Teams   []moverTeam     `json:"teams"`
	// App is the app the files go to; nil: none keeps files yet, and
	// Suggest is the one of the catalog that would.
	App     *switchApp `json:"app,omitempty"`
	Suggest *switchApp `json:"suggest,omitempty"`
	// FilesThere: no app here took the files, so all of them are still at the
	// provider, whatever else came over.
	FilesThere bool `json:"filesThere,omitempty"`
	// Stays is what does not come along, in plain words.
	Stays []string `json:"stays" said:"platform"`

	// Records are the entries at the company's domain. Proof is the one
	// needed before the switch; the others change on the day.
	Records []switchRecord `json:"records"`
	Proven  bool           `json:"proven"`

	Copying *time.Time `json:"copying,omitempty"`
	Here    *time.Time `json:"here,omitempty"`
	// Missing: some of it did not come over yet although it was tried.
	// WaitsFor is the app the files wait for, by its name.
	WaitsFor string     `json:"waitsFor,omitempty"`
	Missing  bool       `json:"missing,omitempty"`
	Switched *time.Time `json:"switched,omitempty"`
	Arrives  *time.Time `json:"arrives,omitempty"`
	// Ends is when it ends by itself.
	Ends    *time.Time `json:"ends,omitempty"`
	Ended   *time.Time `json:"ended,omitempty"`
	Stopped bool       `json:"stopped,omitempty"`
	// Left: the cell's access at the provider is gone. RemoveAt is where to
	// take it away by hand if not.
	Left     bool   `json:"left"`
	RemoveAt string `json:"removeAt,omitempty"`

	// down: the app for the files does not run right now. shut: somebody may
	// not open it.
	down, shut bool
}

type switchConnectView struct {
	Way string `json:"way"`
	// Code is entered at URL; Link is opened instead.
	Code    string     `json:"code,omitempty"`
	URL     string     `json:"url,omitempty"`
	Expires *time.Time `json:"expires,omitempty"`
	Link    string     `json:"link,omitempty"`
	// Script is pasted into Google's own shell at Shell.
	Script string `json:"script,omitempty"`
	Shell  string `json:"shell,omitempty"`
	// Allow is the page where the admin allows the key.
	Allow string `json:"allow,omitempty"`
}

type switchTotals struct {
	People    int   `json:"people"`
	Shared    int   `json:"shared"`
	Teams     int   `json:"teams"`
	Mails     int64 `json:"mails"`
	MailBytes int64 `json:"mailBytes"`
	FileBytes int64 `json:"fileBytes"`
	MailsHere int64 `json:"mailsHere"`
	FilesHere int64 `json:"filesHere"`
	Events    int64 `json:"events"`
	Contacts  int64 `json:"contacts"`
}

type switchApp struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	URL   string `json:"url,omitempty"`
}

type switchRecord struct {
	dnsRecord
	// When is now (harmless, and needed before the switch) or day.
	When string `json:"when"`
}

type moverPerson struct {
	Address string   `json:"address"`
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`
	Aliases []string `json:"aliases,omitempty"`
	Members []string `json:"members,omitempty"`
	Take    bool     `json:"take"`
	// Why says why the platform would leave them out, or what to know.
	Why string `json:"why,omitempty" said:"platform"`
	// Username is who they are here; Had: they had an account before.
	Username  string `json:"username,omitempty"`
	Had       bool   `json:"had,omitempty"`
	Mails     int64  `json:"mails"`
	MailBytes int64  `json:"mailBytes"`
	FileBytes int64  `json:"fileBytes"`
	// State is waiting, copying, here or trouble; Says one line about it.
	State   string         `json:"state"`
	Says    string         `json:"says,omitempty" said:"platform"`
	Trouble *switchTrouble `json:"trouble,omitempty"`

	switchover.Progress
	// Invited is when their invite went out; NoInvite: none could, so an
	// admin gives them a first password.
	Invited  *time.Time `json:"invited,omitempty"`
	NoInvite bool       `json:"noInvite,omitempty"`
}

type moverTeam struct {
	ID        string           `json:"id"`
	Name      string           `json:"name"`
	Take      bool             `json:"take"`
	FileBytes int64            `json:"fileBytes"`
	Members   []string         `json:"members,omitempty"`
	Keeper    string           `json:"keeper,omitempty"`
	State     string           `json:"state"`
	Says      string           `json:"says,omitempty" said:"platform"`
	Unshared  []string         `json:"unshared,omitempty"`
	Files     *switchover.Part `json:"files,omitempty"`
}

func (s *Server) getSwitchover(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	o, err := s.ownMail(ctx)
	if err != nil {
		return err
	}
	v, err := s.lastSwitch(ctx)
	if err != nil {
		return err
	}
	out := switchView{Mail: o != nil && s.Mailboxes != nil, Page: s.movePage()}
	if v != nil {
		if out.Move, err = s.viewSwitch(ctx, v, out.Mail); err != nil {
			return err
		}
	} else {
		users, err := s.Identity.ListUsers(ctx)
		if err != nil {
			return identityError(err)
		}
		if email := addressOf(users, c); ownDomain(email) != "" {
			out.Found = switchFrom(s.mailAtOf(ctx, email))
		}
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// switchFrom is the provider a move can start from, "" for any other.
func switchFrom(at *mailAt) string {
	switch {
	case at == nil:
	case at.At == "Microsoft 365":
		return switchover.Microsoft
	case at.At == "Google":
		return switchover.Google
	}
	return ""
}

func (s *Server) movePage() string { return "https://console." + s.Domain + "/move" }

func (s *Server) viewSwitch(ctx context.Context, v *switchRun, mail bool) (*moveOver, error) {
	m := &moveOver{Provider: v.Provider, Title: v.title(), Folder: v.folder(), Stage: v.Stage, Trouble: v.Trouble, By: v.By, Started: v.Started,
		Company: v.Company, Domain: v.Domain, People: []moverPerson{}, Teams: []moverTeam{}, Stays: v.stays(), Records: []switchRecord{},
		Copying: v.Copying, Here: v.Here, Switched: v.Switched, Arrives: v.Arrives, Ended: v.Ended, Stopped: v.Stopped, Left: v.Left}
	if v.Stage == switchConnect {
		c := &switchConnectView{Way: v.Way, Link: v.Link, Allow: v.Allow}
		if v.Code != nil {
			c.Code, c.URL, c.Expires = v.Code.Code, v.Code.URL, &v.Code.Expires
		}
		if v.Provider == switchover.Google {
			c.Shell = switchover.GoogleShell
			// The command carries the move's one-time code and is long: it is
			// copied from the page, never written off in a conversation.
			if v.Pass != "" && taskOf(ctx).Name == "" && ctx.Value(proposalTaskKey{}) == nil {
				name, err := cell.ReadCompany(ctx, s.Kube)
				if err != nil {
					return nil, err
				}
				name = cmp.Or(name, "your company")
				c.Script = switchover.GoogleScript("the server of "+name, "https://"+s.APIHost+"/v0/switchover/google", v.Pass)
			}
		}
		m.Connect = c
	}
	for i := range v.People {
		x := v.viewPerson(&v.People[i])
		m.People = append(m.People, x)
	}
	for i := range v.Teams {
		m.Teams = append(m.Teams, v.viewTeam(&v.Teams[i]))
	}
	if v.Ended != nil {
		// Nobody tries again.
		gone := "Not all of it came over. It is still at " + v.title() + ", and people can bring it along by hand."
		for i := range m.People {
			if m.People[i].State == overTrouble && m.People[i].Trouble == nil {
				m.People[i].Says = gone
			}
		}
		for i := range m.Teams {
			if m.Teams[i].State == overTrouble {
				m.Teams[i].Says = gone
			}
		}
	}
	m.Totals = v.totals()
	m.Percent = v.percent()
	for _, x := range v.Records {
		n := switchRecord{dnsRecord: x, When: "day"}
		if strings.Contains(x.Name, "._domainkey.") {
			n.When, m.Proven = "now", x.Set
		}
		// Its own name and the address's are the cell's, set long ago.
		if x.Type == "TXT" || x.Type == "MX" {
			m.Records = append(m.Records, n)
		}
	}
	m.Missing = v.moves() && len(v.missing()) > 0
	if !mail || !hasMail(v) {
		m.Proven = true // no mail comes along, so nothing has to be proven
	}
	if v.Stage == switchChoose {
		room, err := s.switchRoom(ctx, v)
		if err != nil {
			return nil, err
		}
		m.Room = room
	}
	if (v.runs() || v.filesThere() && !v.Stopped) && v.Stage != switchConnect && v.Stage != switchLook {
		app, _, err := s.filesApp(ctx, v.App)
		if err != nil {
			return nil, err
		}
		// An app that runs is one more step: until the driver took it for the
		// files, not one of them is on its way.
		m.FilesThere = v.filesThere() && (app == nil || v.moves() || v.Ended != nil)
		switch {
		case app != nil:
			m.App = &switchApp{Name: app.Name, Title: titleOf(app), URL: app.Status.URL}
			m.down, m.shut = !takesFiles(app), len(v.shut()) > 0
			if v.moves() && (m.FilesThere || m.down && v.filesOpen() || v.filesStuck()) {
				m.WaitsFor = m.App.Title
				v.waitFor(m)
			}
		case v.fileRoom() > 0:
			entries, err := s.catalog()
			if err != nil {
				return nil, err
			}
			soon, err := s.filesSoon(ctx, entries)
			if err != nil {
				return nil, err
			}
			if soon != nil {
				m.App = &switchApp{Name: soon.Name, Title: titleOf(soon), URL: soon.Status.URL}
				if v.Ended == nil {
					m.WaitsFor, m.down = m.App.Title, true
				}
			} else if i := slices.IndexFunc(entries, func(e cellv1.App) bool { return e.Annotations[cellv1.AnnotationDAV] != "" }); i >= 0 {
				m.Suggest = &switchApp{Name: entries[i].Name, Title: titleOf(&entries[i])}
			}
		}
		if m.FilesThere && v.Copying != nil {
			v.waitFor(m)
		}
	}
	if v.Stage == switchTrail {
		end := v.Switched.Add(trailMost)
		if v.Arrives != nil && !v.filesDue() {
			end = v.Arrives.Add(trailFor)
		}
		m.Ends = &end
	}
	if v.Ended != nil && !v.Left {
		m.RemoveAt = "https://entra.microsoft.com/#view/Microsoft_AAD_RegisteredApps/ApplicationsListBlade"
		if v.Provider == switchover.Google {
			m.RemoveAt = "https://admin.google.com/ac/owl/domainwidedelegation"
		}
	}
	s.sayWhere(m, v, mail)
	return m, nil
}

// sayWhere puts the move's stage into words, with the one thing to do.
func (s *Server) sayWhere(m *moveOver, v *switchRun, mail bool) {
	step := func(text, operation string) { m.Next = &Step{Text: text, Operation: operation} }
	page := s.movePage()
	switch v.Stage {
	case switchConnect:
		m.Says = "Let the cell in at " + m.Title
		m.What = "It only reads there. Nobody notices anything, and nothing changes at " + m.Title + "."
		switch {
		case v.Allow != "":
			m.Says = "One click at Google is left"
			m.What = "The key is here. Google wants you to allow it once; the page it opens is filled in already."
			step("Open the page and press Authorize. The platform sees it by itself.", "")
			m.Steps = []string{"Open " + page + " and press \"Open the page at Google\".", "Press \"Authorize\" there. It takes Google up to a few minutes to apply it, and the platform goes on by itself."}
		case v.Way == "script":
			step("Paste the command into Google's own window. It runs for about two minutes there.", "")
			m.Steps = []string{"Open " + page + " and press \"Copy the command and open Google\". Sign in there as a super administrator of your company.",
				"Paste the command into the black window at Google and press Enter. Google asks once whether its window may do this: press \"Authorize\". It runs for about two minutes and hands the cell a key that may only read.",
				"Back on the page, press \"Open the page at Google\" and there \"Authorize\". The platform goes on by itself."}
		case v.Way == "key" && v.Provider == switchover.Google:
			step("Choose the key file and enter the address you manage Google with.", "giveSwitchoverAccess")
			m.Steps = []string{"Open " + page + ", choose the key file and enter the address you manage Google with."}
		case v.Way == "key":
			step("Enter the tenant, the client id and the secret of the registration you made.", "giveSwitchoverAccess")
			m.Steps = []string{"Open " + page + " and enter the tenant, the client id and the secret of the registration you made."}
		case v.Link != "":
			step("Sign in with the link, then paste the address your browser ends at.", "giveSwitchoverAccess")
			m.Steps = []string{"Open " + page + ", press \"Open Microsoft\", sign in as a global administrator of your company and agree to what the cell may read.",
				"That tab then shows an error page at localhost. That is right, Microsoft ends this sign-in there: copy the whole address of that tab, go back to the page of the move and press \"Paste the address\"."}
		case v.Code != nil:
			step("Enter the code at Microsoft and sign in as an administrator. The platform goes on by itself.", "")
			m.Steps = []string{fmt.Sprintf("Open %s and enter the code %s. %s", v.Code.URL, v.Code.Code, codeLasts(v.Code.Expires.Sub(s.now()))),
				"Sign in as a global administrator of your company and agree to what the cell may read. The platform goes on by itself.",
				"If Microsoft does not take the code, " + page + " has another way."}
		default:
			step("Start again: you get a new code.", "startSwitchover")
		}
	case switchLook:
		m.Says = "Looking at what you have there"
		m.What = "Who works there, how much mail and which files. This takes a minute or two, longer for a large company. You can close this page."
	case switchChoose:
		t := m.Totals
		m.Says = fmt.Sprintf("%s can come along", count(t.People, "person", "people"))
		if t.Shared > 0 {
			m.Says = fmt.Sprintf("%s and %s can come along", count(t.People, "person", "people"), count(t.Shared, "shared mailbox", "shared mailboxes"))
		}
		m.What = "Everything is copied in the background while everyone goes on working at " + m.Title + ". Nobody notices, and you decide later when to switch."
		if m.FilesThere {
			m.What += " The files come along once there is an app here that keeps them."
		}
		if m.Room != nil && !m.Room.Fits {
			m.What = fmt.Sprintf("All of it needs about %s, and %s are free on this server. Connect or book another one first, or leave something out.", health.Bytes(m.Room.Needs), health.Bytes(m.Room.Free))
		}
		step("Start copying", "copySwitchover")
	case switchCopy:
		m.Says = fmt.Sprintf("%d %% is here", m.Percent)
		m.What = "Everyone goes on working at " + m.Title + ". What is new there comes over too."
		if left := v.left(s.now()); left > 0 {
			m.What = "About " + spell(left) + " to go. " + m.What
		}
		waits := m.WaitsFor != "" && (m.Percent > 0 || v.Here != nil)
		if waits {
			m.What = v.waiting(m, mail)
		}
		// A count that stands at nothing reads as if nothing went on (E-1334):
		// what goes on, and when one can tell how long it takes (E-1337).
		if m.Percent == 0 && !waits {
			m.Says = "Copying has begun"
			if v.Began == nil {
				m.Says = "Getting ready to copy"
			}
			m.What = v.doing() + " How long it takes shows as soon as a little of it is here. You can close this page, and everyone goes on working at " + m.Title + "."
		} else if coming := v.coming(); len(coming) > 0 && !waits {
			m.What += " On the way right now: " + some(coming, 2) + "."
		}
		if m.FilesThere && v.Here == nil && !waits && (m.App == nil || m.down) {
			m.What += " The files come along once there is an app here that keeps them."
			m.bringFiles(step)
		}
		switch {
		case v.Here == nil:
		case len(v.missing()) > 0:
			if m.Percent >= 90 {
				m.Says = "Almost everything is here"
			}
			if !waits {
				m.What = "Still missing: " + some(v.missing(), 3) + ". The platform tries again every few minutes. Nothing is lost, all of it is still at " + m.Title + "."
			}
			step("Give it a little time. If it stays like this, let the assistant look into it.", "")
		case v.filesWithout(m) != "":
			m.Says = "Almost everything is here"
			if m.FilesThere {
				m.Says = "Everything but the files is here"
			}
			m.What = v.filesWithout(m) + " You can also switch before that."
			m.bringFiles(step)
		case hasMail(v) && mail && !m.Proven && len(v.Records) > 0:
			m.Says = "Everything is here"
			m.What = "There is no hurry: what is new comes over too. Before you switch, " + v.Domain + " needs one more entry, and somebody else can add it for you."
			step("Add the entry where you manage your domain. The platform sees it within a minute or two.", "")
		default:
			m.Says = "Everything is here. Switch when it suits you"
			m.What = "What is new at " + m.Title + " keeps coming over until then. Evenings and Fridays are good moments: people find an invite in their mailbox and start here the next morning."
			step("Switch now", "switchOver")
		}
	case switchDay:
		m.Says = "Bringing over the last of it"
		m.What = "Then everyone gets an invite in the mailbox they know. This takes up to half an hour."
	case switchTrail:
		m.Says = "Your company works here now"
		switch {
		case (!hasMail(v) || !mail) && v.filesDue():
		case !hasMail(v) || !mail:
			m.What = "Everything is here."
			step("Finish the move", "finishSwitchover")
		case v.Arrives == nil:
			m.Says = "Now send your mail here"
			m.What = "New mail from outside still arrives at " + m.Title + ", and the platform brings it over every few minutes. Change the entries at your domain, and it arrives here right away."
			step("Change the entries where you manage your domain. The platform sees it by itself.", "")
		case v.filesDue():
			m.What = "New mail arrives here, and what still lands at " + m.Title + " comes over too."
		default:
			m.What = "New mail arrives here. What still lands at " + m.Title + " comes over for another week, then the platform removes its access there and the move is done."
		}
		if missing := v.missing(); len(missing) > 0 {
			m.What += " Still on the way: " + some(missing, 3) + "."
		}
		if files := v.filesWithout(m); files != "" {
			m.What += " " + files
		} else if m.App != nil && v.filesNew() {
			m.What += " The files are on their way into " + m.App.Title + "."
		}
		m.What = strings.TrimSpace(m.What)
		if m.Next == nil {
			m.bringFiles(step)
		}
	case switchDone:
		m.Says, m.What = "The move is done", "Everything that came along is yours and stays here. You can end the contract with "+m.Title+" when you are ready."
		switch behind := v.behind(); {
		case v.Stopped:
			m.Says, m.What = "The move was stopped", "Who and what came over until then is here. At "+m.Title+" nothing has changed."
		case m.FilesThere:
			m.Says = "The move is done, but the files are still at " + m.Title
			m.What = "No app here kept them. Bring them over before you end the contract there: a new move takes them along, and nothing comes twice."
			if m.Suggest != nil {
				m.bringFiles(step)
			} else {
				step("Bring the files over with a new move", "startSwitchover")
			}
		case len(behind) > 0:
			m.Says = "The move is done, but not all of it came over"
			m.What = "Still at " + m.Title + ": " + some(behind, 3) + ". Bring it over before you end the contract there: a new move tries it again, and nothing comes twice."
			step("Bring the rest over with a new move", "startSwitchover")
		}
		if !v.Left {
			m.What += " The cell's access there could not be removed by itself: please take it away."
		}
	}
	// It never came: its programs do not load, say. Longer than any start takes.
	if v.moves() && v.Seen == nil && v.Copying != nil && s.now().Sub(*v.Copying) > 20*time.Minute && m.Trouble == nil {
		m.Trouble = &switchTrouble{Error: "The copying does not start", Code: "copy-not-started", Detail: "The part that copies has not reported yet. Nothing is lost, and all of it is still at " + m.Title + ".",
			Next: []Step{{Text: "Let the assistant look into it."}}}
	}
	// By then it is no app that still starts.
	if v.moves() && v.filesStuck() && !m.down && v.Here != nil && s.now().Sub(*v.Here) > 20*time.Minute && m.Trouble == nil {
		m.Trouble = &switchTrouble{Error: "No file arrives in " + m.WaitsFor, Code: "files-stand", Detail: "The platform has tried for a while. Nothing is lost, and all files are still at " + m.Title + ".",
			Next: []Step{{Text: "Let the assistant look into it."}}, Raw: v.filesRaw()}
	}
	if v.Stuck != "" && v.moves() && m.Trouble == nil {
		m.Trouble = &switchTrouble{Error: "The mail stands still right now", Code: "mail-stands", Detail: "Nothing is lost. The platform tries again every few minutes.",
			Next: []Step{{Text: "If it stays like this, let the assistant look into it."}}, Raw: v.Stuck}
	}
	// A mover that was here before and is silent: its machine restarts, say.
	if v.moves() && v.Seen != nil && s.now().Sub(*v.Seen) > 10*time.Minute && m.Trouble == nil {
		m.Trouble = &switchTrouble{Error: "The copying pauses", Code: "copy-pauses", Detail: "The part that copies has not reported for a while. It goes on where it was once it is back.",
			Next: []Step{{Text: "If it stays like this, let the assistant look into it."}}}
	}
}

// codeLasts says how much time is left for a code.
func codeLasts(left time.Duration) string {
	if left < time.Minute {
		return "It has run out, so ask for a new one first."
	}
	return "It works for " + count(int(left.Minutes()), "more minute", "more minutes") + "."
}

// bringFiles makes what the files wait for the one thing to do now; nothing
// where they come by themselves.
func (m *moveOver) bringFiles(step func(text, operation string)) {
	switch {
	case m.Suggest != nil:
		step("Set up "+m.Suggest.Title+" for the files", "installApp")
	case m.shut:
		step("Give them access to "+m.App.Title, "updateApp")
	}
}

// missing names what does not come over although it was tried.
func (v *switchRun) missing() []string {
	return v.those(func(p *switchover.Part) bool { return p != nil && p.Short })
}

// filesParts are the files that come along, nil where none was tried yet.
func (v *switchRun) filesParts() []*switchover.Part {
	var out []*switchover.Part
	for i := range v.People {
		if p := &v.People[i]; p.Take && v.files(p) {
			out = append(out, p.Progress.Files)
		}
	}
	for i := range v.Teams {
		if t := &v.Teams[i]; t.Take && v.App != "" {
			out = append(out, t.Files)
		}
	}
	return out
}

// filesThere tells whether files come along and no app here has taken any.
func (v *switchRun) filesThere() bool { return v.App == "" && v.fileRoom() > 0 }

// filesWithout is which files are still at the old place because no app here
// takes them, and what brings them; "" for none. Whoever reads that
// everything is here ends the contract there.
func (v *switchRun) filesWithout(m *moveOver) string {
	switch {
	case m.FilesThere && m.WaitsFor != "":
		return "The files are still at " + m.Title + ". They follow by themselves once " + m.WaitsFor + " runs."
	case m.FilesThere:
		return "The files are still at " + m.Title + ", since no app here keeps files yet. Once there is one, they follow by themselves."
	case m.shut:
		return "Still at " + m.Title + ": " + some(v.shut(), 3) + ". What is missing is their access to " + m.App.Title + ": once they have it, the files follow by themselves."
	}
	return ""
}

// shut names the files of whoever may not open the app for them.
func (v *switchRun) shut() []string {
	var out []string
	for i := range v.People {
		if p := &v.People[i]; p.Take && p.Barred && p.FileBytes > 0 {
			out = append(out, "the files of "+cmp.Or(p.Name, p.Address))
		}
	}
	return out
}

// filesNew tells whether files come for the first time.
func (v *switchRun) filesNew() bool {
	return slices.ContainsFunc(v.filesParts(), func(p *switchover.Part) bool { return p == nil || p.At == nil })
}

// filesDue tells whether files are still to come after the switch: the move
// does not end by itself before.
func (v *switchRun) filesDue() bool { return v.filesThere() || v.filesOpen() || len(v.shut()) > 0 }

// behind names what should have come along and is still at the old place.
func (v *switchRun) behind() []string {
	return append(v.those(func(p *switchover.Part) bool { return p == nil || p.At == nil || p.Short }), v.shut()...)
}

// filesOpen tells whether files are still to come.
func (v *switchRun) filesOpen() bool {
	return slices.ContainsFunc(v.filesParts(), func(p *switchover.Part) bool { return p == nil || p.At == nil || p.Short })
}

// filesStuck tells whether all were tried and not one file arrived: then it
// is about the app, not about whose files they are.
func (v *switchRun) filesStuck() bool {
	all := v.filesParts()
	return len(all) > 0 && !slices.ContainsFunc(all, func(p *switchover.Part) bool { return p == nil || !p.Short || p.Here > 0 })
}

// filesRaw is why, as the tool said it.
func (v *switchRun) filesRaw() string {
	for _, p := range v.filesParts() {
		if p != nil && p.Raw != "" {
			return p.Raw
		}
	}
	return ""
}

// waitFor says on each line what waits for the app: nobody has to do
// something about each of them.
func (v *switchRun) waitFor(m *moveOver) {
	alone, both := "The files wait for "+m.WaitsFor+".", "The mail is here. The files wait for "+m.WaitsFor+"."
	switch {
	case m.WaitsFor != "":
	case v.Ended != nil:
		alone, both = "The files are still at "+m.Title+".", "The mail is here. The files are still at "+m.Title+"."
	default:
		alone, both = "The files wait for an app here.", "The mail is here. The files wait for an app here."
	}
	open := func(p *switchover.Part) bool { return m.FilesThere || p == nil || p.At == nil || p.Short }
	for i := range m.People {
		x, p := &m.People[i], &v.People[i]
		if !p.Take || !p.Ready || p.Trouble != nil || !open(p.Progress.Files) || !v.files(p) && (!m.FilesThere || p.FileBytes == 0) {
			continue
		}
		switch mail := p.Progress.Mail; {
		case !v.mails(p):
			x.State, x.Says = overWaits, alone
		case mail != nil && mail.At != nil && !mail.Short:
			x.State, x.Says = overWaits, both
		}
	}
	for i := range m.Teams {
		if x, t := &m.Teams[i], &v.Teams[i]; t.Take && open(t.Files) {
			x.State, x.Says = overWaits, alone
		}
	}
}

// waiting is what the page says while the files wait for the app.
func (v *switchRun) waiting(m *moveOver, mail bool) string {
	out := ""
	if mail && hasMail(v) && !slices.ContainsFunc(v.People, func(p switchPerson) bool {
		return p.Take && v.mails(&p) && (p.Progress.Mail == nil || p.Progress.Mail.At == nil || p.Progress.Mail.Short)
	}) {
		out = "All mail is here. "
	}
	if m.down {
		out += "The files wait for " + m.WaitsFor + ", which does not run right now. They follow by themselves once it does."
	} else {
		out += "No file has arrived in " + m.WaitsFor + " yet. The platform tries again every few minutes."
	}
	return out + " Nothing is lost, all of it is still at " + m.Title + "."
}

// coming names what comes over right now for the first time.
func (v *switchRun) coming() []string {
	return v.those(func(p *switchover.Part) bool { return p != nil && p.State == switchover.Running && p.At == nil })
}

// doing is what the platform does while nothing is counted yet.
func (v *switchRun) doing() string {
	if coming := v.coming(); len(coming) > 0 {
		return "On the way right now: " + some(coming, 2) + "."
	}
	ready, all := 0, 0
	for i := range v.People {
		if p := &v.People[i]; p.Take && p.Trouble == nil {
			all++
			if p.Ready {
				ready++
			}
		}
	}
	switch {
	case ready < all:
		return fmt.Sprintf("First everyone gets their account and mailbox here: %d of %d are ready.", ready, all)
	case v.Seen == nil:
		return "The accounts and mailboxes here are ready. Now the part that copies is starting."
	case v.filesWait():
		return "The app for the files gets more room first."
	}
	return "The part that copies is looking through what is there."
}

// those names the parts that are so.
func (v *switchRun) those(so func(p *switchover.Part) bool) []string {
	var out []string
	add := func(p *switchover.Part, what, whose string) {
		if so(p) {
			out = append(out, fmt.Sprintf("the %s of %s", what, whose))
		}
	}
	for i := range v.People {
		p := &v.People[i]
		if !p.Take {
			continue
		}
		name := cmp.Or(p.Name, p.Address)
		if v.mails(p) {
			add(p.Progress.Mail, "mail", name)
		}
		if v.files(p) {
			add(p.Progress.Files, "files", name)
			if p.Progress.Dates != nil {
				add(p.Progress.Dates, "appointments and contacts", name)
			}
		}
	}
	for i := range v.Teams {
		if t := &v.Teams[i]; t.Take && v.App != "" {
			add(t.Files, "files", t.Name)
		}
	}
	return out
}

// stays is what no move brings along.
func (v *switchRun) stays() []string {
	out := []string{"Passwords: everyone chooses a new one with their invite."}
	if v.Provider == switchover.Google {
		out = append(out, "Messages in Google Chat, and Google Forms and Sites.", "Google Docs, Sheets and Slides come as Word, Excel and PowerPoint files.")
	} else {
		out = append(out, "Messages in Teams.", "OneNote notebooks come as files, not as notes to open here.")
	}
	out = append(out, "Who else may open a single file or folder, and links for people outside: its owner shares it again here. Teams keep their files together.")
	if len(v.Rooms) > 0 {
		out = append(out, "Bookable rooms and devices: "+some(v.Rooms, 3)+".")
	}
	if len(v.Elsewhere) > 0 {
		out = append(out, "Mail to addresses on your other domains, such as "+some(v.Elsewhere, 2)+". This cell takes mail for "+v.Domain+" alone.")
	}
	var outside []string
	for _, p := range v.People {
		if p.Take && len(p.Outside) > 0 {
			outside = append(outside, p.Address)
		}
	}
	if len(outside) > 0 {
		out = append(out, "People outside the company on your lists ("+some(outside, 2)+"): they get no copy any more.")
	}
	return out
}

func some(names []string, n int) string {
	if len(names) <= n {
		return strings.Join(names, ", ")
	}
	return strings.Join(names[:n], ", ") + fmt.Sprintf(" and %d more", len(names)-n)
}

// What a person or a team is up to.
const (
	overWaits   = "waiting"
	overCopies  = "copying"
	overHere    = "here"
	overTrouble = "trouble"
	overStays   = "stays"
)

func (v *switchRun) viewPerson(p *switchPerson) moverPerson {
	x := moverPerson{Address: p.Address, Name: cmp.Or(p.Name, p.Address), Kind: p.Kind, Aliases: p.Aliases, Members: p.Members, Take: p.Take, Username: p.Username,
		Had: p.Ready && !p.Made, Mails: p.Mails, MailBytes: p.MailBytes, FileBytes: p.FileBytes, Trouble: p.Trouble, Progress: p.Progress, Invited: p.Invited, NoInvite: p.NoInvite, State: overWaits}
	switch {
	case p.Locked:
		x.Why = "Can no longer sign in at " + v.title() + ", so probably left the company."
	case p.Kind == switchover.Person && p.NoMail && p.FileBytes == 0 && p.Drive == "":
		x.Why = "Has no mailbox and no files there."
	case p.Kind == switchover.Shared && len(p.Members) == 0:
		x.Why = v.title() + " does not tell who reads it. Choose them under Mail once it is here."
	}
	if !p.Take {
		x.State = overStays
		return x
	}
	if v.Copying == nil {
		return x
	}
	if p.Trouble != nil {
		x.State, x.Says = overTrouble, p.Trouble.Error
		return x
	}
	if !p.Ready {
		x.Says = "Account and mailbox are being made"
		return x
	}
	parts := []*switchover.Part{}
	if v.mails(p) {
		parts = append(parts, p.Progress.Mail)
	}
	if v.files(p) {
		parts = append(parts, p.Progress.Files)
	}
	if d := p.Progress.Dates; d != nil && d.Short {
		parts = append(parts, d)
	}
	x.State, x.Says = partsState(parts)
	// Before the first comes over nobody is in line behind anybody (E-1337).
	if x.State == overWaits && v.Began == nil {
		x.Says = "Ready here, the copy comes next"
	}
	if p.Barred && p.FileBytes > 0 {
		x.State, x.Says = overTrouble, "May not open the app for files, so their files wait. Give them access to it."
	}
	return x
}

func (v *switchRun) viewTeam(t *switchTeam) moverTeam {
	x := moverTeam{ID: t.ID, Name: t.Name, Take: t.Take, FileBytes: t.Bytes, Members: t.Members, Keeper: t.Keeper, Files: t.Files, Unshared: t.Unshared, State: overWaits}
	switch {
	case !t.Take:
		x.State = overStays
	case v.Copying != nil && t.Keeper != "":
		x.State, x.Says = partsState([]*switchover.Part{t.Files})
	}
	if x.State == overHere && len(t.Unshared) > 0 {
		x.Says = "Here. " + some(t.Unshared, 3) + " can open it as soon as they have signed in once."
	}
	return x
}

// partsState sums parts up: one that failed says so, though it tries again.
func partsState(parts []*switchover.Part) (state, says string) {
	state = overHere
	for _, p := range parts {
		switch {
		case p == nil || p.State == switchover.Waiting && p.At == nil:
			if state == overHere {
				state = overWaits
			}
		case p.Short:
			return overTrouble, "Something does not come over yet. The platform tries again every few minutes, and nothing is lost: it is still there."
		case p.At == nil:
			state = overCopies
		}
	}
	return state, ""
}

func (v *switchRun) totals() (t switchTotals) {
	add := func(p *switchover.Part) {
		if p != nil {
			t.FilesHere += p.Here
		}
	}
	for i := range v.People {
		p := &v.People[i]
		if !p.Take {
			continue
		}
		if p.Kind == switchover.Person {
			t.People++
		} else {
			t.Shared++
		}
		t.Mails, t.MailBytes, t.FileBytes = t.Mails+p.Mails, t.MailBytes+p.MailBytes, t.FileBytes+p.FileBytes
		if m := p.Progress.Mail; m != nil {
			t.MailsHere, t.Events, t.Contacts = t.MailsHere+m.Here, t.Events+m.Events, t.Contacts+m.Contacts
		}
		add(p.Progress.Files)
	}
	for i := range v.Teams {
		if x := &v.Teams[i]; x.Take {
			t.Teams++
			t.FileBytes += x.Bytes
			add(x.Files)
		}
	}
	return t
}

// percent is how much of everything is here, by size: never all of it
// before it is, and what was tried and did not come counts as not here.
func (v *switchRun) percent() int {
	if v.Here != nil || v.Stage == switchDay || v.Stage == switchTrail || v.Stage == switchDone && !v.Stopped {
		if !v.filesThere() && len(v.behind()) == 0 {
			return 100
		}
	}
	var here, all float64
	add := func(p *switchover.Part, part, bytes float64) {
		bytes += 1 << 20 // an empty mailbox is something to do too
		all += bytes
		switch {
		case p == nil:
		case p.At != nil && !p.Short:
			here += bytes
		default:
			here += bytes * min(part, 0.99)
		}
	}
	for i := range v.People {
		p := &v.People[i]
		if !p.Take {
			continue
		}
		if v.mails(p) {
			part := 0.0
			if m := p.Progress.Mail; m != nil && p.Mails > 0 {
				// Read there is half of the way.
				part = (float64(m.Read) + float64(m.Here)) / 2 / float64(p.Mails)
				if m.Short {
					part = float64(m.Here) / float64(p.Mails)
				}
			}
			add(p.Progress.Mail, part, float64(p.MailBytes))
		}
		if d := p.Progress.Dates; d != nil && v.files(p) {
			add(d, 0, 0)
		}
		// What no app here takes is not here either.
		if v.files(p) {
			add(p.Progress.Files, partOf(p.Progress.Files, p.FileBytes), float64(p.FileBytes))
		} else if p.Kind == switchover.Person && p.FileBytes > 0 {
			add(nil, 0, float64(p.FileBytes))
		}
	}
	for i := range v.Teams {
		if t := &v.Teams[i]; t.Take && v.App != "" {
			add(t.Files, partOf(t.Files, t.Bytes), float64(t.Bytes))
		} else if t.Take && t.Bytes > 0 {
			add(nil, 0, float64(t.Bytes))
		}
	}
	if all == 0 {
		return 0
	}
	return min(99, int(100*here/all))
}

func partOf(p *switchover.Part, bytes int64) float64 {
	if p == nil || bytes == 0 {
		return 0
	}
	return float64(p.Bytes) / float64(bytes)
}

// left is about how long the copy still takes, 0 while nobody can tell.
func (v *switchRun) left(now time.Time) time.Duration {
	n := v.percent()
	if v.Began == nil || v.Here != nil || n < 3 || v.filesThere() {
		return 0
	}
	gone := now.Sub(*v.Began)
	if gone < 3*time.Minute {
		return 0
	}
	return time.Duration(float64(gone) * float64(100-n) / float64(n))
}

// spell is a time as people say it.
func spell(d time.Duration) string {
	switch {
	case d < 2*time.Minute:
		return "a minute"
	case d < 90*time.Minute:
		return fmt.Sprintf("%d minutes", max(5, int(d.Round(5*time.Minute).Minutes())))
	case d < 36*time.Hour:
		return fmt.Sprintf("%d hours", int(d.Round(time.Hour).Hours()))
	}
	return fmt.Sprintf("%d days", int(d.Round(24*time.Hour).Hours()/24))
}
