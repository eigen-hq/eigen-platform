package media

import (
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

var png, _ = base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==")

func provider(t *testing.T, answer http.HandlerFunc) Provider {
	t.Helper()
	srv := httptest.NewServer(answer)
	t.Cleanup(srv.Close)
	return Provider{Base: srv.URL, Key: "k", Client: Client()}
}

// A picture by others is sent as the images API takes it: a form with files.
func TestPictureFromPictures(t *testing.T) {
	p := provider(t, func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil || r.URL.Path != "/images/edits" {
			t.Errorf("%s: %v", r.URL.Path, err)
			return
		}
		files := r.MultipartForm.File["image[]"]
		if len(files) != 2 || files[0].Header.Get("Content-Type") != "image/png" || r.FormValue("size") != "1024x1024" || r.FormValue("prompt") != "both in one" {
			t.Errorf("asked %v", r.MultipartForm)
		}
		_, _ = io.WriteString(w, `{"data":[{"b64_json":"`+base64.StdEncoding.EncodeToString(png)+`"}],"usage":{"input_tokens":300,"input_tokens_details":{"image_tokens":200},"output_tokens":50}}`)
	})
	f, u, err := p.Picture(t.Context(), Ask{Model: "gpt-image-2", Prompt: "both in one", Shape: Square, From: []File{{png, "image/png"}, {png, "image/png"}}})
	if err != nil || f.Type != "image/png" || u.Text != 100 || u.Pictures != 200 || u.Output != 50 {
		t.Errorf("%v %s %+v", err, f.Type, u)
	}
}

// Why nothing came of it, as the providers say it.
func TestWhy(t *testing.T) {
	for _, c := range []struct {
		code int
		said string
		want string
	}{
		{401, "no", NoKey}, {402, "no", NoCredit}, {429, `{"code":"insufficient_quota"}`, NoCredit}, {429, "slow down", Down}, {400, "content policy", Refused}, {404, "no", NoModel}, {503, "", Down},
		{200, `{"data":[{"b64_json":"` + base64.StdEncoding.EncodeToString([]byte("<svg onload=alert(1)>")) + `"}]}`, Empty},
	} {
		p := provider(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(c.code)
			_, _ = io.WriteString(w, c.said)
		})
		if _, _, err := p.Picture(t.Context(), Ask{Model: "m", Prompt: "x"}); err == nil || Why(err) != c.want {
			t.Errorf("%d %s: %v, want %s", c.code, c.said, err, c.want)
		}
	}
}

// A film model that cannot do what is asked is not asked: that would cost.
func TestFilmFitsTheModel(t *testing.T) {
	var asked string
	p := provider(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/videos/models" {
			_, _ = io.WriteString(w, `{"data":[{"id":"a","supported_durations":[5,10],"supported_frame_images":["first_frame"],"supported_aspect_ratios":["16:9"],"generate_audio":true}]}`)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		asked = string(raw)
		_, _ = io.WriteString(w, `{"id":"1"}`)
	})
	p.OpenRouter = true
	still := &File{png, "image/png"}
	for what, a := range map[string]Ask{"a last picture": {Model: "a", Last: still}, "a shape": {Model: "a", Shape: Square}, "a model": {Model: "b"}} {
		if _, _, err := p.Film(t.Context(), a); Why(err) != NoModel || asked != "" {
			t.Errorf("%s: %v, asked %s", what, err, asked)
		}
	}
	if _, u, err := p.Film(t.Context(), Ask{Model: "a", First: still, Shape: Wide, Seconds: 6, Silent: true}); err != nil || u.Seconds != 10 || !strings.Contains(asked, `"generate_audio":false`) {
		t.Errorf("%v, %d seconds, asked %s", err, u.Seconds, asked)
	}
}

// A provider that points elsewhere takes the API nowhere.
func TestNoRedirect(t *testing.T) {
	inside := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { t.Errorf("reached %s with %q", r.URL, r.Header) }))
	defer inside.Close()
	p := provider(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, inside.URL+"/delete", http.StatusTemporaryRedirect)
	})
	if _, _, err := p.Picture(t.Context(), Ask{Model: "m", Prompt: "x"}); Why(err) != Down {
		t.Errorf("%v", err)
	}
}

// One that takes the question and stays silent may be paid all the same.
func TestLate(t *testing.T) {
	stop := make(chan struct{})
	p := provider(t, func(http.ResponseWriter, *http.Request) { <-stop })
	defer close(stop)
	p.Client.Timeout = 50 * time.Millisecond
	if _, _, err := p.Picture(t.Context(), Ask{Model: "m", Prompt: "x"}); Why(err) != Late || !Paid(Why(err)) {
		t.Errorf("%v", err)
	}
}

// A film too large for the cell ends; it is not loaded again and again.
func TestFilmTooLarge(t *testing.T) {
	p := provider(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/content") {
			_, _ = io.WriteString(w, `{"status":"completed"}`)
			return
		}
		for part := make([]byte, 1<<20); ; {
			if _, err := w.Write(part); err != nil {
				return
			}
		}
	})
	if _, _, done, err := p.Look(t.Context(), "1"); !done || Why(err) != TooLarge {
		t.Errorf("%v %v", done, err)
	}
}
