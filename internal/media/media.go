// Package media has a model make pictures and films (E-1731), write down what
// is said and read aloud (E-1732). Pictures go
// through the OpenAI images API, films through the OpenAI videos API, which
// servers of one's own speak too. The one adapter is OpenRouter's: it has
// its own way for both, and reaches many makers' film models with one key.
// The provider's key stays in the model gateway, which this talks to.
package media

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/textproto"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// MaxFile is the most a picture or a film may weigh.
const MaxFile = 32 << 20

// large are the answers being read that are no small ones: the API has little
// memory, and more of them wait.
var large = make(chan struct{}, 2)

// Provider is the way to one.
type Provider struct {
	// Base is the gateway's address of it, Key what the gateway takes.
	Base, Key string
	// OpenRouter: it speaks OpenRouter's own API.
	OpenRouter bool
	Client     *http.Client
}

// File is a picture or a film and what kind.
type File struct {
	Data []byte
	Type string
}

func (f File) url() string {
	return "data:" + f.Type + ";base64," + base64.StdEncoding.EncodeToString(f.Data)
}

// The shapes of a picture and a film.
const (
	Square = "square"
	Wide   = "wide"
	Tall   = "tall"
)

// Shapes are all of them.
var Shapes = []string{Square, Wide, Tall}

// Ask is a picture or a film to make.
type Ask struct {
	Model, Prompt string
	// Shape is one of Shapes, or "" for the model's own.
	Shape string
	// From are pictures to go by.
	From []File
	// First and Last are what a film starts and ends with.
	First, Last *File
	// Seconds is how long a film is at least; 0 for the model's own.
	Seconds int
	// Silent leaves the sound of a film out where the model makes one.
	Silent bool
}

// Used is what the provider says a picture or film took: its price in US
// dollars, or tokens to count it by.
type Used struct {
	Cost *float64
	// Text and Pictures are the tokens read, Output the ones made.
	Text, Pictures, Output int64
	// Seconds is how long a film was asked to be.
	Seconds int
	// Length is how many seconds of sound were heard or read (E-1732).
	Length float64
	// Later is the number to ask for the price by (CostOf), where the answer
	// does not say it.
	Later string
}

// Why nothing was made.
const (
	// Refused: not this one, whatever the key.
	Refused = "refused"
	// NoCredit: the account there is empty, or at its limit.
	NoCredit = "credit"
	// NoKey: it does not take the key.
	NoKey = "key"
	// NoModel: it does not have the model, or not for this.
	NoModel = "model"
	// Down: it does not answer right now, or has too much to do.
	Down = "down"
	// Late: it took the question and gave no answer in time. It may have made
	// one, and take its money.
	Late = "late"
	// Empty: it answered without a picture or film. It may take its money too.
	Empty = "empty"
	// TooLarge: more than the cell takes.
	TooLarge = "large"
)

// Paid tells whether one that ended with why may cost what it would have,
// where the provider does not say.
func Paid(why string) bool { return why == Late || why == Empty || why == TooLarge }

// Error is a no of the provider.
type Error struct{ Why, Said string }

func (e *Error) Error() string { return "the provider: " + e.Why + ": " + e.Said }

// Why is why err is a no, Down for any other error.
func Why(err error) string {
	if e := (*Error)(nil); errors.As(err, &e) {
		return e.Why
	}
	return Down
}

func (p Provider) call(ctx context.Context, method, path, kind string, body io.Reader, out any) error {
	raw, err := p.send(ctx, method, path, kind, body)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return &Error{Empty, "an answer nobody can read: " + err.Error()}
	}
	return nil
}

func (p Provider) post(ctx context.Context, path string, in map[string]any, out any) error {
	raw, err := json.Marshal(in)
	if err != nil {
		return err
	}
	return p.call(ctx, http.MethodPost, path, "application/json", bytes.NewReader(raw), out)
}

func (p Provider) send(ctx context.Context, method, path, kind string, body io.Reader) ([]byte, error) {
	raw, _, err := p.sendFor(ctx, method, path, kind, body)
	return raw, err
}

