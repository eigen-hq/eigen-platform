package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/media"
)

// speechClient calls the speech model in the cell. A long recording takes a
// while on a CPU.
var speechClient = cell.InsideHTTP(5 * time.Minute)

// maxRecording caps one recording: far more than the console's five minutes.
const maxRecording = 25 << 20

// transcription is what was heard: all of it, and sentence by sentence with
// its times in seconds from the recording's start.
type transcription struct {
	media.Heard
	// Whole: this part was not written down. A provider's model takes the
	// recording once it is over: each part again and again would cost many
	// times as much (E-1732).
	Whole bool `json:"whole,omitempty"`
}

func tooLong() *Error {
	return errorf(http.StatusRequestEntityTooLarge, "This recording is too long | %d MB is the most. | Say it in two parts.", maxRecording>>20)
}

func heardNothing() *Error {
	return errorf(http.StatusBadRequest, "I heard nothing | The recording is empty. | Check the microphone, then say it again.")
}

// transcribe turns a person's recording into text, with the speech model in
// the cell (E-162) or with those an admin named for it (E-1732). It is not
// kept.
func (s *Server) transcribe(w http.ResponseWriter, r *http.Request, c *Caller) error {
	v, _, err := s.models(r.Context())
	if err != nil {
		return err
	}
	// Asked before the model is: one that is off may still answer something,
	// and that is no reason to try again.
	if e := s.voiceAway(r.Context(), v, cell.JobListen); e != nil {
		return e
	}
	kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	format, audio := strings.CutPrefix(kind, "audio/")
	if err != nil || !audio || format == "" {
		return errorf(http.StatusUnsupportedMediaType, "the body is a recording: Content-Type audio/...")
	}
	if r.URL.Query().Get("part") == "true" && v.Outside(cell.JobListen) {
		writeJSON(w, http.StatusOK, transcription{Heard: media.Heard{Segments: []media.Segment{}}, Whole: true})
		return nil
	}
	done, err := placeFor(r)
	if err != nil {
		return err
	}
	defer done()
	rec, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRecording))
	if errors.As(err, new(*http.MaxBytesError)) {
		return tooLong()
	}
	if err != nil {
		return errorf(http.StatusBadRequest, "The recording did not arrive | The connection broke off. | Say it again. | raw: %v", err)
	}
	if len(rec) == 0 {
		return heardNothing()
	}
	h, err := s.hear(r.Context(), v, payer{account: cell.PersonAccountPrefix + c.Username, owner: c.Username}, rec, format, true)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, transcription{Heard: h})
	return nil
}

// hearHere has the speech model in the cell write rec down.
func (s *Server) hearHere(ctx context.Context, rec []byte, format string) (none media.Heard, _ error) {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	// The server reads the format from the file name's extension.
	part, err := form.CreateFormFile("file", "speech."+format)
	if err != nil {
		return none, err
	}
	if _, err := part.Write(rec); err != nil {
		return none, err
	}
	if err := form.WriteField("model", cell.SpeechModelName); err != nil {
		return none, err
	}
	// With the sentences and their times, so the console can tell which
	// words are done while a person still speaks (E-168).
	if err := form.WriteField("response_format", "verbose_json"); err != nil {
		return none, err
	}
	if err := form.Close(); err != nil {
		return none, err
	}
	base := s.Speech
	if base == "" {
		base = cell.SpeechURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/audio/transcriptions", &body)
	if err != nil {
		return none, err
	}
	req.Header.Set("Content-Type", form.FormDataContentType())
	resp, err := speechClient.Do(req)
	if err != nil {
		return none, upstream(http.StatusBadGateway, err, "The speech model does not answer")
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return none, upstream(http.StatusBadGateway, err, "I could not turn this into words")
	}
	if resp.StatusCode != http.StatusOK {
		return none, errorf(http.StatusBadGateway, "I could not turn this into words | The speech model sent an error. | Try again in a minute, or type it. | raw: HTTP %d: %s", resp.StatusCode, bytes.TrimSpace(raw))
	}
	out := media.Heard{Segments: []media.Segment{}}
	if err := json.Unmarshal(raw, &out); err != nil {
		return none, upstream(http.StatusBadGateway, err, "I could not turn this into words")
	}
	out.Text = strings.TrimSpace(out.Text)
	for i := range out.Segments {
		out.Segments[i].Text = strings.TrimSpace(out.Segments[i].Text)
	}
	return out, nil
}
