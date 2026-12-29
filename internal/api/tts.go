package api

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/media"
)

const (
	// maxSpeech caps the text read aloud in one request: an answer of a few
	// minutes.
	maxSpeech = 5000
	// maxAudio caps the sound of one request, well above what maxSpeech
	// characters take at 22 kHz.
	maxAudio = 48 << 20
	// speakFor bounds one request: a voice's first use downloads it.
	speakFor = 5 * time.Minute
)

// The voices the cell reads aloud with (E-210): the recordings they learned
// from and the voices they were tuned from are in the public domain or CC0.
const (
	voiceGerman  = "de_DE-thorsten-medium"
	voiceEnglish = "en_US-ljspeech-high"
)

// speak reads a text aloud, with the voice in the cell (E-210) or with those
// an admin named for it (E-1732), and returns it as WAV. It is not kept.
func (s *Server) speak(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var in struct {
		Text string `json:"text"`
	}
	if err := readJSON(r, &in); err != nil {
		return err
	}
	text := strings.TrimSpace(in.Text)
	if text == "" {
		return errorf(http.StatusBadRequest, "Nothing is written yet | I need a few words. | Tell me what this is about.")
	}
	if n := utf8.RuneCountInString(text); n > maxSpeech {
		return errorf(http.StatusRequestEntityTooLarge, "This is too long to read aloud | It has %d characters, and %d is the most. | Read it on the screen instead.", n, maxSpeech)
	}
	v, _, err := s.models(r.Context())
	if err != nil {
		return err
	}
	if e := s.voiceAway(r.Context(), v, cell.JobSpeak); e != nil {
		return e
	}
	ctx, cancel := context.WithTimeout(r.Context(), speakFor)
	defer cancel()
	wav, err := s.read(ctx, v, payer{account: cell.PersonAccountPrefix + c.Username, owner: c.Username}, text, "")
	if err != nil {
		return err
	}
	sendWAV(w, wav)
	return nil
}

// sendWAV answers with a sound and closes it.
func sendWAV(w http.ResponseWriter, wav io.ReadSeekCloser) {
	defer func() { _ = wav.Close() }()
	size, err := wav.Seek(0, io.SeekEnd)
	if err == nil {
		_, err = wav.Seek(0, io.SeekStart)
	}
	if err != nil {
		writeError(w, unexpected(fmt.Errorf("the sound: %w", err)))
		return
	}
	w.Header().Set("Content-Type", "audio/wav")
	w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	// A copy that breaks off leaves the answer short of its length, which
	// the client sees; nobody else is there to tell.
	_, _ = io.Copy(w, wav)
}

// ownVoice is the cell's voice an app asked for by its name, else the one for
// the text's language.
func ownVoice(asked, text string) string {
	if asked == voiceGerman || asked == voiceEnglish {
		return asked
	}
	return voiceFor(text)
}

// voiceFor picks the German voice for German text, else the English one.
// ponytail: counts common words of the two languages; a language detector
// once the cell speaks more.
func voiceFor(text string) string {
	de, en := 0, 0
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) }) {
		switch w {
		case "der", "die", "das", "und", "ist", "nicht", "ich", "sie", "ein", "eine", "mit", "für", "auf", "zu", "den", "dem", "wird", "sind", "auch":
			de++
		case "the", "and", "is", "not", "you", "it", "a", "an", "with", "for", "on", "to", "of", "are", "will", "this", "that":
			en++
		}
	}
	if de > en {
		return voiceGerman
	}
	return voiceEnglish
}

// errVoiceBusy ends a text the voice did not finish within speakFor.
var errVoiceBusy = fmt.Errorf("it did not finish within %d minutes: it reads one text at a time, so long ones hold up the next; try again, or send a shorter text", int(speakFor.Minutes()))

