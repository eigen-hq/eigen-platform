// Package studio has a provider make pictures and short films (E-1720). No
// standard exists for films, so this is the one place that knows a provider's
// way: OpenRouter's, which reaches the picture and film models of many makers
// with one key. The key stays in the model gateway, which this talks to.
package studio

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// The models that make them, the preferred first: one that is gone from the
// provider's list is passed over.
var (
	pictures = []string{"google/gemini-nano-banana-3", "openai/gpt-image-2.6-sunburst", "bytedance-seed/seedream-5-5"}
	films    = []string{"bytedance/seedance-2.6-flash", "bytedance/seedance-2.0-mini", "minimax/hailuo-3-max", "alibaba/happywan"}
)

// Seconds is how long a film is at least.
const Seconds = 4

// maxAnswer is the most a picture or a film may weigh.
const maxAnswer = 40 << 20

// Studio is the way to the provider.
type Studio struct {
	// Base is the gateway's address of it, Key what the gateway takes.
	Base, Key string
	Client    *http.Client
}

// Picture is a picture and what kind.
type Picture struct {
	Data []byte
	Type string
}

func (p Picture) url() string {
	return "data:" + p.Type + ";base64," + base64.StdEncoding.EncodeToString(p.Data)
}

// Made is what a picture or film cost, in US dollars, and which model made it.
type Made struct {
	Model string
	Cost  float64
}

// Why the provider made nothing.
const (
	// Refused: it does not make this one, whatever the key.
	Refused = "refused"
	// NoCredit: the account there is empty, or at its limit.
	NoCredit = "credit"
	// NoKey: it does not take the key.
	NoKey = "key"
	// Down: it does not answer right now, or has too much to do.
	Down = "down"
)

// Error is a no of the provider.
type Error struct {
	Why, Said string
}

func (e *Error) Error() string { return "the picture provider: " + e.Why + ": " + e.Said }

// Why is why err is a no, Down for any other error.
func Why(err error) string {
	if e := (*Error)(nil); errors.As(err, &e) {
		return e.Why
	}
	return Down
}

func (s Studio) call(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	raw, err := s.send(ctx, method, path, body)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return &Error{Down, "an answer nobody can read: " + err.Error()}
	}
	return nil
}

func (s Studio) send(ctx context.Context, method, path string, body io.Reader) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, s.Base+path, body)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "Bearer "+s.Key)
	res, err := cmp.Or(s.Client, http.DefaultClient).Do(req)
	if err != nil {
		return nil, &Error{Down, err.Error()}
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer*4/3+1<<20))
	if err != nil {
		return nil, &Error{Down, err.Error()}
	}
	if res.StatusCode/100 == 2 {
		return raw, nil
	}
	said := string(raw[:min(len(raw), 300)])
	why := Down
	switch res.StatusCode {
	case http.StatusPaymentRequired:
		why = NoCredit
	case http.StatusUnauthorized:
		why = NoKey
	case http.StatusBadRequest, http.StatusForbidden, http.StatusUnprocessableEntity:
		why = Refused
	}
	return nil, &Error{why, fmt.Sprintf("%d: %s", res.StatusCode, said)}
}

// Picture has a picture made after what prompt says, from the ones before it.
func (s Studio) Picture(ctx context.Context, prompt string, from ...Picture) (Picture, Made, error) {
	refs := []any{}
	for _, p := range from {
		refs = append(refs, map[string]any{"type": "image_url", "image_url": map[string]string{"url": p.url()}})
	}
	var last error
	for _, model := range pictures {
		in := map[string]any{"model": model, "prompt": prompt, "aspect_ratio": "1:1", "n": 1}
		if len(refs) > 0 {
			in["input_references"] = refs
		}
		var out struct {
			Data []struct {
				B64  string `json:"b64_json"`
				Type string `json:"media_type"`
			} `json:"data"`
			Usage struct {
				Cost *float64 `json:"cost"`
			} `json:"usage"`
		}
		if err := s.call(ctx, http.MethodPost, "/images", in, &out); err != nil {
			last = err
			// Another maker may take what this one does not; an empty
			// account is empty for all.
			if why := Why(err); why == NoCredit || why == NoKey || ctx.Err() != nil {
				break
			}
			continue
		}
		made := Made{model, 0.15}
		if out.Usage.Cost != nil {
			made.Cost = *out.Usage.Cost
		}
		if len(out.Data) == 0 {
			last = &Error{Refused, "no picture in the answer"}
			continue
		}
		data, err := base64.StdEncoding.DecodeString(out.Data[0].B64)
		kind := http.DetectContentType(data)
		if err != nil || !strings.HasPrefix(kind, "image/") {
			last = &Error{Down, "no picture in the answer"}
			continue
		}
		return Picture{data, kind}, made, nil
	}
	return Picture{}, Made{}, last
}

