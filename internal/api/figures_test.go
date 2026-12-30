package api

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	pngs "image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/feasts"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// playedStudio makes pictures and films without anybody's model.
type playedStudio struct {
	mu       sync.Mutex
	pictures []string
	seen     []StudioFile
	films    map[string]string // job to what happens in it
	no       error
	// refuses is a word in the wish of a film it never makes.
	refuses string
}

func (p *playedStudio) Picture(_ context.Context, prompt string, from ...StudioFile) (StudioFile, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.no != nil {
		return StudioFile{}, p.no
	}
	p.pictures, p.seen = append(p.pictures, prompt), append(p.seen, from...)
	return StudioFile{Data: []byte("still"), Type: "image/png", Cost: 0.04}, nil
}

func (p *playedStudio) Film(_ context.Context, prompt string, _ StudioFile, _ int) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.refuses != "" && strings.Contains(prompt, p.refuses) {
		return "", &StudioError{Why: StudioRefused}
	}
	job := fmt.Sprintf("job-%d", len(p.films))
	p.films[job] = prompt
	return job, nil
}

func (p *playedStudio) Look(_ context.Context, job string) (StudioFile, bool, error) {
	return StudioFile{Data: []byte("film of " + job), Type: "video/mp4", Cost: 0.2}, true, nil
}

func pngOf(w, h int, c color.Color) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range w * h {
		img.Set(i%w, i/w, c)
	}
	var b bytes.Buffer
	_ = pngs.Encode(&b, img)
	return b.Bytes()
}

func glb(doc string) []byte {
	for len(doc)%4 != 0 {
		doc += " "
	}
	b := []byte("glTF")
	for _, n := range []int{2, 20 + len(doc), len(doc), 0x4E4F534A} {
		b = binary.LittleEndian.AppendUint32(b, uint32(n))
	}
	return append(b, doc...)
}

