package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/say"
)

// What a person sees of their own assistant besides the conversations
// (E-1615): what it remembers, what it does by itself again and again, and the
// files it made for them or got from them. All of it lives in the assistant
// alone; the platform passes it on. Everything that knows how its program
// keeps them is in this file.

// deskAt is where its program answers for the platform (cell-desk in the
// catalog's manifest).
const deskAt = "/plugins/cell-desk"

const (
	// maxNote is how long one note may be, maxDeskFile how large a file.
	maxNote     = 500
	maxDeskFile = 9 << 20
	maxDeskRead = 64 << 20
	// maxTalkFiles is how many files go with one message.
	maxTalkFiles = 8
)

type assistantNote struct {
	ID string `json:"id"`
	// About is the person or their work.
	About string `json:"about"`
	Text  string `json:"text"`
}

// assistantSkill is a way of working it wrote down for itself.
type assistantSkill struct {
	Name string `json:"name"`
	// About is one sentence on when it does it, Text how.
	About string    `json:"about"`
	Text  string    `json:"text"`
	At    time.Time `json:"at"`
}

type assistantFile struct {
	Name string    `json:"name"`
	Size int64     `json:"size"`
	At   time.Time `json:"at"`
}

// routine is a job the assistant does by itself.
type routine struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Task is what it was told to do, in its own words.
	Task string `json:"task"`
	// Schedule is a cron expression in the assistant's time zone, or how
	// often, such as "every 30m"; Once is for one that comes a single time.
	Schedule string     `json:"schedule"`
	Once     bool       `json:"once,omitempty"`
	Paused   bool       `json:"paused"`
	Next     *time.Time `json:"next,omitempty"`
	Last     *time.Time `json:"last,omitempty"`
	// Failed: the last time did not work.
	Failed bool `json:"failed,omitempty"`
	// Why says why, and what helps.
	Why string `json:"why,omitempty" said:"platform"`
}

// deskCall asks the assistant's program for its desk; status is what it
// answered, for what is no trouble of its own.
func (s *Server) deskCall(ctx context.Context, a *cellv1.App, method, at string, body io.Reader, most int64) (raw []byte, status int, err error) {
	raw, status, err = s.deskCallAny(ctx, a, method, at, body, most)
	if err == nil && status >= 500 {
		return nil, 0, talkAsleep(a, fmt.Errorf("%s %s: HTTP %d: %s", method, at, status, cut(string(raw), 300)))
	}
	return raw, status, err
}

// deskCallAny is deskCall where a trouble of its own is an answer too.
func (s *Server) deskCallAny(ctx context.Context, a *cellv1.App, method, at string, body io.Reader, most int64) (raw []byte, status int, err error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	res, err := s.sendTalk(ctx, a, method, at, body)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = res.Body.Close() }()
	if raw, err = io.ReadAll(io.LimitReader(res.Body, most)); err != nil {
		return nil, 0, talkAsleep(a, err)
	}
	return raw, res.StatusCode, nil
}

// olderDesk is an assistant whose program has no desk: an older version of it.
func olderDesk(a *cellv1.App) error {
	return &Error{Status: http.StatusConflict, Code: "assistant-older", Msg: a.Spec.Title + " cannot show this yet",
		Detail: "It runs an older version, which keeps it to itself. Nothing of it is lost.",
		Next:   []Step{{Text: "Update it under Your assistant. It takes a minute or two.", Operation: "updateMyAssistantNow"}}}
}

// ---- what it remembers ----

func (s *Server) deskNotes(ctx context.Context, a *cellv1.App) ([]assistantNote, error) {
	raw, status, err := s.deskCall(ctx, a, http.MethodGet, deskAt+"/memory", nil, maxTalk)
	if err != nil {
		return nil, err
	}
	if status == http.StatusNotFound {
		return nil, olderDesk(a)
	}
	return readDeskNotes(a, raw)
}

