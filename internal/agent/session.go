package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"runtime/debug"
	"strings"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	platform "github.com/eigen-hq/eigen-platform/internal/cell"
)

// session is one task at work: its conversation, and what the model is offered.
type session struct {
	a     *Agent
	t     task
	tr    *transcript
	msgs  []message
	tools []tool
	live  *progress

	model Model
	// billed is the model a call goes to, as the API named it at the
	// call's check: an answer without its model counts there, also when the
	// provider changed while the call ran.
	billed string
	// long tells the conversation outgrew the window.
	long bool
	// made is how many model calls the run made before a restart, calls how
	// many since; cuts is how many turns in a row broke off.
	made, calls, cuts int
	// refused is how many answers of the run the platform did not take.
	refused int
	// seen is how many tools the last call saw, retooled that they changed.
	seen     int
	retooled bool
}

// over ends a step with the task's answer; a step that answers nil goes on.
func over(with answer) *answer { return &with }

// work lets the model work on a claimed task and returns its answer. A fault
// of the harness ends this task alone, and not the others with it (E-1055).
func (a *Agent) work(ctx context.Context, t task) (end answer) {
	defer func() {
		if p := recover(); p != nil {
			a.Log.Error("a run broke", "task", t.Name, "panic", p, "stack", string(debug.Stack()))
			end = failed(platform.Failure{What: "The agent stopped before it finished", Why: "it tripped over a mistake of its own, not of yours", State: "What it did so far is in the steps",
				Next: "Reply to let it go on, or ask again", Raw: fmt.Sprint(p)}.String())
		}
	}()
	s := &session{a: a, t: t, model: *a.Model,
		tr: &transcript{a: a, path: "/v0/tasks/" + url.PathEscape(t.Name) + "/items"}}
	if t.waited {
		// It only looks whether it goes on: others wait too, and a call that
		// breaks off costs.
		s.model.Patience, s.model.once = 0, true
	}
	if err := s.begin(ctx); err != nil {
		return stuck(err)
	}
	if end := s.takeUp(ctx); end != nil && s.taken(ctx, end) {
		return *end
	}
	live, unfollow := a.progress(ctx, t.Name)
	defer unfollow()
	s.live = live
	for {
		if end := s.turn(ctx); end != nil && s.taken(ctx, end) {
			return *end
		}
	}
}

// refusedNote tells the model that the platform did not take its answer.
const refusedNote = "The platform did not take your answer: %s\n\nWhat you found and did stands. Put right what it names and answer again."

// refusals is how often a run's answers may be refused before it fails.
const refusals = 3

// taken hands the run's end to the platform. One the platform refuses goes
// back to the model with why, which can put it right (E-1700); it is false
// then, and the run goes on.
func (s *session) taken(ctx context.Context, end *answer) bool {
	if end.Failed {
		return true
	}
	err := s.a.finish(ctx, s.t.Name, *end)
	if err == nil {
		end.kept = true
		return true
	}
	var said *platformError
	if s.refused++; s.refused >= refusals || !errors.As(err, &said) || passing(err) || s.a.lost(ctx, s.t.Name) {
		return true
	}
	return s.say(ctx, message{Role: "user", Text: fmt.Sprintf(refusedNote, said)}) != nil
}

// begin brings the session its tools, its instructions and what was said so far.
func (s *session) begin(ctx context.Context) error {
	instructions, err := s.offered(ctx)
	if err != nil {
		return err
	}
	// A retry asks as a next call does.
	s.model.Wait = func(ctx context.Context) (string, error) {
		why, v, err := s.a.ready(ctx, s.t.Name, s.long)
		if err == nil && v.BudgetReached != "" {
			err = noMoney(why)
		} else if err == nil && why != "" {
			err = errors.New(why)
		}
		name, bill, _ := v.call(s.a.Model.Name, s.long)
		s.billed = bill
		return name, err
	}
	prompt, err := promptFor(s.t, instructions, s.tools)
	if err != nil {
		return err
	}
	said, made, err := s.a.conversation(ctx, s.t, s.tr, s.tools)
	if err != nil {
		return err
	}
	s.made = made
	s.msgs = append([]message{{Role: "system", Text: prompt}}, said...)
	return s.load(ctx, s.msgs)
}

// offered reads the task's tools. Read for every task: a change to the Agent
// counts from the next one.
func (s *session) offered(ctx context.Context) (instructions string, err error) {
	if s.tools, instructions, err = s.a.offered(ctx, s.t.Name); err != nil {
		return "", err
	}
	return instructions, nil
}

// unkept ends a step whose answer the model gave and the platform could not
// keep: the run asks for it again, which costs each time (E-1055).
func unkept(err error) *answer {
	a := stuck(err)
	if a.Again != nil {
		a.Again.Reason = cellv1.WaitCut
	}
	return &a
}

