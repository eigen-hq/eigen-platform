package api

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/say"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// A person talks to their own assistant (E-1603). The conversations live in
// the assistant, with its memory, and nowhere else: the platform passes on
// what is said and keeps for each only which answers are still under way.
// Everything that knows how the assistant's program takes a message is in
// this file.

const (
	// talkState names what is kept of a conversation in the shared state.
	talkState = "talk/"
	// talkUnasked begins the name of a conversation the assistant began
	// (E-1625). One its person began has no 0 in it (rand.Text).
	talkUnasked = "talk-0self"
	// talkKept is for how long: past it a conversation reads the same, only
	// how its last answer ended is not known any more.
	talkKept = 30 * 24 * time.Hour
	// talkFor is how long an answer is waited for before nobody is told.
	talkFor = time.Hour
	// talkLeft is how long an answer lies before a pass takes it for one
	// nobody tells of any more.
	talkLeft = time.Minute
	// talksShown is how many conversations a list holds, the newest first.
	talksShown = 50
	// maxTalk bounds what the assistant answers the platform.
	maxTalk = 16 << 20
)

var (
	talkID = regexp.MustCompile(`^talk-[a-z0-9]{16}$`)
	// cellTool is how its program names a tool of the cell's gateway.
	cellTool = regexp.MustCompile(`^mcp_+cell_+`)
	// readSoon is how long somebody who looks at a conversation has to read
	// the answer before their phone tells them; tests make it shorter.
	readSoon = 8 * time.Second
	// talkLook is how long the first look at an answer waits; the next ones
	// wait longer, up to ten seconds.
	talkLook = 2 * time.Second
)

// talkClient reads what an assistant answers, a stream for as long as it
// lasts: its context ends it.
var talkClient = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// talkRun is one thing the person said that may still be answered.
type talkRun struct {
	ID   string    `json:"id"`
	Text string    `json:"text"`
	At   time.Time `json:"at,omitzero"`
}

// shown is what was said as one line shows it: files alone by their names.
func (r talkRun) shown() string {
	text, files := saidWith(r.Text)
	return cmp.Or(text, strings.Join(files, ", "))
}

// talkKeep is what the platform keeps of a conversation.
type talkKeep struct {
	Runs []talkRun `json:"runs,omitempty"`
	// End is how the last answer ended: done, failed or stopped.
	End string `json:"end,omitempty"`
	// At is when the last answer ended.
	At time.Time `json:"at,omitzero"`
	// Read: the person saw how it ended, or was told.
	Read bool `json:"read,omitempty"`
}

type myTalk struct {
	ID    string    `json:"id"`
	Title string    `json:"title"`
	At    time.Time `json:"at"`
	// Unasked: the assistant began it, with something it wrote by itself.
	Unasked bool `json:"unasked,omitempty"`
	// State: running, done, failed or stopped.
	State string `json:"state"`
	// Why says why the last answer failed.
	Why string `json:"why,omitempty" said:"platform"`
	// Queued is what the person said that it reads next.
	Queued []string `json:"queued,omitempty"`
	// Waits: it is at other conversations, and begins with this one after them.
	Waits bool `json:"waits,omitempty"`
	// Next is what the person may want to say now, in a tap.
	Next []string `json:"next,omitempty"`
	// Asks is what an app asks the person before it does what the assistant
	// called for.
	Asks *talkAsks `json:"asks,omitempty"`
	// Entries is the conversation, left out in a list.
	Entries []store.Item `json:"entries,omitempty"`
}

// talkAsks is an app's question in a conversation, in the app's words.
type talkAsks struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// talkRefused refuses whoever is neither the person nor an assistant of theirs.
func talkRefused() error {
	return errorf(http.StatusForbidden, "This is theirs alone | Only they and their own assistants read what they say to it. | They open it themselves.")
}

// talkTo is the caller's assistant for a conversation with it, which runs.
func (s *Server) talkTo(ctx context.Context, c *Caller) (*cellv1.App, error) {
	// An agent of the cell calls as the person whose task it works on.
	if c.Role == RoleAgent || agentOf(ctx) != nil || taskOf(ctx).Name != "" || c.Via == ViaApp || c.Support != "" {
		return nil, talkRefused()
	}
	a, err := s.assistantOf(ctx, c.Username)
	if err != nil {
		return nil, err
	}
	switch {
	case a == nil || !a.DeletionTimestamp.IsZero():
		return nil, &Error{Status: http.StatusNotFound, Code: "no-assistant", Msg: "You have no assistant yet",
			Detail: "It waits until you want one.", Next: []Step{{Text: "Switch it on under Your assistant.", Operation: "switchOnAssistant"}}}
	case c.Client == keycloak.AssistantPrefix+a.Name:
		return nil, errorf(http.StatusConflict, "That is you | You are this assistant, and this is the conversation you are in. | Do it yourself, or give it to the IT (createTask)")
	case a.Spec.Assistant.Paused:
		return nil, &Error{Status: http.StatusConflict, Code: "assistant-paused", Msg: a.Spec.Title + " is paused",
			Detail: "It answers nothing until you start it again.", Next: []Step{{Text: "Start it again under Your assistant.", Operation: "updateMyAssistant"}}}
	}
	return a, nil
}

