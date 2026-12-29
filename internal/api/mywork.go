package api

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/say"
)

// What a person's own assistant did by itself, what it is at and what waits
// for their yes, in one place (E-1652). The pieces live in the assistant, as
// its conversations do; the platform adds what runs, and passes on an answer
// as something the person says.

// A piece of work waits for a yes, is under way, or is done.
const (
	workWaits   = "waits"
	workRunning = "running"
	workDone    = "done"
)

type workLink struct {
	Title string `json:"title,omitempty"`
	URL   string `json:"url"`
}

type workStep struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments,omitempty"`
}

type myWork struct {
	ID    string    `json:"id"`
	State string    `json:"state"`
	Title string    `json:"title"`
	Text  string    `json:"text,omitempty"`
	Yes   string    `json:"yes,omitempty"`
	App   string    `json:"app,omitempty"`
	Link  *workLink `json:"link,omitempty"`
	// Talk is the conversation about it, once there is one.
	Talk string `json:"talk,omitempty"`
	// Asked: the person wanted it. Else it is the assistant's own idea.
	Asked bool      `json:"asked"`
	At    time.Time `json:"at"`
	// Again is when the assistant comes back to it by itself.
	Again *time.Time `json:"again,omitempty"`
	// Why says why it is not done, where they said yes before.
	Why string `json:"why,omitempty" said:"platform"`
	// Now is what it does this moment.
	Now *workStep `json:"now,omitempty"`
}

// deskWork is a piece as the assistant's program keeps it.
type deskWork struct {
	myWork
	At     float64 `json:"at"`
	Again  float64 `json:"again"`
	Answer string  `json:"answer"`
	// Why is what kept it from being done (E-1659): what an app asks and has
	// no yes to, or how it ended.
	Why struct {
		Asks string `json:"asks"`
		How  string `json:"how"`
	} `json:"why"`
}

func (d deskWork) view(ctx context.Context) myWork {
	w := d.myWork
	w.At = unixTime(d.At)
	if d.Again > 0 {
		at := unixTime(d.Again)
		w.Again = &at
	}
	if w.State != workWaits {
		w.Yes = ""
		return w
	}
	lang := languageOf(ctx)
	switch {
	case d.Why.Asks != "":
		w.Why = say.In(lang, "Not done yet. The app asks:") + " " + d.Why.Asks
	case d.Why.How == "failed":
		w.Why = say.In(lang, "That did not work. The conversation says why.")
	case d.Why.How == "unsure":
		w.Why = say.In(lang, "It is not certain that this was done. Have a look at the conversation.")
	}
	return w
}

// workCall asks the assistant's program about its work.
func (s *Server) workCall(ctx context.Context, a *cellv1.App, method, id string, body, out any) (int, error) {
	at := deskAt + "/work"
	if id != "" {
		at += "?id=" + url.QueryEscape(id)
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return 0, err
	}
	raw, status, err := s.deskCall(ctx, a, method, at, strings.NewReader(string(raw)), maxTalk)
	if err != nil {
		return 0, err
	}
	if out != nil && status < 300 {
		if err := json.Unmarshal(raw, out); err != nil {
			return status, talkAsleep(a, err)
		}
	}
	return status, nil
}

func (s *Server) getAssistantWork(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	a, err := s.talkTo(ctx, c)
	if err != nil {
		return err
	}
	var desk struct {
		Work []deskWork `json:"work"`
		Runs []struct {
			ID    string     `json:"id"`
			Title string     `json:"title"`
			At    *time.Time `json:"at"`
			Asked bool       `json:"asked"`
		} `json:"runs"`
	}
	if status, err := s.workCall(ctx, a, http.MethodGet, "", nil, &desk); err != nil {
		return err
	} else if status == http.StatusNotFound {
		return olderDesk(a)
	}
	out, named := []myWork{}, map[string]bool{}
	for _, d := range desk.Work {
		if d.State == workRunning && d.Talk != "" {
			// Its conversation says how far it is.
			k, _, err := s.followTalk(ctx, a, d.Talk)
			if err != nil {
				return err
			}
			// An answer given this moment has not reached it yet.
			if named[d.Talk] = true; len(k.Runs) == 0 && (!k.At.Before(unixTime(d.At)) || s.now().Sub(unixTime(d.At)) > 2*time.Minute) {
				how := map[string]string{"answer": "over"}
				if k.End == "failed" || k.End == "stopped" {
					how = map[string]string{"answer": "back", "why": k.End}
				}
				if _, err := s.workCall(ctx, a, http.MethodPost, d.ID, how, &d); err != nil {
					return err
				}
			}
		}
		out = append(out, d.view(ctx))
	}
	for _, run := range desk.Runs {
		at := s.now()
		if run.At != nil {
			at = run.At.UTC()
		}
		out = append(out, myWork{ID: run.ID, State: workRunning, Title: routineName(ctx, run.Title), Asked: run.Asked, At: at})
	}
	talks, err := s.myTalks(ctx, a)
	if err != nil {
		return err
	}
	for _, t := range talks {
		if t.State == workRunning && !named[t.ID] {
			out = append(out, myWork{ID: t.ID, State: workRunning, Title: t.Title, Talk: t.ID, Asked: true, At: t.At})
		}
	}
	for i := range out {
		if out[i].State == workRunning && out[i].Talk != "" {
			out[i].Now = s.lastStep(ctx, a, out[i].Talk)
		}
	}
	order := []string{workWaits, workRunning, workDone}
	slices.SortStableFunc(out, func(x, y myWork) int {
		return cmp.Or(cmp.Compare(slices.Index(order, x.State), slices.Index(order, y.State)), y.At.Compare(x.At))
	})
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
	return nil
}

