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

// An answer to a question of the agent's asks for what the question named
// (E-900): "Shall I open the wiki to marketing?" and "Yes" are one request,
// as are "For whom shall I open the wiki?" and "Marketing". Without it the
// person would be asked for a yes to the yes they just gave.

var (
	// offersTo is a question whether, or for what, the agent shall do something.
	offersTo = regexp.MustCompile(` (?:(?:shall|should|may|can|could) i|want me to|like me to|if i|soll(?:te)? ich|ich soll|darf ich|kann ich|dass ich|wenn ich) `)
	// agrees is a question about the sentence before it: "Is that right?"
	agrees = regexp.MustCompile(`^ (?:(?:passt|stimmt|ist) (?:das|es|dir das)(?: so)?(?: für (?:dich|sie))?(?: ok| okay| recht| in ordnung)?|passt(?: so)?|einverstanden|okay(?: so)?|ok(?: so)?|soll ich(?: das| es)?(?: so)?(?: machen| tun| umsetzen| anlegen| einrichten)?|(?:shall|should) i(?: do (?:it|that|this)| go ahead)?|(?:is|does) (?:that|this)(?: sound| look)? (?:ok|okay|right|fine|good)(?: with you)?|(?:sounds|looks) (?:good|right)|agreed|go ahead) $`)
	// openQuestion asks for more than a yes.
	openQuestion = anyOf(`who whom whose what which how where when wer wen wem wessen was welche\p{L}* wie wo wohin wann`)
	// ifI is no condition: "Is it fine if I open it?"
	ifI = regexp.MustCompile(` (?:if i|wenn ich) `)
)

// questionIn is what the agent asked at the end of text, in the sentence that
// asks and the one it is about; "" when it offers nothing that a yes, or a
// name, answers clearly.
func questionIn(text string) string {
	all := sentences(strings.TrimSpace(text))
	at := len(all) - 1
	for at >= 0 && !strings.Contains(all[at], "?") {
		at--
	}
	if at < 0 {
		return ""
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

// answered is the request that answer makes together with the question it
// answers; "" when it is none.
func answered(question, answer string) string {
	p := spoken(answer)
	if question == "" || takesBack.MatchString(p) || strings.Contains(answer, "?") {
		return ""
	}
	last := sentences(question)
	yes := saysYes.MatchString(p)
	switch q := spoken(last[len(last)-1]); {
	case !yes && (!openQuestion.MatchString(q) || len(strings.Fields(p)) > maxNamed):
		return ""
	}
	// A passing "ok" is no yes to what cannot be undone.
	if deletes.MatchString(spoken(question)) && !clearYes.MatchString(p) {
		return ""
	}
	return strings.TrimRight(question, "?! ") + ": " + answer
}

// lastAsked is the question the agent of t ended its last turn with.
func lastAsked(t *cellv1.Task) string {
	switch t.Status.Phase {
	case cellv1.RunSucceeded, cellv1.RunWaitingForInput:
	default:
		return ""
	}
	said := t.Status.Result
	if a := t.Status.Answer; a != nil {
		said = a.Summary
	}
	q := questionIn(unmark(said))
	if utf8.RuneCountInString(q) > maxAskedFor {
		return ""
	}
	return q
}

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
	var next Budget
	if json.Unmarshal(raw, &next) != nil || next.Monthly <= 0 || !aboutMoney.MatchString(spoken(q.Words)) || !q.names(fmt.Sprint(next.Monthly)) {
		return false, nil
	}
	// Prices left out come from the release's list again.
	return next.Currency == was.Currency && next.OwnApps == was.OwnApps && next.Knowledge == was.Knowledge &&
		maps.Equal(next.Agents, was.Agents) && maps.Equal(next.Keys, was.Keys) && maps.Equal(next.Apps, was.Apps) && maps.Equal(next.Departments, was.Departments) &&
		(next.Prices == nil || maps.Equal(next.Prices, was.Prices)), nil
}