// talkAsleep is an assistant that does not answer now.
func talkAsleep(a *cellv1.App, err error) *Error {
	return &Error{Status: http.StatusServiceUnavailable, Code: "assistant-away", Msg: a.Spec.Title + " does not answer right now",
		Detail: "Mostly it just starts, which takes a minute or two. What you talked about is still there.",
		Next:   []Step{{Text: "Try again in a minute."}, {Text: "If it stays like this, see what is wrong under Your assistant.", Operation: "getMyAssistant"}}, Raw: err.Error()}
}

// open sends the assistant's program a request; body and the answer are JSON
// unless the caller reads a stream.
func (s *Server) openTalk(ctx context.Context, a *cellv1.App, method, path string, body any) (*http.Response, error) {
	if body == nil {
		return s.sendTalk(ctx, a, method, path, nil)
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	return s.sendTalk(ctx, a, method, path, bytes.NewReader(raw))
}

// programKey is the key of the assistant's program, read once: a word to it
// waits for no cluster under load (E-1630). fresh reads it again.
func (s *Server) programKey(ctx context.Context, a *cellv1.App, fresh bool) (string, error) {
	if key, ok := s.talkKeys.Load(string(a.UID)); ok && !fresh {
		return key.(string), nil
	}
	var sec corev1.Secret
	if err := s.Kube.Get(ctx, client.ObjectKey{Namespace: "app-" + a.Name, Name: cell.AssistantKeySecret}, &sec); err != nil {
		if apierrors.IsNotFound(err) {
			return "", talkAsleep(a, err)
		}
		return "", fmt.Errorf("the key of %s: %w", a.Name, err)
	}
	key := string(sec.Data[cell.AssistantKey])
	s.talkKeys.Store(string(a.UID), key)
	return key, nil
}

// sendTalk is openTalk with the body as it goes out.
func (s *Server) sendTalk(ctx context.Context, a *cellv1.App, method, path string, in io.Reader) (*http.Response, error) {
	base, err := s.appBase(a)
	if err != nil {
		return nil, err
	}
	key, err := s.programKey(ctx, a, false)
	if err != nil {
		return nil, err
	}
	for again := false; ; again = true {
		req, err := http.NewRequestWithContext(ctx, method, base+path, in)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Content-Type", "application/json")
		res, err := talkClient.Do(req)
		if err != nil {
			return nil, talkAsleep(a, err)
		}
		if res.StatusCode != http.StatusUnauthorized || again {
			return res, nil
		}
		// It has another key by now. What cannot be sent twice goes with the
		// next try of its sender.
		if key, err = s.programKey(ctx, a, true); err != nil {
			_ = res.Body.Close()
			return nil, err
		}
		if in != nil {
			back, ok := in.(io.Seeker)
			if !ok {
				return res, nil
			}
			if _, err := back.Seek(0, io.SeekStart); err != nil {
				return res, nil
			}
		}
		_ = res.Body.Close()
	}
}

// fineFor is how long an assistant that was seen to answer its person counts
// as one that does: the page they write on just read it.
const fineFor = 2 * time.Minute

// maySay tells whether the assistant answers now, else what helps.
func (s *Server) maySay(ctx context.Context, c *Caller, a *cellv1.App) error {
	if at, ok := s.talkFine.Load(string(a.UID)); ok && s.now().Sub(at.(time.Time)) < fineFor {
		return nil
	}
	v, err := s.myAssistantView(ctx, c.Username)
	if err != nil {
		return err
	}
	if v.Reached {
		return &Error{Status: http.StatusConflict, Code: "assistant-limit", Msg: a.Spec.Title + " has used up this month's limit", Detail: v.Why,
			Next: []Step{{Text: "Raise its limit under Your assistant, or ask an admin.", Operation: "updateMyAssistant"}}}
	}
	if v.State == "signedOut" {
		return &Error{Status: http.StatusConflict, Code: "assistant-signed-out", Msg: a.Spec.Title + " is signed out", Detail: "So it cannot work in your apps.",
			Next: []Step{{Text: "Sign it in again under Your assistant.", Operation: "switchOnAssistant"}}}
	}
	return nil
}

// errNoTalk: the assistant knows no such conversation or answer.
var errNoTalk = errors.New("not found in the assistant")

func (s *Server) askTalk(ctx context.Context, a *cellv1.App, method, path string, body, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	res, err := s.openTalk(ctx, a, method, path, body)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxTalk))
	switch {
	case err != nil:
		return talkAsleep(a, err)
	case res.StatusCode == http.StatusNotFound:
		return errNoTalk
	case res.StatusCode >= 300:
		return talkAsleep(a, fmt.Errorf("%s %s: HTTP %d: %s", method, path, res.StatusCode, cut(string(raw), 300)))
	case out == nil:
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return talkAsleep(a, err)
	}
	return nil
}

