package stalwart

import (
	"strings"
	"testing"
)

func TestParseLine(t *testing.T) {
	l, ok := ParseLine(`2026-12-13T10:00:00Z INFO Authenticated message queued (queue.authenticated-message-queued) queueId = 1234, from = "Ann@Example.com", to = ["b@y.com", "c@z.com"], size = 5000, nextRetry = 2026-12-13T10:00:00Z`)
	if !ok || l.Event != "queue.authenticated-message-queued" || l.From != "ann@example.com" || len(l.To) != 2 || l.To[1] != "c@z.com" {
		t.Fatalf("got %+v %v", l, ok)
	}
	b, ok := ParseLine(`2026-12-13T10:00:00Z INFO Message queued (queue.message-queued) queueId = 9, from = "", to = ["ann@example.com"], size = 10`)
	if !ok || b.From != "" || len(b.To) != 1 {
		t.Fatalf("bounce: %+v %v", b, ok)
	}
	if _, ok := ParseLine(`2026-12-13T10:00:00Z INFO Something else (smtp.mail-from) from = "a@b"`); ok {
		t.Fatal("other events are not ours")
	}
}

func TestThrottles(t *testing.T) {
	out, in, err := Limits{Hour: 100, Day: 500, Senders: map[string]Rate{"news@x.com": {Day: 3000}}, Held: []string{"spam@x.com"}}.throttles()
	if err != nil {
		t.Fatal(err)
	}
	every := out[throttlePrefix+"every sender, an hour"]["match"].(map[string]any)["else"].(string)
	if !strings.Contains(every, "source == 'authenticated'") || !strings.Contains(every, "news@x.com") || !strings.Contains(every, "spam@x.com") {
		t.Errorf("every sender: %s", every)
	}
	if out[throttlePrefix+"news@x.com, a day"]["rate"].(map[string]any)["count"] != 3000 || out[throttlePrefix+"news@x.com, an hour"] != nil {
		t.Errorf("own limit: %v", out)
	}
	if out[throttlePrefix+"held"] == nil || in[throttlePrefix+"held, handed in"] == nil {
		t.Errorf("held: %v %v", out, in)
	}
	if _, _, err := (Limits{Held: []string{"o'brien@x.com"}}).throttles(); err == nil {
		t.Error("a quote in an address must be refused")
	}
}
