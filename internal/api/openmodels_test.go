package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

func openHarness(t *testing.T, free int64, objs ...client.Object) *harness {
	t.Helper()
	b, err := json.Marshal([]cell.MachineRoom{{Name: "a", Memory: 64 << 30, Requested: 64<<30 - free, Open: true}})
	if err != nil {
		t.Fatal(err)
	}
	objs = append(objs, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: "cell-budget"}})
	return newHarness(t, append(objs, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: "cell-system", Name: cell.ModelsRoom}, Data: map[string]string{cell.ModelsRoomKey: string(b)}})...)
}

// An open model is picked by its name (E-1560): the list says what fits and
// recommends the best that does, its name alone runs it with all it needs, and
// named as the cell's provider it starts by itself.
func TestOpenModels(t *testing.T) {
	small := cell.OpenModelOf(cell.DefaultOpenModel)
	recommended := func(h *harness) (name string, copies any) {
		t.Helper()
		code, got := h.do("GET", "/v0/models/open", "agent", nil)
		if code != 200 || len(got.([]any)) != len(cell.OpenModels) {
			t.Fatalf("list: %d %v", code, got)
		}
		for _, m := range got.([]any) {
			if field(m, "recommended") == true {
				name += field(m, "name").(string)
				copies = field(m, "copies")
			}
		}
		return name, copies
	}
	if name, copies := recommended(openHarness(t, 60<<30)); name != cell.OpenModels[0].Name || copies == float64(0) {
		t.Errorf("a large machine: %s, %v", name, copies)
	}
	if name, copies := recommended(openHarness(t, 1<<30)); name != cell.OpenModels[len(cell.OpenModels)-1].Name || copies != float64(0) {
		t.Errorf("a full machine: %s, %v", name, copies)
	}
	h := openHarness(t, 60<<30)
	code, got := h.do("PUT", "/v0/models/cell/"+small.Name, "admin", map[string]any{})
	if code != 200 || field(got, "file") != small.File || field(got, "memory") != sizeOf(small.Memory).String() || field(got, "storage") == "" {
		t.Fatalf("by name alone: %d %v", code, got)
	}
	// A change of one thing keeps the others.
	if code, got = h.do("PUT", "/v0/models/cell/"+small.Name, "admin", map[string]any{"replicas": 2}); code != 200 || field(got, "file") != small.File || field(got, "replicas") != 2.0 {
		t.Errorf("more copies: %d %v", code, got)
	}
	if code, _ = h.do("PUT", "/v0/models/cell/nobody", "admin", map[string]any{}); code != 400 {
		t.Errorf("a name nobody knows: %d", code)
	}
	best := cell.OpenModels[0].Name
	if code, got = h.do("PUT", "/v0/models", "admin", map[string]any{"provider": "cell", "model": best}); code != 200 || field(got, "model") != "cell-"+best {
		t.Fatalf("for everything: %d %v", code, got)
	}
	if err := h.kube.Get(t.Context(), client.ObjectKey{Name: best}, &cellv1.Model{}); err != nil {
		t.Errorf("it does not start by itself: %v", err)
	}
	if code, _ = h.do("PUT", "/v0/models", "admin", map[string]any{"provider": "cell", "model": "cell-nobody"}); code != 400 {
		t.Errorf("a model nobody runs, for everything: %d", code)
	}
}