func talkKey(a *cellv1.App, id string) string { return talkState + string(a.UID) + "/" + id }

func (s *Server) keptTalk(ctx context.Context, a *cellv1.App, id string) (talkKeep, error) {
	var k talkKeep
	raw, err := s.shared().State(ctx, talkKey(a, id))
	if err != nil {
		return k, dbDown(err)
	}
	if raw != nil {
		err = json.Unmarshal(raw, &k)
	}
	return k, err
}

// changeTalk changes what is kept of a conversation, whichever pod else does
// so at the same time, and answers what is kept then.
func (s *Server) changeTalk(ctx context.Context, a *cellv1.App, id string, change func(*talkKeep)) (k talkKeep, err error) {
	err = s.shared().ChangeState(ctx, talkKey(a, id), func(raw []byte) ([]byte, error) {
		k = talkKeep{}
		if raw != nil {
			if err := json.Unmarshal(raw, &k); err != nil {
				return nil, err
			}
		}
		change(&k)
		return json.Marshal(k)
	})
	if err != nil {
		return k, dbDown(err)
	}
	return k, nil
}

// followTalk is what is kept of a conversation, brought to how things are:
// the answers that ended are gone from it, and queued is what waits its turn.
func (s *Server) followTalk(ctx context.Context, a *cellv1.App, id string) (k talkKeep, queued []string, err error) {
	if k, err = s.keptTalk(ctx, a, id); err != nil || len(k.Runs) == 0 {
		return k, nil, err
	}
	ended := map[string]string{}
	for _, run := range k.Runs {
		var is struct {
			Status  string `json:"status"`
			Pending []struct {
				Kind       string `json:"kind"`
				Prompt     string `json:"prompt_id"`
				Generation int    `json:"execution_generation"`
			} `json:"pending_controls"`
		}
		if err := s.askTalk(ctx, a, http.MethodGet, "/v1/runs/"+url.PathEscape(run.ID), nil, &is); err != nil && !errors.Is(err, errNoTalk) {
			return k, nil, err
		}
		switch is.Status {
		case "failed":
			ended[run.ID] = "failed"
		case "cancelled":
			ended[run.ID] = "stopped"
		case "":
			// The program does not know it any more, so there is nothing to tell.
			ended[run.ID] = "gone"
		case "completed":
			ended[run.ID] = "done"
		case "interrupted":
			// It started anew in the middle of its answer.
			ended[run.ID] = "failed"
		default:
			if is.Status == "queued" {
				queued = append(queued, run.shown())
			}
			// It asks before a command that deletes on its own disk. Nobody
			// here can judge one, and the work in people's apps needs none:
			// what an app asks is kept beside this (openAsks).
			for _, p := range is.Pending {
				if p.Kind != "approval" {
					continue
				}
				if err := s.askTalk(ctx, a, http.MethodPost, "/v1/runs/"+url.PathEscape(run.ID)+"/approval", map[string]any{"request_id": p.Prompt, "execution_generation": p.Generation, "choice": "deny"}, nil); err != nil {
					s.log().Warn("an assistant waits for a yes to a command", "app", a.Name, "error", err)
				}
			}
		}
	}
	if len(ended) == 0 {
		return k, queued, nil
	}
	// More may have been said while the assistant was asked.
	k, err = s.changeTalk(ctx, a, id, func(k *talkKeep) {
		var open []talkRun
		for _, run := range k.Runs {
			if end, over := ended[run.ID]; over {
				k.End, k.At, k.Read = strings.Replace(end, "gone", "done", 1), s.now(), end == "gone"
			} else {
				open = append(open, run)
			}
		}
		k.Runs = open
	})
	return k, queued, err
}

// sayTalk gives the assistant what its person says in conversation id.
func (s *Server) sayTalk(ctx context.Context, c *Caller, a *cellv1.App, id string, said talkSaid) error {
	text := said.Text
	switch n := utf8.RuneCountInString(text); {
	case text == "" && len(said.Files) == 0:
		return errorf(http.StatusBadRequest, "There is nothing in it yet | It holds no words. | Write what you want, then send it.")
	case n > maxAsk:
		return errorf(http.StatusBadRequest, "This is too long | It has %d characters, and %d is the most. | Shorten it, or say it in two messages.", n, maxAsk)
	}
	if err := s.maySay(ctx, c, a); err != nil {
		return err
	}
	var run struct {
		ID string `json:"run_id"`
	}
	at := s.now()
	// Who loses the connection now has said it all the same.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
	defer cancel()
	// What they name it may read on the web (E-1614).
	if err := s.shared().Saw(ctx, store.SeenByAssistant(c.ID, at), addressesIn(text)); err != nil {
		return dbDown(err)
	}
	if err := s.askTalk(ctx, a, http.MethodPost, "/v1/runs", map[string]string{"input": saysWith(text, said.Files), "session_id": id}, &run); err != nil {
		if errors.Is(err, errNoTalk) {
			return talkAsleep(a, err)
		}
		return err
	}
	k, err := s.changeTalk(ctx, a, id, func(k *talkKeep) {
		k.Runs, k.End = append(k.Runs, talkRun{ID: run.ID, Text: strings.TrimSpace(saysWith(text, said.Files)), At: at}), ""
	})
	if err != nil {
		return err
	}
	if len(k.Runs) == 1 {
		// Whoever put their phone away hears of the answer.
		go s.tellAnswered(context.WithoutCancel(ctx), c.ID, c.Username, a, id)
	}
	return nil
}

