package agent

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	platform "github.com/eigen-hq/eigen-platform/internal/cell"
)

// Model is the client of the cell's model gateway (E-80). It speaks Chat
// Completions, which the gateway translates to every provider (E-94); this
// file alone knows that wire format, the loop works with message.
type Model struct {
	// URL is the gateway's base URL.
	URL string
	// Key is the agent's own key to the gateway, sent as a Bearer token (E-81).
	Key string
	// Name is the model the agent asks for; the gateway sends the one an
	// admin set.
	Name string
	HTTP *http.Client
	// Retries are the attempts after the first of a call that broke off,
	// which costs, or that a provider refused: two of these hand over to the
	// next provider (E-280). Any other waits for the gateway at least as often.
	Retries int
	// Patience is how long a call goes on asking while nobody answers for a
	// reason that passes and costs nothing; then its task waits (E-1055).
	Patience time.Duration
	// once asks no second time for an answer that broke off, which costs: the
	// run waited, and its task counts these (E-1055).
	once bool
	// Wait, if set, runs before each retry and tells the model to ask for
	// then: a gateway that restarts for another provider cuts calls (E-211),
	// and the agent's own model may change meanwhile (E-201).
	Wait func(context.Context) (string, error)
	// plain is the model that refused an effort: it gets none (E-1059).
	plain string
	// tight is the model that refused room for a long answer: it gets less.
	// small says that the cell runs it itself, with little room for all.
	tight string
	small bool
	// answered is the provider of the last answer, refused the ones that
	// refused a call since for a reason only a person ends, with why.
	answered string
	refused  map[string]string
}

// message is one turn of a conversation.
type message struct {
	// Role is "system", "user", "assistant" or "tool".
	Role string
	Text string
	// Calls are an assistant's tool calls.
	Calls []toolCall
	// CallID is the call a tool message answers.
	CallID string
	// Name is the person who wrote a user message, a reply (E-99): the
	// transcript keeps it, the model does not get it.
	Name string
	// Reasoning and Signature are the provider's reasoning on an assistant
	// turn; they go back unchanged, since a provider may need them to go on.
	Reasoning, Signature string
	// Files are the files a person sent with a user message (E-209).
	Files []file
	// Platform says that the platform wrote a user message for the person in
	// Name, such as after they pressed a button (E-1217).
	Platform bool
	// During says that the message came in while the run worked (E-1701).
	During bool
	// Sum tells the agent's own summary of what was said before (E-890).
	Sum bool
}

// file is a file a person sent to the agent (E-209). data is its text, or
// its content as a data URL, once loaded; empty when it is no longer kept.
type file struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	MediaType string `json:"mediaType"`
	data      string
}

// archive tells a file no model reads.
func (f file) archive() bool {
	return f.MediaType == "application/zip" || f.MediaType == "application/gzip"
}

type toolCall struct {
	ID, Name string
	Args     json.RawMessage
}

type wireMessage struct {
	Role               string     `json:"role"`
	Content            any        `json:"content"`
	ToolCalls          []wireCall `json:"tool_calls,omitempty"`
	ToolCallID         string     `json:"tool_call_id,omitempty"`
	ReasoningContent   string     `json:"reasoning_content,omitempty"`
	ReasoningSignature string     `json:"reasoning_signature,omitempty"`
}

type wireCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type wireTool struct {
	Type     string `json:"type"`
	Function struct {
		Name        string         `json:"name"`
		Description string         `json:"description"`
		Parameters  map[string]any `json:"parameters"`
	} `json:"function"`
}

// usage is what model calls used, as the API counts it (E-169), and the
// model the gateway named in its answer.
// Cached is the part of Input the provider read from its cache (E-773),
// Written the part it put there; the API knows what each costs (E-1350).
type usage struct {
	// Call names the model calls of one post (E-184).
	Call    string `json:"call,omitempty"`
	Model   string `json:"model,omitempty"`
	Input   int64  `json:"inputTokens"`
	Cached  int64  `json:"cachedTokens,omitempty"`
	Written int64  `json:"writtenTokens,omitempty"`
	Output  int64  `json:"outputTokens"`
}