// Any other model runs by the link a person has: to the maker's page, whose
// files for processors lie in a page beside it, or to a file anywhere.
func TestModelByLink(t *testing.T) {
	hub := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/models/acme/Thinker-4B":
			_, _ = w.Write([]byte(`{"sha":"aaa","cardData":{"license":"mit"},"siblings":[{"rfilename":"model.safetensors","size":9}]}`))
		case "/api/models/unsloth/Thinker-4B-GGUF":
			_, _ = w.Write([]byte(`{"sha":"abc123","cardData":{"license":"mit"},"siblings":[
				{"rfilename":"mmproj-Q4_K_M.gguf","size":5},{"rfilename":"eagle3-Thinker-4B-Q4_K_M.gguf","size":6},{"rfilename":"Thinker-4B-Q8_0.gguf","size":8000000000},
				{"rfilename":"q4/Thinker-4B-Q4_K_M-00001-of-00002.gguf","size":3000000000},{"rfilename":"q4/Thinker-4B-Q4_K_M-00002-of-00002.gguf","size":1000000000}]}`))
		case "/api/models/acme/Only-Large":
			_, _ = w.Write([]byte(`{"sha":"aaa","siblings":[{"rfilename":"model.safetensors","size":9}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(hub.Close)
	files := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Header().Set("Content-Length", "2000000000") }))
	t.Cleanup(files.Close)
	h := openHarness(t, 60<<30)
	h.server.ModelHub, h.server.ModelHubClient = hub.URL, hub.Client()
	for link, want := range map[string]struct {
		code       int
		file, name string
		size       float64
	}{
		"/acme/Thinker-4B": {200, "/unsloth/Thinker-4B-GGUF/resolve/abc123/q4/Thinker-4B-Q4_K_M-00001-of-00002.gguf", "thinker-4b", 4e9},
		"/unsloth/Thinker-4B-GGUF/blob/main/Thinker-4B-Q8_0.gguf": {400, "", "", 0}, // no such revision there
		"/acme/Only-Large": {400, "", "", 0},
		"/acme/Gone":       {400, "", "", 0},
		"/models":          {400, "", "", 0},
	} {
		code, got := h.do("GET", "/v0/models/open?link="+hub.URL+link, "admin", nil)
		if code != want.code {
			t.Errorf("%s: %d %v", link, code, got)
			continue
		}
		if code != 200 {
			continue
		}
		if m := got.([]any)[0]; field(m, "file") != hub.URL+want.file || field(m, "name") != want.name || field(m, "size") != want.size || field(m, "recommended") != false {
			t.Errorf("%s: %v", link, m)
		}
	}
	// A file on any other server works by its own address.
	h.server.ModelHubClient = files.Client()
	if code, got := h.do("GET", "/v0/models/open?link="+files.URL+"/own.gguf", "admin", nil); code != 200 || field(got.([]any)[0], "file") != files.URL+"/own.gguf" || field(got.([]any)[0], "size") != 2e9 {
		t.Errorf("own file: %d %v", code, got)
	}
	h.server.ModelHubClient = hub.Client()
	// One of the list is that one, with the memory somebody measured.
	for _, page := range []string{"/google/gemma-4-e4b-it", "/google/gemma-4-E4B-it-qat-q4_0-gguf"} {
		if code, got := h.do("GET", "/v0/models/open?link="+hub.URL+page, "admin", nil); code != 200 || field(got.([]any)[0], "name") != "gemma-4-e4b" || field(got.([]any)[0], "memory") != "6Gi" {
			t.Errorf("%s, which the list has: %d %v", page, code, got)
		}
	}
	code, got := h.do("PUT", "/v0/models/cell/mine", "admin", map[string]any{"file": hub.URL + "/acme/Thinker-4B"})
	if code != 200 || !strings.HasSuffix(field(got, "file").(string), "abc123/q4/Thinker-4B-Q4_K_M-00001-of-00002.gguf") || field(got, "memory") != "6Gi" || field(got, "storage") != "5Gi" {
		t.Errorf("run by link: %d %v", code, got)
	}
}

// What a stopped model says becomes a sentence with a way on.
func TestWhyStopped(t *testing.T) {
	for raw, want := range map[string]string{
		"":          "",
		"OOMKilled": "ran out of memory at 6 GB",
		"error loading model architecture: unknown model architecture: 'x9'": "newer than what your cell can run",
		"common_download_file_single: HTTP 404":                              "file does not come",
		"write: No space left on device":                                     "disk is too small",
		"segfault":                                                           "stops right after it starts",
	} {
		if got := whyStopped(raw, "6 GB"); (want == "") != (got == "") || !strings.Contains(got, want) {
			t.Errorf("%q: %q", raw, got)
		}
	}
}