// tellAnswered waits until a conversation has its answer and tells its person
// on their phone, unless they read it already.
func (s *Server) tellAnswered(ctx context.Context, personID, username string, a *cellv1.App, id string) {
	ctx, cancel := context.WithTimeout(ctx, talkFor)
	defer cancel()
	if s.Ending != nil {
		defer context.AfterFunc(s.Ending, cancel)()
	}
	wait := func(d time.Duration) bool {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(d):
			return true
		}
	}
	for every := talkLook; ; every = min(every*3/2, 10*time.Second) {
		if !wait(every) {
			return
		}
		// One that does not answer now may again in a moment.
		if k, _, err := s.followTalk(ctx, a, id); err == nil && len(k.Runs) == 0 {
			break
		}
	}
	if !wait(readSoon) {
		return
	}
	if err := s.tellAnswer(ctx, personID, username, a, id); err != nil {
		s.log().Warn("nobody was told of an assistant's answer", "app", a.Name, "error", err)
	}
}

func (s *Server) tellAnswer(ctx context.Context, personID, username string, a *cellv1.App, id string) error {
	if s.Notices == nil {
		return nil
	}
	// One who tells it is enough.
	tell := false
	k, err := s.changeTalk(ctx, a, id, func(k *talkKeep) {
		if tell = !k.Read && len(k.Runs) == 0 && (k.End == "done" || k.End == "failed"); tell {
			k.Read = true
		}
	})
	if err != nil || !tell {
		return err
	}
	to, err := s.Notices.NoticeBrowsers(ctx, personID)
	if err != nil || len(to) == 0 {
		return err
	}
	u, err := s.requesterOf(ctx, cellv1.Requester{Kind: "Human", Name: username, ID: personID})
	if err != nil || u == nil {
		return err
	}
	key, err := s.noticeKey(ctx)
	if err != nil {
		return err
	}
	lang := preferencesOf(u).Language
	n := notice{Title: a.Spec.Title, Body: say.In(lang, "I have an answer for you."), Navigate: s.startLink("/ask/" + id), Lang: lang, Tag: id}
	if k.End == "failed" {
		n.Body = say.In(lang, "That did not work. Have a look.")
	}
	_, err = s.toBrowsers(ctx, key, to, n, true)
	return err
}

// PassTalks goes on with what a pod that ended left behind: it follows the
// answers still under way, tells those who did not read theirs, and drops what
// is kept of assistants that are gone.
func (s *Server) PassTalks(ctx context.Context) error {
	kept, err := s.shared().States(ctx, talkState)
	if err != nil || len(kept) == 0 {
		return err
	}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return err
	}
	of := map[string]*cellv1.App{}
	for i := range apps.Items {
		of[string(apps.Items[i].UID)] = &apps.Items[i]
	}
	for name, raw := range kept {
		uid, id, _ := strings.Cut(strings.TrimPrefix(name, talkState), "/")
		a := of[uid]
		if a == nil {
			err = errors.Join(err, s.shared().PutState(ctx, name, nil))
			continue
		}
		var k talkKeep
		if json.Unmarshal(raw, &k) != nil || len(k.Runs) == 0 && (k.Read || k.End == "stopped" || s.now().Sub(k.At) < talkLeft) || a.Spec.Assistant == nil || a.Spec.Assistant.Paused {
			continue
		}
		// One that does not answer now may at the next pass.
		if k, _, away := s.followTalk(ctx, a, id); away != nil || len(k.Runs) > 0 || s.now().Sub(k.At) < talkLeft {
			continue
		}
		people, away := s.Identity.ListUsers(ctx)
		if away != nil {
			continue
		}
		for _, u := range people {
			if u.Username == a.Spec.Owner && u.Active {
				err = errors.Join(err, s.tellAnswer(ctx, u.UID, u.Username, a, id))
			}
		}
	}
	return err
}

// ---- what the page reads ----

// talkSession is a conversation as the assistant's program lists it.
type talkSession struct {
	ID      string  `json:"id"`
	Title   string  `json:"title"`
	Preview string  `json:"preview"`
	Started float64 `json:"started_at"`
	Active  float64 `json:"last_active"`
}

func unixTime(at float64) time.Time { return time.UnixMilli(int64(at * 1000)).UTC() }