// platformSays goes before the platform's news, which comes in English as a
// person's message does: a model answered it in English to a person who had
// written German (E-1212).
const platformSays = "The platform writes this, not a person. What they read from you stays in the language you two have been using.\n\n"

// fromPlatform is msg's text, marked where the platform wrote it.
func fromPlatform(msg message) string {
	if msg.Role == "user" && (msg.Platform || msg.Name == platform.OperatorAccount) {
		return platformSays + msg.Text
	}
	return msg.Text
}

// content is what the model reads of msg: its text, then each file a
// person sent under its name (E-209), in the parts the gateway translates
// for every provider. A file in sent went with an earlier message of the
// request: it goes once, so a task's files stay within its bounds.
func content(msg message, sent map[string]bool) any {
	msg.Text = fromPlatform(msg)
	if len(msg.Files) == 0 {
		return msg.Text
	}
	var parts []map[string]any
	text := func(s string) { parts = append(parts, map[string]any{"type": "text", "text": s}) }
	if msg.Text != "" {
		text(msg.Text)
	}
	for _, f := range msg.Files {
		switch {
		case f.archive():
			text(fmt.Sprintf("File %s, an archive. You cannot look inside, but you can install the app in it: callOperation uploadDeploy with file {\"attachment\": %q}, and with their whole message as askedFor when they ask for it.", f.Name, f.ID))
		case f.data == "":
			text(fmt.Sprintf("[file %s is no longer kept]", f.Name))
		case sent[f.ID]:
			text(fmt.Sprintf("[file %s, as sent above]", f.Name))
		case f.MediaType == "text/plain":
			text(fmt.Sprintf("File %s:\n\n%s", f.Name, f.data))
		case f.MediaType == "application/pdf":
			text(fmt.Sprintf("File %s:", f.Name))
			parts = append(parts, map[string]any{"type": "file", "file": map[string]any{"filename": f.Name, "file_data": f.data}})
		default:
			text(fmt.Sprintf("File %s:", f.Name))
			parts = append(parts, map[string]any{"type": "image_url", "image_url": map[string]any{"url": f.data}})
		}
		sent[f.ID] = true
	}
	return parts
}

// delta is what a model call streamed since the last one: text and
// reasoning as they come. Start says an answer starts: what came before,
// of an attempt that failed, is void.
type delta struct {
	Text, Reasoning string
	Start           bool
}

// completion is the gateway's answer, streamed or not.
type completion struct {
	Model   string   `json:"model"`
	Choices []choice `json:"choices"`
	Usage   *struct {
		Input  int64 `json:"prompt_tokens"`
		Output int64 `json:"completion_tokens"`
		Total  int64 `json:"total_tokens"`
		// CacheWrite and CacheRead are in Input too, as Anthropic names
		// them; the others tell both in Details.
		CacheWrite int64 `json:"cache_creation_input_tokens"`
		CacheRead  int64 `json:"cache_read_input_tokens"`
		Details    struct {
			Cached  int64 `json:"cached_tokens"`
			Written int64 `json:"cache_write_tokens"`
		} `json:"prompt_tokens_details"`
	} `json:"usage"`
}

type choice struct {
	Message      wireMessage `json:"message"`
	FinishReason string      `json:"finish_reason"`
}

