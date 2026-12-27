package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/retry"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// A plain yes, typed or said, is the same as a press of the button under the
// agent's answer (E-880): on the console, from a person's assistant and from
// an outside agent.

// askedAgainAnnotation on a change that waits is the turn (turnOf) in which
// its agent asks for the yes to it once more.
const askedAgainAnnotation = "cell.internal/asked-again"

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

// yesIn are the yes of languages the platform does not speak, alone or with a
// please or a thank you, and whether it is a clear one: people type it to an
// agent that answered them in their language. Only as the whole message, since
// what else is in it only the agent understands. A word that says another
// thing elsewhere is a passing one ("tak" is thanks in Danish).
var yesIn = func() map[bool]*regexp.Regexp {
	of := func(words string) *regexp.Regexp {
		return regexp.MustCompile(`^ (?:` + words + `)(?: (?:merci|s il (?:te|vous) plaît|por favor|gracias|per favore|grazie|obrigad[oa]|alstublieft|alsjeblieft|bedankt|proszę|dziękuję|dzięki|lütfen|teşekkürler|пожалуйста|спасибо|будь ласка|дякую|prosím|děkuji))? $`)
	}
	return map[bool]*regexp.Regexp{
		true:  of(`oui|sí|sì|si|sim|evet|да|так|igen|ano|oui confirme|sí confirmo|sì confermo|sim confirmo`),
		false: of(`d accord|vale|de acuerdo|va bene|d accordo|está bem|akkoord|tak|dobrze|tamam|хорошо|добре|bien sûr|claro`),
	}
}()

// inOurWords is a yes of another language as ours, clear or passing, and any
// other text as it is.
func inOurWords(text string) string {
	switch p := spoken(text); {
	case strings.Contains(text, "?"):
	case yesIn[true].MatchString(p):
		return "Yes"
	case yesIn[false].MatchString(p):
		return "Ok"
	}
	return text
}