func (s *session) load(ctx context.Context, msgs []message) error {
	if err := s.a.load(ctx, s.t.Name, msgs); err != nil {
		return fmt.Errorf("files: %w", err)
	}
	return nil
}

// say adds messages to the conversation and its transcript.
func (s *session) say(ctx context.Context, msgs ...message) error {
	s.msgs = append(s.msgs, msgs...)
	return s.tr.add(ctx, msgs...)
}

// takeUp goes on with a run after a restart (E-184) where it stopped: with
// the calls of its last turn that have no output yet, or with the end that
// turn's outputs make. It keeps the model calls it made before.
func (s *session) takeUp(ctx context.Context) *answer {
	switch last := s.msgs[len(s.msgs)-1]; {
	case last.Role == "assistant" && len(last.Calls) == 0:
		return over(answer{Result: strings.TrimSpace(last.Text)})
	case last.Role == "assistant" || last.Role == "tool":
		turn := len(s.msgs) - 1
		for s.msgs[turn].Role == "tool" {
			turn--
		}
		if end := s.act(context.WithValue(ctx, resumedKey{}, true), s.msgs[turn].Calls, s.msgs[turn+1:]); end != nil {
			return end
		}
	}
	// It goes on counting the cuts it ended with.
	for i := len(s.msgs) - 1; s.made > 0 && i >= 0 && cut(s.msgs[i]); i-- {
		s.cuts++
	}
	if s.cuts >= 2 {
		return over(brokeOff("", ""))
	}
	return nil
}

// act makes the calls of a turn; had are the outputs it has already.
func (s *session) act(ctx context.Context, calls []toolCall, had []message) *answer {
	if owed(s.msgs) {
		ctx = context.WithValue(ctx, owedKey{}, true)
	}
	outputs, end, done, err := s.a.act(ctx, s.tools, s.tr, calls, had)
	if err != nil {
		return over(stuck(err))
	}
	// Also when the turn ends the task: the platform may refuse the end, and
	// then the run goes on from here (taken).
	s.msgs = append(s.msgs, outputs...)
	if done {
		return &end
	}
	return nil
}

// turn is one call of the model, and the calls it wants made.
func (s *session) turn(ctx context.Context) *answer {
	if end := s.nudge(ctx); end != nil {
		return end
	}
	if err := s.listen(ctx); err != nil {
		return over(stuck(err))
	}
	fits, small, end := s.ready(ctx)
	if end != nil {
		return end
	}
	see, fits, err := s.shown(ctx, fits, small)
	if err != nil {
		return unkept(err) // its summary
	}
	reply, stop, err := s.ask(ctx, see, fits)
	if err != nil {
		end := noAnswer(err)
		end.Refused = s.model.refused
		return &end
	}
	s.calls++
	if stop != "stop" && (stop != "tool_calls" || len(reply.Calls) == 0) {
		return s.cutOff(ctx, reply, stop)
	}
	text := strings.TrimSpace(reply.Text)
	if len(reply.Calls) == 0 && text == "" {
		// Nobody can read an end without a word.
		return s.cutOff(ctx, reply, "it was empty")
	}
	s.cuts = 0
	if err := s.say(ctx, reply); err != nil {
		return unkept(err)
	}
	if len(reply.Calls) == 0 {
		return over(answer{Result: text})
	}
	return s.act(ctx, reply.Calls, nil)
}

// nudge stops a run that goes in circles, after telling it so, and has a long
// one take stock.
func (s *session) nudge(ctx context.Context) *answer {
	note, all := "", s.made+s.calls
	switch n := again(s.msgs); {
	case n >= circles:
		return over(failed(platform.Failure{What: "I stopped because I was going in circles", Why: fmt.Sprintf("the same step brought nothing new %d times in a row", n),
			State: "What I found so far is in the steps", Next: "Reply with anything that could help me on, or just ask me to try another way"}.String()))
	case n == circling:
		note = fmt.Sprintf(circleNote, n)
	case all > 0 && all%stockEvery == 0:
		note = fmt.Sprintf(stockNote, all)
	}
	if note == "" || noted(s.msgs) {
		return nil
	}
	if err := s.say(ctx, message{Role: "user", Text: note}); err != nil {
		return over(stuck(err))
	}
	return nil
}

// listen takes in what people sent while the agent worked, before its next
// call (E-218).
func (s *session) listen(ctx context.Context) error {
	more, _, err := s.a.queued(ctx, s.t.Name)
	if err != nil || len(more) == 0 {
		return err
	}
	if err := s.load(ctx, more); err != nil {
		return err
	}
	if err := s.say(ctx, more...); err != nil {
		return err
	}
	// One may say that an admin gave it a tool (E-462).
	_, err = s.offered(ctx)
	return err
}

