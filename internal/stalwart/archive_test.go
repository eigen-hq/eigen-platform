package stalwart

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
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

// A move-in imports each message on its own: the session's paths are asked
// once, not for each message.
func TestImportAsksTheSessionOnce(t *testing.T) {
	var sessions atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/jmap/session":
			sessions.Add(1)
			_, _ = io.WriteString(w, `{"downloadUrl":"https://mail.example/jmap/download/{accountId}/{blobId}/{name}","uploadUrl":"https://mail.example/jmap/upload/{accountId}/"}`)
		case "/jmap/upload/a/":
			_, _ = io.WriteString(w, `{"blobId":"b"}`)
		default:
			_, _ = io.WriteString(w, `{"methodResponses":[["Email/import",{"created":{"m":{"id":"e"}}},"0"]]}`)
		}
	}))
	defer srv.Close()
	c := &Client{URL: srv.URL, HTTP: srv.Client()}
	for range 3 {
		if err := c.Import(context.Background(), "a", "f", Message{}, []byte("Subject: hi\r\n\r\nhi\r\n")); err != nil {
			t.Fatal(err)
		}
	}
	if n := sessions.Load(); n != 1 {
		t.Fatalf("asked the session %d times for 3 messages, want 1", n)
	}
}

// People delete mail while it is read: what moves up into a page that was
// read already is still handed out.
func TestEachMessageWhileMailGoes(t *testing.T) {
	const n = 1200
	f := newFakeMail(t)
	for i := range n {
		f.put("a", "inbox", fmt.Sprint(i))
	}
	box := f.boxes("a")[0]
	pages := 0
	f.on = func(method, _ string) bool {
		if method == "Email/query" {
			if pages++; pages == 2 {
				box.messages = box.messages[3:]
			}
		}
		return true
	}
	got := map[string]bool{}
	if err := f.c.EachMessage(t.Context(), "a", box.id, func(_ Message, raw []byte) error { got[string(raw)] = true; return nil }); err != nil {
		t.Fatal(err)
	}
	for _, m := range box.messages {
		if !got[string(m.raw)] {
			t.Errorf("skipped %q", m.raw)
		}
	}
}
