package api

import (
	"cmp"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// handover is who took a task over and when (E-556).
type handover struct {
	To string `json:"to"`
	// Names are who got it: the admins by name, or the host's support.
	Names []string  `json:"names"`
	At    time.Time `json:"at"`
}

// handOver brings a person into a task the agent cannot solve (E-556): it
// mails the cell's other admins, or the support of the cell's host
// (E-473), what the person asked and what the agent checked, so nobody
// tells it twice. An admin calls it, or the task's own agent, which says
// what it understood and checked: mid-run, the task's answer is not yet
// written. Only a person sends a task outside the cell, to support.
func (s *Server) handOver(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	name := r.PathValue("name")
	other := agentOf(ctx) != nil && taskOf(ctx).Name != name
	if other && (!taskOf(ctx).theirHands() || taskOf(ctx).Asked.Words == "") {
		return errorf(http.StatusForbidden, "Nobody asked to pass on that other conversation | You pass on your own, and another one only when your person asks for it. | Call it again with their words in askedFor.")
	}
	var req struct {
		To         string   `json:"to"`
		Note       string   `json:"note"`
		Understood string   `json:"understood"`
		Checked    []string `json:"checked"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if n := utf8.RuneCountInString(req.Note); n > 1000 {
		return errorf(http.StatusBadRequest, "This is too long | It has %d characters, and 1000 is the most. | Say it shorter.", n)
	}
	if len(req.Checked) > 10 {
		return errorf(http.StatusBadRequest, "checked has %d items, at most 10: the ones that matter", len(req.Checked))
	}
	if agentOf(ctx) != nil && req.To == "support" && taskOf(ctx).Asked.Words == "" {
		return errorf(http.StatusForbidden, "support is outside the cell: offer it as an option, and hand it over with askedFor once the person asks for it")
	}
	t, err := s.task(ctx, name)
	if err != nil {
		return err
	}
	if agentOf(ctx) == nil && !seesTask(c, t) {
		return notYours(name)
	}
	// The host's support is called by those who answer for the cell (E-892).
	theirs := agentOf(ctx) == nil && onlyTheirs(c) || agentOf(ctx) != nil && c.For != "" && c.For != RoleAdmin
	if req.To == "support" && theirs {
		return errorf(http.StatusForbidden, "Your own IT comes first | They know your company, and they bring in the support of the host where it takes that. | Pass it on to them (handOver) | raw: to admins")
	}
	if agentOf(ctx) == nil {
		if err := onlyRequester(ctx, c, t); err != nil {
			return err
		}
	} else if other && t.IsPrivate() && t.Spec.Requester.ID != taskOf(ctx).Requester.ID {
		return errorf(http.StatusForbidden, "This conversation stays with its person | %[2]s read things in it that only they may see. | Ask %[2]s to pass it on. | raw: task %[1]s", t.Name, t.Spec.Requester.Name)
	}
	reach, err := s.adminReach(ctx)
	if err != nil {
		return err
	}
	// Who is no admin cannot set up either of it.
	nobody := func(code string) error {
		tell := "Tell them in person that you need help."
		if !t.IsPrivate() {
			tell += " They find our conversation under Agents, so you do not have to explain it again."
		}
		return &Error{Status: http.StatusConflict, Code: code, Msg: "I cannot reach anyone from here yet",
			Detail: "The people who look after your IT get no mail from me.",
			Next:   []Step{{Text: tell}}}
	}
	if reach.mail == nil && theirs {
		return nobody("no-mail")
	}
	if reach.mail == nil {
		return &Error{Status: http.StatusConflict, Code: "no-mail", Msg: "The cell cannot send mail yet, so nobody can be brought in",
			Detail: "A handover goes out by mail, and the cell has no mail server set.",
			Next:   []Step{{Text: "Set up how the cell sends mail.", Operation: "setMail"}}}
	}
	var to []cell.Reader
	var names []string
	switch req.To {
	case "admins":
		for _, u := range reach.users {
			if u.Active && u.Email != "" && !u.Machine && slices.Contains(u.Groups, GroupAdmins) && u.UID != c.ID && u.UID != t.Person().ID {
				to, names = append(to, reader(u)), append(names, cmp.Or(u.Name, u.Username))
			}
		}
		if len(to) == 0 && theirs {
			return nobody("no-admin")
		}
		if len(to) == 0 {
			return &Error{Status: http.StatusConflict, Code: "no-admin", Msg: "No other admin can be reached by mail",
				Detail: "A handover goes to the cell's other admins, and none has a mail address.",
				Next:   []Step{{Text: "Hand it to the support of your cell's host.", Operation: "handOver"}, {Text: "Give a second person admin rights under People."}}}
		}
	case "support":
		cm, err := s.systemConfig(ctx, cell.HostingProfile)
		if err != nil {
			return err
		}
		h := cell.Hosting{}
		if cm != nil {
			if h, err = cell.ReadHosting(cm.Data); err != nil {
				return err
			}
		}
		if h.SupportEmail == "" {
			return &Error{Status: http.StatusConflict, Code: "no-support", Msg: "This cell has no support from a host",
				Detail: "Nobody hosts this cell for you, so there is no support address to write to.",
				Next: []Step{{Text: "Let the person who supports you in for a while.", Operation: "grantSupport"},
					{Text: "Hand it to another admin instead.", Operation: "handOver"}}}
		}
		to, names = []cell.Reader{{Address: h.SupportEmail}}, []string{cmp.Or(h.SupportName, "Support")}
	default:
		return errorf(http.StatusBadRequest, "to is admins or support")
	}
	who := cmp.Or(t.Person().Name, "The platform")
	asked, _, _ := strings.Cut(strings.TrimSpace(t.Spec.Input), "\n")
	subject := fmt.Sprintf("%s needs your help: %s", who, oneLine(asked, 80))
	var b strings.Builder
	fmt.Fprintf(&b, "%s asked an agent for help, and the agent could not solve it alone. Can you take over?\n\nWhat %s asked:\n%s\n", who, who, oneLine(t.Spec.Input, 1000))
	if req.Understood != "" || len(req.Checked) > 0 {
		if req.Understood != "" {
			fmt.Fprintf(&b, "\nHow the agent understood it: %s\n", oneLine(req.Understood, 400))
		}
		if len(req.Checked) > 0 {
			b.WriteString("\nWhat it has checked so far:\n")
			for _, x := range req.Checked {
				fmt.Fprintf(&b, "- %s\n", oneLine(x, 300))
			}
		}
	} else if a := t.Status.Answer; a != nil {
		if a.Understood != "" {
			fmt.Fprintf(&b, "\nHow the agent understood it: %s\n", oneLine(a.Understood, 400))
		}
		if a.Summary != "" {
			fmt.Fprintf(&b, "\nWhere it stands: %s\n", oneLine(a.Summary, 1000))
		}
		if len(a.Findings) > 0 {
			b.WriteString("\nWhat it has checked so far:\n")
			for _, f := range a.Findings[:min(len(a.Findings), 10)] {
				state := map[string]string{"confirmed": "This is it", "ruledOut": "Not the reason"}[f.Status]
				fmt.Fprintf(&b, "- %s: %s\n", cmp.Or(state, "Not sure"), oneLine(f.Claim, 300))
			}
		}
	}
	if req.Note != "" {
		u, _ := userNamed(reach.users, c.Username)
		fmt.Fprintf(&b, "\n%s adds: %s\n", cmp.Or(u.Name, cell.Who(c.Username)), oneLine(req.Note, 1000))
	}
	in := ""
	if req.To == "support" {
		in = "To open it, ask an admin of the cell to let you in (Settings, Let someone in)."
	}
	see := "Read the whole conversation and answer there"
	if t.IsPrivate() {
		// Its agent reads as that person, for that person alone (E-236).
		see = "Read the whole conversation"
	}
	l := cell.Letter{Subject: subject, Say: []string{b.String(), in}, See: see,
		Link: fmt.Sprintf("https://%s/agents/%s", reach.cfg.Host("console"), t.Name), Domain: reach.cfg.Domain}
	if err := s.post(ctx, *reach.mail, to, l); err != nil {
		return upstream(http.StatusBadGateway, err, "The mail with the handover did not go out")
	}
	// Whom they pass it on to reads what was theirs alone (E-892).
	if t.IsPrivate() && req.To == "admins" {
		if err := s.annotateTask(ctx, t.Name, func(t *cellv1.Task) {
			metav1.SetMetaDataAnnotation(&t.ObjectMeta, shownAnnotation, "true")
		}); err != nil {
			return err
		}
	}
	affects(ctx, "task/"+t.Name)
	actionDetail(ctx, "to "+req.To)
	writeJSON(w, http.StatusOK, handover{To: req.To, Names: names, At: s.now().UTC()})
	return nil
}

// oneLine is text on one line, cut to at most n characters.
func oneLine(text string, n int) string {
	r := []rune(strings.Join(strings.Fields(text), " "))
	if len(r) > n {
		return string(r[:n]) + "..."
	}
	return string(r)
}
