package agent

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"slices"
	"strings"
)

// A conversation that outgrows the model's window is summed up by the agent
// itself (E-890), so a task can go on for days and through many replies. The
// summary is an item of the transcript, which keeps everything before it: a
// run taken up again reads on from the summary, people read it all.

// sumUpAsk asks the model for the summary it goes on from.
const sumUpAsk = "This conversation no longer fits. Write the note you go on from: everything above goes, except what people wrote. Call no tool, answer with the note alone. Put down, in this order:\n\n" +
	"1. What was asked, and what people decided or ruled out.\n" +
	"2. What you found, each with its step ([step N]) and the exact names, versions, times and numbers you still need.\n" +
	"3. What you changed, with the number of each change and how it ended.\n" +
	"4. What waits, and for whom.\n" +
	"5. What you tried or ruled out, so you do not try it again.\n" +
	"6. What you do next.\n\n" +
	"Only what the conversation shows; say what you are not sure of."

// sumHead tells the model what the summary is when it reads it back.
const sumHead = "Your own note on the work so far; the conversation before it no longer fits and is left out, except what people wrote. Topics you opened are closed again: open what you still need.\n\n"

// summary is the message of a summary's text.
func summary(text string) message {
	return message{Role: "user", Text: sumHead + text, Sum: true}
}

// sumUp has the model sum up msgs, which fit its window.
func (m *Model) sumUp(ctx context.Context, msgs []message, tools []tool, effort string) (message, usage, error) {
	ask := message{Role: "user", Text: sumUpAsk}
	reply, stop, used, err := m.complete(ctx, append(slices.Clone(msgs), ask), tools, effort, nil)
	// Reasoning made under another prompt is refused, as in work.
	var refused *statusError
	if errors.As(err, &refused) && refused.Code == http.StatusBadRequest && unreason(msgs) {
		reply, stop, used, err = m.complete(ctx, append(slices.Clone(msgs), ask), tools, effort, nil)
	}
	if err != nil {
		return message{}, usage{}, err
	}
	text := strings.TrimSpace(reply.Text)
	if text == "" || stop == "length" || stop == "content_filter" {
		return message{}, used, errors.New("the model gave no whole summary (" + stop + ")")
	}
	return summary(text), used, nil
}

// summedUp is a conversation, without its system prompt, whose last message
// sums it up: what was asked, the newest of what people wrote, up to a
// quarter of the window, and the summary. Their words stay as they are,
// since a request counts only word for word (askedFor).
func summedUp(msgs []message) []message {
	sum := msgs[len(msgs)-1]
	var kept []message
	left := window / 4
	for i := len(msgs) - 2; i >= 0; i-- {
		m := msgs[i]
		if m.Role != "user" || m.Sum || i > 0 && (m.Name == "" || len(m.Text) > left) {
			continue
		}
		left -= len(m.Text)
		kept = append(kept, m)
	}
	slices.Reverse(kept)
	return append(kept, sum)
}

// sums tells whether msgs, with their system prompt first, outgrew fits and
// a summary would help: what it leaves in place counts for nothing.
func sums(msgs []message, fits int) bool {
	n := size(msgs)
	stays := size(msgs[:1]) + size(summedUp(append(msgs[1:len(msgs):len(msgs)], message{})))
	return n > fits && n-stays > fits/4
}

// count adds what a model call used to the next post (E-169).
func (tr *transcript) count(used usage, billed string) {
	if used == (usage{}) {
		return
	}
	if tr.used.Call == "" {
		tr.used.Call = rand.Text()
	}
	tr.used.Model = cmp.Or(used.Model, billed)
	tr.used.Input += used.Input
	tr.used.Cached += used.Cached
	tr.used.Output += used.Output
}
