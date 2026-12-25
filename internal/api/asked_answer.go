package api

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"strings"
	"unicode/utf8"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// An answer to an offer of the agent's asks for what the agent said
// (E-900): "Shall I open the wiki to marketing?" and "Yes" are one request,
// as are "For whom shall I open the wiki?" and "Marketing". Without it the
// person would be asked for a yes to the yes they just gave.
//
// An agent rarely puts all of it in the question: it says what it found in
// the wiki and asks "Shall I let marketing in?". The person read the whole
// message, so what it names counts, and the question says whether a yes is
// clear (E-934).

var (
	// offersTo is a question whether, or for what, the agent shall do something.
	offersTo = regexp.MustCompile(` (?:shall|should|(?:may|can|could) i|want me to|like me to|do you want|would you like|ok(?:ay)? to|if i|soll(?:en|te|ten)?|darf ich|kann ich|dass ich|wenn ich|(?:möchtest|willst) du|(?:möchten|wollen) (?:sie|wir)) `)
	// agrees is a question about the sentence before it: "Is that right?"
	agrees = regexp.MustCompile(`^ (?:(?:passt|stimmt|ist) (?:das|es|dir das)(?: so)?(?: für (?:dich|sie))?(?: ok| okay| recht| richtig| in ordnung)?|(?:möchtest du|möchten sie|willst du|wollen sie) (?:das|es)(?: so)?|passt(?: so)?|einverstanden|okay(?: so)?|ok(?: so)?|soll ich(?: das| es)?(?: so)?(?: machen| tun| umsetzen| anlegen| einrichten)?|(?:shall|should) i(?: do (?:it|that|this)| go ahead)?|(?:is|does) (?:that|this)(?: sound| look)? (?:ok|okay|right|fine|good)(?: with you)?|(?:sounds|looks) (?:good|right)|agreed|go ahead) $`)
	// openQuestion asks for more than a yes.
	openQuestion = anyOf(`who whom whose what which how where when wer wen wem wessen was welche\p{L}* wie wo wohin wann`)
	// ifI is no condition: "Is it fine if I open it?"
	ifI = regexp.MustCompile(` (?:if i|wenn ich) `)
	// asksForYes is a sentence that asks for a yes without a question: "Just
	// say yes, and I set it up."
	asksForYes = regexp.MustCompile(` (?:ja|yes|ok|okay) (?:.* )?(?:genüg\p{L}*|reich\p{L}*|enough|will do|dann|then|and i|and it) | (?:antworte\p{L}*|sag\p{L}*|schreib\p{L}*|brauche|warte\p{L}*|reply|answer|say|write|type|need|wait\p{L}*) (?:.* )?(?:ja|yes|ok|okay) | (?:bestätig\p{L}*|confirm) `)
)

// questionIn is what the agent asked at the end of text, in the sentence that
// asks and the one it is about; "" when it offers nothing that a yes, or a
// name, answers clearly.
func questionIn(text string) string {
	all := sentences(strings.TrimSpace(text))
	last := func(is func(string) bool) int {
		at := len(all) - 1
		for at >= 0 && !is(all[at]) {
			at--
		}
		return at
	}
	at := last(func(s string) bool { return strings.Contains(s, "?") })
	if at < 0 {
		if at = last(func(s string) bool { return asksForYes.MatchString(spoken(s)) }); at < 0 {
			return ""
		}
		return strings.TrimSpace(all[at])
	}
	q := all[at]
	switch p := spoken(q); {
	case agrees.MatchString(p) && at > 0:
		q = all[at-1] + q
	case agrees.MatchString(p) || !offersTo.MatchString(p):
		return ""
	}
	// "Shall I leave it closed?", "this one or that one?": which one a yes
	// means is not clear.
	rest, _ := leftOut(q)
	if p := spoken(rest); saysNo.MatchString(p) || depends.MatchString(ifI.ReplaceAllString(p, " ")) {
		return ""
	}
	return strings.TrimSpace(q)
}

// maxNamed is the most words of an answer that only names something: a longer
// one is a request of its own.
const maxNamed = 8

// answered is the request that answer makes together with the question in
// what the agent said before it; "" when it is none.
func answered(said, answer string) string {
	question, p := questionIn(said), spoken(inOurWords(answer))
	if question == "" || takesBack.MatchString(p) || strings.Contains(answer, "?") {
		return ""
	}
	last := sentences(question)
	yes := saidYesTo(answer)
	switch q := spoken(last[len(last)-1]); {
	case !yes && (!openQuestion.MatchString(q) || len(strings.Fields(p)) > maxNamed):
		return ""
	}
	// A passing "ok" is no yes to what cannot be undone.
	if deletes.MatchString(spoken(question)) && !clearYes.MatchString(p) {
		return ""
	}
	return strings.TrimRight(question, "?!. ") + ": " + answer
}

// lastOffer is what the agent of t said last, when it ends in an offer an
// answer can take up.
func lastOffer(t *cellv1.Task) string {
	switch t.Status.Phase {
	case cellv1.RunSucceeded, cellv1.RunWaitingForInput:
	default:
		return ""
	}
	said := t.Status.Result
	if a := t.Status.Answer; a != nil {
		said = a.Summary
	}
	said = strings.TrimSpace(unmark(said))
	if q := questionIn(said); q == "" || utf8.RuneCountInString(q) > maxAskedFor {
		return ""
	}
	return said
}

// amount tells whether the request names amount n: where the question or the
// answer has a number, it is that one.
func (q request) amount(n float64) bool {
	if anyNumber.MatchString(q.Words) {
		return mentions(q.Words, fmt.Sprint(n))
	}
	return mentions(q.Seen, fmt.Sprint(n))
}

var anyNumber = regexp.MustCompile(`\p{N}`)

// aboutMoney names a limit for what may be spent.
var aboutMoney = anyOf(`limit\p{L}* budget\p{L}* cap most maximum spend cost costs höchstens maximal obergrenze kostenlimit monatslimit ausgeben kosten`)

// budgetAsked tells whether request q names the limit that body sets for the
// month, and body changes nothing else of the budget (E-900).
func (s *Server) budgetAsked(ctx context.Context, q request, body map[string]json.RawMessage) (bool, error) {
	was, err := s.budget(ctx)
	if err != nil {
		return false, err
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return false, err
	}
	next, err := was.with(raw)
	if err != nil || next.Monthly <= 0 || !aboutMoney.MatchString(spoken(q.Words+" "+q.Seen)) || !q.amount(next.Monthly) {
		return false, nil
	}
	return next.Currency == was.Currency && next.OwnApps == was.OwnApps && next.Knowledge == was.Knowledge &&
		maps.Equal(next.Agents, was.Agents) && maps.Equal(next.Keys, was.Keys) && maps.Equal(next.Apps, was.Apps) && maps.Equal(next.Departments, was.Departments) &&
		maps.Equal(next.Prices, was.Prices), nil
}

// saidYesTo tells whether answer is a yes to the offer it answers: one that
// only starts like one ("Ok, tell me more") is none.
func saidYesTo(answer string) bool {
	if yes, _ := plainYes(answer); yes != "" {
		return true
	}
	yes, _ := fullYes(answer)
	return yes != ""
}