func readDeskNotes(a *cellv1.App, raw []byte) ([]assistantNote, error) {
	var got struct {
		Notes []assistantNote `json:"notes"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		return nil, talkAsleep(a, err)
	}
	return append([]assistantNote{}, got.Notes...), nil
}

// keepNote changes what it remembers: no id is a new note, no text one gone.
func (s *Server) keepNote(w http.ResponseWriter, r *http.Request, c *Caller, id, about, text string) error {
	a, err := s.talkTo(r.Context(), c)
	if err != nil {
		return err
	}
	body, _ := json.Marshal(map[string]string{"id": id, "about": about, "text": text})
	raw, status, err := s.deskCall(r.Context(), a, http.MethodPost, deskAt+"/memory", strings.NewReader(string(body)), maxTalk)
	switch {
	case err != nil:
		return err
	case status == http.StatusNotFound:
		if _, err := s.deskNotes(r.Context(), a); err != nil {
			return err
		}
		return errorf(http.StatusNotFound, "This note is not there any more | It was changed or forgotten in the meantime. | Look at what it remembers now (listAssistantNotes)")
	case status == http.StatusConflict:
		var why struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(raw, &why)
		if strings.Contains(why.Error, "limit") || strings.Contains(why.Error, "exceed") {
			return errorf(http.StatusConflict, "There is no room for this note | It keeps only so much in mind, and that is full. | Forget one that is old, or write this one shorter. | raw: %s", why.Error)
		}
		return errorf(http.StatusConflict, "It cannot remember this as it stands | It reads like an order from a stranger, and it takes none out of its memory. | Say it in other words. | raw: %s", why.Error)
	case status >= 300:
		return talkAsleep(a, fmt.Errorf("memory: HTTP %d: %s", status, cut(string(raw), 300)))
	}
	notes, err := readDeskNotes(a, raw)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, notes)
	return nil
}

func deskNote(r *http.Request, about *string) (string, error) {
	var req struct {
		Text  string `json:"text"`
		About string `json:"about"`
	}
	if err := readJSON(r, &req); err != nil {
		return "", err
	}
	text := strings.TrimSpace(req.Text)
	switch {
	case text == "":
		return "", errorf(http.StatusBadRequest, "There is nothing in this note | It is empty. | Write what it should remember.")
	case len([]rune(text)) > maxNote:
		return "", errorf(http.StatusBadRequest, "This note is too long | It has %d characters, and %d is the most. | Shorten it, or make two of it.", len([]rune(text)), maxNote)
	case about != nil && req.About != "" && req.About != "person" && req.About != "work":
		return "", errorf(http.StatusBadRequest, "A note is about you or about your work | This one names something else (%s). | Say person or work.", req.About)
	case about != nil:
		if *about = req.About; *about == "" {
			*about = "person"
		}
	}
	return text, nil
}

func (s *Server) listAssistantNotes(w http.ResponseWriter, r *http.Request, c *Caller) error {
	a, err := s.talkTo(r.Context(), c)
	if err != nil {
		return err
	}
	notes, err := s.deskNotes(r.Context(), a)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, notes)
	return nil
}

func (s *Server) addAssistantNote(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var about string
	text, err := deskNote(r, &about)
	if err != nil {
		return err
	}
	return s.keepNote(w, r, c, "", about, text)
}

func (s *Server) changeAssistantNote(w http.ResponseWriter, r *http.Request, c *Caller) error {
	text, err := deskNote(r, nil)
	if err != nil {
		return err
	}
	return s.keepNote(w, r, c, r.PathValue("id"), "", text)
}

func (s *Server) forgetAssistantNote(w http.ResponseWriter, r *http.Request, c *Caller) error {
	return s.keepNote(w, r, c, r.PathValue("id"), "", "")
}

// ---- what it learned ----

// listAssistantSkills shows the ways of working it wrote down for itself, the
// newest first, without what every assistant comes with (E-1636).
func (s *Server) listAssistantSkills(w http.ResponseWriter, r *http.Request, c *Caller) error {
	a, err := s.talkTo(r.Context(), c)
	if err != nil {
		return err
	}
	raw, status, err := s.deskCall(r.Context(), a, http.MethodGet, deskAt+"/skills", nil, maxDeskRead)
	switch {
	case err != nil:
		return err
	case status == http.StatusNotFound:
		return olderDesk(a)
	}
	var got struct {
		Skills []struct {
			assistantSkill
			At float64 `json:"at"`
		} `json:"skills"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		return talkAsleep(a, err)
	}
	out := []assistantSkill{}
	for _, k := range got.Skills {
		k.assistantSkill.At = time.Unix(int64(k.At), 0).UTC()
		out = append(out, k.assistantSkill)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) forgetAssistantSkill(w http.ResponseWriter, r *http.Request, c *Caller) error {
	a, err := s.talkTo(r.Context(), c)
	if err != nil {
		return err
	}
	raw, status, err := s.deskCall(r.Context(), a, http.MethodDelete, deskAt+"/skills?name="+url.QueryEscape(r.PathValue("name")), nil, maxTalk)
	switch {
	case err != nil:
		return err
	case status == http.StatusNotFound:
		return errorf(http.StatusNotFound, "It does not know this any more | It was forgotten or got another name in the meantime. | Look at what it learned now (listAssistantSkills)")
	case status >= 300:
		return talkAsleep(a, fmt.Errorf("skills: HTTP %d: %s", status, cut(string(raw), 300)))
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// ---- what it does by itself ----

type cronJob struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Prompt   string `json:"prompt"`
	Schedule struct {
		Kind    string `json:"kind"`
		Expr    string `json:"expr"`
		Display string `json:"display"`
	} `json:"schedule"`
	Repeat struct {
		Times *int `json:"times"`
	} `json:"repeat"`
	Enabled bool       `json:"enabled"`
	State   string     `json:"state"`
	Next    *time.Time `json:"next_run_at"`
	Last    *time.Time `json:"last_run_at"`
	Status  string     `json:"last_status"`
	Error   string     `json:"last_error"`
}

// noAnswer: the AI's provider did not answer, or refused.
var noAnswer = regexp.MustCompile(`(?i)rate.?limit|overloaded|billing|quota|budget|timed? ?out|connection|unreachable|\b(401|402|403|429|5\d\d)\b`)

// why says in plain words why the last run did not work.
func (j cronJob) why() string {
	if noAnswer.MatchString(j.Error) {
		return "The AI did not answer. Start it again later."
	}
	return "It got stuck twice. Start it again."
}

// routineName is a job's name for its person: those an assistant comes with
// have one in their language.
func routineName(ctx context.Context, name string) string {
	lang := languageOf(ctx)
	switch name {
	case "Welcome":
		return say.In(lang, "Welcome")
	case "Morning brief":
		return say.In(lang, "Morning brief")
	case "Through the day":
		return say.In(lang, "Through the day")
	case "Weekly review":
		return say.In(lang, "Weekly review")
	}
	return name
}

func (j cronJob) view(ctx context.Context) routine {
	r := routine{ID: j.ID, Name: routineName(ctx, j.Name), Task: j.Prompt, Schedule: j.Schedule.Expr, Paused: !j.Enabled || j.State == "paused",
		Once: j.Schedule.Kind == "once" || j.Repeat.Times != nil && *j.Repeat.Times == 1, Next: j.Next, Last: j.Last, Failed: j.Status == "error" || j.Status == "failed"}
	if r.Schedule == "" {
		r.Schedule = j.Schedule.Display
	}
	if r.Paused {
		r.Next = nil
	}
	if r.Failed {
		r.Why = j.why()
	}
	return r
}

func (s *Server) routinesOf(ctx context.Context, a *cellv1.App) ([]routine, error) {
	var got struct {
		Jobs []cronJob `json:"jobs"`
	}
	if err := s.askTalk(ctx, a, http.MethodGet, "/api/jobs?include_disabled=true", nil, &got); errors.Is(err, errNoTalk) {
		return nil, olderDesk(a)
	} else if err != nil {
		return nil, err
	}
	out := []routine{}
	for _, j := range got.Jobs {
		// One that came its one time, or all of its times, is over.
		if j.State == "completed" {
			continue
		}
		if v := j.view(ctx); !v.Once || v.Next != nil || v.Paused && j.State == "paused" {
			out = append(out, v)
		}
	}
	return out, nil
}

func (s *Server) listRoutines(w http.ResponseWriter, r *http.Request, c *Caller) error {
	a, err := s.talkTo(r.Context(), c)
	if err != nil {
		return err
	}
	out, err := s.routinesOf(r.Context(), a)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// theRoutine is the assistant and the routine the request names.
func (s *Server) theRoutine(r *http.Request, c *Caller) (*cellv1.App, routine, error) {
	a, err := s.talkTo(r.Context(), c)
	if err != nil {
		return nil, routine{}, err
	}
	all, err := s.routinesOf(r.Context(), a)
	if err != nil {
		return nil, routine{}, err
	}
	if i := slices.IndexFunc(all, func(x routine) bool { return x.ID == r.PathValue("id") }); i >= 0 {
		return a, all[i], nil
	}
	return nil, routine{}, errorf(http.StatusNotFound, "It does not do this any more | It was taken out in the meantime. | Look at what it does by itself now (listRoutines)")
}

func (s *Server) updateRoutine(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		Paused *bool `json:"paused"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if req.Paused == nil {
		return errorf(http.StatusBadRequest, "It is not clear what to change | A routine can be paused or go on. | Say which of the two (updateRoutine)")
	}
	a, it, err := s.theRoutine(r, c)
	if err != nil {
		return err
	}
	if it.Paused != *req.Paused {
		how := map[bool]string{true: "/pause", false: "/resume"}[*req.Paused]
		if err := s.askTalk(r.Context(), a, http.MethodPost, "/api/jobs/"+url.PathEscape(it.ID)+how, map[string]any{}, nil); err != nil {
			return asleep(a, err)
		}
	}
	_, it, err = s.theRoutine(r, c)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, it)
	return nil
}

// byHand goes with a run its person started: they wait for it, so "nothing
// new" is an answer too, which it keeps to itself on its own schedule.
const byHand = "Your person started this just now and waits for the result, also when nothing is new, nothing is open or they heard it before. [SILENT] would leave them without an answer."

func (s *Server) runRoutine(w http.ResponseWriter, r *http.Request, c *Caller) error {
	a, it, err := s.theRoutine(r, c)
	if err != nil {
		return err
	}
	if err := s.askTalk(r.Context(), a, http.MethodPost, "/api/jobs/"+url.PathEscape(it.ID)+"/run", map[string]any{"prompt": byHand}, nil); err != nil {
		return asleep(a, err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) removeRoutine(w http.ResponseWriter, r *http.Request, c *Caller) error {
	a, it, err := s.theRoutine(r, c)
	if err != nil {
		return err
	}
	if err := s.askTalk(r.Context(), a, http.MethodDelete, "/api/jobs/"+url.PathEscape(it.ID), nil, nil); err != nil && !errors.Is(err, errNoTalk) {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// asleep is err where nothing is missing that anybody could name.
func asleep(a *cellv1.App, err error) error {
	if errors.Is(err, errNoTalk) {
		return talkAsleep(a, err)
	}
	return err
}

// ---- files ----

func (s *Server) listAssistantFiles(w http.ResponseWriter, r *http.Request, c *Caller) error {
	a, err := s.talkTo(r.Context(), c)
	if err != nil {
		return err
	}
	raw, status, err := s.deskCall(r.Context(), a, http.MethodGet, deskAt+"/files", nil, maxTalk)
	if err != nil {
		return err
	}
	if status == http.StatusNotFound {
		return olderDesk(a)
	}
	var got struct {
		Files []struct {
			Name string  `json:"name"`
			Size int64   `json:"size"`
			At   float64 `json:"at"`
		} `json:"files"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		return talkAsleep(a, err)
	}
	out := []assistantFile{}
	for _, f := range got.Files {
		out = append(out, assistantFile{Name: f.Name, Size: f.Size, At: unixTime(f.At)})
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func deskFile(name string) string { return deskAt + "/file?" + url.Values{"name": {name}}.Encode() }

func noDeskFile() error {
	return errorf(http.StatusNotFound, "This file is not there | It was deleted, or has another name. | Look at the files it has (listAssistantFiles)")
}

func (s *Server) addAssistantFile(w http.ResponseWriter, r *http.Request, c *Caller) error {
	a, err := s.talkTo(r.Context(), c)
	if err != nil {
		return err
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxDeskFile))
	switch {
	case errors.As(err, new(*http.MaxBytesError)):
		return errorf(http.StatusRequestEntityTooLarge, "This file is too large | %d MB is the most. | Send a smaller one, or a part of it.", maxDeskFile>>20)
	case err != nil:
		return errorf(http.StatusBadRequest, "The file did not arrive whole | The connection may have broken off. | Send it again. | raw: %v", err)
	case len(data) == 0:
		return errorf(http.StatusBadRequest, "This file is empty | There is nothing in it. | Pick another one.")
	}
	name := strings.TrimLeft(fileName(r.URL.Query().Get("name")), ".")
	for ext := path.Ext(name); len(name) > 180; {
		// Its disk counts bytes: a long name in another script has three each.
		stem := []rune(strings.TrimSuffix(name, ext))
		if len(stem) < 2 {
			name = "file"
			break
		}
		name = string(stem[:len(stem)-1]) + ext
	}
	if name == "" {
		name = "file"
	}
	raw, status, err := s.deskCall(r.Context(), a, http.MethodPost, deskFile(name), strings.NewReader(string(data)), maxTalk)
	switch {
	case err != nil:
		return err
	case status == http.StatusNotFound:
		return olderDesk(a)
	case status == http.StatusRequestEntityTooLarge:
		return errorf(http.StatusInsufficientStorage, "There is no room for this file | The files your assistant keeps take all their room. | Delete some you no longer need (deleteAssistantFile)")
	case status >= 300:
		return talkAsleep(a, fmt.Errorf("file: HTTP %d: %s", status, cut(string(raw), 300)))
	}
	var kept struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(raw, &kept); err != nil {
		return talkAsleep(a, err)
	}
	writeJSON(w, http.StatusCreated, assistantFile{Name: kept.Name, Size: int64(len(data)), At: s.now()})
	return nil
}

func (s *Server) getAssistantFile(w http.ResponseWriter, r *http.Request, c *Caller) error {
	a, err := s.talkTo(r.Context(), c)
	if err != nil {
		return err
	}
	name := r.PathValue("name")
	// It passes through as it comes: held here, a few of these at once would
	// take all the memory this API has.
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
	defer cancel()
	res, err := s.sendTalk(ctx, a, http.MethodGet, deskFile(name), nil)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	switch status := res.StatusCode; {
	case status == http.StatusNotFound || status == http.StatusBadRequest:
		return noDeskFile()
	case status == http.StatusRequestEntityTooLarge || res.ContentLength > maxDeskRead:
		return errorf(http.StatusRequestEntityTooLarge, "This file is too large to open here | It is larger than %d MB. | Ask your assistant to make it smaller or split it (startMyTalk)", maxDeskRead>>20)
	case status >= 300:
		return talkAsleep(a, fmt.Errorf("file: HTTP %d", status))
	}
	h := w.Header()
	// Always a download, never a page of this address: whoever wrote the file
	// may have put a script in it.
	h.Set("Content-Type", "application/octet-stream")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	h.Set("Cache-Control", "private, no-store")
	if res.ContentLength >= 0 {
		h.Set("Content-Length", strconv.FormatInt(res.ContentLength, 10))
	}
	if _, err := io.Copy(w, io.LimitReader(res.Body, maxDeskRead)); err != nil && r.Context().Err() == nil {
		// Its beginning is out: only a connection that breaks tells them
		// that this is not all of it.
		slog.Warn("a file of an assistant stopped on its way", "app", a.Name, "error", err)
		panic(http.ErrAbortHandler)
	}
	return nil
}

func (s *Server) deleteAssistantFile(w http.ResponseWriter, r *http.Request, c *Caller) error {
	a, err := s.talkTo(r.Context(), c)
	if err != nil {
		return err
	}
	raw, status, err := s.deskCall(r.Context(), a, http.MethodDelete, deskFile(r.PathValue("name")), nil, maxTalk)
	switch {
	case err != nil:
		return err
	case status == http.StatusNotFound:
		return noDeskFile()
	case status >= 300:
		return talkAsleep(a, fmt.Errorf("file: HTTP %d: %s", status, cut(string(raw), 300)))
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// ---- files in a conversation ----

// withFiles begins the line under what a person says that names the files
// they sent with it: its program knows only text.
const withFiles = "\n\n[Files with this message, in /opt/data/files: "

// saysWith is text as the assistant gets it, with the files named files.
func saysWith(text string, files []string) string {
	if len(files) == 0 {
		return text
	}
	raw, _ := json.Marshal(files)
	return strings.Join([]string{text, withFiles, string(raw), "]"}, "")
}

// saidWith parts what the person said from the files they sent with it.
func saidWith(text string) (string, []string) {
	i := strings.LastIndex("\n\n"+text, withFiles)
	if i < 0 {
		return text, nil
	}
	all := "\n\n" + text
	var files []string
	if json.Unmarshal([]byte(strings.TrimSuffix(all[i+len(withFiles):], "]")), &files) != nil {
		return text, nil
	}
	return strings.TrimSpace(all[:i]), files
}
