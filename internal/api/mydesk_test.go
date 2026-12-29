package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// deskProgram answers as the assistant's program and its cell-desk plugin do.
type deskProgram struct {
	sync.Mutex
	older, full bool
	notes       []map[string]string
	jobs        map[string]map[string]any
	files       map[string]string
	skills      []string
	ran         []string
	talk        talkProgram
}

func (p *deskProgram) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	at, desk := strings.CutPrefix(r.URL.Path, "/plugins/cell-desk")
	jobs, job := strings.CutPrefix(r.URL.Path, "/api/jobs")
	if !desk && !job {
		p.talk.ServeHTTP(w, r)
		return
	}
	p.Lock()
	defer p.Unlock()
	if r.Header.Get("Authorization") != "Bearer k1" {
		http.Error(w, "{}", http.StatusUnauthorized)
		return
	}
	if p.older {
		http.Error(w, "{}", http.StatusNotFound)
		return
	}
	out := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	name := r.URL.Query().Get("name")
	switch {
	case job && jobs == "":
		all := []any{}
		for _, id := range []string{"j1", "j2", "j3"} {
			if j := p.jobs[id]; j != nil {
				all = append(all, j)
			}
		}
		out(map[string]any{"jobs": all})
	case job:
		id, how, _ := strings.Cut(jobs[1:], "/")
		switch {
		case p.jobs[id] == nil:
			http.Error(w, "{}", http.StatusNotFound)
			return
		case r.Method == http.MethodDelete:
			delete(p.jobs, id)
		case how == "pause":
			p.jobs[id]["enabled"], p.jobs[id]["state"] = false, "paused"
		case how == "resume":
			p.jobs[id]["enabled"], p.jobs[id]["state"] = true, "scheduled"
		case how == "run":
			p.ran = append(p.ran, id)
		}
		out(map[string]any{"job": p.jobs[id]})
	case at == "/memory":
		if r.Method == http.MethodPost {
			var in map[string]string
			_ = json.NewDecoder(r.Body).Decode(&in)
			if p.full {
				w.WriteHeader(http.StatusConflict)
				out(map[string]string{"error": "would exceed the limit"})
				return
			}
			i := slices.IndexFunc(p.notes, func(n map[string]string) bool { return n["id"] == in["id"] })
			switch {
			case in["id"] == "":
				p.notes = append(p.notes, map[string]string{"id": fmt.Sprint("n", len(p.notes)+1), "about": in["about"], "text": in["text"]})
			case i < 0:
				http.Error(w, "{}", http.StatusNotFound)
				return
			case in["text"] == "":
				p.notes = slices.Delete(p.notes, i, i+1)
			default:
				p.notes[i]["text"] = in["text"]
			}
		}
		out(map[string]any{"notes": p.notes})
	case at == "/skills" && r.Method == http.MethodDelete:
		i := slices.Index(p.skills, name)
		if i < 0 {
			http.Error(w, "{}", http.StatusNotFound)
			return
		}
		p.skills = slices.Delete(p.skills, i, i+1)
		out(map[string]any{})
	case at == "/skills":
		all := []any{}
		for _, n := range p.skills {
			all = append(all, map[string]any{"name": n, "about": "Every Friday.", "text": "Do it.", "at": 1798452626.2})
		}
		out(map[string]any{"skills": all})
	case at == "/files":
		all := []any{}
		for n, b := range p.files {
			all = append(all, map[string]any{"name": n, "size": len(b), "at": 1798452626.2})
		}
		out(map[string]any{"files": all})
	case at == "/file" && r.Method == http.MethodPost:
		b := new(strings.Builder)
		_, _ = fmt.Fprint(b, readAll(r))
		p.files[name] = b.String()
		out(map[string]string{"name": name})
	case at == "/file" && p.files[name] == "":
		http.Error(w, "{}", http.StatusNotFound)
	case at == "/file" && r.Method == http.MethodDelete:
		delete(p.files, name)
		w.WriteHeader(http.StatusNoContent)
	case at == "/file":
		_, _ = fmt.Fprint(w, p.files[name])
	}
}

func readAll(r *http.Request) string {
	b := new(strings.Builder)
	buf := make([]byte, 4096)
	for {
		n, err := r.Body.Read(buf)
		b.Write(buf[:n])
		if err != nil {
			return b.String()
		}
	}
}