// Whatever somebody has becomes how their assistant looks (E-1720): a picture
// or words come alive with the company's AI, a pet and a model are there at
// once, and nobody sees what is another's.
func TestAnOwnFigure(t *testing.T) {
	h := newHarness(t, &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "assistant-none-user"}, Spec: cellv1.AppSpec{Owner: "none-user", Assistant: &cellv1.AssistantSettings{}}})
	mem := &store.Memory{}
	h.server.Figures, h.server.Usage = mem, mem
	h.server.Now = func() time.Time { return time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC) }
	const at = "/v0/me/assistant/figures"
	send := func(token, query string, data []byte) (int, any) {
		t.Helper()
		req, _ := http.NewRequest("POST", h.srv.URL+at+query, bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/octet-stream")
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := h.srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		raw, _ := io.ReadAll(resp.Body)
		var out any
		_ = json.Unmarshal(raw, &out)
		return resp.StatusCode, out
	}
	cat := pngOf(80, 100, color.RGBA{200, 120, 40, 255})

	// Without an AI for it the page knows beforehand, and says where it is added.
	if code, body := h.do("GET", at, "none", nil); code != 200 || field(body, "missing") != true || field(body, "canMake") != false || field(body, "seasons") != true {
		t.Fatalf("without an AI: %d %v", code, body)
	}
	if code, body := send("none", "?name=cat.png", cat); code != 409 || !strings.Contains(fmt.Sprint(field(body, "next")), "admin") {
		t.Fatalf("make without an AI: %d %v", code, body)
	}

	st := &playedStudio{films: map[string]string{}, refuses: "paw or hand"}
	h.server.Studio = func(context.Context, string) (Studio, error) { return st, nil }
	code, body := send("none", "?name=Minka.png&about=our+old+cat", cat)
	if code != 201 || field(body, "state") != "making" || field(body, "name") != "Minka" {
		t.Fatalf("from a picture: %d %v", code, body)
	}
	id := field(body, "id").(string)
	rounds := func(n int) {
		t.Helper()
		for range n {
			fs, _ := mem.FiguresInMaking(t.Context())
			for _, f := range fs {
				if err := h.server.goOnMaking(t.Context(), f); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	mine := func() (any, any) {
		_, all := h.do("GET", at, "none", nil)
		return all, nth(field(all, "figures"), 0)
	}
	rounds(3)
	all, fig := mine()
	states := map[string]any{}
	for _, x := range field(fig, "scenes").([]any) {
		states[field(x, "name").(string)] = field(x, "state")
	}
	// The one it would not make is left out; the figure lives and is worn.
	if field(all, "own") != id || field(fig, "state") != "ready" || states["idle"] != "ready" || states["sleep"] != "ready" || states["ask"] != "failed" {
		t.Fatalf("made: %v", all)
	}
	if len(st.pictures) != 3 || len(st.seen) != 3 || !bytes.HasPrefix(st.seen[0].Data, []byte{0xff, 0xd8}) || !strings.Contains(st.pictures[0], "our old cat") {
		t.Errorf("asked for %d pictures with %d before them", len(st.pictures), len(st.seen))
	}

	// Its person has it do more, and takes that away again; not what it needs.
	if code, body := h.do("POST", at+"/"+id+"/scenes", "none", map[string]any{"wish": "it plays with wool"}); code != 200 {
		t.Fatalf("a wish: %d %v", code, body)
	}
	rounds(2)
	_, fig = mine()
	wish := nth(field(fig, "scenes"), 5)
	if field(wish, "state") != "ready" {
		t.Fatalf("the wish: %v", wish)
	}
	if code, _ := h.do("DELETE", at+"/"+id+"/scenes/idle", "none", nil); code != 404 {
		t.Errorf("take away how it rests: %d", code)
	}
	if code, _ := h.do("DELETE", at+"/"+id+"/scenes/"+field(wish, "name").(string), "none", nil); code != 200 {
		t.Errorf("take the wish away: %d", code)
	}

	// At Christmas it does something of its own, once.
	h.server.Now = func() time.Time { return time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC) }
	mine()
	rounds(2)
	_, fig = mine()
	if x := nth(field(fig, "scenes"), 5); field(x, "season") != "christmas" || field(x, "now") != true || field(x, "state") != "ready" {
		t.Errorf("at Christmas: %v", x)
	}
	h.do("DELETE", at+"/"+id+"/scenes/season-christmas", "none", nil)
	if _, fig = mine(); len(field(fig, "scenes").([]any)) != 5 {
		t.Errorf("it came back: %v", fig)
	}

	// Which feasts it joins in is theirs to say; two at a time are two.
	if code, _ := h.do("PATCH", at, "none", map[string]any{"feasts": map[string]bool{"birthday-of-nobody": true}}); code != 400 {
		t.Errorf("a feast nobody knows: %d", code)
	}
	h.server.Now = func() time.Time { return time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC) }
	h.do("PATCH", at, "none", map[string]any{"feasts": map[string]bool{"christmas": true, "hanukkah": true}})
	rounds(2)
	_, fig = mine()
	if got := field(fig, "scenes").([]any); len(got) != 7 || field(got[5], "now") != true || field(got[6], "now") != true {
		t.Errorf("Christmas and Hanukkah: %v", got)
	}
	_, all = h.do("PATCH", at, "none", map[string]any{"feasts": map[string]bool{"christmas": false}})
	for _, x := range field(nth(field(all, "figures"), 0), "scenes").([]any) {
		if field(x, "season") == "christmas" && field(x, "now") != false {
			t.Errorf("switched off and still there: %v", x)
		}
	}

	// Nobody else reads, changes or deletes it.
	for _, c := range [][2]string{{"GET", "/files/idle"}, {"POST", "/retry"}, {"DELETE", ""}} {
		if code, _ := h.do(c[0], at+"/"+id+c[1], "viewer", nil); code != 404 && code != 409 {
			t.Errorf("%s %s of another: %d", c[0], c[1], code)
		}
	}
	if code, _ := h.do("PATCH", at, "viewer", map[string]any{"own": id}); code != 404 {
		t.Errorf("wear another's: %d", code)
	}

	// An empty account is said, and trying again goes on.
	st.no = &StudioError{Why: StudioNoCredit}
	_, body = send("none", "?about=a+small+dragon", nil)
	dragon := field(body, "id").(string)
	rounds(1)
	if _, fig = mine(); field(fig, "state") != "failed" || !strings.Contains(fmt.Sprint(field(fig, "why")), "credit") {
		t.Errorf("without credit: %v", fig)
	}
	st.no = nil
	h.do("POST", at+"/"+dragon+"/retry", "none", nil)
	rounds(3)
	if all, fig = mine(); field(fig, "state") != "ready" || field(all, "own") != dragon {
		t.Errorf("tried again: %v", fig)
	}

	// What is finished is worn at once.
	sheet := pngOf(petWide, petHigh, color.RGBA{1, 2, 3, 255})
	var z bytes.Buffer
	zw := zip.NewWriter(&z)
	for name, data := range map[string][]byte{"boba/pet.json": []byte(`{"displayName":"Boba","spritesheetPath":"s.png"}`), "boba/s.png": sheet} {
		w, _ := zw.Create(name)
		_, _ = w.Write(data)
	}
	_ = zw.Close()
	if code, body := send("none", "?name=pet.zip", z.Bytes()); code != 201 || field(body, "kind") != "pet" || field(body, "name") != "Boba" {
		t.Errorf("a pet: %d %v", code, body)
	}
	if code, body := send("none", "?name=fox.glb", glb(`{"asset":{"version":"2.0"},"meshes":[{"primitives":[]}],"animations":[{"name":"Walk"}],"extensionsUsed":["VRMC_vrm"],"extensions":{"VRMC_vrm":{}}}`)); code != 201 || field(body, "kind") != "model" || field(body, "vrm") != true || fmt.Sprint(field(body, "moves")) != "[Walk]" {
		t.Errorf("a model: %d %v", code, body)
	}
	for name, data := range map[string][]byte{
		"outside.glb": glb(`{"asset":{"version":"2.0"},"meshes":[{"primitives":[]}],"buffers":[{"uri":"https://example.test/x.bin","byteLength":1}]}`),
		"cut.glb":     glb(`{}`)[:18], "bad.zip": []byte("PK\x03\x04nothing"), "a.txt": []byte("hello"), "none.png": nil,
	} {
		if code, _ := send("none", "?name="+name, data); code != 400 && code != 415 {
			t.Errorf("%s: %d", name, code)
		}
	}

	// It goes with the person's data.
	figs, err := h.server.personFigures(t.Context(), "uid-none-user")
	if err != nil || len(figs) != 4 {
		t.Errorf("their data: %v %v", figs, err)
	}
	if code, _ := h.do("DELETE", at+"/"+id, "none", nil); code != 204 {
		t.Errorf("delete: %d", code)
	}
}

// A phone's picture stands upright and says no more where it was taken.
func TestAPictureForTheModel(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 100, 60))
	for i := range 6000 {
		img.Set(i%100, i/100, color.RGBA{30, 200, 40, 255})
	}
	var b bytes.Buffer
	_ = jpeg.Encode(&b, img, nil)
	exif := "Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00\x00\x00\x00\x00"
	app0 := "\xff\xe0\x00\x04ab"
	data := []byte("\xff\xd8" + app0 + "\xff\xe1\x00" + string(rune(len(exif)+2)) + exif)
	data = append(data, b.Bytes()[2:]...)
	out, back, err := forModel(data)
	if err != nil || back != backMagenta || bytes.Contains(out, []byte("Exif")) {
		t.Fatalf("%v %s", err, back)
	}
	if c, _, _ := image.DecodeConfig(bytes.NewReader(out)); c.Width != 60 || c.Height != 100 {
		t.Errorf("%d by %d", c.Width, c.Height)
	}
}

