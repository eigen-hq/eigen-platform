package api

import (
	"net/http"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// Admins read the conversations of everyone, as the people of an IT
// department read its tickets. One that read what only its person reads
// (E-236), such as their mail, stays between that person and the agent
// (E-892): everyone else sees that it is there and how it stands, until its
// person passes it on.

// shownAnnotation marks a private conversation whose person passed it on.
var shownAnnotation = cellv1.GroupVersion.Group + "/shown"

// staysBetween tells whether what t says is for its person alone. An agent
// has rules of its own (taskFor, agentSees).
func staysBetween(c *Caller, t *cellv1.Task) bool {
	p := t.Person()
	return t.IsPrivate() && c.Role != RoleAgent && p.ID != "" && c.ID != p.ID && t.Annotations[shownAnnotation] == ""
}

// readsTask tells whether c sees task t and may read what it says: for a
// door that has no half view of a conversation, such as A2A.
func readsTask(c *Caller, t *cellv1.Task) bool { return seesTask(c, t) && !staysBetween(c, t) }

// mayListen refuses what t says to everyone it is not for.
func mayListen(c *Caller, t *cellv1.Task) error {
	if !staysBetween(c, t) {
		return nil
	}
	who := t.Person().Name
	return errorf(http.StatusForbidden, "This stays between %[1]s and the agent | It holds something only %[1]s may read. | %[1]s can pass it on from the conversation, then you see all of it. | raw: task %[2]s", who, t.Name)
}

// withhold empties v of everything the task says.
func (v *taskView) withhold() {
	v.Withheld = true
	v.Input, v.Result, v.About, v.Answer, v.Reply, v.Proposal = "", "", nil, nil, nil, nil
	v.Queued, v.Todos, v.Rights, v.Attachments = []replyView{}, []todoView{}, []rightView{}, nil
}
