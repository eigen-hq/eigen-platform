package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Sound goes through the OpenAI audio API (E-1732), which OpenRouter and
// servers of one's own speak too.

// Heard is what a model wrote down.
type Heard struct {
	Text string `json:"text"`
	// Segments are its sentences with their times, where the model says them.
	Segments []Segment `json:"segments"`
}

// Segment is a sentence, with its times in seconds from the start.
type Segment struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Text  string  `json:"text"`
}

// Hear has rec, a recording of format (webm, wav …), written down. The times
// of its sentences come only where timed asks for them; a model without them
// gives all as one.
func (p Provider) Hear(ctx context.Context, model string, rec []byte, format string, timed bool) (Heard, Used, error) {
	// What a phone records as mp4 is what every list calls m4a.
	if format == "mp4" {
		format = "m4a"
	}
	ask := func(answer string) (Heard, Used, error) {
		var body bytes.Buffer
		body.Grow(len(rec) + 1<<10)
		form := multipart.NewWriter(&body)
		// Written into memory: no write fails. The provider reads the format
		// from the name.
		part, _ := form.CreateFormFile("file", "speech."+format)
		_, _ = part.Write(rec)
		_ = form.WriteField("model", model)
		_ = form.WriteField("response_format", answer)
		_ = form.Close()
		var out struct {
			Heard
			Text     *string `json:"text"`
			Duration any     `json:"duration"`
			Usage    struct {
				Cost    *float64 `json:"cost"`
				Seconds float64  `json:"seconds"`
			} `json:"usage"`
		}
		if err := p.call(ctx, http.MethodPost, "/audio/transcriptions", form.FormDataContentType(), &body, &out); err != nil {
			return Heard{}, Used{}, err
		}
		u := Used{Cost: out.Usage.Cost, Length: out.Usage.Seconds}
		if u.Length <= 0 {
			// OpenAI's own whisper says it as text.
			switch d := out.Duration.(type) {
			case float64:
				u.Length = d
			case string:
				u.Length, _ = strconv.ParseFloat(d, 64)
			}
		}
		if u.Length <= 0 || math.IsNaN(u.Length) || u.Length > 24*60*60 {
			u.Length = LengthOf(rec)
		}
		if out.Text == nil {
			return Heard{}, u, &Error{Empty, "no text in the answer"}
		}
		h := Heard{Text: strings.TrimSpace(*out.Text), Segments: []Segment{}}
		for _, s := range out.Segments {
			s.Text = strings.TrimSpace(s.Text)
			h.Segments = append(h.Segments, s)
		}
		// Whoever asked for sentences reads only them.
		if timed && len(h.Segments) == 0 && h.Text != "" {
			h.Segments = append(h.Segments, Segment{End: LengthOf(rec), Text: h.Text})
		}
		return h, u, nil
	}
	if timed {
		h, u, err := ask("verbose_json")
		if Why(err) != Refused || err == nil {
			return h, u, err
		}
		// Newer models have no times, and refuse the question.
	}
	return ask("json")
}

// LengthOf is about how many seconds rec has: as its header says, else by
// the little that speech takes.
func LengthOf(rec []byte) float64 {
	if rate, head, data, ok := wave(rec); ok && honest(rate, head) {
		return float64(len(data)) / float64(rate)
	}
	return float64(len(rec)) / 2000
}

// honest tells whether the header head of bare samples fits rate, its bytes in
// a second: what a recording costs goes by it, and who sends it may lie.
func honest(rate int, head []byte) bool {
	at := bytes.Index(head, []byte("fmt "))
	if at < 0 || at+24 > len(head) {
		return false
	}
	le, f := binary.LittleEndian, head[at+8:]
	kind := le.Uint16(f)
	if kind == 0xfffe && len(f) >= 26 { // the kind stands further back
		kind = le.Uint16(f[24:])
	}
	channels, samples, bits := int(le.Uint16(f[2:])), int(le.Uint32(f[4:])), int(le.Uint16(f[14:]))
	return (kind == 1 || kind == 3) && channels <= 8 && samples <= 192000 && bits <= 64 && rate == channels*samples*bits/8
}

// wave reads a WAV file: the bytes in a second, its header up to the sound,
// and the sound.
func wave(b []byte) (rate int, head, data []byte, ok bool) {
	if len(b) < 12 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return 0, nil, nil, false
	}
	le := binary.LittleEndian
	for at := 12; at+8 <= len(b); {
		n := int64(le.Uint32(b[at+4:]))
		from := at + 8
		if string(b[at:at+4]) == "data" {
			// A stream does not know its length and says none or too much.
			if n == 0 || n > int64(len(b)-from) {
				n = int64(len(b) - from)
			}
			return rate, b[:from], b[from : from+int(n)], rate > 0
		}
		if string(b[at:at+4]) == "fmt " && from+12 <= len(b) {
			rate = int(le.Uint32(b[from+8:]))
		}
		if n > int64(len(b)-from) {
			break
		}
		at = from + int(n) + int(n&1)
	}
	return 0, nil, nil, false
}

