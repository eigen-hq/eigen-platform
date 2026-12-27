package api

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"

	apidoc "github.com/eigen-hq/eigen-platform/api"
	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/say"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// The end of a run: its answer and its receipt, checked against what was read.

// maxResult is the most of a result the task keeps, in bytes.
const maxResult = 16384

// finishTask records the agent's answer and ends the task.
func (s *Server) finishTask(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req finishTaskRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if req.Failed && req.Waiting {
		return errorf(http.StatusBadRequest, "a task fails or waits, not both")
	}
	if req.Answer != nil && (req.Failed || req.Waiting || req.Result != "") {
		return errorf(http.StatusBadRequest, "an answer ends a task that succeeded, in place of a result")
	}
	if req.Check && req.Answer == nil {
		return errorf(http.StatusBadRequest, "check needs an answer")
	}
	req.Result = cut(req.Result, maxResult)
	var t *cellv1.Task
	err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var err error
		if t, err = s.task(r.Context(), r.PathValue("name")); err != nil {
			return err
		}
		if t.Status.Phase != cellv1.RunRunning || t.Status.Assignee != c.Username {
			return errorf(http.StatusConflict, "task %s is not running for you (phase %s, assignee %q)", t.Name, t.Status.Phase, t.Status.Assignee)
		}
		if err := superseded(r, t); err != nil {
			return err
		}
		// The news of a change is answered with a receipt (E-109); a plain
		// result would end the task as if the change were seen to. For one
		// that went well the platform writes it (E-1036).
		if news := t.Status.Reply; req.Answer == nil && !req.Failed && !req.Waiting && news != nil && news.Change != "" {
			cr, err := s.taskChange(r.Context(), t, news.Change)
			if err != nil {
				return err
			}
			outcome := wentWell(cr)
			if outcome == "" || strings.TrimSpace(req.Result) == "" {
				return errorf(http.StatusBadRequest, "the news of change %s needs an answer with a receipt for it", news.Change)
			}
			req.Answer = &cellv1.TaskAnswer{Summary: begin(req.Result, 1900), Receipt: &cellv1.TaskReceipt{Change: cr.Name, Outcome: outcome}}
			req.Result = ""
		}
		result := req.Result
		if req.Answer != nil {
			if err := s.checkAnswer(r.Context(), t, req.Answer); err != nil {
				return err
			}
			if req.Check {
				return nil
			}
			if req.Answer.Sources, err = s.sourcesOf(r.Context(), t, req.Answer); err != nil {
				return err
			}
			// An unknown language costs the answer only its headings' words.
			u, _ := s.requesterOf(r.Context(), t.Person())
			language, _ := s.readsIn(r.Context(), u)
			result = cut(render(req.Answer, language), maxResult)
			// checkAnswer let only a receipt for it answer the news.
			if news := t.Status.Reply; news != nil && news.Change != "" {
				if t.Status.Received == nil {
					t.Status.Received = map[string]string{}
				}
				t.Status.Received[news.Change] = cell.NewsID(news.Text)
			}
		}
		now := metav1.NewTime(s.now())
		if req.Failed {
			// What people wrote meanwhile stays queued: the run reads it as it
			// goes on.
			if waits, err := s.waitOn(r.Context(), t, req.Again, now); err != nil {
				return err
			} else if waits {
				return s.Kube.Status().Update(r.Context(), t)
			}
		}
		t.Status.Waits = nil
		said := req.Result
		if req.Answer != nil {
			said = req.Answer.Summary
		}
		if quiet := !req.Failed && !req.Waiting && endsQuiet(t, said); quiet {
			t.Status.Unsay()
		} else {
			t.Status.Phase, t.Status.Result, t.Status.Answer, t.Status.FinishedAt = cellv1.RunSucceeded, result, req.Answer, &now
			// What a round says first is its letter to every admin (E-1039).
			// Whoever wrote into it while it worked may have had it read what
			// is theirs alone.
			if t.Spec.Kind == cellv1.TaskRound && t.Status.Letter == nil && req.Answer != nil && !t.IsPrivate() {
				t.Status.Letter = &cellv1.TaskLetter{Run: t.Status.Run(), At: now, Answer: *req.Answer}
			}
		}
		if req.Failed {
			t.Status.Phase = cellv1.RunFailed
			// The API refuses the calls of a task whose person is gone, so
			// its agent can only give up. An account that cannot be read
			// tells nothing.
			if _, why, err := s.runsFor(r.Context(), t); err == nil && why != "" {
				forNobody(t, why, now)
			}
		}
		if req.Waiting {
			t.Status.Phase = cellv1.RunWaitingForInput
		}
		// Messages sent while it worked start the next run (E-218), when
		// the task may go on; otherwise they go with the run.
		if len(t.Status.Queued) > 0 {
			why, err := cell.CannotGoOn(r.Context(), s.Kube, t)
			if err != nil {
				return err
			}
			if why != "" {
				t.Status.Queued = nil
			} else {
				t.Status.GoOn(nil)
				t.Status.Proposal = nil
			}
		}
		// A right given for the task ends with it (E-462).
		if over, err := s.over(r.Context(), t); err != nil {
			return err
		} else if over {
			t.Status.EndRights(cellv1.RightTask)
		}
		err = s.Kube.Status().Update(r.Context(), t)
		if apierrors.IsInvalid(err) {
			return notTaken(err)
		}
		return err
	})
	if err != nil {
		return err
	}
	s.noteProviders(r.Context(), t, "", req.Refused)
	writeJSON(w, http.StatusOK, viewTask(t))
	return nil
}