// lastStep is what the assistant last began in a conversation; without one,
// or where its program does not say, there is nothing to show.
func (s *Server) lastStep(ctx context.Context, a *cellv1.App, talk string) *workStep {
	var said struct {
		Data []talkMessage `json:"data"`
	}
	if err := s.askTalk(ctx, a, http.MethodGet, "/api/sessions/"+url.PathEscape(talk)+"/messages", nil, &said); err != nil {
		return nil
	}
	for _, m := range slices.Backward(said.Data) {
		if m.Role == "user" {
			return nil
		}
		if n := len(m.Calls); n > 0 {
			f := m.Calls[n-1].Function
			return &workStep{Name: cellTool.ReplaceAllString(f.Name, ""), Arguments: f.Arguments}
		}
	}
	return nil
}

func noWork() error {
	return errorf(http.StatusNotFound, "This is not there any more | It was put away, or it is too old to be kept. | Look at what waits now (getAssistantWork)")
}

func (s *Server) answerAssistantWork(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	var in struct {
		Yes  *bool  `json:"yes"`
		Text string `json:"text"`
	}
	if err := readJSON(r, &in); err != nil {
		return err
	}
	in.Text = strings.TrimSpace(in.Text)
	if in.Yes == nil && in.Text == "" {
		return errorf(http.StatusBadRequest, "It is not clear what you want | An answer is a yes, a no, or how it should be instead. | Say one of them (answerAssistantWork)")
	}
	a, err := s.talkTo(ctx, c)
	if err != nil {
		return err
	}
	answer := "change"
	switch {
	case in.Yes != nil && *in.Yes:
		answer = "yes"
	case in.Yes != nil:
		answer = "no"
	}
	id := r.PathValue("id")
	if answer != "no" {
		// Nothing begins that its limit or a pause would stop.
		if err := s.maySay(ctx, c, a); err != nil {
			return err
		}
	}
	var d deskWork
	status, err := s.workCall(ctx, a, http.MethodPost, id, map[string]string{"answer": answer}, &d)
	switch {
	case err != nil:
		return err
	case status == http.StatusNotFound:
		return noWork()
	case status == http.StatusConflict:
		return &Error{Status: http.StatusConflict, Code: "already-answered", Msg: "You decided this already", Detail: "Your first answer counts, from this device or another one.",
			Next: []Step{{Text: "Look at how it stands.", Operation: "getAssistantWork"}}}
	case status >= 300:
		return talkAsleep(a, fmt.Errorf("work: HTTP %d", status))
	}
	if answer != "no" {
		words := []string{}
		if answer == "yes" {
			words = append(words, say.In(languageOf(ctx), "Yes, do it."))
		}
		if in.Text != "" {
			words = append(words, in.Text)
		}
		if err := s.sayTalk(ctx, c, a, d.Talk, talkSaid{Text: strings.Join(words, " ")}); err != nil {
			if _, back := s.workCall(context.WithoutCancel(ctx), a, http.MethodPost, id, map[string]string{"answer": "back", "why": "stopped"}, nil); back != nil {
				s.log().Warn("an answer did not reach an assistant, and its work seems under way", "app", a.Name, "error", back)
			}
			return err
		}
	}
	if d.State == "declined" {
		d.State = workDone
	}
	writeJSON(w, http.StatusOK, d.view(ctx))
	return nil
}

func (s *Server) removeAssistantWork(w http.ResponseWriter, r *http.Request, c *Caller) error {
	a, err := s.talkTo(r.Context(), c)
	if err != nil {
		return err
	}
	if status, err := s.workCall(r.Context(), a, http.MethodDelete, r.PathValue("id"), nil, nil); err != nil {
		return err
	} else if status == http.StatusNotFound {
		return noWork()
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
