package api

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	appcatalog "github.com/eigen-hq/eigen-platform/catalog"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// The record of processing (E-1262): written from what runs, guessed by the
// kind of app where nobody said it, and put right by people.
func TestRecordOfProcessing(t *testing.T) {
	wiki, crm, mine := installed("wiki", "oidc"), installed("crm", "proxy"), installed("mine", "proxy")
	crm.Spec.Source.Image = &cellv1.ImageSource{Repository: "example/crm"}
	wiki.Spec.Title, crm.Spec.Title, mine.Spec.Owner = "Wiki", "Customers here", "ben"
	providers, _ := json.Marshal(cell.ModelsView{Configured: true, Providers: []cell.ProviderView{{Name: "anthropic", Provider: cell.ProviderAnthropic, Model: "claude-x"}}})
	config := func(name string, data map[string]string) *corev1.ConfigMap {
		return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: name}, Data: data}
	}
	h := newHarness(t, wiki, crm, mine, config(cell.ModelsStatus, map[string]string{cell.ModelsStatusKey: string(providers)}), config(cell.Processing, nil),
		config(cell.Company, map[string]string{"name": "Berg GmbH"}))
	h.server.Actions = &store.Memory{}
	h.server.Catalog = fstest.MapFS{"crm/manifest.yaml": {Data: []byte("apiVersion: cell.internal/v1alpha1\nkind: App\nmetadata:\n  name: crm\n  annotations:\n    cell.internal/category: Customers\n    cell.internal/description: Keeps who your customers are.\nspec:\n  title: CRM\n  version: \"1\"\n  source:\n    image: {repository: example/crm}\n")}}
	// A kind of app the catalog has needs a first word on what it holds.
	entries, err := appcatalog.Entries(appcatalog.FS)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if kind := e.Annotations[cellv1.AnnotationCategory]; keptByKind[kind].people == "" {
			t.Errorf("keptByKind does not say whose data an app of the kind %q holds (%s)", kind, e.Name)
		}
	}

	read := func(method, who string, body any, want int) processingView {
		t.Helper()
		code, got := h.do(method, "/v0/processing", who, body)
		if code != want {
			t.Fatalf("%s as %s: %d %v", method, who, code, got)
		}
		var v processingView
		raw, _ := json.Marshal(got)
		_ = json.Unmarshal(raw, &v)
		return v
	}
	activity := func(v processingView, key string) processingActivity {
		t.Helper()
		i := slices.IndexFunc(v.Activities, func(a processingActivity) bool { return a.Key == key })
		if i < 0 {
			t.Fatalf("no %s in %+v", key, v.Activities)
		}
		return v.Activities[i]
	}
	open := func(v processingView) string {
		var out []string
		for _, o := range v.Open {
			out = append(out, o.Kind+" "+o.Key)
		}
		return strings.Join(out, ", ")
	}

	read("GET", "none", nil, 403)
	v := read("GET", "auditor", nil, 200)
	if a := activity(v, "app/crm"); a.Says != "rule" || !strings.Contains(a.People, "Customers") || a.Purpose == "" {
		t.Errorf("by its kind: %+v", a)
	}
	if a := activity(v, "app/wiki"); a.Says != "nobody" || a.People != "" {
		t.Errorf("an app nobody knows: %+v", a)
	}
	if slices.ContainsFunc(v.Activities, func(a processingActivity) bool { return a.App == "mine" }) {
		t.Error("somebody's own app is in the company's record")
	}
	if a := activity(v, "agents"); !slices.Contains(a.To, "model/anthropic") {
		t.Errorf("who gets the conversations: %+v", a)
	}
	if got := open(v); got != "contact , app app/wiki, contract hosting, contract model/anthropic, officer " {
		t.Errorf("open: %s", got)
	}
	if i := slices.IndexFunc(v.Recipients, func(r processingRecipient) bool { return r.Key == "model/anthropic" }); i < 0 || !v.Recipients[i].Outside {
		t.Errorf("recipients: %+v", v.Recipients)
	}

	read("PATCH", "auditor", map[string]any{"contact": "x"}, 403)
	read("PATCH", "admin", map[string]any{}, 400)
	read("PATCH", "admin", map[string]any{"contracts": map[string]string{"model/other": "none"}}, 404)
	read("PATCH", "admin", map[string]any{"contracts": map[string]string{"hosting": "2030-01-01"}}, 400)
	read("PATCH", "admin", map[string]any{"officer": strings.Repeat("x", 501)}, 400)
	v = read("PATCH", "admin", map[string]any{"contact": "Berg GmbH, Hauptstr. 1", "officer": "none",
		"apps":      map[string]any{"wiki": map[string]string{"people": "Staff <b>only</b>"}},
		"contracts": map[string]string{"hosting": "none", "model/anthropic": "2026-03-01"}}, 200)
	if len(v.Open) != 0 {
		t.Errorf("still open: %s", open(v))
	}
	if a := activity(v, "app/wiki"); a.Says != "person" || a.By != "admin-user" || a.People != "Staff <b>only</b>" {
		t.Errorf("what a person said: %+v", a)
	}
	// Taken back, the question is there again; the rest stays.
	if v = read("PATCH", "admin", map[string]any{"apps": map[string]any{"wiki": map[string]string{}}}, 200); open(v) != "app app/wiki" {
		t.Errorf("taken back: %s", open(v))
	}

	page := func(lang string) string {
		t.Helper()
		req, _ := http.NewRequest("POST", h.srv.URL+"/v0/processing", nil)
		req.Header.Set("Authorization", "Bearer admin")
		req.Header.Set("Accept-Language", lang)
		resp, err := h.srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		data, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Content-Disposition"), "record-of-processing-") {
			t.Fatalf("page: %d %s", resp.StatusCode, data)
		}
		return string(data)
	}
	if got := page("de"); !strings.Contains(got, "Verzeichnis der Verarbeitungen") || !strings.Contains(got, "Berg GmbH, Hauptstr. 1") || !strings.Contains(got, "2026-03-01") {
		t.Errorf("the page in German: %s", got)
	} else if dir := os.Getenv("SHOW"); dir != "" {
		_ = os.WriteFile(dir+"/record.html", []byte(got), 0o600)
	}
}