// complete asks the model for its next turn at an effort (low, medium,
// high). stop is why the model ended it: "stop", "tool_calls", "length" or
// "content_filter"; used is what the call used. The answer streams: on, if
// set, gets its text and reasoning as they come.
func (m *Model) complete(ctx context.Context, msgs []message, tools []tool, effort string, on func(delta)) (reply message, stop string, used usage, err error) {
	type streamOptions struct {
		IncludeUsage bool `json:"include_usage"`
	}
	req := struct {
		Model         string        `json:"model"`
		Messages      []wireMessage `json:"messages"`
		Tools         []wireTool    `json:"tools,omitempty"`
		MaxTokens     int           `json:"max_completion_tokens"`
		Effort        string        `json:"reasoning_effort,omitempty"`
		Stream        bool          `json:"stream"`
		StreamOptions streamOptions `json:"stream_options"`
	}{Stream: true, StreamOptions: streamOptions{IncludeUsage: true}}
	sent := map[string]bool{}
	for _, msg := range msgs {
		w := wireMessage{Role: msg.Role, Content: content(msg, sent), ToolCallID: msg.CallID,
			ReasoningContent: msg.Reasoning, ReasoningSignature: msg.Signature}
		for _, c := range msg.Calls {
			wc := wireCall{ID: c.ID, Type: "function"}
			wc.Function.Name, wc.Function.Arguments = c.Name, string(c.Args)
			w.ToolCalls = append(w.ToolCalls, wc)
		}
		req.Messages = append(req.Messages, w)
	}
	for _, t := range tools {
		wt := wireTool{Type: "function"}
		wt.Function.Name, wt.Function.Description, wt.Function.Parameters = t.Name, t.Description, t.Params
		req.Tools = append(req.Tools, wt)
	}
	if on == nil {
		on = func(delta) {}
	}
	var body []byte
	render := func() ([]byte, error) {
		req.Model, req.Effort, req.MaxTokens = m.Name, effort, longAnswer
		if m.small || m.tight == m.Name {
			req.MaxTokens = shortAnswer
		}
		if m.plain == m.Name {
			req.Effort = ""
		}
		body, err = json.Marshal(req)
		return body, err
	}
	res, err := m.post(ctx, render, on)
	// How long a turn may get differs too, and no standard tells (E-1700).
	if req.MaxTokens == longAnswer && refusedRoom(err) {
		m.tight = m.Name
		res, err = m.post(ctx, render, on)
	}
	// Each generation of models says how hard to think in its own way, and
	// the gateway knows a new one only later: one that refuses the call gets
	// it once without, and thinks as hard as it does by itself. A refused
	// call costs nothing.
	if unfit(err) && req.Effort != "" {
		before := m.plain
		m.plain = m.Name
		if res, err = m.post(ctx, render, on); err != nil {
			m.plain = before
		}
	}
	if err != nil {
		return message{}, "", usage{}, err
	}
	if len(res.Choices) == 0 {
		return message{}, "", usage{}, errors.New("answer of the gateway without a choice")
	}
	w := res.Choices[0].Message
	text, ok := w.Content.(string)
	if !ok && w.Content != nil {
		return message{}, "", usage{}, fmt.Errorf("answer of the gateway with content of type %T", w.Content)
	}
	reply = message{Role: "assistant", Text: text, Reasoning: w.ReasoningContent, Signature: w.ReasoningSignature}
	for _, c := range w.ToolCalls {
		args := json.RawMessage(c.Function.Arguments)
		if strings.TrimSpace(c.Function.Arguments) == "" {
			args = json.RawMessage("{}")
		}
		reply.Calls = append(reply.Calls, toolCall{ID: c.ID, Name: c.Function.Name, Args: args})
	}
	// Gemini counts reasoning in total_tokens but not in completion_tokens;
	// the gateway's own count takes the larger, as here. An answer without
	// usage, or with no tokens in it, counts the most the call could use, so
	// a budget still stops it: a token is at least a byte, and the output at
	// most MaxTokens.
	used = usage{Model: res.Model, Input: int64(len(body)), Output: int64(req.MaxTokens)}
	if u := res.Usage; u != nil && u.Input+u.Output+u.Total > 0 {
		used.Input, used.Output = u.Input, max(u.Output, u.Total-u.Input)
		used.Cached = min(max(u.CacheRead, u.Details.Cached), u.Input)
		used.Written = min(max(u.CacheWrite, u.Details.Written), u.Input-used.Cached)
	}
	return reply, res.Choices[0].FinishReason, used, nil
}

// longAnswer is how many tokens a turn may have, its thinking included: a
// model that thinks hard about a long manifest needs them (E-1700).
// shortAnswer is for one that takes no more.
const (
	longAnswer  = 64_000
	shortAnswer = 16_000
)