// sendFor is send with what the answer says of itself.
func (p Provider) sendFor(ctx context.Context, method, path, kind string, body io.Reader) ([]byte, http.Header, error) {
	req, err := http.NewRequestWithContext(ctx, method, p.Base+path, body)
	if err != nil {
		return nil, nil, err
	}
	if kind != "" {
		req.Header.Set("Content-Type", kind)
	}
	req.Header.Set("Authorization", "Bearer "+p.Key)
	res, err := cmp.Or(p.Client, http.DefaultClient).Do(req)
	if err != nil {
		if n := net.Error(nil); errors.As(err, &n) && n.Timeout() || ctx.Err() != nil {
			return nil, nil, &Error{Late, err.Error()}
		}
		return nil, nil, &Error{Down, err.Error()}
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := read(ctx, res)
	if err != nil {
		if e := (*Error)(nil); !errors.As(err, &e) {
			err = &Error{Late, err.Error()}
		}
		return nil, nil, err
	}
	if res.StatusCode/100 == 2 {
		return raw, res.Header, nil
	}
	said := string(raw[:min(len(raw), 300)])
	why := Down
	switch res.StatusCode {
	case http.StatusPaymentRequired:
		why = NoCredit
	case http.StatusUnauthorized:
		why = NoKey
	case http.StatusNotFound, http.StatusMethodNotAllowed, http.StatusNotImplemented:
		why = NoModel
	case http.StatusBadRequest, http.StatusForbidden, http.StatusUnprocessableEntity:
		why = Refused
	}
	// OpenAI says an empty account with a 429 or a 400.
	if strings.Contains(said, "insufficient_quota") || strings.Contains(said, "billing_hard_limit") {
		why = NoCredit
	}
	return nil, nil, &Error{why, fmt.Sprintf("%d: %s", res.StatusCode, said)}
}

// read is what res says.
func read(ctx context.Context, res *http.Response) ([]byte, error) {
	// A picture comes as base64, a third larger.
	const most, small = MaxFile*4/3 + 1<<20, 4 << 20
	raw, err := io.ReadAll(io.LimitReader(res.Body, small))
	if err != nil || len(raw) < small {
		return raw, err
	}
	if res.ContentLength > most {
		return nil, &Error{TooLarge, "the answer is too large"}
	}
	select {
	case large <- struct{}{}:
		defer func() { <-large }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	// Grown once where the length is known: growing step by step takes twice
	// the memory.
	all := bytes.NewBuffer(make([]byte, 0, max(res.ContentLength+bytes.MinRead, 2*small)))
	all.Write(raw)
	if _, err := all.ReadFrom(io.LimitReader(res.Body, most+1-small)); err != nil {
		return nil, err
	}
	if all.Len() > most {
		return nil, &Error{TooLarge, "the answer is too large"}
	}
	return all.Bytes(), nil
}

var (
	ratios     = map[string]string{Square: "1:1", Wide: "16:9", Tall: "9:16"}
	sizes      = map[string]string{Square: "1024x1024", Wide: "1536x1024", Tall: "1024x1536"}
	filmSizes  = map[string]string{Square: "720x720", Wide: "1280x720", Tall: "720x1280"}
	picturesOf = map[string]bool{"image/png": true, "image/jpeg": true, "image/webp": true, "image/gif": true}
)

// Picture makes one.
func (p Provider) Picture(ctx context.Context, a Ask) (File, Used, error) {
	var out struct {
		Data []struct {
			B64 string `json:"b64_json"`
		} `json:"data"`
		Usage struct {
			Cost    *float64 `json:"cost"`
			Input   int64    `json:"input_tokens"`
			Output  int64    `json:"output_tokens"`
			Details struct {
				Pictures int64 `json:"image_tokens"`
			} `json:"input_tokens_details"`
		} `json:"usage"`
	}
	if err := p.draw(ctx, a, &out); err != nil {
		return File{}, Used{}, err
	}
	u := Used{Cost: out.Usage.Cost, Text: max(out.Usage.Input-out.Usage.Details.Pictures, 0), Pictures: out.Usage.Details.Pictures, Output: out.Usage.Output}
	if len(out.Data) == 0 {
		return File{}, u, &Error{Empty, "no picture in the answer"}
	}
	data, err := base64.StdEncoding.DecodeString(out.Data[0].B64)
	kind := http.DetectContentType(data)
	if err != nil || !picturesOf[kind] {
		return File{}, u, &Error{Empty, "no picture in the answer"}
	}
	return File{data, kind}, u, nil
}

func (p Provider) draw(ctx context.Context, a Ask, out any) error {
	in := map[string]any{"model": a.Model, "prompt": a.Prompt, "n": 1}
	if p.OpenRouter {
		if a.Shape != "" {
			in["aspect_ratio"] = ratios[a.Shape]
		}
		if len(a.From) > 0 {
			in["input_references"] = links(a.From, "")
		}
		return p.post(ctx, "/images", in, out)
	}
	if a.Shape != "" {
		in["size"] = sizes[a.Shape]
	}
	// The models that answer with a link unless asked, and refuse no such
	// question; OpenAI's own ones always send the picture.
	if !strings.Contains(a.Model, "gpt-image") && !strings.Contains(a.Model, "chatgpt-image") {
		in["response_format"] = "b64_json"
	}
	if len(a.From) == 0 {
		return p.post(ctx, "/images/generations", in, out)
	}
	field := "image"
	if len(a.From) > 1 {
		field = "image[]"
	}
	body, kind, err := form(in, field, a.From)
	if err != nil {
		return err
	}
	return p.call(ctx, http.MethodPost, "/images/edits", kind, body, out)
}

// links are pictures as OpenRouter takes them; frame says which of a film.
func links(files []File, frame string) []any {
	var out []any
	for _, f := range files {
		l := map[string]any{"type": "image_url", "image_url": map[string]string{"url": f.url()}}
		if frame != "" {
			l["frame_type"] = frame
		}
		out = append(out, l)
	}
	return out
}

// form is a request with files as the OpenAI API takes it.
func form(in map[string]any, field string, files []File) (io.Reader, string, error) {
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	for k, v := range in {
		if err := w.WriteField(k, fmt.Sprint(v)); err != nil {
			return nil, "", err
		}
	}
	for i, f := range files {
		_, kind, _ := strings.Cut(f.Type, "/")
		h := textproto.MIMEHeader{"Content-Type": {f.Type}, "Content-Disposition": {fmt.Sprintf(`form-data; name="%s"; filename="%d.%s"`, field, i+1, kind)}}
		part, err := w.CreatePart(h)
		if err == nil {
			_, err = part.Write(f.Data)
		}
		if err != nil {
			return nil, "", err
		}
	}
	return &b, w.FormDataContentType(), w.Close()
}

// filmModel is what OpenRouter says a film model takes.
type filmModel struct {
	ID          string   `json:"id"`
	Resolutions []string `json:"supported_resolutions"`
	Ratios      []string `json:"supported_aspect_ratios"`
	Durations   []int    `json:"supported_durations"`
	Frames      []string `json:"supported_frame_images"`
	Audio       bool     `json:"generate_audio"`
}

// Film starts one; its number is for Look.
func (p Provider) Film(ctx context.Context, a Ask) (job string, u Used, err error) {
	var out struct {
		ID string `json:"id"`
	}
	if u.Seconds = a.Seconds; p.OpenRouter {
		var in map[string]any
		if in, u.Seconds, err = p.filmAsk(ctx, a); err == nil {
			err = p.post(ctx, "/videos", in, &out)
		} else if Paid(Why(err)) {
			err = &Error{Down, err.Error()} // only its list was asked for
		}
	} else {
		if a.Last != nil {
			return "", u, &Error{Refused, "a film that ends with a given picture"}
		}
		in := map[string]any{"model": a.Model, "prompt": a.Prompt}
		if a.Seconds > 0 {
			in["seconds"] = strconv.Itoa(a.Seconds)
		}
		if a.Shape != "" {
			in["size"] = filmSizes[a.Shape]
		}
		first := a.From
		if a.First != nil {
			first = []File{*a.First}
		}
		if len(first) == 0 {
			err = p.post(ctx, "/videos", in, &out)
		} else {
			body, kind, ferr := form(in, "input_reference", first[:1])
			if ferr != nil {
				return "", u, ferr
			}
			err = p.call(ctx, http.MethodPost, "/videos", kind, body, &out)
		}
	}
	if err != nil {
		return "", u, err
	}
	if out.ID == "" {
		return "", u, &Error{Empty, "the film has no number"}
	}
	return out.ID, u, nil
}

// filmAsk is a as OpenRouter's film model takes it, and how long the film
// gets: what the model cannot do is refused before it costs anything.
func (p Provider) filmAsk(ctx context.Context, a Ask) (map[string]any, int, error) {
	var all struct {
		Data []filmModel `json:"data"`
	}
	if err := p.call(ctx, http.MethodGet, "/videos/models", "", nil, &all); err != nil {
		return nil, 0, err
	}
	i := slices.IndexFunc(all.Data, func(m filmModel) bool { return m.ID == a.Model })
	if i < 0 {
		return nil, 0, &Error{NoModel, "no film model " + a.Model}
	}
	m, in := all.Data[i], map[string]any{"model": a.Model, "prompt": a.Prompt}
	var frames []any
	for frame, f := range map[string]*File{"first_frame": a.First, "last_frame": a.Last} {
		if f == nil {
			continue
		}
		if !slices.Contains(m.Frames, frame) {
			return nil, 0, &Error{NoModel, a.Model + " takes no " + frame}
		}
		frames = append(frames, links([]File{*f}, frame)...)
	}
	if len(frames) > 0 {
		in["frame_images"] = frames
	}
	if len(a.From) > 0 {
		in["input_references"] = links(a.From, "")
	}
	if a.Shape != "" {
		if len(m.Ratios) > 0 && !slices.Contains(m.Ratios, ratios[a.Shape]) {
			return nil, 0, &Error{NoModel, a.Model + " makes none of this shape"}
		}
		in["aspect_ratio"] = ratios[a.Shape]
	}
	// The shortest that is long enough, else its longest.
	seconds := 0
	if len(m.Durations) > 0 {
		ds := slices.Sorted(slices.Values(m.Durations))
		seconds = ds[len(ds)-1]
		if i := slices.IndexFunc(ds, func(d int) bool { return d >= max(a.Seconds, 1) }); i >= 0 {
			seconds = ds[i]
		}
		in["duration"] = seconds
	}
	for _, r := range []string{"720p", "768p", "480p"} {
		if slices.Contains(m.Resolutions, r) {
			in["resolution"] = r
			break
		}
	}
	if m.Audio && a.Silent {
		in["generate_audio"] = false
	}
	return in, seconds, nil
}

// Look is the film of a number once it is done; done is false while it is
// being made, and true with an error when it will never be.
func (p Provider) Look(ctx context.Context, job string) (film File, u Used, done bool, err error) {
	at := "/videos/" + url.PathEscape(job)
	var out struct {
		Status string          `json:"status"`
		Error  json.RawMessage `json:"error"`
		Usage  struct {
			Cost *float64 `json:"cost"`
		} `json:"usage"`
	}
	if err := p.call(ctx, http.MethodGet, at, "", nil, &out); err != nil {
		return File{}, u, false, err
	}
	u.Cost = out.Usage.Cost
	switch out.Status {
	case "completed":
	case "failed", "cancelled", "expired":
		return File{}, u, true, &Error{Refused, out.Status + ": " + string(out.Error[:min(len(out.Error), 300)])}
	default:
		return File{}, u, false, nil
	}
	path := at + "/content"
	if p.OpenRouter {
		path += "?index=0"
	}
	data, err := p.send(ctx, http.MethodGet, path, "", nil)
	if err != nil {
		return File{}, u, Why(err) == TooLarge, err
	}
	// Films are MP4 or WebM; nothing else is kept.
	kind := http.DetectContentType(data)
	if len(data) > MaxFile {
		return File{}, u, true, &Error{TooLarge, "the film is too large"}
	}
	if kind != "video/mp4" && kind != "video/webm" {
		// Some MP4s name a brand Go does not know.
		if len(data) < 12 || string(data[4:8]) != "ftyp" {
			return File{}, u, true, &Error{Empty, "the answer is no film"}
		}
		kind = "video/mp4"
	}
	return File{data, kind}, u, true, nil
}

// Client is one for a provider: a picture takes up to a few minutes. A
// provider that points elsewhere is not followed: that would take the API,
// with its key for the gateway, wherever the provider says.
func Client() *http.Client {
	return &http.Client{Timeout: 5 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}