// cut keeps at most n bytes of s, ending on a whole character.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// checkAnswer refuses an answer the task cannot keep or the console could
// not show: too long, steps the task does not have, more than one
// recommended option, a change of another task (E-100), news of a change
// left without a receipt, or a receipt the change contradicts (E-109).
func (s *Server) checkAnswer(ctx context.Context, t *cellv1.Task, a *cellv1.TaskAnswer) error {
	long := func(what, v string, most int) error {
		if n := utf8.RuneCountInString(v); n > most {
			return errorf(http.StatusBadRequest, "%s has %d characters, at most %d", what, n, most)
		}
		return nil
	}
	bad := func(format string, args ...any) error { return errorf(http.StatusBadRequest, format, args...) }
	all, err := s.steps(ctx, t, true)
	if err != nil {
		return err
	}
	loc, err := s.zone(ctx)
	if err != nil {
		return err
	}
	steps := func(what string, ns []int32) error {
		if len(ns) > 20 {
			return bad("%s names more than 20 steps", what)
		}
		for _, n := range ns {
			if n < 1 || int(n) > len(all) {
				return bad("%s names step %d; the task has steps 1 to %d", what, n, len(all))
			}
		}
		return nil
	}
	item := func(what, v string) error {
		if strings.TrimSpace(v) == "" {
			return bad("%s needs text", what)
		}
		return long(what, v, 200)
	}
	if strings.TrimSpace(a.Summary) == "" {
		return bad("the answer needs a summary")
	}
	if err := long("the summary", a.Summary, 2000); err != nil {
		return err
	}
	if err := long("understood", a.Understood, 1000); err != nil {
		return err
	}
	if len(a.Findings) > 12 || len(a.Options) > 4 {
		return bad("an answer has at most 12 findings and 4 options")
	}
	for i, f := range a.Findings {
		if strings.TrimSpace(f.Claim) == "" {
			return bad("finding %d needs a claim", i+1)
		}
		if err := long(fmt.Sprintf("finding %d", i+1), f.Claim, 1000); err != nil {
			return err
		}
		switch f.Status {
		case "confirmed", "suspected", "ruledOut":
		default:
			return bad("finding %d: status must be confirmed, suspected or ruledOut", i+1)
		}
		if err := steps(fmt.Sprintf("finding %d", i+1), f.Steps); err != nil {
			return err
		}
		if err := long(fmt.Sprintf("finding %d's quote", i+1), f.Quote, 300); err != nil {
			return err
		}
		if f.Quote != "" && !slices.ContainsFunc(f.Steps, func(n int32) bool { return quoted(all[n-1], f.Quote, loc) }) {
			return bad("finding %d quotes what none of its steps' results holds: quote word for word from the start or end of a result, or drop the quote", i+1)
		}
	}
	if len(a.Affected) > 8 || len(a.Healthy) > 8 || len(a.Unchecked) > 8 {
		return bad("an answer lists at most 8 affected, 8 healthy and 8 unchecked items")
	}
	for i, v := range a.Affected {
		if err := item(fmt.Sprintf("affected item %d", i+1), v); err != nil {
			return err
		}
	}
	for i, h := range a.Healthy {
		what := fmt.Sprintf("healthy item %d", i+1)
		if err := item(what, h.What); err != nil {
			return err
		}
		if err := steps(what, h.Steps); err != nil {
			return err
		}
	}
	for i, v := range a.Unchecked {
		if err := item(fmt.Sprintf("unchecked item %d", i+1), v); err != nil {
			return err
		}
	}
	if len(a.FollowUps) > 3 {
		return bad("an answer offers at most 3 follow-ups")
	}
	for i, v := range a.FollowUps {
		what := fmt.Sprintf("follow-up %d", i+1)
		if err := item(what, v); err != nil {
			return err
		}
		if err := long(what, v, 80); err != nil {
			return err
		}
	}
	recommended := 0
	var changes []*cellv1.ChangeRequest
	for i, o := range a.Options {
		if strings.TrimSpace(o.Title) == "" {
			return bad("option %d needs a title", i+1)
		}
		if err := long(fmt.Sprintf("option %d's title", i+1), o.Title, 200); err != nil {
			return err
		}
		if err := long(fmt.Sprintf("option %d's why", i+1), o.Why, 1000); err != nil {
			return err
		}
		if err := long(fmt.Sprintf("option %d's effort", i+1), o.Effort, 200); err != nil {
			return err
		}
		if err := long(fmt.Sprintf("option %d's done", i+1), o.Done, 300); err != nil {
			return err
		}
		if o.Recommended {
			recommended++
		}
		// The risk is the change's (E-247): the model's word is not taken.
		a.Options[i].Risk = ""
		if o.Change == "" {
			continue
		}
		cr, err := s.taskChange(ctx, t, o.Change)
		if err != nil {
			return err
		}
		if cr == nil {
			return bad("option %d names change %q, which this task did not propose", i+1, o.Change)
		}
		if slices.ContainsFunc(changes, func(c *cellv1.ChangeRequest) bool { return c.Name == cr.Name }) {
			return bad("option %d names change %s again: one option per change", i+1, cr.Name)
		}
		a.Options[i].Risk = cr.Spec.Risk
		changes = append(changes, cr)
	}
	if recommended > 1 {
		return bad("at most one option is recommended")
	}
	// Options that name changes exclude each other (E-247): a person
	// approves one and the API rejects the others. So each still waits for
	// a decision; one that applied itself (E-95) is done, not an option.
	for _, cr := range changes {
		if len(changes) > 1 && t.Spec.Kind != cellv1.TaskRound && (cr.Spec.Approval.Decision != "" || cr.Status.FinishedAt != nil) {
			return bad("change %s was decided already: only changes that wait for a person can be options against each other, name it in the summary instead", cr.Name)
		}
	}
	if err := s.checkBlocks(ctx, t, a.Blocks, all); err != nil {
		return err
	}
	return s.checkReceipt(ctx, t, a.Receipt)
}

