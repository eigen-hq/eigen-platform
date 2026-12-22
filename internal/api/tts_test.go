package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// say asks for a text read aloud as the console does and checks the
// exchange against the OpenAPI document.
func (h *harness) say(token, text string) (int, string, []byte) {
	h.t.Helper()
	body, _ := json.Marshal(map[string]string{"text": text})
	req, _ := http.NewRequest("POST", h.srv.URL+"/v0/speech", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := h.srv.Client().Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, _ := io.ReadAll(resp.Body)
	h.validate(req, body, resp, data)
	return resp.StatusCode, resp.Header.Get("Content-Type"), data
}

// wyoming writes a Wyoming event as wyoming's async_write_event does: the
// header line without its data, then the data, then the payload.
func wyoming(w io.Writer, kind string, data map[string]any, payload []byte) {
	head := map[string]any{"type": kind, "version": "1.8.0"}
	var extra []byte
	if len(data) > 0 {
		extra, _ = json.Marshal(data)
		head["data_length"] = len(extra)
	}
	if len(payload) > 0 {
		head["payload_length"] = len(payload)
	}
	line, _ := json.Marshal(head)
	_, _ = fmt.Fprintf(w, "%s\n%s%s", line, extra, payload)
}

// The voice reads a text aloud through the Wyoming protocol (E-210).
func TestSpeak(t *testing.T) {
	h := newHarness(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	h.server.TTS = ln.Addr().String()
	type asked struct{ text, voice string }
	got := make(chan asked, 10)
	var fail atomic.Bool
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			var ev struct {
				Type string
				Data struct {
					Text  string
					Voice struct{ Name string }
				}
			}
			line, _ := bufio.NewReader(conn).ReadBytes('\n')
			if json.Unmarshal(line, &ev) != nil || ev.Type != "synthesize" {
				t.Errorf("the voice got %q", line)
			}
			got <- asked{ev.Data.Text, ev.Data.Voice.Name}
			format := map[string]any{"rate": 22050, "width": 2, "channels": 1}
			if fail.Load() {
				wyoming(conn, "error", map[string]any{"text": "voice not found", "code": "VoiceNotFoundError"}, nil)
			} else {
				// One start and stop for all sentences, chunks in between.
				wyoming(conn, "audio-start", map[string]any{"rate": 22050, "width": 2, "channels": 1, "timestamp": nil}, nil)
				wyoming(conn, "audio-chunk", format, []byte("abcd"))
				wyoming(conn, "audio-chunk", format, []byte("ef"))
				wyoming(conn, "audio-stop", nil, nil)
			}
			_ = conn.Close()
		}
	}()

	code, kind, wav := h.say("admin", "  The notes app runs again.  ")
	if code != 200 || kind != "audio/wav" || len(wav) != 50 || string(wav[:4]) != "RIFF" || string(wav[44:]) != "abcdef" {
		t.Fatalf("speak: %d %s %q", code, kind, wav)
	}
	if a := <-got; a != (asked{"The notes app runs again.", voiceEnglish}) {
		t.Errorf("the voice was asked %+v", a)
	}
	if code, _, _ := h.say("admin", "Die Notizen-App läuft wieder, und das Backup ist fertig."); code != 200 {
		t.Errorf("german: %d", code)
	}
	if a := <-got; a.voice != voiceGerman {
		t.Errorf("german text got the voice %s", a.voice)
	}
	fail.Store(true)
	if code, _, body := h.say("admin", "Hello."); code != 502 || !bytes.Contains(body, []byte("voice not found")) {
		t.Errorf("the voice fails: %d %s", code, body)
	}
	<-got
	for _, c := range []struct {
		name, token, text string
		code              int
	}{
		{"a viewer", "viewer", "Hello.", 403},
		{"empty", "admin", "  ", 400},
		{"too long", "admin", string(bytes.Repeat([]byte("ä"), maxSpeech+1)), 413},
	} {
		if code, _, body := h.say(c.token, c.text); code != c.code {
			t.Errorf("%s: %d %s", c.name, code, body)
		}
	}
	if len(got) != 0 {
		t.Errorf("refused texts reached the voice")
	}
}