// A large picture is unpacked alone and without a second copy as large as
// itself: two photos at once ended the API.
func TestALargePictureForTheModel(t *testing.T) {
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, 5000, 4800)), nil); err != nil {
		t.Fatal(err)
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	if _, _, err := forModel(b.Bytes()); err != nil {
		t.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	if mb := (after.TotalAlloc - before.TotalAlloc) >> 20; mb > 200 {
		t.Errorf("it took %d MB", mb)
	}
	if err := oneDecodes(t.Context()); err != nil {
		t.Fatal(err)
	}
	defer func() { <-decodes }()
	gone, leave := context.WithCancel(t.Context())
	leave()
	h, _, db := mediaHarness(t)
	h.server.Figures = db
	giveAssistant(t, h, "")
	r := httptest.NewRequestWithContext(gone, "POST", "/v0/me/assistant/figures?name=cat.jpg", bytes.NewReader(b.Bytes()))
	err := h.server.addMyFigure(httptest.NewRecorder(), r, &Caller{ID: "x", Username: "none-user"})
	if e, ok := errors.AsType[*Error](err); !ok || e.Code != "media-busy" {
		t.Errorf("a second one at the same time: %v", err)
	}
}

// Every feast has something a figure does, and nothing is left over.
func TestFeastsHappen(t *testing.T) {
	for _, f := range feasts.All {
		if feastHappens[f.Name] == "" {
			t.Errorf("nothing happens at %s", f.Name)
		}
	}
	if len(feastHappens) != len(feasts.All) {
		t.Errorf("%d happen, %d are known", len(feastHappens), len(feasts.All))
	}
}