type filmModel struct {
	ID          string   `json:"id"`
	Resolutions []string `json:"supported_resolutions"`
	Shapes      []string `json:"supported_aspect_ratios"`
	Durations   []int    `json:"supported_durations"`
	Frames      []string `json:"supported_frame_images"`
	Audio       bool     `json:"generate_audio"`
}

// filmWith is the first model of films the provider has that starts and ends
// with a given picture and makes a square one; skip are left out.
func (s Studio) filmWith(ctx context.Context, skip []string) (filmModel, error) {
	var all struct {
		Data []filmModel `json:"data"`
	}
	if err := s.call(ctx, http.MethodGet, "/videos/models", nil, &all); err != nil {
		return filmModel{}, err
	}
	for _, want := range films {
		i := slices.IndexFunc(all.Data, func(m filmModel) bool { return m.ID == want })
		if i < 0 || slices.Contains(skip, want) {
			continue
		}
		if m := all.Data[i]; slices.Contains(m.Frames, "first_frame") && slices.Contains(m.Frames, "last_frame") && slices.Contains(m.Shapes, "1:1") {
			return m, nil
		}
	}
	return filmModel{}, &Error{Down, "none of the known film models is there"}
}

// Film starts a film that begins and ends with still, so that it runs in a
// loop and goes over into any other of the same still. Its number is for Look.
func (s Studio) Film(ctx context.Context, prompt string, still Picture, skip ...string) (job, model string, err error) {
	m, err := s.filmWith(ctx, skip)
	if err != nil {
		return "", "", err
	}
	frame := func(kind string) any {
		return map[string]any{"type": "image_url", "frame_type": kind, "image_url": map[string]string{"url": still.url()}}
	}
	in := map[string]any{"model": m.ID, "prompt": prompt, "aspect_ratio": "1:1", "duration": m.seconds(), "frame_images": []any{frame("first_frame"), frame("last_frame")}}
	if r := m.resolution(); r != "" {
		in["resolution"] = r
	}
	if m.Audio {
		in["generate_audio"] = false
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := s.call(ctx, http.MethodPost, "/videos", in, &out); err != nil {
		return "", m.ID, err
	}
	if out.ID == "" {
		return "", m.ID, &Error{Down, "the film has no number"}
	}
	return out.ID, m.ID, nil
}

func (m filmModel) seconds() int {
	best := 0
	for _, d := range m.Durations {
		if d >= Seconds && (best == 0 || d < best) {
			best = d
		}
	}
	return cmp.Or(best, Seconds)
}

func (m filmModel) resolution() string {
	for _, r := range []string{"720p", "768p", "480p"} {
		if slices.Contains(m.Resolutions, r) {
			return r
		}
	}
	return ""
}

// Look is the film of a number once it is done; done is false while it is
// being made.
func (s Studio) Look(ctx context.Context, job string) (film []byte, cost float64, done bool, err error) {
	at := "/videos/" + url.PathEscape(job)
	var out struct {
		Status string `json:"status"`
		Error  any    `json:"error"`
		Usage  struct {
			Cost *float64 `json:"cost"`
		} `json:"usage"`
	}
	if err := s.call(ctx, http.MethodGet, at, nil, &out); err != nil {
		return nil, 0, false, err
	}
	switch out.Status {
	case "completed":
	case "failed", "cancelled", "expired":
		return nil, 0, true, &Error{Refused, fmt.Sprintf("%s: %v", out.Status, out.Error)}
	default:
		return nil, 0, false, nil
	}
	cost = 0.4
	if out.Usage.Cost != nil {
		cost = *out.Usage.Cost
	}
	film, err = s.send(ctx, http.MethodGet, at+"/content?index=0", nil)
	if err != nil {
		return nil, 0, false, err
	}
	// An MP4 names itself in its first box; nothing else is kept.
	if len(film) < 12 || string(film[4:8]) != "ftyp" || len(film) > maxAnswer {
		return nil, cost, true, &Error{Down, "the film is no MP4"}
	}
	return film, cost, true, nil
}

// Client is one for a studio: a picture takes up to two minutes.
func Client() *http.Client { return &http.Client{Timeout: 4 * time.Minute} }
