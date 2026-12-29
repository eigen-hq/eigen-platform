package api

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/say"
)

// The screen of the computer a person's assistant works on (E-1617): they
// watch it, take it over where only they can go on, such as a sign-in, and
// give it back. The picture and what they type are the RFB protocol (RFC
// 6143), as any VNC viewer speaks it; they go over plain requests, so the
// sign-in, the limits and the way through a proxy are those of every call.

const (
	maxScreenPiece = 4 << 20
	maxScreenInput = 1 << 20
	// screenWaits is for how long a conversation waits for its person's hands.
	screenWaits = 12 * time.Hour
)

type assistantScreen struct {
	// On: there is a picture to see. It comes on with its browser, and goes
	// off when nobody needs it.
	On bool `json:"on"`
	// Hands is who works on it: assistant, you (this window) or elsewhere
	// (another window of yours).
	Hands string `json:"hands"`
	// Talk is the conversation that goes on now that they gave it back.
	Talk string `json:"talk,omitempty"`
}

// screenView is a window of the person: a name it gives itself.
var screenView = regexp.MustCompile(`^[A-Za-z0-9-]{8,64}$`)

func screenAt(r *http.Request, what string, more ...string) (string, error) {
	view, n := r.PathValue("view"), r.URL.Query().Get("n")
	if view == "" {
		view = r.URL.Query().Get("view")
	}
	if (view != "" || r.Method != http.MethodGet) && !screenView.MatchString(view) || len(n) > 20 {
		return "", errorf(http.StatusBadRequest, "This window is not known | Its name is missing or too long. | Open the screen again. | raw: view: 8 to 64 letters, digits and hyphens; n: 20 at most")
	}
	q := url.Values{"view": {view}, "n": {n}}
	for _, m := range more {
		q.Set(m, "1")
	}
	return deskAt + "/screen" + what + "?" + q.Encode(), nil
}

// screenGone is a window whose line to the screen ended: it opens a new one.
func screenGone(a *cellv1.App) error {
	return &Error{Status: http.StatusGone, Code: "screen-gone", Msg: "The picture stopped", Detail: a.Spec.Title + "'s screen went off, or the connection broke off.",
		Next: []Step{{Text: "Open it again."}}}
}

