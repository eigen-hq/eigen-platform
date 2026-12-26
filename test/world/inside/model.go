package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/agent/agenttest"
)

// aiHost is where the played AI provider is, at a real one's address: whoever
// sets it up goes the way everyone goes.
const aiHost = "api.openai.com"

// model is that provider. It takes every key, except one that holds "wrong",
// and one that holds "empty" is of an account without credit: it gets the
// list and no answer, as at the real ones. It thinks nothing of its own: it
// says what a test told it to say.
type model struct {
	answers http.Handler

	mu   sync.Mutex
	cues []cue
	// asked is what people and platform asked it, the newest last.
	asked []agenttest.Conversation
	// live hands every question to a stand-in, which reads it and answers in
	// the model's place (make problems), instead of to the cues.
	live bool
	open []*question
	last int
}

// question waits for the stand-in.
type question struct {
	ID int `json:"id"`
	// Asked is the request as a provider gets it.
	Asked  json.RawMessage `json:"asked"`
	answer chan agenttest.Turn
}

// patience is how long a question waits for the stand-in.
const patience = 4 * time.Minute

// cue is what the model does once somebody says something: turn by turn, each
// a few tool calls or its last words.
type cue struct {
	// When is a regular expression on the last thing somebody said.
	When  string           `json:"when"`
	Turns []agenttest.Turn `json:"turns"`
	// Slow is how many seconds it thinks before each turn.
	Slow int `json:"slow"`
	// Run is the run of a problem whose situation says it (make problems): it
	// holds while that is set up, also when a stand-in answers for others.
	Run string `json:"run"`

	when *regexp.Regexp
}

func newModel() *model {
	m := &model{}
	played := agenttest.Serve(m.next)
	played.List("gpt-6.2-sol", "gpt-6-luna", "text-embedding-3-small")
	m.answers = played.Config.Handler
	return m
}

func (m *model) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "); {
	case key == "" || strings.Contains(key, "wrong"):
		no(w, http.StatusUnauthorized, "invalid_request_error", "invalid_api_key", "Incorrect API key provided.")
	case strings.Contains(key, "empty") && r.Method == http.MethodPost:
		no(w, http.StatusTooManyRequests, "insufficient_quota", "insufficient_quota", "You exceeded your current quota, please check your plan and billing details.")
	default:
		m.answers.ServeHTTP(w, r)
	}
}

// no is how the provider refuses.
func no(w http.ResponseWriter, status int, kind, code, words string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"message": words, "type": kind, "param": nil, "code": code}})
}

// next is the model's next turn.
func (m *model) next(c agenttest.Conversation) (agenttest.Turn, error) {
	if turn, ok := m.standIn(c); ok {
		return turn, nil
	}
	turn, slow := m.turn(c)
	time.Sleep(time.Duration(slow) * time.Second)
	return turn, nil
}

// standIn is what the stand-in answers, if there is one.
func (m *model) standIn(c agenttest.Conversation) (agenttest.Turn, bool) {
	m.mu.Lock()
	if !m.live || slices.ContainsFunc(m.cues, func(q cue) bool { return q.Run != "" && q.says(c) }) {
		m.mu.Unlock()
		return agenttest.Turn{}, false
	}
	m.last++
	q := &question{ID: m.last, Asked: c.Raw, answer: make(chan agenttest.Turn, 1)}
	m.open, m.asked = append(m.open, q), append(m.asked, c)
	m.mu.Unlock()
	select {
	case turn := <-q.answer:
		return turn, true
	case <-time.After(patience):
		m.take(q.ID)
		return agenttest.Turn{Text: "I have nothing to add."}, true
	}
}

// take takes a question off the list, nil when it is not open any more.
func (m *model) take(id int) *question {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := slices.IndexFunc(m.open, func(q *question) bool { return q.ID == id })
	if i < 0 {
		return nil
	}
	q := m.open[i]
	m.open = slices.Delete(m.open, i, i+1)
	return q
}

