package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// A plain yes, typed or said, is the same as a press of the button under the
// agent's answer (E-880): on the console, from a person's assistant and from
// an outside agent.

var (
	// yesWords are all a sentence that only says yes is made of, in German
	// and English. Any other word may mean another thing than what waits.
	yesWords = anyOf(`yes yeah yep sure ok okay fine right agreed confirm confirmed go ahead do it that this them so please thanks thank you
		approve approved accept and i for good all of its data permanently forever the an
		with ja jo jep jawohl klar gerne genau okay passt einverstanden bestätigt bestätige ich mach mache machen los leg das dies es sie ihn alles so bitte
		danke genehmigt genehmige freigegeben und mit den daten allen allem dem der die endgültig wirklich`)
	// saysYes is the word that makes it one.
	saysYes = regexp.MustCompile(` (?:yes|yeah|yep|sure|ok|okay|agreed|confirmed?|go ahead|do (?:it|that|this|so)|approved?|accept|ja|jo|jep|jawohl|klar|gerne|genau|passt|einverstanden|bestätigt?e?|mach (?:das|es|so)|leg los|genehmigt?e?|freigegeben) `)
	// saysGone names what deletes, as a thing too: "approve the removal".
	saysGone = anyOf(`delete deleting deletion remove removing removal erase wipe uninstall lösch\p{L}* loesch\p{L}* entfern\p{L}*`)
	// clearYes is one for what cannot be undone, where a passing "ok" is
	// none.
	clearYes = regexp.MustCompile(` (?:yes|yep|confirmed?|do (?:it|that|this)|approved?|ja|jawohl|bestätigt?e?|mach (?:das|es)|genehmigt?e?|freigegeben) `)
)

// plainYes tells whether what a person wrote starts with a sentence that
// says yes and nothing else, with nothing after it that takes it back, and
// answers that sentence and what they wrote after it. What waits is called by the names it goes by.
func plainYes(text string, names ...string) (yes, rest string) {
	all := sentences(strings.TrimSpace(text))
	p := spoken(all[0])
	for _, n := range names {
		if w := wordsOf(n); strings.TrimSpace(w) != "" {
			p = strings.ReplaceAll(p, w, " ")
		}
	}
	if !saysYes.MatchString(p) && !deletes.MatchString(p) || !isRequest(all[0]) || takesBack.MatchString(p) {
		return "", ""
	}
	for _, w := range strings.Fields(p) {
		if w = " " + w + " "; !yesWords.MatchString(w) && !approves.MatchString(w) && !deletes.MatchString(w) {
			return "", ""
		}
	}
	for _, s := range all[1:] {
		if withdraws(s) {
			return "", ""
		}
	}
	return p, strings.TrimSpace(strings.Join(all[1:], ""))
}