func (t talkSession) view(k talkKeep, queued []string) myTalk {
	if t.Preview == "" && len(k.Runs) > 0 {
		t.Preview = k.Runs[0].shown() // its program names it with the answer
	}
	// Its beginning, without the line that names the files: that one may be
	// cut off in here.
	if said, _, ok := strings.Cut("\n\n"+t.Preview, withFiles); ok {
		t.Preview = strings.TrimSpace(said)
	}
	v := myTalk{ID: t.ID, Unasked: strings.HasPrefix(t.ID, talkUnasked), Title: cmp.Or(strings.TrimSpace(t.Title), begin(t.Preview, 80)), At: unixTime(cmp.Or(t.Active, t.Started)), State: cmp.Or(k.End, "done"), Queued: queued}
	if len(k.Runs) > 0 {
		v.State, v.Waits = "running", len(queued) == len(k.Runs)
	}
	return v
}

func (s *Server) listMyTalks(w http.ResponseWriter, r *http.Request, c *Caller) error {
	a, err := s.talkTo(r.Context(), c)
	if err != nil {
		return err
	}
	out, err := s.myTalks(r.Context(), a)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// myTalks are the conversations with a, the newest first.
func (s *Server) myTalks(ctx context.Context, a *cellv1.App) ([]myTalk, error) {
	var got struct {
		Data []talkSession `json:"data"`
	}
	if err := s.askTalk(ctx, a, http.MethodGet, fmt.Sprintf("/api/sessions?source=api_server&limit=%d", talksShown), nil, &got); err != nil {
		return nil, err
	}
	kept, err := s.shared().States(ctx, talkKey(a, ""))
	if err != nil {
		return nil, dbDown(err)
	}
	out := []myTalk{}
	for _, t := range got.Data {
		if !talkID.MatchString(t.ID) {
			continue
		}
		var k talkKeep
		var queued []string
		if raw := kept[talkKey(a, t.ID)]; raw != nil {
			if err := json.Unmarshal(raw, &k); err != nil {
				return nil, err
			}
		}
		if len(k.Runs) > 0 { // only these can have moved on
			if k, queued, err = s.followTalk(ctx, a, t.ID); err != nil {
				return nil, err
			}
		}
		out = append(out, t.view(k, queued))
	}
	return out, nil
}

func (s *Server) myTalkID(r *http.Request) (string, error) {
	if id := r.PathValue("id"); talkID.MatchString(id) {
		return id, nil
	}
	return "", noSuchTalk()
}

func noSuchTalk() error {
	return errorf(http.StatusNotFound, "This conversation is not there | It belongs to somebody else, or to an assistant you removed. | Start a new one (startMyTalk)")
}

func (s *Server) getMyTalk(w http.ResponseWriter, r *http.Request, c *Caller) error {
	a, err := s.talkTo(r.Context(), c)
	if err != nil {
		return err
	}
	id, err := s.myTalkID(r)
	if err != nil {
		return err
	}
	return s.showTalk(w, r, c, a, id, http.StatusOK)
}

func (s *Server) showTalk(w http.ResponseWriter, r *http.Request, c *Caller, a *cellv1.App, id string, status int) error {
	ctx := r.Context()
	// How it stands first: what ended until then is in the messages.
	k, queued, err := s.followTalk(ctx, a, id)
	if err != nil {
		return err
	}
	var one struct {
		Session talkSession `json:"session"`
	}
	var said struct {
		Data []talkMessage `json:"data"`
	}
	at := "/api/sessions/" + url.PathEscape(id)
	err = s.askTalk(ctx, a, http.MethodGet, at, nil, &one)
	if err == nil {
		err = s.askTalk(ctx, a, http.MethodGet, at+"/messages?include_compacted=true", nil, &said)
	}
	switch {
	case errors.Is(err, errNoTalk) && len(k.Runs) == 0:
		return noSuchTalk()
	case errors.Is(err, errNoTalk):
		// Just begun: the assistant did not write it down yet.
		one.Session = talkSession{ID: id, Started: float64(s.now().Unix())}
	case err != nil:
		return err
	}
	v := one.Session.view(k, queued)
	if n := len(said.Data); n > 0 {
		v.At = unixTime(said.Data[n-1].At)
	}
	v.Entries, v.Next = talkEntries(unwritten(said.Data, k.Runs[:max(0, len(k.Runs)-len(queued))]), c.Username)
	if v.State != "running" {
		if v.Asks, err = s.openAsks(ctx, a, id); err != nil {
			return err
		}
	}
	if v.State != "done" || v.Asks != nil {
		v.Next = nil
	}
	if v.State == "failed" {
		v.Why = "That did not work. Nothing is lost: say it once more."
		if m, err := s.myAssistantView(ctx, c.Username); err == nil && m.Reached {
			v.Why = m.Why
		}
	}
	if len(k.Runs) == 0 && k.End != "" && !k.Read && c.Via == "" {
		// Only while nothing more was said: that has an end of its own.
		if _, err := s.changeTalk(ctx, a, id, func(k *talkKeep) { k.Read = len(k.Runs) == 0 }); err != nil {
			return err
		}
	}
	writeJSON(w, status, v)
	return nil
}

// talkMessage is a message as the assistant's program keeps it.
type talkMessage struct {
	Role    string  `json:"role"`
	Content any     `json:"content"`
	CallID  string  `json:"tool_call_id"`
	At      float64 `json:"timestamp"`
	Kind    string  `json:"display_kind"`
	Calls   []struct {
		ID       string `json:"id"`
		Function struct {
			Name      string `json:"name"`
			Arguments string `json:"arguments"`
		} `json:"function"`
	} `json:"tool_calls"`
}

// unwritten adds what the person said whose turn came and which the program
// has not written down: it does so only once it starts to think.
func unwritten(ms []talkMessage, turns []talkRun) []talkMessage {
	for _, run := range turns {
		// Clocks of two machines may be a little apart.
		since := float64(run.At.Add(-5*time.Second).UnixMilli()) / 1000
		if !slices.ContainsFunc(ms, func(m talkMessage) bool {
			return m.Role == "user" && m.At >= since && strings.Contains(m.text(), run.Text)
		}) {
			ms = append(ms, talkMessage{Role: "user", Content: run.Text, At: float64(run.At.UnixMilli()) / 1000})
		}
	}
	return ms
}

// haltedMark begins what the program writes in its own words where an answer
// was stopped; the state says so already.
const haltedMark = "Operation interrupted"

func (m talkMessage) text() string {
	s, _ := m.Content.(string)
	return strings.TrimSpace(s)
}

// talkEntries are messages in the shape of a task's transcript, so a page that
// shows one shows the other: what the tools answered is left out, as it is for
// the assistant. next is what its last words offer to say now.
func talkEntries(ms []talkMessage, username string) (out []store.Item, next []string) {
	out = []store.Item{}
	add := func(m talkMessage, it item) {
		it.clean()
		raw, _ := json.Marshal(it)
		out = append(out, store.Item{Seq: len(out), At: unixTime(m.At), Item: raw})
	}
	words := func(s string) []part { return []part{{MediaType: "text/plain", Text: s}} }
	for _, m := range ms {
		text := m.text()
		switch m.Role {
		case "user":
			next = nil
			// Notes its program writes to the model in the person's place.
			if text != "" && !strings.HasPrefix(text, "[System") && !strings.HasPrefix(text, "[IMPORTANT") {
				said, files := saidWith(text)
				var parts []part
				if said != "" {
					parts = words(said)
				}
				for _, f := range files {
					parts = append(parts, part{MediaType: "application/octet-stream", Attachment: f, Name: f})
				}
				add(m, item{Type: "message", Role: "user", Name: username, Parts: parts})
			}
		case "assistant":
			if m.Kind == "failed_turn" || strings.HasPrefix(text, haltedMark) {
				continue
			}
			text, next = talkNext(text)
			if text != "" {
				add(m, item{Type: "message", Role: "assistant", Parts: words(text)})
			}
			for _, call := range m.Calls {
				add(m, item{Type: "function_call", CallID: call.ID, Name: cellTool.ReplaceAllString(call.Function.Name, ""), Arguments: call.Function.Arguments})
			}
		case "tool":
			output := ""
			if strings.HasPrefix(m.text(), `{"error"`) || strings.HasPrefix(m.text(), "Error") {
				output = "ERROR"
			}
			add(m, item{Type: "function_call_output", CallID: m.CallID, Output: output})
		}
	}
	return out, next
}

// nextMark begins the last line of an answer when the assistant offers what
// its person may want to say now (its instructions, in the manifest).
const nextMark = "Next:"

// talkNext parts an answer from what it offers to say now.
func talkNext(text string) (said string, next []string) {
	i := strings.LastIndex("\n"+text, "\n"+nextMark)
	if i < 0 || strings.Contains(strings.TrimSpace(text[i:]), "\n") {
		return text, nil
	}
	for _, o := range strings.Split(text[i+len(nextMark):], "|") {
		if o = strings.TrimSpace(o); o != "" && len(next) < 3 && utf8.RuneCountInString(o) <= 80 {
			next = append(next, o)
		}
	}
	return strings.TrimSpace(text[:i]), next
}

// shownNow is what of an answer that still comes may show: not a last line
// that is or may become what it offers to say.
func shownNow(text string) string {
	i := strings.LastIndex(text, "\n") + 1
	if last := text[i:]; strings.HasPrefix(last, nextMark) || strings.HasPrefix(nextMark, last) {
		return text[:i]
	}
	return text
}

// ---- what the person does ----

// talkSaid is what a person says: words, and files they gave it before
// (addAssistantFile), by name.
type talkSaid struct {
	Text  string   `json:"text"`
	Files []string `json:"files"`
}

func readSaid(r *http.Request) (talkSaid, error) {
	var req talkSaid
	if err := readJSON(r, &req); err != nil {
		return req, err
	}
	req.Text = strings.TrimSpace(req.Text)
	if len(req.Files) > maxTalkFiles {
		return req, errorf(http.StatusBadRequest, "These are too many files | Up to %d go with one message. | Send the rest with the next one.", maxTalkFiles)
	}
	for _, f := range req.Files {
		if f == "" || len(f) > 255 || strings.ContainsAny(f, "/\x00") {
			return req, noDeskFile()
		}
	}
	return req, nil
}

// fromKept lets a word to one's assistant read the cell from memory, as a page
// does: it changes nothing in the cluster, and waits for none (E-1630).
func fromKept(r *http.Request) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), looksOver{}, true))
}