func (s *Server) getAssistantScreen(w http.ResponseWriter, r *http.Request, c *Caller) error {
	_, out, err := s.tellScreen(r, c, nil)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// takeAssistantScreen puts the person's hands on it, or the assistant's again.
func (s *Server) takeAssistantScreen(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var in struct {
		Yours bool `json:"yours"`
	}
	if err := readJSON(r, &in); err != nil {
		return err
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return err
	}
	a, out, err := s.tellScreen(r, c, strings.NewReader(string(raw)))
	if err != nil {
		return err
	}
	if !in.Yours && out.Hands == "assistant" {
		// They have their hands off it either way.
		if out.Talk, err = s.goOnAfter(r.Context(), c, a); err != nil {
			s.log().Warn("an assistant does not go on after its person gave the screen back", "app", a.Name, "error", err)
		}
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// goOnAfter lets the assistant go on in the conversation where it waits for
// its person's hands (E-1651), and answers which one that is: the last one
// whose answer was at the browser or led to its screen. One that is under way
// goes on by itself; if its last words were that it waits for them, because it
// asked just before, it hears it then (E-1655).
func (s *Server) goOnAfter(ctx context.Context, c *Caller, a *cellv1.App) (string, error) {
	var got struct {
		Data []talkSession `json:"data"`
	}
	if err := s.askTalk(ctx, a, http.MethodGet, "/api/sessions?source=api_server&limit=10", nil, &got); err != nil {
		return "", err
	}
	looked := 0
	for _, t := range got.Data {
		if !talkID.MatchString(t.ID) || s.now().Sub(unixTime(cmp.Or(t.Active, t.Started))) > screenWaits {
			continue
		}
		if looked++; looked > 3 {
			break
		}
		var said struct {
			Data []talkMessage `json:"data"`
		}
		if err := s.askTalk(ctx, a, http.MethodGet, "/api/sessions/"+url.PathEscape(t.ID)+"/messages", nil, &said); err != nil {
			return "", err
		}
		if !atScreen(said.Data) {
			continue
		}
		k, _, err := s.followTalk(ctx, a, t.ID)
		if err != nil {
			return t.ID, err
		}
		if len(k.Runs) > 0 {
			go s.goOnOnceSaid(context.WithoutCancel(ctx), c, a, t.ID)
			return t.ID, nil
		}
		return t.ID, s.sayTalk(ctx, c, a, t.ID, talkSaid{Text: say.In(languageOf(ctx), "I'm done, go on.")})
	}
	return "", nil
}

// goOnOnceSaid waits for the end of the answer that is under way in the
// conversation id.
func (s *Server) goOnOnceSaid(ctx context.Context, c *Caller, a *cellv1.App, id string) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
		k, _, err := s.followTalk(ctx, a, id)
		if err != nil {
			return
		}
		if len(k.Runs) > 0 {
			continue
		}
		var said struct {
			Data []talkMessage `json:"data"`
		}
		if err := s.askTalk(ctx, a, http.MethodGet, "/api/sessions/"+url.PathEscape(id)+"/messages", nil, &said); err != nil || !keptOut(said.Data) {
			return
		}
		if err := s.sayTalk(ctx, c, a, id, talkSaid{Text: say.In(languageOf(ctx), "I'm done, go on.")}); err != nil {
			s.log().Warn("an assistant does not go on after its person gave the screen back", "app", a.Name, "error", err)
		}
		return
	}
}

// keptOut: the last it tried at its browser since its person said something
// was refused, because they had the screen.
func keptOut(ms []talkMessage) bool {
	said := map[string]string{}
	for _, m := range slices.Backward(ms) {
		switch m.Role {
		case "user":
			return false
		case "tool":
			said[m.CallID] = m.text()
		case "assistant":
			for _, call := range slices.Backward(m.Calls) {
				if strings.HasPrefix(call.Function.Name, "browser_") {
					return strings.Contains(said[call.ID], "human_has_control")
				}
			}
		}
	}
	return false
}

// atScreen: since its person last said something, the assistant worked in its
// browser or sent them to its screen.
func atScreen(ms []talkMessage) bool {
	for _, m := range slices.Backward(ms) {
		switch m.Role {
		case "user":
			return false
		case "assistant":
			if strings.Contains(m.text(), "/screen)") || strings.HasSuffix(strings.TrimSpace(m.text()), "/screen") {
				return true
			}
			for _, call := range m.Calls {
				if strings.HasPrefix(call.Function.Name, "browser_") {
					return true
				}
			}
		}
	}
	return false
}

func (s *Server) tellScreen(r *http.Request, c *Caller, body io.Reader) (a *cellv1.App, out assistantScreen, err error) {
	a, err = s.talkTo(r.Context(), c)
	if err != nil {
		return nil, out, err
	}
	at, err := screenAt(r, "")
	if err != nil {
		return nil, out, err
	}
	raw, status, err := s.deskCall(r.Context(), a, r.Method, at, body, maxTalk)
	switch {
	case err != nil:
		return nil, out, err
	case status == http.StatusNotFound:
		return nil, out, olderDesk(a)
	case status >= 300:
		return nil, out, talkAsleep(a, fmt.Errorf("screen: HTTP %d: %s", status, cut(string(raw), 300)))
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, out, talkAsleep(a, err)
	}
	return a, out, nil
}

func (s *Server) typeOnAssistantScreen(w http.ResponseWriter, r *http.Request, c *Caller) error {
	a, err := s.talkTo(r.Context(), c)
	if err != nil {
		return err
	}
	at, err := screenAt(r, "/input")
	if err != nil {
		return err
	}
	raw, status, err := s.deskCall(r.Context(), a, http.MethodPost, at, http.MaxBytesReader(w, r.Body, maxScreenInput), maxTalk)
	switch {
	case err != nil:
		return err
	case status == http.StatusNotFound:
		return olderDesk(a)
	case status == http.StatusGone:
		return screenGone(a)
	case status >= 300:
		return talkAsleep(a, fmt.Errorf("screen input: HTTP %d: %s", status, cut(string(raw), 300)))
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// watchAssistantScreen streams the picture until the window closes. Its
// program answers piece by piece; what is left unread there waits.
func (s *Server) watchAssistantScreen(w http.ResponseWriter, r *http.Request, c *Caller) error {
	a, err := s.talkTo(r.Context(), c)
	if err != nil {
		return err
	}
	first, err := screenAt(r, "/picture", "new")
	if err != nil {
		return err
	}
	next, _ := screenAt(r, "/picture")
	flusher, ok := w.(http.Flusher)
	if !ok {
		return fmt.Errorf("streaming not supported")
	}
	ctx, cancel := context.WithDeadline(r.Context(), followEnd(c))
	defer cancel()
	ctx, left := s.following(ctx, c)
	defer left()
	for at, began := first, false; ; at = next {
		piece, status, err := s.screenPiece(ctx, a, at)
		switch {
		case began && (err != nil || status >= 300):
			return nil // the window connects again
		case err != nil:
			return err
		case status == http.StatusNotFound:
			return olderDesk(a)
		case status == http.StatusServiceUnavailable:
			return &Error{Status: http.StatusServiceUnavailable, Code: "screen-off", Msg: "The screen does not come on",
				Detail: a.Spec.Title + "'s computer is starting, or has no room for it right now.",
				Next:   []Step{{Text: "Try again in a minute."}}, Raw: cut(string(piece), 300)}
		case status == http.StatusGone:
			return screenGone(a)
		case status >= 300:
			return talkAsleep(a, fmt.Errorf("screen: HTTP %d: %s", status, cut(string(piece), 300)))
		}
		if !began {
			began = true
			h := w.Header()
			h.Set("Content-Type", "application/octet-stream")
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("Cache-Control", "private, no-store")
			w.WriteHeader(http.StatusOK)
		}
		if len(piece) > 0 {
			if _, err := w.Write(piece); err != nil {
				return nil
			}
		}
		flusher.Flush()
	}
}

func (s *Server) screenPiece(ctx context.Context, a *cellv1.App, at string) ([]byte, int, error) {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	return s.deskCallAny(ctx, a, http.MethodGet, at, nil, maxScreenPiece)
}
