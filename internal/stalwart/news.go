package stalwart

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// newsEvent is a mail that reached an inbox, not one the spam filter took.
const newsEvent = "message-ingest.ham"

// ensureNews has the server say at once when mail reached a mailbox (E-1654),
// so nobody has to ask it over and over. It says whose, never what.
func (c *Client) ensureNews(ctx context.Context) error {
	want := map[string]any{"enable": true, "url": cell.MailNewsURL, "level": "info", "events": map[string]bool{newsEvent: true}, "eventsPolicy": "include",
		// Word that is late is worth nothing: whoever waits for it looks by themselves.
		"lossy": true, "throttle": 1000, "discardAfter": 60000, "timeout": 10000}
	var hooks []map[string]any
	if err := c.list(ctx, "WebHook", nil, &hooks); err != nil {
		return err
	}
	// The server has no other: nobody but Setup writes its settings.
	if len(hooks) == 0 {
		c.settled = false
		_, err := c.create(ctx, "WebHook", want)
		return err
	}
	for k, v := range want {
		if !sameJSON(hooks[0][k], v) {
			id, _ := hooks[0]["id"].(string)
			c.settled = false
			_, err := c.set(ctx, "WebHook", map[string]any{"update": map[string]any{id: want}})
			return err
		}
	}
	return nil
}

// News is a mail that reached mailboxes.
type News struct {
	From string   `json:"from"`
	To   []string `json:"to"`
}

// ReadNews is what the server tells, addresses in lower case.
func ReadNews(r io.Reader) ([]News, error) {
	var in struct {
		Events []struct {
			Type string `json:"type"`
			Data News   `json:"data"`
		} `json:"events"`
	}
	if err := json.NewDecoder(r).Decode(&in); err != nil {
		return nil, fmt.Errorf("the mail server's word: %w", err)
	}
	var out []News
	for _, e := range in.Events {
		if e.Type != newsEvent {
			continue
		}
		e.Data.From = strings.ToLower(e.Data.From)
		for i, to := range e.Data.To {
			e.Data.To[i] = strings.ToLower(to)
		}
		out = append(out, e.Data)
	}
	return out, nil
}