func (s *Server) startMyTalk(w http.ResponseWriter, r *http.Request, c *Caller) error {
	r = fromKept(r)
	a, err := s.talkTo(r.Context(), c)
	if err != nil {
		return err
	}
	said, err := readSaid(r)
	if err != nil {
		return err
	}
	id := "talk-" + strings.ToLower(rand.Text()[:16])
	if err := s.sayTalk(r.Context(), c, a, id, said); err != nil {
		return err
	}
	return s.showTalk(w, r, c, a, id, http.StatusCreated)
}

func (s *Server) replyMyTalk(w http.ResponseWriter, r *http.Request, c *Caller) error {
	r = fromKept(r)
	a, err := s.talkTo(r.Context(), c)
	if err != nil {
		return err
	}
	id, err := s.myTalkID(r)
	if err != nil {
		return err
	}
	said, err := readSaid(r)
	if err != nil {
		return err
	}
	k, err := s.keptTalk(r.Context(), a, id)
	if err != nil {
		return err
	}
	if len(k.Runs) == 0 {
		// Its program would begin one of this name.
		if err := s.askTalk(r.Context(), a, http.MethodGet, "/api/sessions/"+url.PathEscape(id), nil, nil); errors.Is(err, errNoTalk) {
			return noSuchTalk()
		} else if err != nil {
			return err
		}
	}
	if err := s.sayTalk(r.Context(), c, a, id, said); err != nil {
		return err
	}
	return s.showTalk(w, r, c, a, id, http.StatusOK)
}

