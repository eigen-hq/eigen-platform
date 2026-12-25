package api

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"
)

// A call names people and groups; what it makes of them it does not say. A
// request holds these names for other reasons too ("restart Notes and tell
// the admin Ben"), so it has a word for that as well.

// asksOf tells whether the request asks for what p makes of the people in it.
func (q request) asksOf(p *planOperation, known inCell) bool {
	var b struct {
		Add, Remove, Groups []string
		Username, Name      string
		Guest               bool
		Kind                *string
		Parent              string
	}
	if raw, err := json.Marshal(p.Body); err != nil || json.Unmarshal(raw, &b) != nil {
		return false
	}
	switch p.Operation {
	case "changeGroupMembers":
		return q.changesMembers(p.Path["name"], b.Add, b.Remove, known)
	case "createUser":
		return q.asGuest(b.Guest) && (!slices.ContainsFunc(b.Groups, adminGroup) || q.makesAdmin(known, b.Username, b.Name))
	case "setGroupStructure":
		return b.Kind == nil || q.moves(p.Path["name"], b.Parent, known)
	}
	return true
}

func adminGroup(name string) bool { return strings.EqualFold(strings.TrimSpace(name), GroupAdmins) }

// changesMembers tells whether the request asks that add join group and remove
// leave it. Who is in the admins' opens everything here, and who goes loses
// what the group opened.
func (q request) changesMembers(group string, add, remove []string, known inCell) bool {
	return (len(remove) == 0 || outOf.MatchString(spoken(q.Words)) || outOf.MatchString(spoken(q.Seen))) &&
		(!adminGroup(group) || !slices.ContainsFunc(add, func(who string) bool { return !q.makesAdmin(known, who) }))
}

// moves tells whether the request asks that group be a team of department:
// everyone in it opens what the department opens. "" is no department.
func (q request) moves(group, department string, known inCell) bool {
	var under []string // where it is now: groups of one name in another case all count
	for _, c := range known {
		if c.kind == "groups" && c.is(group) {
			under = append(under, c.under)
		}
	}
	if under == nil { // a new one
		under = []string{""}
	}
	return !slices.ContainsFunc(under, func(u string) bool { return u != department && !q.names(cmp.Or(department, u)) })
}

// asGuest tells whether an account is of the kind the request asks for. Who is
// from outside opens the apps they were let in to; an account like everyone's
// opens what all people here open, too (E-939).
func (q request) asGuest(guest bool) bool {
	return guest || !fromOutside.MatchString(spoken(q.Words)) && !fromOutside.MatchString(spoken(q.Seen))
}

// makesAdmin tells whether the request says that who, also called ways,
// becomes an admin of the cell.
func (q request) makesAdmin(known inCell, who string, ways ...string) bool {
	who = strings.TrimSpace(who)
	ways = append(ways, who)
	var others []string
	for _, c := range known {
		switch {
		case c.kind != "users":
		case c.is(who):
			ways = slices.Concat(ways, c.ids, c.ways)
		default:
			others = slices.Concat(others, c.ids, c.ways)
		}
	}
	mark := func(s string) string { return signed(signed(spoken(s), ways, " _ "), others, " + ") }
	text := q.Words + "\n\n" + q.Seen
	alone := strings.Contains(mark(text), " _ ") && !strings.Contains(mark(text), " + ")
	return slices.ContainsFunc(sentences(text), func(s string) bool {
		return slices.ContainsFunc(append(clauseEnd.Split(strings.ToLower(s), -1), s), func(part string) bool {
			if part = mark(part); alone {
				part = pronoun.ReplaceAllString(part, " _ ")
			}
			return toAdmin.MatchString(part)
		})
	})
}

// signed is s, as spoken, with sign in place of each of ways. The word admin
// stays: it may be somebody's name here.
func signed(s string, ways []string, sign string) string {
	for _, w := range slices.SortedFunc(slices.Values(ways), func(a, b string) int { return len(b) - len(a) }) {
		if w = wordsOf(w); strings.TrimSpace(w) != "" && !anAdmin.MatchString(w) {
			s = strings.ReplaceAll(s, w, sign)
		}
	}
	return s
}