// sayYes carries out what waits in task name when c's message text is a
// plain yes to it, and answers the task as it is then; nil when the message
// is for the agent. Only what the agent's last run brought up counts, as
// that is what the person just read. Several changes that can be undone go
// together; what cannot be undone, a setting or a right goes only when
// nothing else waits.
func (s *Server) sayYes(ctx context.Context, c *Caller, name, text string, check func(*cellv1.Task) error) (*cellv1.Task, error) {
	if c.Role == RoleAgent || c.Via == ViaApp || agentsTask(ctx) != "" || !saysYes.MatchString(spoken(text)) && !deletes.MatchString(spoken(text)) {
		return nil, nil
	}
	t, err := s.task(ctx, name)
	if err != nil {
		return nil, err
	}
	switch t.Status.Phase {
	case cellv1.RunSucceeded, cellv1.RunFailed, cellv1.RunWaitingForInput:
	default:
		return nil, nil
	}
	if check != nil {
		if err := check(t); err != nil {
			return nil, err
		}
	}
	if err := onlyRequester(ctx, c, t); err != nil {
		return nil, err
	}
	var open []inboxItem
	asks := false
	s.taskWaits(t, func(it inboxItem) {
		switch it.Kind {
		case "question":
			asks = true
		case "proposal", "right":
			open = append(open, it)
		}
	})
	if err := s.waitingChanges(ctx, c, func(it inboxItem) {
		if it.Task == t.Name && (t.Status.StartedAt == nil || !it.At.Before(t.Status.StartedAt.UTC().Truncate(1e9))) {
			open = append(open, it)
		}
	}); err != nil {
		return nil, err
	}
	if len(open) == 0 {
		return nil, nil
	}
	var names []string
	for _, it := range open {
		names = append(names, it.App)
		if a, err := s.appNow(ctx, it.App); err != nil {
			return nil, err
		} else if a != nil {
			names = append(names, a.Spec.Title)
		}
	}
	// The longer name first: "Wiki Test" before "Wiki".
	slices.SortFunc(names, func(a, b string) int { return len(b) - len(a) })
	yes, rest := plainYes(text, names...)
	if yes == "" {
		return nil, nil
	}
	// A yes to a question of the agent's is its to read, unless it says what
	// to do.
	if asks && !approves.MatchString(yes) && !deletes.MatchString(yes) {
		return nil, nil
	}
	var changes []*cellv1.ChangeRequest
	for _, it := range open {
		forGoodHere := it.Kind == "proposal" && forGood(t.Status.Proposal) != ""
		if it.Kind == "change" {
			cr, err := s.change(ctx, strings.TrimPrefix(it.ID, "change:"))
			if err != nil {
				return nil, err
			}
			forGoodHere = lasts(cr.Spec)
			changes = append(changes, cr)
		} else if len(open) > 1 {
			return nil, nil
		}
		if forGoodHere && (len(open) > 1 || !clearYes.MatchString(yes) && !deletes.MatchString(yes)) {
			return nil, nil
		}
		if deletes.MatchString(yes) && it.Kind == "change" && changes[len(changes)-1].Spec.Action != "remove" && !forGoodHere {
			return nil, nil // "delete it" is no yes to an update
		}
	}
	if a := t.Status.Answer; a != nil && len(open) > 1 && slices.ContainsFunc(a.Options, func(o cellv1.TaskOption) bool { return o.Change != "" }) {
		return nil, nil // one way or another: the agent asks which
	}
	if p := t.Status.Proposed(); p != nil && len(p.Credentials) > 0 && open[0].Kind == "proposal" {
		e := &Error{Status: http.StatusConflict, Code: "needs-entry", Msg: "One thing is still missing",
			Detail: "This needs what only you know: " + strings.Join(p.Credentials, ", ") + ". A password does not belong into the conversation, and nothing happened yet.",
			Next:   []Step{{Text: "Enter it in the field under the agent's answer and press the button there."}}}
		if c.Via != "" {
			e.Next = []Step{{Text: "Approve it with approveProposal: your person gets a link to enter it.", Operation: "approveProposal"}}
		}
		return nil, e
	}
	ctx = context.WithValue(ctx, confirmedKey{}, true)
	for _, it := range open {
		answer := "yes"
		if it.Kind == "right" {
			answer = "task"
		}
		if _, err := s.a2aAnswerOne(ctx, c, open, a2aDecision{ID: it.ID, Answer: answer}); err != nil {
			var e *Error
			if errors.As(err, &e) && e.Code == "already-decided" {
				continue
			}
			return nil, err
		}
	}
	if len(changes) == 0 {
		if rest == "" {
			return s.task(ctx, name)
		}
		return s.replyDirect(ctx, c, name, rest, nil, nil)
	}
	// The agent reads that it is approved before it reads the yes.
	for _, cr := range changes {
		values, err := json.Marshal(map[string]string{"name": cr.Name})
		if err != nil {
			return nil, err
		}
		if err := s.approvedItem(ctx, t, cr.Name, string(values)); err != nil {
			s.log().Error("the agent does not read that its change was approved", "task", name, "change", cr.Name, "err", err)
		}
	}
	return s.replyDirect(ctx, c, name, text, nil, nil)
}

// approvedItem tells the agent of task t, in its transcript, that its person
// approved change; one without a transcript starts over and looks itself.
func (s *Server) approvedItem(ctx context.Context, t *cellv1.Task, change, values string) error {
	ts, err := s.transcripts()
	if err != nil {
		return err
	}
	key, err := transcriptOf(t)
	if err != nil {
		return err
	}
	items, err := ts.Items(ctx, key)
	if err != nil || len(items) == 0 {
		return err
	}
	return s.callResult(ctx, t, "approved-"+change, &cellv1.TaskProposal{Operation: "approveChange", Values: values},
		"The person said yes, so the platform approved this change and carries it out now. It tells you here how it ended. Do not propose or approve it again.")
}

// lasts tells a change nobody can take back.
func lasts(spec cellv1.ChangeRequestSpec) bool {
	return spec.DeleteData || spec.Action == "direct" || spec.Command != nil && spec.Command.Effect == cellv1.EffectDelete
}