// openAsks is what an app asks in a conversation and has no answer to yet
// (E-1659). The call that led to it ended with nothing done.
func (s *Server) openAsks(ctx context.Context, a *cellv1.App, id string) (*talkAsks, error) {
	raw, status, err := s.deskCall(ctx, a, http.MethodGet, askedAt(id), nil, maxTalk)
	if err != nil || status != http.StatusOK {
		return nil, err // one of before does not know them
	}
	var q talkAsks
	if err := json.Unmarshal(raw, &q); err != nil {
		return nil, talkAsleep(a, err)
	}
	if q.ID == "" {
		return nil, nil
	}
	return &q, nil
}

func askedAt(talk string) string { return deskAt + "/asked?talk=" + url.QueryEscape(talk) }

// answerMyTalk is the person's yes or no to what an app asks. Their yes is for
// these words of the app and for one call.
func (s *Server) answerMyTalk(w http.ResponseWriter, r *http.Request, c *Caller) error {
	r = fromKept(r)
	ctx := r.Context()
	var in struct {
		ID  string `json:"id"`
		Yes *bool  `json:"yes"`
	}
	if err := readJSON(r, &in); err != nil {
		return err
	}
	if in.ID == "" || in.Yes == nil {
		return errorf(http.StatusBadRequest, "It is not clear what you want | An answer is a yes or a no to what the app asks. | Say one of them (answerMyTalk)")
	}
	a, err := s.talkTo(ctx, c)
	if err != nil {
		return err
	}
	id, err := s.myTalkID(r)
	if err != nil {
		return err
	}
	if *in.Yes {
		// Nothing begins that its limit or a pause would stop.
		if err := s.maySay(ctx, c, a); err != nil {
			return err
		}
	}
	tell := func(ctx context.Context, what map[string]any) (int, error) {
		raw, err := json.Marshal(what)
		if err != nil {
			return 0, err
		}
		_, status, err := s.deskCall(ctx, a, http.MethodPost, askedAt(id), bytes.NewReader(raw), maxTalk)
		return status, err
	}
	switch status, err := tell(ctx, map[string]any{"id": in.ID, "yes": *in.Yes}); {
	case err != nil:
		return err
	case status == http.StatusConflict || status == http.StatusNotFound:
		return &Error{Status: http.StatusConflict, Code: "already-answered", Msg: "This question is not open any more", Detail: "It was answered, or the app asks something else by now.",
			Next: []Step{{Text: "Look at how it stands.", Operation: "getMyTalk"}}}
	case status >= 300:
		return talkAsleep(a, fmt.Errorf("asked: HTTP %d", status))
	}
	if *in.Yes {
		if err := s.sayTalk(ctx, c, a, id, talkSaid{Text: say.In(languageOf(ctx), "Yes, do it.")}); err != nil {
			if _, back := tell(context.WithoutCancel(ctx), map[string]any{"id": in.ID, "back": true}); back != nil {
				s.log().Warn("a yes did not reach an assistant", "app", a.Name, "error", back)
			}
			return err
		}
	}
	return s.showTalk(w, r, c, a, id, http.StatusOK)
}