// tooRoomy is how providers say that a model writes no answer that long, or
// that it does not fit beside the conversation.
var tooRoomy = regexp.MustCompile(`(?i)max_?(completion_|output_|new_)?_?tokens|(completion|output) tokens|context[ _](length|window)|request too large`)

// tooLarge is a 429 no wait ends: the one call asks for more than a minute has.
var tooLarge = regexp.MustCompile(`(?i)request too large`)

// refusedRoom tells whether err is about the room a call asks for.
func refusedRoom(err error) bool {
	var se *statusError
	return errors.As(err, &se) && se.Code < http.StatusInternalServerError && !noCredit.Match(se.Body) && tooRoomy.Match(se.Body) &&
		(se.Code != http.StatusTooManyRequests || tooLarge.Match(se.Body))
}

// unfit tells whether a provider refused the call as it was put; some say
// with the same code that the account there is out of credit.
func unfit(err error) bool {
	var se *statusError
	return errors.As(err, &se) && (se.Code == http.StatusBadRequest || se.Code == http.StatusUnprocessableEntity) && !noCredit.Match(se.Body)
}

// errIdle cuts a call whose answer stopped coming.
var errIdle = errors.New("the gateway sent nothing for too long")

// post sends one request, again while the gateway is busy or unreachable
// or its answer breaks off. It does not wait on the cell's token limit: the
// gateway's 429 asks to wait until the hour refills (E-81), which the task
// does in the queue. The HTTP client's timeout bounds each wait for
// the answer's next bytes, not the whole answer: a long turn streams for
// minutes.
func (m *Model) post(ctx context.Context, body func() ([]byte, error), on func(delta)) (*completion, error) {
	hc := *m.HTTP
	hc.Timeout = 0
	began, tried := time.Now(), map[string]int{}
	for attempt := 0; ; attempt++ {
		b, err := body()
		if err != nil {
			return nil, err
		}
		on(delta{Start: true})
		res, err := m.ask(ctx, &hc, b, on)
		if err == nil {
			return res, nil
		}
		why := troubleOf(err)
		if why.provider != "" && slices.Contains([]string{cellv1.WaitRefused, cellv1.WaitCredit, cellv1.WaitUnknown}, why.reason) {
			if m.refused == nil {
				m.refused = map[string]string{}
			}
			m.refused[why.provider] = why.reason
		}
		wait := max(why.after, pause(attempt))
		tries := attempt
		if slices.Contains([]string{cellv1.WaitCut, cellv1.WaitRefused, cellv1.WaitCredit}, why.reason) {
			tries = tried[why.reason+why.provider]
			tried[why.reason+why.provider]++
		} else if time.Since(began)+wait < m.Patience {
			tries = 0
		}
		if why.reason == "" || why.reason == cellv1.WaitUnknown || why.reason == cellv1.WaitCut && m.once || tries >= m.Retries || wait > time.Minute {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
		}
		if m.Wait != nil {
			name, err := m.Wait(ctx)
			if err != nil {
				return nil, err
			}
			m.Name = name
		}
	}
}

// pause is how long to wait after a failed attempt, from 0: twice as long
// each time, at most a minute.
func pause(attempt int) time.Duration {
	return min(500*time.Millisecond<<min(attempt, 10), time.Minute)
}

// unanswered is a call that got no whole answer, for reason
// (cellv1.Wait...): WaitCut once one had begun, or may have.
type unanswered struct {
	error
	reason string
}

func (e *unanswered) Unwrap() error { return e.error }

// trouble is why a model call got no answer: reason is what its task waits
// for (cellv1.Wait...), "" when waiting does not help. provider is who
// answered so, as the gateway names it, and after how long it asks to wait,
// below 0 without a word.
type trouble struct {
	reason, provider string
	after            time.Duration
}

// noCredit is how providers say that the account there is out of credit or
// at a limit it set, besides 402: some do it with a 429, a 400 or a 403.
var noCredit = regexp.MustCompile(`(?i)credit[ _]balance|insufficient_(quota|credit)|(spend|spending|usage|key)[ _]limit|(workspace|guardrail)_budget|billing_error`)

