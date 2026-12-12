package stalwart

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"time"
)

// An mbox keeps each message's text, read and answered state and time,
// also a text line that starts with "From " and one already quoted.
func TestMboxRoundTrip(t *testing.T) {
	at := time.Date(2026, 12, 12, 3, 4, 5, 0, time.UTC)
	msgs := []struct {
		m   Message
		raw string
	}{
		{Message{Received: at, Keywords: []string{"$answered", "$seen"}}, "Subject: one\r\nFrom: a@x\r\n\r\nhello\r\nFrom the start\r\n>From quoted\r\n"},
		{Message{Received: at.Add(time.Hour)}, "Subject: two\r\n\r\nno newline at the end"},
	}
	var buf bytes.Buffer
	for _, m := range msgs {
		if err := WriteMbox(&buf, m.m, []byte(m.raw)); err != nil {
			t.Fatal(err)
		}
	}
	if !strings.Contains(buf.String(), "\n>From the start\n>>From quoted\n") || !strings.HasPrefix(buf.String(), "From MAILER-DAEMON Sat Dec 12 03:04:05 2026\nStatus: RO\nX-Status: A\n") {
		t.Fatalf("mbox:\n%s", buf.String())
	}
	var got []string
	var kept []Message
	if err := ReadMbox(&buf, func(m Message, raw []byte) error { got, kept = append(got, string(raw)), append(kept, m); return nil }); err != nil {
		t.Fatal(err)
	}
	want := []string{msgs[0].raw, msgs[1].raw + "\r\n"}
	if !slices.Equal(got, want) {
		t.Errorf("messages %q, want %q", got, want)
	}
	if !kept[0].Received.Equal(at) || !slices.Equal(kept[0].Keywords, []string{"$seen", "$answered"}) || len(kept[1].Keywords) != 0 {
		t.Errorf("state %+v", kept)
	}
}