// Say has text read aloud by one of the model's voices. The sound is WAV,
// which every browser plays.
func (p Provider) Say(ctx context.Context, model, voice, text string) ([]byte, Used, error) {
	ask := func(format string) ([]byte, http.Header, error) {
		raw, err := json.Marshal(map[string]any{"model": model, "input": text, "voice": voice, "response_format": format})
		if err != nil {
			return nil, nil, err
		}
		return p.sendFor(ctx, http.MethodPost, "/audio/speech", "application/json", bytes.NewReader(raw))
	}
	var sound []byte
	var head http.Header
	err := error(&Error{Refused, ""})
	if !p.OpenRouter { // it has MP3 and bare samples only
		sound, head, err = ask("wav")
	}
	if Why(err) == Refused && err != nil {
		if sound, head, err = ask("pcm"); err == nil && !bytes.HasPrefix(sound, []byte("RIFF")) {
			rate, channels := 24000, 1 // as the API has it
			kind, params, _ := mime.ParseMediaType(head.Get("Content-Type"))
			if n, err := strconv.Atoi(params["rate"]); err == nil && n > 0 && n <= 192000 {
				rate = n
			}
			if n, err := strconv.Atoi(params["channels"]); err == nil && n > 0 && n <= 2 {
				channels = n
			}
			if len(sound) == 0 || kind == "audio/mpeg" || strings.HasSuffix(kind, "json") || strings.HasPrefix(kind, "text/") {
				return nil, p.took(head, 0), &Error{Empty, "no sound in the answer: " + kind}
			}
			sound = slices.Concat(WaveHeader(rate, 2, channels, len(sound)), sound)
		}
	}
	if err != nil {
		return nil, Used{}, err
	}
	rate, front, data, ok := wave(sound)
	if !ok || len(data) == 0 {
		return nil, p.took(head, 0), &Error{Empty, "the answer is no sound"}
	}
	// A stream's header does not say how long it is, and a browser needs it.
	at := len(front) - 4
	binary.LittleEndian.PutUint32(sound[at:], uint32(len(data)))
	binary.LittleEndian.PutUint32(sound[4:], uint32(len(front)+len(data)-8))
	return sound[:len(front)+len(data)], p.took(head, float64(len(data))/float64(rate)), nil
}

// took is what the sound of an answer with head took. OpenRouter tells its
// price only afterwards, by the number of the answer.
func (p Provider) took(head http.Header, length float64) Used {
	u := Used{Length: length}
	if p.OpenRouter {
		u.Later = head.Get("X-Generation-Id")
	}
	return u
}

// costWaits are the pauses before each question for a price: it is there
// within seconds.
var costWaits = []time.Duration{time.Second, 3 * time.Second, 10 * time.Second}

// CostOf is what the answer of number id cost in US dollars, nil if the
// provider does not say.
func (p Provider) CostOf(ctx context.Context, id string) *float64 {
	for _, wait := range costWaits {
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return nil
		}
		var out struct {
			Data struct {
				Cost *float64 `json:"total_cost"`
			} `json:"data"`
		}
		err := p.call(ctx, http.MethodGet, "/generation?id="+url.QueryEscape(id), "", nil, &out)
		if err == nil && out.Data.Cost != nil {
			return out.Data.Cost
		}
		if e := (*Error)(nil); errors.As(err, &e) && e.Why == NoKey {
			return nil
		}
	}
	return nil
}

// WaveHeader makes size bytes of raw samples after it a WAV file.
func WaveHeader(rate, width, channels, size int) []byte {
	h := make([]byte, 44)
	le := binary.LittleEndian
	copy(h, "RIFF")
	le.PutUint32(h[4:], uint32(36+size))
	copy(h[8:], "WAVEfmt ")
	le.PutUint32(h[16:], 16)
	le.PutUint16(h[20:], 1) // PCM
	le.PutUint16(h[22:], uint16(channels))
	le.PutUint32(h[24:], uint32(rate))
	le.PutUint32(h[28:], uint32(rate*width*channels))
	le.PutUint16(h[32:], uint16(width*channels))
	le.PutUint16(h[34:], uint16(8*width))
	copy(h[36:], "data")
	le.PutUint32(h[40:], uint32(size))
	return h
}