// noModel is how a provider says with a 403 that the account there may not
// use the model; any other 403 is about the one call, such as its words.
var noModel = regexp.MustCompile(`(?i)model_not_found|access to (the )?model`)

func troubleOf(err error) trouble {
	t := trouble{after: -1}
	var se *statusError
	var un *unanswered
	switch {
	case errors.As(err, &se):
	case errors.As(err, &un):
		t.reason = un.reason
		return t
	case passing(err):
		t.reason = cellv1.WaitPlatform
		return t
	default:
		return t
	}
	t.provider = se.Header.Get(platform.ProviderHeader)
	// At the cell's own limit the gateway says when the hour refills.
	for _, h := range []string{"Retry-After", "X-Ratelimit-Reset"} {
		if s, err := strconv.Atoi(se.Header.Get(h)); err == nil && (h == "Retry-After" || se.Header.Get("X-Ratelimit-Remaining") == "0") {
			t.after = time.Duration(s) * time.Second
			break
		}
	}
	switch refused := t.provider != ""; {
	case se.Code == http.StatusPaymentRequired, se.Code < 500 && noCredit.Match(se.Body):
		t.reason = cellv1.WaitCredit
	case se.limit():
		t.reason = cellv1.WaitLimit
	case se.Code == http.StatusTooManyRequests:
		t.reason = cellv1.WaitBusy
	// The gateway's own: it does not know the agent's key yet.
	case se.Code == http.StatusUnauthorized && !refused:
		t.reason = cellv1.WaitPlatform
	case se.Code == http.StatusUnauthorized:
		t.reason = cellv1.WaitRefused
	// One a task or an agent names is theirs to correct: it fails at once.
	case refused && !se.Named && (se.Code == http.StatusNotFound || se.Code == http.StatusForbidden && noModel.Match(se.Body)):
		t.reason = cellv1.WaitUnknown
	// The gateway ended a call that took too long: it may have been at work.
	case se.Code == http.StatusGatewayTimeout:
		t.reason = cellv1.WaitCut
	case se.Code == http.StatusRequestTimeout || se.Code >= http.StatusInternalServerError:
		t.reason = cellv1.WaitAway
	}
	return t
}

// ask sends one request and reads its answer, streamed or not.
func (m *Model) ask(ctx context.Context, hc *http.Client, b []byte, on func(delta)) (res *completion, err error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	idle := m.HTTP.Timeout
	var timer *time.Timer
	if idle > 0 {
		timer = time.AfterFunc(idle, func() { cancel(errIdle) })
		defer timer.Stop()
	}
	broke := func(err error, reason string) error {
		if errors.Is(context.Cause(ctx), errIdle) {
			return &unanswered{fmt.Errorf("%w (%s)", errIdle, platform.Took(idle)), cellv1.WaitCut}
		}
		return &unanswered{err, reason}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(m.URL, "/")+"/v1/chat/completions", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+m.Key)
	resp, err := hc.Do(req)
	if err != nil {
		return nil, broke(err, cellv1.WaitPlatform) // the gateway is the cell's own
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusOK {
		m.answered = resp.Header.Get(platform.ProviderHeader)
	}
	r := &idleReader{r: resp.Body, timer: timer, idle: idle}
	if resp.StatusCode != http.StatusOK {
		out, err := io.ReadAll(r)
		if err != nil {
			return nil, broke(err, cellv1.WaitAway)
		}
		return nil, &statusError{Code: resp.StatusCode, Header: resp.Header, Body: out, Named: m.Name != platform.ModelAlias && m.Name != platform.FastAlias}
	}
	if mt, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type")); mt == "text/event-stream" {
		res, begun, err := stream(r, on)
		if err != nil && begun {
			return nil, broke(err, cellv1.WaitCut)
		} else if err != nil {
			return nil, broke(err, cellv1.WaitAway)
		}
		return res, nil
	}
	out, err := io.ReadAll(r)
	if err != nil {
		return nil, broke(err, cellv1.WaitCut)
	}
	res = &completion{}
	if err := json.Unmarshal(out, res); err != nil {
		return nil, fmt.Errorf("answer of the gateway: %w", err)
	}
	return res, nil
}