// plainYes tells whether what a person wrote starts with a sentence that
// says yes and nothing else, with nothing after it that takes it back, and
// answers that sentence and what they wrote after it. What waits is called by the names it goes by.
func plainYes(text string, names ...string) (yes, rest string) {
	all := sentences(strings.TrimSpace(inOurWords(text)))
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

// maxYes is the most words of a yes that goes on: "Yes, open the wiki to
// marketing". A longer one is for the agent to read.
const maxYes = 12

// startsYes is the yes a message begins with.
var startsYes = regexp.MustCompile(`^ (?:yes|yeah|yep|sure|ok|okay|ja|jo|jep|jawohl|klar|gerne|genau|passt|einverstanden) `)

// acts is what a yes that goes on asks for. A word that is none leaves the
// message to the agent, which can still approve with the person's words.
var acts = anyOf(`open opens add give grant install update upgrade restart start stop create make set change move switch turn enable disable
	raise lower increase reduce close lock unlock block remove revoke restore undo invite send connect book approve accept keep use apply run
	öffne\p{L}* gib geb\p{L}* installier\p{L}* aktualisier\p{L}* starte\p{L}* stoppe\p{L}* leg\p{L}* anleg\p{L}* erstell\p{L}* richte\p{L}* einricht\p{L}* setz\p{L}* änder\p{L}*
	stell\p{L}* schalt\p{L}* erhöh\p{L}* senk\p{L}* schließ\p{L}* schliess\p{L}* sperr\p{L}* entsperr\p{L}* entfern\p{L}* nimm nehm\p{L}* verschieb\p{L}* lad\p{L}* einlad\p{L}*
	schick\p{L}* sende\p{L}* verbind\p{L}* buch\p{L}* genehmig\p{L}* freigeb\p{L}* freigib behalt\p{L}* nutz\p{L}* trag\p{L}* eintrag\p{L}* frag umsetz\p{L}* wiederherstell\p{L}*`)

// asAdvised is a yes to what the agent advised.
var asAdvised = regexp.MustCompile(` (?:as you (?:recommend\p{L}*|suggest\p{L}*|propose\p{L}*|say|said)|wie (?:du|sie) (?:es |das )?(?:empf\p{L}*|vorschl\p{L}*|sag\p{L}*)|wie (?:empfohlen|vorgeschlagen)) `)

// aboutMe asks the agent to tell or show something, not to do what waits.
var aboutMe = anyOf(`me mir uns us`)

// doesIt tells whether p, which begins once approved, goes on to ask for the
// deed: its verb comes first after the yes, or last, as in "das Wiki öffnen".
func doesIt(p string) bool {
	if asAdvised.MatchString(p) {
		return true
	}
	if aboutMe.MatchString(p) || asksBack.MatchString(p) {
		return false
	}
	var left []string
	for _, w := range strings.Fields(p) {
		if !yesWords.MatchString(" "+w+" ") || acts.MatchString(" "+w+" ") {
			left = append(left, w)
		}
	}
	return len(left) > 0 && (acts.MatchString(" "+left[0]+" ") || acts.MatchString(" "+left[len(left)-1]+" "))
}

// fullYes is the first sentence of text when it says yes and goes on to say
// to what ("Yes, open it to marketing", "Ja, mach es so, wie du es
// empfiehlst"), and what they wrote after it; "" for anything else, such as
// "Ok, tell me more about it". Whether
// what it names is what waits, the caller checks (E-934).
func fullYes(text string) (yes, rest string) {
	all := sentences(strings.TrimSpace(text))
	p := spoken(all[0])
	if !startsYes.MatchString(p) || len(strings.Fields(p)) > maxYes || !isRequest(all[0]) || takesBack.MatchString(p) || strings.Contains(all[0], "?") || !doesIt(p) || slices.ContainsFunc(all[1:], withdraws) {
		return "", ""
	}
	return p, strings.TrimSpace(strings.Join(all[1:], ""))
}

// namesOther tells whether text names an app, a group or a person that the
// agent did not speak of: then it is no plain yes to what the agent said.
func (s *Server) namesOther(ctx context.Context, text string, t *cellv1.Task) (bool, error) {
	known, err := s.known(ctx)
	if err != nil {
		return false, err
	}
	said := t.Status.Result
	if a := t.Status.Answer; a != nil {
		said += "\n" + a.Summary
	}
	for _, c := range known {
		if ways := slices.Concat(c.ids, c.ways); (request{Words: text}).names(ways...) && !(request{Words: said}).names(ways...) {
			return true, nil
		}
	}
	return false, nil
}

// sayYes carries out what waits in task name when c's message text is a
// plain yes to it, and answers the task as it is then; nil when the message
// is for the agent. Only what the agent's last run brought up counts, as
// that is what the person just read, and what they name with the word that
// deletes it. Several changes that can be undone go
// together; what cannot be undone, a setting or a right goes only when
// nothing else waits.
func (s *Server) sayYes(ctx context.Context, c *Caller, name, text string, check func(*cellv1.Task) error) (*cellv1.Task, error) {
	if c.Role == RoleAgent || c.Via == ViaApp || agentsTask(ctx) != "" || !saysYes.MatchString(spoken(inOurWords(text))) && !deletes.MatchString(spoken(text)) {
		return nil, nil
	}
	// Whose yes it is in a message with somebody else's words, the agent reads.
	if wordsOf(withoutPassedOn(text)) != wordsOf(text) {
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
	var open, earlier, named []inboxItem
	asks := false
	s.taskWaits(t, func(it inboxItem) {
		switch it.Kind {
		case "question":
			asks = true
		case "proposal", "right":
			open = append(open, it)
		}
	})
	var hereErr error
	if err := s.waitingChanges(ctx, c, func(it inboxItem) {
		if it.Task != t.Name {
			_, here, err := s.deployHere(ctx, it.deploy, t.Name)
			if hereErr = errors.Join(hereErr, err); !here {
				return
			}
		}
		if t.Status.StartedAt == nil || !it.At.Before(t.Status.StartedAt.UTC().Truncate(1e9)) || it.asked == turnOf(t) {
			open = append(open, it)
		} else {
			earlier = append(earlier, it)
		}
	}); err != nil || hereErr != nil {
		return nil, errors.Join(err, hereErr)
	}
	var names []string
	for i, it := range append(slices.Clone(open), earlier...) {
		called := []string{it.App}
		if a, err := s.appNow(ctx, it.App); err != nil {
			return nil, err
		} else if a != nil {
			called = append(called, a.Spec.Title)
		}
		names = append(names, called...)
		if i >= len(open) && deletes.MatchString(spoken(text)) && (request{Words: text}).names(called...) {
			named = append(named, it)
		}
	}
	if open = append(open, named...); len(open) == 0 {
		if yes, _ := plainYes(text, names...); yes != "" && !asks && len(earlier) == 1 {
			return nil, s.stillWaits(ctx, t, strings.TrimPrefix(earlier[0].ID, "change:"))
		}
		return nil, nil
	}
	// The longer name first: "Wiki Test" before "Wiki".
	slices.SortFunc(names, func(a, b string) int { return len(b) - len(a) })
	yes, rest := plainYes(text, names...)
	plain := yes != ""
	if !plain {
		if yes, rest = fullYes(text); yes == "" {
			return nil, nil
		}
		if other, err := s.namesOther(ctx, text, t); err != nil || other {
			return nil, err
		}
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
		if forGoodHere && (len(open) > 1 || !plain) {
			return nil, nil
		}
		if forGoodHere && !clearYes.MatchString(yes) && !deletes.MatchString(yes) {
			return s.weakYes(ctx, c, t, it, text)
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

// turnOf names the turn of t's conversation: the message its agent answers
// or answered last.
func turnOf(t *cellv1.Task) string {
	if r := t.Status.Reply; r != nil {
		return r.At.UTC().Format(time.RFC3339)
	}
	return t.CreationTimestamp.UTC().Format(time.RFC3339)
}

// asksAgain notes on change that the agent of t asks for the yes to it once
// more in this turn, so a plain yes to its next answer counts as it did when
// the change was new.
func (s *Server) asksAgain(ctx context.Context, t *cellv1.Task, change string) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		cr, err := s.change(ctx, change)
		if err != nil {
			return err
		}
		metav1.SetMetaDataAnnotation(&cr.ObjectMeta, askedAgainAnnotation, turnOf(t))
		return s.Kube.Update(ctx, cr)
	})
}

// askHere tells the agent of this task, which took its person's words for the
// yes to a change it proposed here, to ask them right there: their next plain
// yes counts then. It is nil for a change they cannot decide in this task.
func (s *Server) askHere(ctx context.Context, change string) (*Error, error) {
	task := taskOf(ctx)
	cr, err := s.change(ctx, change)
	if err != nil {
		return nil, err
	}
	if here, err := s.changeHere(ctx, cr, task.Name); err != nil || !here || cr.Status.Phase != cellv1.RunWaitingForApproval || cr.Spec.Approval.Decision != "" {
		return nil, err
	}
	if who, err := s.whoDecides(ctx, task, cr); err != nil || who != decidesHere {
		return nil, err
	}
	t, err := s.task(ctx, task.Name)
	if err != nil {
		return nil, err
	}
	if err := s.asksAgain(ctx, t, cr.Name); err != nil {
		return nil, err
	}
	return &Error{Status: http.StatusConflict, Code: "theirs-to-decide", Msg: "They have not clearly said yes to this yet",
		Detail: "It still waits as it is, and nothing happened. The platform carries it out by itself once they say yes to it here.",
		Next:   []Step{{Text: "End your answer (with answer, not with ask) with one friendly question whether you should do it, and say what is gone for good. A plain yes from them is enough then. " + theyDecide}}}, nil
}

// weakYes hands the agent a yes too weak for what waits in t, which nobody
// can undo, and has it ask for a clear one right there.
func (s *Server) weakYes(ctx context.Context, c *Caller, t *cellv1.Task, it inboxItem, text string) (*cellv1.Task, error) {
	const ask = "Nothing happened: their answer was too short to be sure, and this cannot be undone. %s Ask them once more, in one friendly sentence at the end of your answer (with answer, not with ask), and say what is gone for good. A plain yes from them is enough then. " + theyDecide
	call, note := &cellv1.TaskProposal{Operation: "approveChange"}, fmt.Sprintf(ask, "It still waits as it is: do not propose or approve it yourself.")
	change := strings.TrimPrefix(it.ID, "change:")
	if it.Kind == "change" {
		values, err := json.Marshal(map[string]string{"name": change})
		if err != nil {
			return nil, err
		}
		call.Values = string(values)
	} else {
		// A reply ends a proposal.
		call, note = t.Status.Proposal, fmt.Sprintf(ask, "Make the same call again now, so it waits for their approval.")
	}
	if err := s.toldItem(ctx, t, "weak-"+s.now().UTC().Format("20060102150405"), call, note); err != nil {
		return nil, err
	}
	next, err := s.replyDirect(ctx, c, t.Name, text, nil, nil)
	if err != nil || it.Kind != "change" {
		return next, err
	}
	return next, s.asksAgain(ctx, next, change)
}

// stillWaits tells the agent of t, before it reads its person's plain yes,
// that change waits from before the talk moved on: the yes did not count for
// it, and a clear one right there does.
func (s *Server) stillWaits(ctx context.Context, t *cellv1.Task, change string) error {
	values, err := json.Marshal(map[string]string{"name": change})
	if err != nil {
		return err
	}
	return s.toldItem(ctx, t, "waits-"+s.now().UTC().Format("20060102150405"), &cellv1.TaskProposal{Operation: "getChange", Values: string(values)},
		"This still waits, and their yes did nothing to it, as you had moved on to something else. If they mean what you asked last, do that and leave this alone. "+
			"Else call approveChange for it once: it opens the question again and says how to ask. "+theyDecide)
}

// approvedItem tells the agent of task t, in its transcript, that its person
// approved change; one without a transcript starts over and looks itself.
func (s *Server) approvedItem(ctx context.Context, t *cellv1.Task, change, values string) error {
	return s.toldItem(ctx, t, "approved-"+change, &cellv1.TaskProposal{Operation: "approveChange", Values: values},
		"The person said yes, so the platform approved this change and carries it out now. It tells you here how it ended. Do not propose or approve it again.")
}

// toldItem writes call and what came of it into the transcript of t, if it
// has one.
func (s *Server) toldItem(ctx context.Context, t *cellv1.Task, id string, call *cellv1.TaskProposal, note string) error {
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
	return s.callResult(ctx, t, id, call, note)
}

// lasts tells a change nobody can take back.
func lasts(spec cellv1.ChangeRequestSpec) bool {
	return spec.DeleteData || spec.Action == "direct" || spec.Command != nil && spec.Command.Effect == cellv1.EffectDelete
}