// questions answers what waits for the stand-in; with live=true in the
// question one is there from now on, with live=false no more. With set=<run>
// the situation of that run is set up, and what it said is over.
func (m *model) questions(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if run := r.FormValue("set"); run != "" {
		m.cues = slices.DeleteFunc(m.cues, func(q cue) bool { return q.Run == run })
	}
	if v := r.FormValue("live"); v != "" {
		if m.live = v == "true"; !m.live {
			for _, q := range m.open {
				q.answer <- agenttest.Turn{Text: "I have nothing to add."}
			}
			m.open = nil
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(append([]*question{}, m.open...))
}

// answered takes the stand-in's answer to one question.
func (m *model) answered(w http.ResponseWriter, r *http.Request) {
	var a struct {
		ID   int            `json:"id"`
		Turn agenttest.Turn `json:"turn"`
	}
	if err := json.NewDecoder(r.Body).Decode(&a); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	q := m.take(a.ID)
	if q == nil {
		http.Error(w, "that question is not open", http.StatusNotFound)
		return
	}
	q.answer <- a.Turn
}

// says reports whether the cue has the next turn of this conversation.
func (q cue) says(c agenttest.Conversation) bool {
	return q.when.MatchString(c.Last) && c.Since < len(q.Turns)
}

func (m *model) turn(c agenttest.Conversation) (turn agenttest.Turn, slow int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.asked = append(m.asked, c)
	for _, q := range slices.Backward(m.cues) {
		if (!m.live || q.Run != "") && q.says(c) {
			return read(q.Turns[c.Since], c.Results), q.Slow
		}
	}
	return agenttest.Turn{Text: "I have nothing to add."}, 0
}

// blank is a name in what the model says, such as {{left}}.
var blank = regexp.MustCompile(`{{(\w+)}}`)

// read is a turn with its blanks filled from what the tools answered just
// now: {{left}} is the value they gave under "left". So what a person reads,
// and what the model calls next, comes from the app, as it does from a real
// model.
func read(t agenttest.Turn, results []string) agenttest.Turn {
	answers := strings.ReplaceAll(strings.Join(results, "\n"), `\"`, `"`)
	value := func(b string) (raw, text string, ok bool) {
		got := regexp.MustCompile(`"` + strings.Trim(b, `"{}`) + `"\s*:\s*("([^"]*)"|[^",}\]\s]+)`).FindStringSubmatch(answers)
		if got == nil {
			return "", "", false
		}
		return got[1], strings.Trim(got[1], `"`), true
	}
	t.Text = blank.ReplaceAllStringFunc(t.Text, func(b string) string {
		if _, text, ok := value(b); ok {
			return text
		}
		return b
	})
	t.Calls = slices.Clone(t.Calls)
	for i, call := range t.Calls {
		in, err := json.Marshal(call.Input)
		if err != nil {
			continue
		}
		// A blank alone keeps its type, so that a number stays one.
		t.Calls[i].Input = json.RawMessage(blankValue.ReplaceAllStringFunc(string(in), func(b string) string {
			if raw, _, ok := value(b); ok {
				return raw
			}
			return b
		}))
	}
	return t
}

// blankValue is a blank that is a value of its own in JSON.
var blankValue = regexp.MustCompile(`"{{\w+}}"`)

// cue takes what the model is to say from now on; a later one comes first.
func (m *model) cue(w http.ResponseWriter, r *http.Request) {
	var q cue
	err := json.NewDecoder(r.Body).Decode(&q)
	if err == nil {
		q.when, err = regexp.Compile(q.When)
	}
	if err != nil {
		http.Error(w, fmt.Sprintf("what the model is to say: %v", err), http.StatusBadRequest)
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cues = append(m.cues, q)
}

// told answers what the model was asked so far.
func (m *model) told(w http.ResponseWriter, _ *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(m.asked)
}