// A person sees and changes what their own assistant remembers, does by
// itself and has as files, and sends files with a message (E-1615).
func TestMyDesk(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t, cellConfigured(), &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Assistants}})
	brief := map[string]any{"id": "j1", "name": "Morning brief", "prompt": "Write it.", "enabled": true, "state": "scheduled", "next_run_at": "2026-12-29T07:00:00+01:00", "schedule": map[string]any{"kind": "cron", "expr": "0 7 * * 1-5"}, "repeat": map[string]any{"times": nil}}
	over := map[string]any{"id": "j2", "name": "Welcome", "enabled": false, "state": "completed", "schedule": map[string]any{"kind": "once", "display": "in 2m"}, "repeat": map[string]any{"times": 1}}
	thrice := map[string]any{"id": "j3", "name": "Welcome", "enabled": false, "state": "completed", "schedule": map[string]any{"kind": "interval", "display": "every 3m"}, "repeat": map[string]any{"times": 3}}
	p := &deskProgram{jobs: map[string]map[string]any{"j1": brief, "j2": over, "j3": thrice}, files: map[string]string{}, notes: []map[string]string{}, talk: talkProgram{status: "running"}}
	srv := httptest.NewServer(p)
	defer srv.Close()
	h.server.Apps = srv.URL
	raw, err := os.ReadFile("../../catalog/hermes/manifest.yaml")
	if err != nil {
		t.Fatal(err)
	}
	app := &cellv1.App{}
	if err := yaml.Unmarshal(raw, app); err != nil {
		t.Fatal(err)
	}
	app.Name, app.UID, app.Spec.Title, app.Spec.Owner, app.Spec.Assistant = "assistant-none", "u-mine", "Mika", "none-user", &cellv1.AssistantSettings{}
	if err := h.kube.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := h.kube.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "app-assistant-none", Name: cell.AssistantKeySecret}, Data: map[string][]byte{cell.AssistantKey: []byte("k1")}}); err != nil {
		t.Fatal(err)
	}
	const me = "/v0/me/assistant/"
	is := func(method, path string, body any, want int, holds string) {
		t.Helper()
		code, got := h.do(method, me+path, "none", body)
		said, _ := json.Marshal(got)
		if code != want || !strings.Contains(string(said), holds) {
			t.Errorf("%s %s: %d %s", method, path, code, said)
		}
	}

	// What it learned.
	p.skills = []string{"weekly-report"}
	is("GET", "skills", nil, 200, `[{"about":"Every Friday.","at":"2026-12-28T10:10:26Z","name":"weekly-report","text":"Do it."}]`)
	is("DELETE", "skills/other", nil, 404, "does not know this any more")
	is("DELETE", "skills/weekly-report", nil, 204, "")
	is("GET", "skills", nil, 200, "[]")

	// What it remembers.
	is("POST", "notes", map[string]any{"text": " Fridays are free. "}, 200, `"about":"person","id":"n1","text":"Fridays are free."`)
	is("PATCH", "notes/n1", map[string]any{"text": "Mondays are free."}, 200, "Mondays")
	is("PATCH", "notes/n7", map[string]any{"text": "x"}, 404, "not there any more")
	is("POST", "notes", map[string]any{"text": " "}, 400, "nothing in this note")
	is("POST", "notes", map[string]any{"text": strings.Repeat("ä", maxNote+1)}, 400, "too long")
	is("POST", "notes", map[string]any{"text": "x", "about": "weather"}, 400, "weather")
	is("DELETE", "notes/n1", nil, 200, "[]")
	p.full = true
	is("POST", "notes", map[string]any{"text": "x"}, 409, "no room")

	// What it does by itself: what came its one time is over.
	is("GET", "routines", nil, 200, `"schedule":"0 7 * * 1-5"`)
	if _, got := h.do("GET", me+"routines", "none", nil); strings.Contains(fmt.Sprint(got), "Welcome") {
		t.Errorf("a routine that is over: %v", got)
	}
	is("PATCH", "routines/j1", map[string]any{"paused": true}, 200, `"paused":true`)
	is("PATCH", "routines/j1", map[string]any{"paused": false}, 200, `"paused":false`)
	is("PATCH", "routines/j1", map[string]any{}, 400, "not clear")
	is("POST", "routines/j1/run", nil, 204, "")
	is("DELETE", "routines/j1", nil, 204, "")
	is("POST", "routines/j1/run", nil, 404, "not do this any more")
	if len(p.ran) != 1 {
		t.Errorf("ran %v", p.ran)
	}

	// Its files, and one that goes with a message.
	send := func(name, data string) (int, string) {
		t.Helper()
		req := httptest.NewRequest("POST", me+"files?name="+name, strings.NewReader(data))
		req.Header.Set("Authorization", "Bearer none")
		rec := httptest.NewRecorder()
		h.server.Handler().ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	if code, body := send("..%2F..%2F.env%2FOffer.pdf", "%PDF"); code != 201 || !strings.Contains(body, `"name":"Offer.pdf"`) {
		t.Errorf("sent: %d %s", code, body)
	}
	if code, _ := send("empty.txt", ""); code != 400 {
		t.Errorf("an empty file: %d", code)
	}
	if code, _ := send("big.bin", strings.Repeat("x", maxDeskFile+1)); code != 413 {
		t.Errorf("a large file: %d", code)
	}
	is("GET", "files", nil, 200, `"name":"Offer.pdf"`)
	req := httptest.NewRequest("GET", me+"files/Offer.pdf", nil)
	req.Header.Set("Authorization", "Bearer none")
	rec := httptest.NewRecorder()
	h.server.Handler().ServeHTTP(rec, req)
	if rec.Code != 200 || rec.Body.String() != "%PDF" || rec.Header().Get("Content-Type") != "application/octet-stream" || !strings.HasPrefix(rec.Header().Get("Content-Disposition"), "attachment") {
		t.Errorf("got: %d %q %v", rec.Code, rec.Body, rec.Header())
	}
	// A large one passes through in pieces: held whole, a few at once would
	// take all the memory this API has.
	p.files["film.mp4"] = strings.Repeat("x", 8<<20)
	req = httptest.NewRequest("GET", me+"files/film.mp4", nil)
	req.Header.Set("Authorization", "Bearer none")
	large := &pieces{ResponseRecorder: httptest.NewRecorder()}
	h.server.Handler().ServeHTTP(large, req)
	if large.Body.Len() != 8<<20 || large.most > 1<<20 {
		t.Errorf("a large file: %d bytes, %d of them at once", large.Body.Len(), large.most)
	}
	code, said := h.do("POST", me+"talks", "none", map[string]any{"text": "Sum it up.", "files": []string{"Offer.pdf"}})
	if all, _ := json.Marshal(said); code != 201 || strings.Contains(string(all), "/opt/data") || !strings.Contains(string(all), "Offer.pdf") {
		t.Errorf("said with a file: %d %s", code, all)
	}
	if got := p.talk.asked; len(got) != 1 || got[0] != "Sum it up."+withFiles+`["Offer.pdf"]]` {
		t.Errorf("the assistant got %q", got)
	}
	is("POST", "talks", map[string]any{"text": "", "files": slices.Repeat([]string{"a"}, maxTalkFiles+1)}, 400, "too many files")
	is("DELETE", "files/Offer.pdf", nil, 204, "")
	is("GET", "files/Offer.pdf", nil, 404, "not there")

	// Nobody else reads any of it, and an older program says what helps.
	for _, at := range []string{"notes", "routines", "files"} {
		if code, _ := h.do("GET", me+at, "admin", nil); code != 404 {
			t.Errorf("an admin without one reads %s: %d", at, code)
		}
	}
	p.older = true
	for _, at := range []string{"notes", "routines", "files"} {
		is("GET", at, nil, 409, "assistant-older")
	}
}

// pieces notes the largest piece an answer was written in.
type pieces struct {
	*httptest.ResponseRecorder
	most int
}

func (p *pieces) Write(b []byte) (int, error) {
	p.most = max(p.most, len(b))
	return p.ResponseRecorder.Write(b)
}

func TestSaidWith(t *testing.T) {
	for _, c := range []struct {
		text  string
		files []string
	}{{"Hello", nil}, {"Hello", []string{`a "b"].pdf`, "ü.txt"}}, {"", []string{"a.pdf"}}} {
		if text, files := saidWith(saysWith(c.text, c.files)); text != c.text || !slices.Equal(files, c.files) {
			t.Errorf("%q %q came back as %q %q", c.text, c.files, text, files)
		}
	}
	cut := saysWith("Check it", []string{"a long name.pdf"})
	if v := (talkSession{Preview: cut[:len(cut)-9]}).view(talkKeep{}, nil); v.Title != "Check it" {
		t.Errorf("a conversation is called %q", v.Title)
	}
}