// synthesize asks a Wyoming server (Piper's protocol) to read text aloud
// with a voice: one synthesize event out; audio-start, audio-chunk events
// with raw samples and audio-stop back, or an error event. The sound goes
// to a WAV file that is already deleted and lives until it is closed: a long
// text takes megabytes, and several people listen at the same time.
func synthesize(ctx context.Context, addr, text, voice string) (_ *os.File, err error) {
	wav, err := os.CreateTemp("", "speech-*.wav")
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = wav.Close()
		}
		if err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
			err = errVoiceBusy
		}
	}()
	if err := os.Remove(wav.Name()); err != nil {
		return nil, err
	}
	// The header needs the size; it is written last.
	if _, err := wav.Seek(wavHeader, io.SeekStart); err != nil {
		return nil, err
	}
	conn, err := cell.Dialer().DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()
	req, err := json.Marshal(map[string]any{"type": "synthesize", "data": map[string]any{"text": text, "voice": map[string]string{"name": voice}}})
	if err != nil {
		return nil, err
	}
	if _, err := conn.Write(append(req, '\n')); err != nil {
		return nil, err
	}
	in := bufio.NewReader(conn)
	size := 0
	var format struct{ Rate, Width, Channels int }
	for {
		line, err := in.ReadBytes('\n')
		if err != nil {
			return nil, fmt.Errorf("reading its answer: %w", err)
		}
		var ev struct {
			Type          string          `json:"type"`
			Data          json.RawMessage `json:"data"`
			DataLength    int             `json:"data_length"`
			PayloadLength int             `json:"payload_length"`
		}
		if err := json.Unmarshal(line, &ev); err != nil || ev.DataLength < 0 || ev.DataLength > 1<<20 || ev.PayloadLength < 0 {
			return nil, fmt.Errorf("its event %.200q: %v", line, err)
		}
		// The data comes in the line, after it, or both; the part after it
		// wins.
		var data struct {
			Rate, Width, Channels int
			Text, Code            string
		}
		if len(ev.Data) > 0 && string(ev.Data) != "null" {
			if err := json.Unmarshal(ev.Data, &data); err != nil {
				return nil, fmt.Errorf("its %s event: %w", ev.Type, err)
			}
		}
		if ev.DataLength > 0 {
			extra := make([]byte, ev.DataLength)
			if _, err := io.ReadFull(in, extra); err != nil {
				return nil, err
			}
			if err := json.Unmarshal(extra, &data); err != nil {
				return nil, fmt.Errorf("its %s event: %w", ev.Type, err)
			}
		}
		if size+ev.PayloadLength > maxAudio {
			return nil, fmt.Errorf("the sound is larger than %d MiB", maxAudio>>20)
		}
		sink := io.Discard
		if ev.Type == "audio-chunk" {
			sink = wav
			size += ev.PayloadLength
		}
		if _, err := io.CopyN(sink, in, int64(ev.PayloadLength)); err != nil {
			return nil, err
		}
		switch ev.Type {
		case "audio-start":
			format.Rate, format.Width, format.Channels = data.Rate, data.Width, data.Channels
		case "audio-stop":
			if format.Rate <= 0 || format.Width <= 0 || format.Channels <= 0 {
				return nil, errors.New("its sound came without a format")
			}
			if _, err := wav.WriteAt(media.WaveHeader(format.Rate, format.Width, format.Channels, size), 0); err != nil {
				return nil, err
			}
			return wav, nil
		case "error":
			return nil, fmt.Errorf("%s (%s)", data.Text, data.Code)
		}
	}
}

// wavHeader is the length of a WAV file's header.
const wavHeader = 44

// Voice answers the OpenAI speech API, POST /v1/audio/speech, with the
// cell's voice at the Wyoming address addr (E-447). Apps reach it through
// the model gateway, which checks their key and counts the call; only the
// gateway reaches its port.
func Voice(addr string) http.Handler {
	if addr == "" {
		addr = cell.TTSAddr
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/audio/speech", func(w http.ResponseWriter, r *http.Request) {
		wav, err := openAISpeech(r, addr)
		if err != nil {
			// The OpenAI error shape, which the apps' SDKs read.
			writeJSON(w, err.Status, map[string]any{"error": map[string]string{"message": err.Error(), "type": "invalid_request_error"}})
			return
		}
		sendWAV(w, wav)
	})
	return mux
}

// openAISpeech reads an OpenAI speech request aloud. The voice is one of
// the cell's by its name, else the one for the text's language; the sound
// is WAV, the one format the voice gives, so another is refused instead
// of mislabeled.
func openAISpeech(r *http.Request, addr string) (*os.File, *Error) {
	text, asked, bad := speechAsk(r)
	if bad != nil {
		return nil, bad
	}
	ctx, cancel := context.WithTimeout(r.Context(), speakFor)
	defer cancel()
	wav, err := synthesize(ctx, addr, text, ownVoice(asked, text))
	if err != nil {
		return nil, upstream(http.StatusBadGateway, err, "The voice did not answer")
	}
	return wav, nil
}