// checkReceipt refuses a receipt for a change of another task or one that
// has not ended, "worked" for a change that never applied, and an answer
// to the news of a change without a receipt for it (E-109).
func (s *Server) checkReceipt(ctx context.Context, t *cellv1.Task, rc *cellv1.TaskReceipt) error {
	bad := func(format string, args ...any) error { return errorf(http.StatusBadRequest, format, args...) }
	if news := t.Status.Reply; news != nil && news.Change != "" && (rc == nil || rc.Change != news.Change) {
		return bad("the answer to the news of change %s needs a receipt for it", news.Change)
	}
	if rc == nil {
		return nil
	}
	switch rc.Outcome {
	case "worked", "didNotWork", "unclear":
	default:
		return bad("the receipt's outcome must be worked, didNotWork or unclear")
	}
	cr, err := s.taskChange(ctx, t, rc.Change)
	if err != nil {
		return err
	}
	if cr == nil {
		return bad("the receipt names change %q, which this task did not propose", rc.Change)
	}
	if cr.Status.FinishedAt == nil {
		return bad("change %s has not ended yet: a receipt follows its news", rc.Change)
	}
	if rc.Outcome == "worked" && cr.Status.Phase != cellv1.RunSucceeded {
		return bad("change %s ended %s, so it did not work as proposed", rc.Change, cr.Status.Phase)
	}
	return nil
}

