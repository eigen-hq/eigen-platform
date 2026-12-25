package api

import (
	"cmp"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// maxMissed is how many tasks that did not help the report names.
const maxMissed = 20

// aiReport is how the agents' work went (E-772): what it was for, what
// helped, what did not and what it cost.
type aiReport struct {
	Since    time.Time `json:"since"`
	Days     int       `json:"days"`
	Currency string    `json:"currency"`
	aiScore
	// Unpriced are the models used whose price nobody knows: their tokens
	// count in Spent at a guess (E-935).
	Unpriced []string `json:"unpriced"`
	// Purposes are the kinds of work, the most frequent first.
	Purposes []aiPurpose `json:"purposes"`
	// Missed are the newest tasks that did not help.
	Missed []aiMissed `json:"missed"`
	// Traces are the apps that show every answer step by step (E-774).
	Traces []aiTraces `json:"traces"`
}

// aiTraces is an app that gets the agents' traces, and when it last got one,
// nil before the first.
type aiTraces struct {
	App  string     `json:"app"`
	Last *time.Time `json:"last"`
}

// aiScore counts tasks by how they ended: Helped are those that came to an
// end and that nobody rated down. Up and Down count ratings.
type aiScore struct {
	Tasks   int     `json:"tasks"`
	Helped  int     `json:"helped"`
	Failed  int     `json:"failed"`
	Down    int     `json:"down"`
	Up      int     `json:"up"`
	Stopped int     `json:"stopped"`
	Open    int     `json:"open"`
	Spent   float64 `json:"spent"`
	Tokens  int64   `json:"tokens"`
	// Seconds is how long half of the ended tasks took at most, 0 without
	// one.
	Seconds int `json:"seconds"`
	took    []float64
}

type aiPurpose struct {
	Kind string `json:"kind"`
	aiScore
}

type aiMissed struct {
	Task string    `json:"task"`
	Kind string    `json:"kind"`
	App  string    `json:"app"`
	At   time.Time `json:"at"`
	// Why: failed, or down for one a person rated down.
	Why string `json:"why"`
	// Said is what the person said about the answer, else how the task's
	// result begins; empty where the caller may not read it.
	Said string `json:"said" said:"mixed"`
}

// machineText is text of a program: an error that begins with the part it
// comes from ("transcript: ..."), a call and its answer, or an error of the
// network.
var machineText = regexp.MustCompile(`^[a-z]+: |\bHTTP \d{3}\b|\{"|\b(GET|POST|PUT|PATCH|DELETE) /|dial tcp|context (deadline|canceled)|connection re(fused|set)`)

// inWords is a task's result as a person reads it in a list: without the
// details (cell.Failure), and a sentence in place of a program's text,
// which the task itself still shows.
func inWords(result string) string {
	said, _, _ := strings.Cut(result, " Details: ")
	if machineText.MatchString(said) {
		return "It stopped over a technical problem. Open it to see which."
	}
	return said
}

// getAIReport sums the tasks begun in the last days. A task an agent asked
// another agent for is part of the task it asked from: its cost counts
// there, and it is no work of its own.
func (s *Server) getAIReport(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	n := 30
	if q := r.URL.Query().Get("days"); q != "" {
		var err error
		if n, err = strconv.Atoi(q); err != nil || n < 1 || n > 90 {
			return errorf(http.StatusBadRequest, "The report looks back 1 to 90 days | %q is not in that range. | Leave days out for the last 30.", q)
		}
	}
	b, err := s.budget(ctx)
	if err != nil {
		return err
	}
	ts, err := s.transcripts()
	if err != nil {
		return err
	}
	since := s.now().UTC().AddDate(0, 0, -n)
	v := aiReport{Since: since, Days: n, Currency: cmp.Or(b.Currency, "USD"), Unpriced: []string{}, Purposes: []aiPurpose{}, Missed: []aiMissed{}, Traces: []aiTraces{}}

	var list cellv1.TaskList
	if err := s.Kube.List(ctx, &list); err != nil {
		return err
	}
	// Those that ended a while ago and left the cluster (E-1057).
	left, err := s.pastTasks(ctx, store.PastFilter{Since: since})
	if err != nil {
		return err
	}
	list.Items = withPast(list.Items, left)
	byName := map[string]*cellv1.Task{}
	for i := range list.Items {
		byName[list.Items[i].Name] = &list.Items[i]
	}
	// An agent working on one app reads only that app's work.
	only := ""
	if c.Role == RoleAgent {
		only = taskOf(ctx).only()
	}
	if only == "" && s.Traces != nil {
		var apps cellv1.AppList
		if err := s.Kube.List(ctx, &apps); err != nil {
			return err
		}
		for i := range apps.Items {
			a := &apps.Items[i]
			if !takesTraces(a) {
				continue
			}
			sent, err := s.Traces.TracesSent(ctx, string(a.UID))
			if err != nil {
				return err
			}
			x := aiTraces{App: a.Name}
			if len(sent) > 0 {
				x.Last = &sent[len(sent)-1].At
			}
			v.Traces = append(v.Traces, x)
		}
	}
	tasks := map[string]*cellv1.Task{}
	root := map[string]string{}
	uids := []string{}
	for i := range list.Items {
		t := &list.Items[i]
		top := t
		// Ancestors are bounded (TaskSpec.Ancestors); so is this walk.
		for range 4 {
			if p := byName[top.Spec.Parent]; p != nil {
				top = p
			}
		}
		if top.CreationTimestamp.Time.Before(since) || only != "" && top.Spec.App != only || !agentSees(ctx, c, top) {
			continue
		}
		root[string(t.UID)] = string(top.UID)
		if t == top {
			tasks[string(t.UID)] = t
			uids = append(uids, string(t.UID))
		}
	}

	type use struct {
		spent  float64
		tokens int64
	}
	cost := map[string]use{}
	if s.Usage != nil {
		rows, err := s.Usage.UsageByTask(ctx, since)
		if err != nil {
			return err
		}
		for _, u := range rows {
			top, ok := root[u.Task]
			if !ok {
				continue
			}
			x := cost[top]
			x.tokens += u.Input + u.Output
			p, known := b.counts(u.Model, "")
			x.spent += p.cost(u.Input, u.Cached, u.Output)
			if !known && !slices.Contains(v.Unpriced, u.Model) {
				v.Unpriced = append(v.Unpriced, u.Model)
			}
			cost[top] = x
		}
		slices.Sort(v.Unpriced)
	}
	rated := map[string][]store.Rating{}
	if len(uids) > 0 {
		rs, err := ts.Ratings(ctx, uids...)
		if err != nil {
			return err
		}
		for _, x := range rs {
			rated[x.Task] = append(rated[x.Task], x)
		}
	}

	by := map[string]*aiPurpose{}
	for uid, t := range tasks {
		p := by[t.Spec.Kind]
		if p == nil {
			p = &aiPurpose{Kind: t.Spec.Kind}
			by[t.Spec.Kind] = p
		}
		why, said := "", ""
		// The newest rating down speaks for the task.
		var at time.Time
		var up, down int
		for _, x := range rated[uid] {
			if x.Up {
				up++
				continue
			}
			down++
			if x.At.After(at) {
				at, said, why = x.At, x.Comment, "down"
			}
		}
		failed := t.Status.Phase == cellv1.RunFailed && t.Status.Stopped == nil
		if failed && why == "" {
			why = "failed"
		}
		for _, sc := range []*aiScore{&v.aiScore, &p.aiScore} {
			sc.Tasks++
			sc.Up += up
			sc.Down += down
			sc.Spent += cost[uid].spent
			sc.Tokens += cost[uid].tokens
			switch {
			case t.Status.Stopped != nil:
				sc.Stopped++
			case failed:
				sc.Failed++
			case !t.Status.Phase.Ended():
				sc.Open++
			case why == "":
				sc.Helped++
			}
			if t.Status.StartedAt != nil && t.Status.FinishedAt != nil {
				sc.took = append(sc.took, t.Status.FinishedAt.Sub(t.Status.StartedAt.Time).Seconds())
			}
		}
		if why == "" {
			continue
		}
		m := aiMissed{Task: t.Name, Kind: t.Spec.Kind, App: t.Spec.App, At: t.CreationTimestamp.UTC(), Why: why}
		if t.Status.FinishedAt != nil {
			m.At = t.Status.FinishedAt.UTC()
		}
		// What a private task read is its requester's, and an agent reads
		// no other agent's results.
		if c.Role != RoleAgent && onlyRequester(ctx, c, t) == nil {
			m.Said = begin(cmp.Or(said, inWords(t.Status.Result)), 300)
		}
		v.Missed = append(v.Missed, m)
	}
	slices.SortFunc(v.Missed, func(a, b aiMissed) int { return cmp.Or(b.At.Compare(a.At), cmp.Compare(a.Task, b.Task)) })
	v.Missed = v.Missed[:min(len(v.Missed), maxMissed)]
	v.Seconds = median(v.took)
	for _, p := range by {
		p.Seconds = median(p.took)
		v.Purposes = append(v.Purposes, *p)
	}
	slices.SortFunc(v.Purposes, func(a, b aiPurpose) int { return cmp.Or(cmp.Compare(b.Tasks, a.Tasks), cmp.Compare(a.Kind, b.Kind)) })
	writeJSON(w, http.StatusOK, v)
	return nil
}

func median(xs []float64) int {
	if len(xs) == 0 {
		return 0
	}
	slices.Sort(xs)
	return int(math.Round(xs[(len(xs)-1)/2]))
}