func (s *Server) stopMyTalk(w http.ResponseWriter, r *http.Request, c *Caller) error {
	r = fromKept(r)
	a, err := s.talkTo(r.Context(), c)
	if err != nil {
		return err
	}
	id, err := s.myTalkID(r)
	if err != nil {
		return err
	}
	k, err := s.keptTalk(r.Context(), a, id)
	if err != nil {
		return err
	}
	// The last first, or the one before it makes way for it.
	for i := len(k.Runs) - 1; i >= 0; i-- {
		if err := s.askTalk(r.Context(), a, http.MethodPost, "/v1/runs/"+url.PathEscape(k.Runs[i].ID)+"/stop", map[string]any{}, nil); err != nil && !errors.Is(err, errNoTalk) {
			// It may just have ended by itself.
			if now, _, again := s.followTalk(r.Context(), a, id); again != nil || len(now.Runs) > i {
				return err
			}
		}
	}
	return s.showTalk(w, r, c, a, id, http.StatusOK)
}

// ---- live ----

// streamMyTalk streams what the assistant does as it happens, in the words of
// a task's stream (taskStream): its steps, and what it says as it comes.
func (s *Server) streamMyTalk(w http.ResponseWriter, r *http.Request, c *Caller) error {
	a, err := s.talkTo(r.Context(), c)
	if err != nil {
		return err
	}
	id, err := s.myTalkID(r)
	if err != nil {
		return err
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		return fmt.Errorf("streaming not supported")
	}
	ctx, cancel := context.WithDeadline(r.Context(), followEnd(c))
	defer cancel()
	ctx, left := s.following(ctx, c)
	defer left()
	k, _, err := s.followTalk(ctx, a, id)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	write := func(e agEvent) {
		data, _ := json.Marshal(e)
		_, _ = fmt.Fprintf(w, "data: %s\n\n", data)
		flusher.Flush()
	}
	for len(k.Runs) > 0 {
		run := k.Runs[0].ID
		write(agEvent{Type: "RUN_STARTED", ThreadID: id, RunID: run})
		if err := s.passOn(ctx, a, run, write, func() { _, _ = io.WriteString(w, ": keepalive\n\n"); flusher.Flush() }); err != nil {
			return nil // the reader connects again
		}
		write(agEvent{Type: "RUN_FINISHED", ThreadID: id, RunID: run})
		// It says that it ended a moment before it is.
		for range 20 {
			if k, _, err = s.followTalk(ctx, a, id); err != nil {
				return nil
			}
			if len(k.Runs) == 0 || k.Runs[0].ID != run {
				break
			}
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(300 * time.Millisecond):
			}
		}
		if len(k.Runs) > 0 && k.Runs[0].ID == run {
			return nil
		}
	}
	return nil
}

// passOn writes what the assistant's program tells of one answer until it ends.
func (s *Server) passOn(ctx context.Context, a *cellv1.App, run string, write func(agEvent), alive func()) error {
	res, err := s.openTalk(ctx, a, http.MethodGet, "/v1/runs/"+url.PathEscape(run)+"/events", nil)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode == http.StatusNotFound {
		return nil // it ended before it was heard
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("the answer's stream: HTTP %d", res.StatusCode)
	}
	n, all, shown := 0, "", 0
	message := func() string { return fmt.Sprintf("%s-%d", run, n) }
	end := func() {
		if shown > 0 {
			write(agEvent{Type: "TEXT_MESSAGE_END", MessageID: message()})
		}
		n, all, shown = n+1, "", 0
	}
	lines := bufio.NewScanner(res.Body)
	lines.Buffer(nil, maxItemSize)
	for lines.Scan() {
		data, ok := strings.CutPrefix(lines.Text(), "data:")
		if !ok {
			if strings.HasPrefix(lines.Text(), ":") {
				alive()
			}
			continue
		}
		var e struct {
			Event string `json:"event"`
			Delta string `json:"delta"`
			Tool  string `json:"tool"`
		}
		if json.Unmarshal([]byte(data), &e) != nil {
			continue
		}
		step := cellTool.ReplaceAllString(e.Tool, "")
		switch {
		case e.Event == "message.delta":
			if all == "" {
				e.Delta = strings.TrimLeft(e.Delta, "\n")
			}
			all += e.Delta
			now := shownNow(all)
			if len(now) <= shown {
				continue
			}
			if shown == 0 {
				write(agEvent{Type: "TEXT_MESSAGE_START", MessageID: message(), Role: "assistant"})
			}
			write(agEvent{Type: "TEXT_MESSAGE_CONTENT", MessageID: message(), Delta: now[shown:]})
			shown = len(now)
		case e.Event == "tool.started":
			end()
			write(agEvent{Type: "STEP_STARTED", StepName: step})
		case e.Event == "tool.completed":
			write(agEvent{Type: "STEP_FINISHED", StepName: step})
		case strings.HasPrefix(e.Event, "run."):
			end()
			return nil
		}
	}
	return lines.Err()
}