// Apps read aloud through the OpenAI speech API with the cell's voice
// (E-447): WAV only, a voice of the cell's by its name, else by language;
// a format the voice cannot give is refused in the OpenAI error shape.
func TestVoice(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	voices := make(chan string, 10)
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			var ev struct {
				Data struct{ Voice struct{ Name string } }
			}
			line, _ := bufio.NewReader(conn).ReadBytes('\n')
			_ = json.Unmarshal(line, &ev)
			voices <- ev.Data.Voice.Name
			format := map[string]any{"rate": 22050, "width": 2, "channels": 1}
			wyoming(conn, "audio-start", format, nil)
			wyoming(conn, "audio-chunk", format, []byte("pcm!"))
			wyoming(conn, "audio-stop", nil, nil)
			_ = conn.Close()
		}
	}()
	srv := httptest.NewServer(Voice(ln.Addr().String()))
	t.Cleanup(srv.Close)
	speak := func(body string) (int, string, []byte) {
		res, err := http.Post(srv.URL+"/v1/audio/speech", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		data, _ := io.ReadAll(res.Body)
		return res.StatusCode, res.Header.Get("Content-Type"), data
	}

	// What the OpenAI SDK sends: a voice of OpenAI's picks by language.
	code, kind, wav := speak(`{"model":"text-to-speech","input":"Das Backup ist fertig und die App läuft.","voice":"alloy","instructions":"calm"}`)
	if code != 200 || kind != "audio/wav" || string(wav[:4]) != "RIFF" || string(wav[44:]) != "pcm!" {
		t.Fatalf("speech: %d %s %q", code, kind, wav)
	}
	if v := <-voices; v != voiceGerman {
		t.Errorf("german text read by %s", v)
	}
	if code, _, _ := speak(`{"model":"text-to-speech","input":"Hallo.","voice":"en_US-ljspeech-high","response_format":"wav"}`); code != 200 {
		t.Errorf("a voice by its name: %d", code)
	}
	if v := <-voices; v != voiceEnglish {
		t.Errorf("asked for the English voice, got %s", v)
	}
	for body, want := range map[string]string{
		`{"model":"text-to-speech","input":"Hi.","response_format":"mp3"}`: "wav only",
		`{"model":"text-to-speech","input":"Hi.","speed":1.5}`:             "speed 1 only",
		`{"model":"text-to-speech","input":"  "}`:                          "Nothing is written yet",
	} {
		code, _, data := speak(body)
		var e struct {
			Error struct{ Message, Type string }
		}
		if code != 400 || json.Unmarshal(data, &e) != nil || !strings.Contains(e.Error.Message, want) || e.Error.Type != "invalid_request_error" {
			t.Errorf("%s: %d %s", body, code, data)
		}
	}
	if res, err := http.Get(srv.URL + "/v1/audio/speech"); err != nil || res.StatusCode != 405 {
		t.Errorf("GET: %v %v", res, err)
	}
}

// A voice still busy with other texts when the time is up is named as that,
// not as a closed connection.
func TestVoiceBusy(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := synthesize(ctx, ln.Addr().String(), "Hello.", voiceEnglish); !errors.Is(err, errVoiceBusy) {
		t.Errorf("a voice that does not answer: %v", err)
	}
}

// A long text's sound does not pass through memory: the API has little, and
// several people listen at the same time.
func TestVoiceMemory(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	const chunks = 32
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		_, _ = bufio.NewReader(conn).ReadBytes('\n')
		format := map[string]any{"rate": 22050, "width": 2, "channels": 1}
		wyoming(conn, "audio-start", format, nil)
		head := fmt.Sprintf("{\"type\":\"audio-chunk\",\"payload_length\":%d}\n", 1<<20)
		chunk := make([]byte, 1<<20)
		for range chunks {
			_, _ = io.WriteString(conn, head)
			_, _ = conn.Write(chunk)
		}
		wyoming(conn, "audio-stop", nil, nil)
	}()
	srv := httptest.NewServer(Voice(ln.Addr().String()))
	t.Cleanup(srv.Close)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	res, err := http.Post(srv.URL+"/v1/audio/speech", "application/json", strings.NewReader(`{"input":"A long text."}`))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	n, err := io.Copy(io.Discard, res.Body)
	runtime.ReadMemStats(&after)
	if want := int64(44 + chunks<<20); err != nil || n != want {
		t.Fatalf("got %d bytes (%v), want %d", n, err, want)
	}
	if got := after.TotalAlloc - before.TotalAlloc; got > 8<<20 {
		t.Errorf("%d MiB of sound took %d MiB of memory", chunks, got>>20)
	}
}