// idleReader pushes the idle limit back with each read that brings bytes.
type idleReader struct {
	r     io.Reader
	timer *time.Timer
	idle  time.Duration
}

func (r *idleReader) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	if n > 0 && r.timer != nil {
		r.timer.Reset(r.idle)
	}
	return n, err
}

// stream reads a streamed answer (server-sent chat.completion.chunk events)
// into the answer the gateway sends unstreamed: text and reasoning joined,
// each tool call's arguments joined by its index, the finish reason and the
// last usage. A stream that ends without usage broke off: the gateway asks
// for usage always, and drops a provider's error mid-stream, ending the
// stream so; begun tells whether any of the answer had come.
func stream(body io.Reader, on func(delta)) (_ *completion, begun bool, _ error) {
	var c struct {
		Model   string `json:"model"`
		Choices []struct {
			Delta struct {
				Content            string `json:"content"`
				ReasoningContent   string `json:"reasoning_content"`
				ReasoningSignature string `json:"reasoning_signature"`
				ToolCalls          []struct {
					Index    int    `json:"index"`
					ID       string `json:"id"`
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"delta"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Usage json.RawMessage `json:"usage"`
		Error json.RawMessage `json:"error"`
	}
	var (
		res                        completion
		text, reasoning, signature strings.Builder
		calls                      []wireCall
		at                         = map[int]int{} // a call's index, its place in calls
		finish                     string
		chose, used                bool
	)
	lines := bufio.NewReader(body)
	for done := false; !done; {
		line, err := lines.ReadString('\n')
		switch {
		case err == io.EOF:
			done = true
		case err != nil:
			return nil, chose, err
		}
		data, ok := strings.CutPrefix(strings.TrimSpace(line), "data:")
		data = strings.TrimSpace(data)
		if !ok || data == "" {
			continue // event names, comments, blank lines
		}
		if data == "[DONE]" {
			break
		}
		c.Model, c.Choices, c.Usage, c.Error = "", nil, nil, nil
		if err := json.Unmarshal([]byte(data), &c); err != nil {
			return nil, chose, fmt.Errorf("stream of the gateway: %w", err)
		}
		if len(c.Error) > 0 && string(c.Error) != "null" {
			return nil, chose, fmt.Errorf("stream of the gateway: %s", c.Error)
		}
		res.Model = cmp.Or(c.Model, res.Model)
		if len(c.Usage) > 0 && string(c.Usage) != "null" {
			res.Usage = nil // the last usage counts, whole
			if err := json.Unmarshal(c.Usage, &res.Usage); err != nil {
				return nil, chose, fmt.Errorf("stream of the gateway: usage: %w", err)
			}
			used = true
		}
		for _, ch := range c.Choices {
			chose = true
			d := ch.Delta
			if d.Content != "" || d.ReasoningContent != "" {
				text.WriteString(d.Content)
				reasoning.WriteString(d.ReasoningContent)
				on(delta{Text: d.Content, Reasoning: d.ReasoningContent})
			}
			signature.WriteString(d.ReasoningSignature)
			for _, tc := range d.ToolCalls {
				i, ok := at[tc.Index]
				if !ok {
					i, at[tc.Index] = len(calls), len(calls)
					calls = append(calls, wireCall{Type: "function"})
				}
				calls[i].ID = cmp.Or(tc.ID, calls[i].ID)
				calls[i].Function.Name = cmp.Or(tc.Function.Name, calls[i].Function.Name)
				calls[i].Function.Arguments += tc.Function.Arguments
			}
			finish = cmp.Or(ch.FinishReason, finish)
		}
	}
	if !used {
		return nil, chose, errors.New("stream of the gateway ended without usage: it broke off")
	}
	if !chose {
		return &res, chose, nil // complete refuses an answer without a choice
	}
	res.Choices = []choice{{FinishReason: finish, Message: wireMessage{Role: "assistant", Content: text.String(), ToolCalls: calls,
		ReasoningContent: reasoning.String(), ReasoningSignature: signature.String()}}}
	return &res, chose, nil
}

// lists tells whether the gateway lists name among its models. It asks
// again, as post does, while the gateway is busy or unreachable: one that
// restarts for another key cuts the request.
func (m *Model) lists(ctx context.Context, name string) (bool, error) {
	for attempt := 0; ; attempt++ {
		ids, retry, err := m.listed(ctx)
		if err == nil {
			return slices.Contains(ids, name), nil
		}
		if !retry || attempt >= m.Retries {
			return false, err
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(time.Duration(500<<attempt) * time.Millisecond):
		}
	}
}

// listed asks the gateway once for its models; retry tells whether asking
// again may help.
func (m *Model) listed(ctx context.Context) (ids []string, retry bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(m.URL, "/")+"/v1/models", nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("Authorization", "Bearer "+m.Key)
	res, err := m.HTTP.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= http.StatusInternalServerError, &platformError{res.StatusCode, fmt.Errorf("the gateway's model list: HTTP %d", res.StatusCode)}
	}
	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(res.Body).Decode(&list); err != nil {
		return nil, true, fmt.Errorf("the gateway's model list: %w", err)
	}
	for _, d := range list.Data {
		ids = append(ids, d.ID)
	}
	return ids, false, nil
}

// statusError is an answer of the gateway other than 200. Named says that the
// call named a model, instead of the cell's usual or fast one.
type statusError struct {
	Code   int
	Header http.Header
	Body   []byte
	Named  bool
}

// limit tells the cell's own token limit: the gateway's 429 with none of its
// tokens left. A provider's 429 carries the gateway's headers too.
func (e *statusError) limit() bool {
	return e.Code == http.StatusTooManyRequests && e.Header.Get(platform.ProviderHeader) == "" && e.Header.Get("X-Ratelimit-Remaining") == "0"
}

func (e *statusError) Error() string {
	body := string(e.Body)
	if len(body) > 2000 {
		body = body[:2000]
	}
	return fmt.Sprintf("HTTP %d: %s", e.Code, strings.TrimSpace(body))
}

// stoppedByModel is a task's end when its model did not answer (E-519).
func stoppedByModel(err error) string {
	why := modelError(err)
	if why != err.Error() {
		return platform.Failure{What: "The agent stopped", Why: why}.String()
	}
	return platform.Failure{What: "The agent stopped", Why: "the model did not answer", Next: "Reply to let it try again; if this keeps happening, check the model provider on the AI page", Raw: why}.String()
}

// noMoney is why the budget lets no model call through. The task waits for the
// next month, or until somebody raises it (E-1037).
type noMoney string

func (m noMoney) Error() string { return string(m) }

func (m noMoney) answer() answer {
	a := failed(platform.Failure{What: "The agent stopped before an answer", Why: string(m),
		Next: "An admin can raise it on the AI page, under Models and budgets; then reply to let it go on"}.String())
	a.Again = &later{Reason: cellv1.WaitBudget}
	return a
}

// noAnswer ends a run whose model did not answer; its task waits, unless
// waiting does not help (E-1055).
func noAnswer(err error) answer {
	var m noMoney
	if errors.As(err, &m) {
		return m.answer()
	}
	a := failed(stoppedByModel(err))
	if t := troubleOf(err); t.reason != "" {
		a.Again = &later{Reason: t.reason, After: int(max(t.after, 0).Seconds())}
	}
	return a
}

// modelError explains the cell's token limit; any other error stays as it is.
func modelError(err error) string {
	var e *statusError
	if errors.As(err, &e) && e.limit() {
		h := e.Header
		if limit := h.Get("X-Ratelimit-Limit"); limit != "" {
			wait := "later"
			if s, perr := strconv.Atoi(h.Get("X-Ratelimit-Reset")); perr == nil {
				if wait = "in a minute"; s > 60 {
					wait = fmt.Sprintf("in %d minutes", (s+59)/60)
				}
			}
			return fmt.Sprintf("the cell's limit of %s tokens per hour is used up; ask again %s, or raise the limit on the AI page", limit, wait)
		}
	}
	return err.Error()
}