// wentWell is what the platform itself can say in a receipt for cr: it
// worked, or its watch still goes on. Empty where somebody has to look: it
// did not succeed, or one of its checks failed or saw too little.
func wentWell(cr *cellv1.ChangeRequest) string {
	if cr == nil || cr.Status.Phase != cellv1.RunSucceeded {
		return ""
	}
	outcome := "worked"
	if len(cr.Status.Checks) < len(cr.Spec.Checks) {
		outcome = "unclear"
	}
	for _, c := range cr.Status.Checks {
		switch c.State {
		case "Failed", "Inconclusive":
			return ""
		case "Passed":
		default:
			outcome = "unclear"
		}
	}
	return outcome
}

// quoted tells whether the step's result holds quote, whitespace aside (a
// model spaces JSON as it likes): as it stands in the JSON the API answered,
// or as the model read it, without what is empty in between and with times and
// sizes in its words.
func quoted(st store.Step, quote string, loc *time.Location) bool {
	flat := func(s string) string { return strings.Join(strings.Fields(s), "") }
	q := flat(asWritten.Replace(quote))
	if q == "" {
		return false
	}
	j := strconv.Quote(q)
	method, path, _ := strings.Cut(st.Call, " ")
	for _, read := range []string{st.Excerpt, apidoc.Told(method, path, []byte(st.Excerpt), 2*len(st.Excerpt), loc),
		// A long answer has only its ends kept, which are no JSON.
		apidoc.ToldPiece(st.Excerpt, false, loc), apidoc.ToldPiece(st.Excerpt, true, loc)} {
		e := flat(asWritten.Replace(read))
		if strings.Contains(e, q) || strings.Contains(e, j[1:len(j)-1]) {
			return true
		}
	}
	return false
}

// asWritten takes back what JSON escapes for HTML's sake alone.
var asWritten = strings.NewReplacer(`\u003c`, "<", `\u003e`, ">", `\u0026`, "&")

// taskChange is change name if task t proposed it, or nil. A change that
// does not exist and one of another task look the same: an agent learns no
// names of changes outside its task.
func (s *Server) taskChange(ctx context.Context, t *cellv1.Task, name string) (*cellv1.ChangeRequest, error) {
	var cr cellv1.ChangeRequest
	err := s.Kube.Get(ctx, client.ObjectKey{Name: name}, &cr)
	if err != nil && !apierrors.IsNotFound(err) && !apierrors.IsInvalid(err) {
		return nil, err
	}
	if err != nil || cr.Spec.Task != t.Name {
		return nil, nil
	}
	return &cr, nil
}

// readsIn is the language a task's person reads, for nobody's task (nil) the
// company's.
func (s *Server) readsIn(ctx context.Context, u *keycloak.User) (string, error) {
	language, err := cell.ReadCompanyLanguage(ctx, s.Kube)
	if err != nil || u == nil {
		return language, err
	}
	return cmp.Or(preferencesOf(u).Language, language), nil
}

