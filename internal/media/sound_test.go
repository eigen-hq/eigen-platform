package media

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"time"
)

// A recording is written down with its times, or without them by a model that
// has none; how long it was comes along, for the price.
func TestHear(t *testing.T) {
	wav := append(WaveHeader(16000, 2, 1, 64000), make([]byte, 64000)...)
	for name, c := range map[string]struct {
		answer   func(format string) (int, string)
		length   float64
		segments int
		cost     float64
		why      string
	}{
		"with times": {func(string) (int, string) {
			return 200, `{"text":" Hi. ","duration":"2.5","segments":[{"start":0,"end":2.5,"text":" Hi."}]}`
		}, 2.5, 1, 0, ""},
		"with a price": {func(string) (int, string) { return 200, `{"text":"Hi.","usage":{"seconds":9.2,"cost":0.0005}}` }, 9.2, 1, 0.0005, ""},
		"no times": {func(f string) (int, string) {
			return map[string]int{"json": 200}[f] + map[string]int{"verbose_json": 400}[f], `{"text":"Hi."}`
		}, 2, 1, 0, ""},
		"nothing was said":  {func(string) (int, string) { return 200, `{"text":""}` }, 2, 0, 0, ""},
		"no text at all":    {func(string) (int, string) { return 200, `{}` }, 2, 0, 0, Empty},
		"an empty account":  {func(string) (int, string) { return 429, `{"error":{"code":"insufficient_quota"}}` }, 0, 0, 0, NoCredit},
		"no such recording": {func(string) (int, string) { return 400, `{}` }, 0, 0, 0, Refused},
	} {
		p := provider(t, func(w http.ResponseWriter, r *http.Request) {
			f, head, err := r.FormFile("file")
			if err != nil || r.URL.Path != "/audio/transcriptions" || r.FormValue("model") != "whisper-1" || head.Filename != "speech.m4a" {
				t.Errorf("%s: asked %s %v", name, r.URL.Path, err)
				return
			}
			if got, _ := io.ReadAll(f); !bytes.Equal(got, wav) {
				t.Errorf("%s: %d bytes arrived", name, len(got))
			}
			code, body := c.answer(r.FormValue("response_format"))
			w.WriteHeader(code)
			_, _ = io.WriteString(w, body)
		})
		h, u, err := p.Hear(t.Context(), "whisper-1", wav, "mp4", true)
		if c.why != "" {
			if err == nil || Why(err) != c.why {
				t.Errorf("%s: %v, want %s", name, err, c.why)
			}
			continue
		}
		if err != nil || len(h.Segments) != c.segments || u.Length != c.length || c.cost > 0 && (u.Cost == nil || *u.Cost != c.cost) {
			t.Errorf("%s: %+v %+v %v", name, h, u, err)
		}
	}
}

// What is read aloud is a WAV file that says its length, whatever the provider
// has: one of a stream, or bare samples.
func TestSay(t *testing.T) {
	samples := bytes.Repeat([]byte{1, 0}, 24000)
	stream := append(WaveHeader(24000, 2, 1, 0), samples...)
	copy(stream[40:], []byte{0xff, 0xff, 0xff, 0xff})
	for name, c := range map[string]struct {
		router bool
		kind   string
		rate   int
	}{"a stream": {false, "audio/wav", 24000}, "bare samples": {true, "audio/pcm;rate=48000;channels=1", 48000}, "only samples": {false, "audio/pcm", 24000}} {
		p := provider(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet {
				_, _ = io.WriteString(w, `{"data":{"total_cost":0.002}}`)
				return
			}
			var in struct {
				Voice  string `json:"voice"`
				Format string `json:"response_format"`
			}
			_ = json.NewDecoder(r.Body).Decode(&in)
			if in.Voice != "anna" {
				t.Errorf("%s: voice %q", name, in.Voice)
			}
			if in.Format == "wav" && c.kind != "audio/wav" {
				http.Error(w, "no wav", http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", c.kind)
			w.Header().Set("X-Generation-Id", "gen-1")
			if in.Format == "wav" {
				_, _ = w.Write(stream)
			} else {
				_, _ = w.Write(samples)
			}
		})
		p.OpenRouter = c.router
		wav, u, err := p.Say(t.Context(), "tts", "anna", "Hello")
		if err != nil || !bytes.Equal(wav, append(WaveHeader(c.rate, 2, 1, len(samples)), samples...)) || u.Length != 24000/float64(c.rate) {
			t.Errorf("%s: %d bytes, %+v, %v", name, len(wav), u, err)
		}
		if c.router {
			costWaits = []time.Duration{0}
			if cost := p.CostOf(t.Context(), u.Later); cost == nil || *cost != 0.002 {
				t.Errorf("its price: %v", cost)
			}
		}
	}
	for name, answer := range map[string]string{"nothing": "", "a word": "sorry"} {
		p := provider(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/plain")
			_, _ = io.WriteString(w, answer)
		})
		if _, _, err := p.Say(t.Context(), "tts", "anna", "Hello"); err == nil || Why(err) != Empty {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A file that lies about itself does no harm.
func TestBrokenWave(t *testing.T) {
	good := append(WaveHeader(16000, 2, 1, 100), make([]byte, 100)...)
	for i := range good {
		LengthOf(good[:i])
	}
	odd := bytes.Clone(good)
	copy(odd[16:], []byte{0xff, 0xff, 0xff, 0xff})
	LengthOf(odd)
	if LengthOf(good) != 100.0/32000 {
		t.Error("a good one's length")
	}
	// What it costs goes by its length: one that says it is short is not.
	short := bytes.Clone(good)
	copy(short[28:], []byte{0xff, 0xff, 0xff, 0x7f})
	if got := LengthOf(short); got != float64(len(short))/2000 {
		t.Errorf("a false one's length: %v", got)
	}
}