// ready settles which model the next call goes to and how much of the
// conversation fits; small tells a model with little room. Asked before each call: the budget may run out mid-task
// (E-169).
// ponytail: each running task may spend one call past the budget; a gateway
// that prices calls would stop it exactly.
func (s *session) ready(ctx context.Context) (fits int, small bool, end *answer) {
	s.long = size(s.msgs) > window
	why, v, err := s.a.ready(ctx, s.t.Name, s.long)
	if err != nil {
		return 0, false, over(stuck(fmt.Errorf("models: %w", err)))
	}
	// The gateway routes a model of the agent's own to the provider (E-201).
	s.model.Name, s.billed, fits = v.call(s.a.Model.Name, s.long)
	s.model.small = v.Context > 0
	if why != "" {
		if v.BudgetReached != "" {
			return 0, false, over(noMoney(why).answer())
		}
		return 0, false, over(failed(platform.Failure{What: "The agent stopped before an answer", Why: why}.String()))
	}
	return fits, v.Context > 0, nil
}

// shown is what the next call sees: its tools, and a conversation that fits
// beside them.
func (s *session) shown(ctx context.Context, fits int, small bool) (see []tool, room int, err error) {
	if see, err = shown(s.t.Kind, s.tools, s.msgs); err != nil {
		return nil, 0, err
	}
	// The tools go with every call, and count where the room is small.
	if small {
		for _, x := range see {
			b, _ := json.Marshal(x.Params)
			fits -= len(x.Name) + len(x.Description) + len(b)
		}
		fits = max(fits, minRoom)
	}
	// What no longer fits is summed up by the agent itself (E-890), so
	// it goes on with what it knows. Without a summary the oldest
	// outputs go, as trim says.
	if !sums(s.msgs, fits) {
		return see, fits, nil
	}
	sum, used, err := s.model.sumUp(ctx, trim(s.msgs, fits), see, effortOf(s.t))
	s.tr.count(used, s.billed)
	if err != nil {
		s.a.Log.Warn("the conversation was not summed up", "task", s.t.Name, "error", err)
		return see, fits, nil
	}
	if err := s.tr.add(ctx, sum); err != nil {
		return nil, 0, err
	}
	s.msgs = append(s.msgs[:1:1], summedUp(append(s.msgs[1:], sum))...)
	see, err = shown(s.t.Kind, s.tools, s.msgs)
	return see, fits, err
}

// ask makes the model call.
func (s *session) ask(ctx context.Context, see []tool, fits int) (reply message, stop string, err error) {
	first := s.calls == 0
	s.retooled, s.seen = s.retooled || !first && len(see) != s.seen, len(see)
	complete := func() (used usage, err error) {
		reply, stop, used, err = s.model.complete(ctx, trim(s.msgs, fits), see, effortOf(s.t), s.live.add)
		return used, err
	}
	used, err := complete()
	// A reply, and a run taken up again after a restart, go on under the
	// system prompt and tools of now: other notes, other instructions,
	// another release. Claude refuses reasoning made under another one, or
	// before outputs trimmed since (preserved thinking), while older Claude
	// models need a tool call's reasoning back: the first call sends it, and
	// on a refusal the run goes on without any, which is allowed, and keeps
	// it out.
	if (first || s.retooled || size(s.msgs) > fits) && unfit(err) && unreason(s.msgs) {
		if s.model.Name, err = s.model.Wait(ctx); err == nil {
			used, err = complete()
		}
	}
	// The rest of the turn's text is shown before the turn goes in.
	s.live.send(ctx)
	if err != nil {
		return reply, stop, err
	}
	s.tr.count(used, s.billed)
	s.tr.answered, s.tr.refused, s.model.refused = s.model.answered, s.model.refused, nil
	s.model.Patience, s.model.once = s.a.Model.Patience, false
	return reply, stop, nil
}

// cutOff drops a turn cut at the token limit or by a filter: it may hold half
// a call, half an answer, or reasoning without its signature. The model, told
// so, does it again. A second cut in a row would likely repeat. Calls on a
// turn that ended as "stop" are whole; some OpenAI-compatible servers end
// every turn so.
// The note goes into the transcript even on the second cut: it carries the
// call's usage, and a reply that goes on from there tells the model what was
// lost.
func (s *session) cutOff(ctx context.Context, reply message, stop string) *answer {
	if err := s.say(ctx, message{Role: "user", Text: fmt.Sprintf(cutNote, stop)}); err != nil {
		return unkept(err)
	}
	if s.cuts++; s.cuts == 2 {
		return over(brokeOff(" ("+stop+")", strings.TrimSpace(reply.Text)))
	}
	return nil
}

func brokeOff(how, raw string) answer {
	return failed(platform.Failure{What: "The agent stopped before an answer", Why: "the model broke off its reply twice in a row" + how,
		Next: "Reply to let it go on, or ask again in a narrower task", Raw: raw}.String())
}