// statusWords are what a finding's status is called in an answer's text.
var statusWords = map[string]string{"confirmed": "Confirmed", "suspected": "Suspected", "ruledOut": "Ruled out"}

// render is an answer as plain text, the task's result, with its headings in
// the language of whoever reads it: once they stand between the agent's words
// nothing says them any more (E-1333). What the agent took the task to be
// stays out (E-899).
func render(a *cellv1.TaskAnswer, language string) string {
	in := func(words string) string { return say.In(language, words) }
	var b strings.Builder
	b.WriteString(unmark(strings.TrimSpace(a.Summary)))
	if len(a.Findings) > 0 {
		b.WriteString("\n\n" + in("Found") + ":")
	}
	for _, f := range a.Findings {
		fmt.Fprintf(&b, "\n- [%s] %s%s", strings.ToLower(in(statusWords[f.Status])), unmark(f.Claim), stepsText(f.Steps))
		if f.Quote != "" {
			fmt.Fprintf(&b, " %q", f.Quote)
		}
	}
	renderBlocks(&b, a.Blocks, in)
	if len(a.Options) > 0 {
		b.WriteString("\n\n" + in("Options") + ":")
	}
	for i, o := range a.Options {
		fmt.Fprintf(&b, "\n%d. %s", i+1, unmark(o.Title))
		if o.Recommended {
			b.WriteString(" (" + strings.ToLower(in("Recommended")) + ")")
		}
		if o.Why != "" {
			b.WriteString(": " + unmark(o.Why))
		}
		if o.Change != "" {
			b.WriteString(" " + in("Change: "+o.Change))
		}
		if o.Risk != "" {
			b.WriteString(" " + in("Risk: "+o.Risk+"."))
		}
		if o.Effort != "" {
			b.WriteString(" " + in("Effort: "+unmark(o.Effort)))
		}
		if o.Done != "" {
			b.WriteString(" " + in("Done when: "+unmark(o.Done)))
		}
	}
	if rc := a.Receipt; rc != nil {
		b.WriteString("\n\n" + in(fmt.Sprintf("Receipt for change %s: %s", rc.Change, rc.Outcome)))
	}
	b.WriteString(readOn(a.Sources))
	// The scope comes last: a long one must not cut the options off the result.
	healthy := make([]string, len(a.Healthy))
	for i, h := range a.Healthy {
		healthy[i] = h.What + stepsText(h.Steps)
	}
	for _, l := range []struct {
		title string
		items []string
	}{{"Affected", a.Affected}, {"Checked and healthy", healthy}, {"Not checked", a.Unchecked}} {
		if len(l.items) > 0 {
			items := make([]string, len(l.items))
			for i, it := range l.items {
				items[i] = unmark(it)
			}
			b.WriteString("\n\n" + in(l.title) + ":\n- " + strings.Join(items, "\n- "))
		}
	}
	return b.String()
}

// marks are the bold and code marks an answer's prose may carry (E-254).
var marks = regexp.MustCompile("`([^`]+)`|\\*\\*((?:`[^`]*`|.)+?)\\*\\*")

// unmark drops them, so the result stays plain text; code keeps its contents.
func unmark(s string) string {
	return marks.ReplaceAllStringFunc(s, func(m string) string {
		if strings.HasPrefix(m, "`") {
			return m[1 : len(m)-1]
		}
		return unmark(m[2 : len(m)-2])
	})
}

// stepsText names the steps that show a claim, as " (steps 1, 3)".
func stepsText(ns []int32) string {
	if len(ns) == 0 {
		return ""
	}
	steps := make([]string, len(ns))
	for i, n := range ns {
		steps[i] = strconv.Itoa(int(n))
	}
	label := " (steps "
	if len(steps) == 1 {
		label = " (step "
	}
	return label + strings.Join(steps, ", ") + ")"
}
