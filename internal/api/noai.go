package api

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Asked before there is an AI (E-1870): the question is taken and waits, and
// is answered by itself once an admin connected one. An admin connects it
// where they asked; everyone else's question reaches the admins.

// toldAIAnnotation marks the question the admins got a mail about.
var toldAIAnnotation = cellv1.GroupVersion.Group + "/told-ai"

// noAI is what needs an AI the cell does not have, in the parts of errorf.
// One code for all of it: a page connects one on the spot and goes on.
func noAI(text string) *Error {
	parts := strings.Split(text, " | ")
	e := inParts(http.StatusConflict, parts, parts)
	e.Code = cellv1.CodeNoAI
	return e
}

// asksAI are the questions of people that wait for an AI, the oldest first.
func asksAI(tasks []cellv1.Task) []*cellv1.Task {
	var out []*cellv1.Task
	for i := range tasks {
		t := &tasks[i]
		if (t.Status.Phase == "" || t.Status.Phase == cellv1.RunPending) && t.Status.Waits == nil && t.Spec.Kind == "ask" && t.Spec.Parent == "" && t.Person().Kind == "Human" {
			out = append(out, t)
		}
	}
	slices.SortFunc(out, func(a, b *cellv1.Task) int { return a.CreationTimestamp.Compare(b.CreationTimestamp.Time) })
	return out
}

// waitingAI is that the cell has no AI while others wait for one: their
// questions, and their apps an agent has to look into. What who asked
// themselves asks for an AI where they asked it.
func (s *Server) waitingAI(ctx context.Context, who *Caller, add func(inboxItem)) error {
	model, _, err := cell.WhoThinks(ctx, s.Kube)
	if err != nil || model {
		return err
	}
	var tasks cellv1.TaskList
	if err := s.Kube.List(ctx, &tasks); err != nil {
		return err
	}
	var deploys cellv1.DeployList
	if err := s.Kube.List(ctx, &deploys); err != nil {
		return err
	}
	team, people := s.team(ctx), []string{}
	var since time.Time
	first := ""
	waits := func(username, name string, at time.Time) {
		if username == who.Username {
			return
		}
		if first == "" || at.Before(since) {
			since, first = at, name
		}
		if called := team.called(username); !slices.Contains(people, called) {
			people = append(people, called)
		}
	}
	for _, t := range asksAI(tasks.Items) {
		waits(t.Person().Name, t.Name, t.CreationTimestamp.UTC())
	}
	for i := range deploys.Items {
		if d := &deploys.Items[i]; d.Status.AwaitsAI && !d.Spec.Cancelled && !slices.Contains([]string{cellv1.DeployReady, cellv1.DeployFailed, cellv1.DeployCancelled}, d.Status.Stage) && d.Spec.Requester.Kind == "Human" {
			waits(d.Spec.Requester.Name, d.Name, d.CreationTimestamp.UTC())
		}
	}
	if len(people) == 0 {
		return nil
	}
	add(inboxItem{ID: "ai:" + first, Kind: "ai", Title: "Your agents need an AI to answer", Ours: true,
		Means: waitFor(people, 0) + " Once an AI is connected, the agents answer by themselves.",
		By:    byOf(cellv1.Requester{}), At: since, Open: refp("getModels"),
		Actions: []inboxAction{act("yes", "Connect an AI", ref("setModels"), nil, "provider", "apiKey")}})
	return nil
}

// tellAI mails the admins once that somebody asked the agents and there is
// no AI to answer, and has the answer reach that person by mail (E-1870).
// What they asked stays between them and the agent.
func (s *Server) tellAI(ctx context.Context) error {
	var tasks cellv1.TaskList
	if err := s.Kube.List(ctx, &tasks); err != nil {
		return err
	}
	asked := asksAI(tasks.Items)
	if !slices.ContainsFunc(asked, func(t *cellv1.Task) bool { return t.Annotations[newsAnnotation] == "" }) {
		return nil
	}
	if model, _, err := cell.WhoThinks(ctx, s.Kube); err != nil || model {
		return err
	}
	reach, err := s.adminReach(ctx)
	if err != nil {
		return err
	}
	told := slices.ContainsFunc(asked, func(t *cellv1.Task) bool { return t.Annotations[toldAIAnnotation] != "" })
	for _, t := range asked {
		p := activePerson(reach.users, t.Person().ID)
		// An admin connects one where they asked.
		if t.Annotations[newsAnnotation] != "" || p == nil || slices.Contains(p.Groups, GroupAdmins) {
			continue
		}
		if !told {
			who := p.Name
			if who == "" {
				who = p.Username
			}
			if err := reach.tell(ctx, s, p.UID, func(string) cell.Letter {
				return cell.Letter{Subject: who + " waits for an answer of your agents", Feels: cell.Asks, See: "Connect an AI",
					Say:  []string{"Your agents have no AI to think with yet. It takes a few minutes to connect one, and then they answer by themselves."},
					Link: "https://" + reach.cfg.Host("console") + "/ai", Domain: reach.cfg.Domain}
			}); err != nil {
				return err
			}
		}
		if err := s.annotateTask(ctx, t.Name, func(t *cellv1.Task) {
			at := t.CreationTimestamp.UTC().Format(time.RFC3339)
			metav1.SetMetaDataAnnotation(&t.ObjectMeta, newsAnnotation, at)
			if !told {
				metav1.SetMetaDataAnnotation(&t.ObjectMeta, toldAIAnnotation, at)
			}
		}); err != nil {
			return err
		}
		told = true
	}
	return nil
}
