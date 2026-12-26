package api

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/controller"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// topics is what the stand-in model understands: the words of one line
// mean the same to it. What its real vectors do is proven in the store.
var topics = [][]string{
	{"sick leave", "Krankheit", "unwell"},
	{"complaint", "parcel", "Beschwerde"},
	{"heating", "Heizung"},
}

// fakeModel answers as the model gateway does, with a vector per topic.
// The known pairs are a little apart, so what is near has a width.
type fakeModel struct {
	*httptest.Server
	broken bool
	asked  []string // models and keys
}

func newFakeModel(t *testing.T) *fakeModel {
	f := &fakeModel{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model string   `json:"model"`
			Input []string `json:"input"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || r.URL.Path != "/v1/embeddings" || f.broken || strings.HasSuffix(req.Model, "/unknown") {
			http.Error(w, "no such model", http.StatusNotFound)
			return
		}
		f.asked = append(f.asked, req.Model+" "+r.Header.Get("Authorization"))
		type one struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		}
		var data []one
		for i, text := range req.Input {
			v := make([]float32, 128)
			h := fnv.New32()
			_, _ = h.Write([]byte(text))
			at := 64 + int(h.Sum32()%64) // a topic of its own
			for k, p := range pairs {
				if slices.Contains(p[:], text) && !strings.Contains(req.Model, "english") {
					v[at], at = 0.3, k
				}
			}
			for k, words := range topics {
				if slices.ContainsFunc(words, func(w string) bool { return strings.Contains(text, w) }) {
					at = len(pairs) + k
				}
			}
			v[at] = 1
			if strings.Contains(text, "in passing") {
				v[63] = 1 // near, but clearly farther
			}
			data = append(data, one{i, v})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
	t.Cleanup(f.Close)
	return f
}

// newMeaningHarness is a cell with a machine that has free bytes of memory
// left and two providers, one of which can make vectors.
func newMeaningHarness(t *testing.T, free int64) (*linkHarness, *fakeModel) {
	t.Helper()
	told := func(name, key string, v any) *corev1.ConfigMap {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: name}, Data: map[string]string{key: string(raw)}}
	}
	l := newLinkHarness(t,
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.KnowledgeSearch}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Budget}},
		told(cell.ModelsStatus, cell.ModelsStatusKey, cell.ModelsView{Providers: []cell.ProviderView{
			{Name: "mistral", Provider: cell.ProviderOpenAI, BaseURL: "https://api.mistral.example/v1"}, {Name: "claude", Provider: cell.ProviderAnthropic}}}),
		told(cell.ModelsOffered, "mistral", cell.Offered{From: "openai https://api.mistral.example/v1", Models: []cell.OfferedModel{
			{Name: "large", Kind: cell.ModelChats, Input: new(2.0), Output: new(6.0)},
			{Name: "embed-big", Kind: cell.ModelEmbeds, Input: new(0.2), Output: new(0.0)},
			{Name: "embed", Kind: cell.ModelEmbeds, Input: new(0.02), Output: new(0.0)},
			{Name: "embed-english", Kind: cell.ModelEmbeds, Input: new(0.01), Output: new(0.0)},
			{Name: "embed-gift", Kind: cell.ModelEmbeds, Input: new(0.0), Output: new(0.0)},
			{Name: "embed:batch", Kind: cell.ModelEmbeds, Input: new(0.005), Output: new(0.0)}}}),
		told(cell.ModelsRoom, cell.ModelsRoomKey, []cell.MachineRoom{{Name: "node-1", Memory: 8 << 30, Requested: 8<<30 - free, Open: true}}))
	f := newFakeModel(t)
	l.server.Models, l.server.ModelKey = f.URL, "platform-key"
	return l, f
}

// by chooses how the search finds things, as an admin does.
func (l *linkHarness) by(by string) any {
	l.t.Helper()
	code, out := l.do("PUT", "/v0/knowledge-search", "admin", map[string]any{"by": by})
	if code != 200 {
		l.t.Fatalf("search by %s: %d %v", by, code, out)
	}
	return out
}

// read has the platform read everything that is new.
func (l *linkHarness) read() {
	l.t.Helper()
	for {
		more, err := l.server.readKnowledge(context.Background())
		if err != nil {
			l.t.Fatal(err)
		}
		if !more {
			return
		}
	}
}

// find is what a search of token finds: titles, the similar ones with a ~.
func (l *linkHarness) find(token, q string) string {
	l.t.Helper()
	code, out := l.do("GET", "/v0/context?q="+url.QueryEscape(q), token, nil)
	if code != 200 {
		l.t.Fatalf("search %q: %d %v", q, code, out)
	}
	var got []string
	for _, e := range out.([]any) {
		title := field(e, "title").(string)
		if field(e, "similar") == true {
			title = "~" + title
		}
		got = append(got, title)
	}
	return strings.Join(got, ",")
}

// similar is what may belong to the entry title, for token.
func (l *linkHarness) similar(token, title string) string {
	l.t.Helper()
	code, out := l.do("GET", "/v0/context/"+l.ids[title]+"/similar", token, nil)
	if code != 200 {
		return fmt.Sprint(code)
	}
	var got []string
	for _, e := range out.([]any) {
		got = append(got, field(e, "title").(string))
	}
	slices.Sort(got)
	return strings.Join(got, ",")
}

// Past the first three, only what is about as near is shown, and what a
// reader may not read does not count among them (E-489).
func TestSearchKeepsTheNearest(t *testing.T) {
	l, _ := newMeaningHarness(t, 0)
	l.share("admin", "Minutes", "Someone named the Heizung in passing.", "*")
	for _, title := range []string{"Boiler", "Radiators"} {
		l.share("admin", title, "The Heizung is checked in May.", "*")
	}
	l.share("admin", "Offer", "A new Heizung.")
	l.by("mistral/embed")
	l.read()
	for token, want := range map[string]string{"viewer": "~Radiators,~Boiler,~Minutes", "admin": "~Offer,~Radiators,~Boiler"} {
		if got := l.find(token, "heating"); got != want {
			t.Errorf("%s finds %s, want %s", token, got, want)
		}
	}
}

// The search finds what means the same in other words, after what holds
// the words, and names only what the reader may read; so does what may
// belong to an entry, until a person connects the two (E-482, E-484).
func TestSearchByMeaning(t *testing.T) {
	l, f := newMeaningHarness(t, 0)
	l.share("admin", "Absence", "Bei Krankheit bis neun Uhr melden.", "*")
	l.share("admin", "Form", "Feeling unwell? Fill in this form.", "*")
	l.share("admin", "Payroll note", "The unwell of the board.")
	l.share("admin", "Boiler", "The Heizung is checked in May.", "*")
	l.put("crm", map[string]any{"id": "INV-2041", "kind": "document", "title": "Invoice INV-2041", "body": "A complaint.", "author": "admin-user", "readers": []string{"group:sales"}},
		map[string]any{"id": "INV-2042", "kind": "document", "title": "Invoice INV-2042", "body": "A complaint.", "author": "admin-user", "readers": []string{"*"}})
	books := []map[string]any{}
	for i := range 6 {
		id := fmt.Sprint(i)
		l.may["viewer-user"] = []string{"5"}
		books = append(books, map[string]any{"id": id, "kind": "ticket", "title": "Ticket " + id, "body": "The parcel came open.", "author": "admin-user", "readers": []string{"*"}, "check": true})
	}
	l.put("books", books...)

	// Nobody chose a model and the machine is full: words, as ever.
	l.read()
	if got := l.find("viewer", "sick leave"); got != "" || len(f.asked) != 0 {
		t.Errorf("without a model: %q, asked %v", got, f.asked)
	}
	if got := l.similar("admin", "Absence"); got != "" {
		t.Errorf("without a model, may belong to Absence: %s", got)
	}

	l.by("mistral/embed")
	l.read()
	if f.asked[0] != "mistral/embed Bearer platform-key" {
		t.Errorf("asked as %s", f.asked[0])
	}
	if code, out := l.do("GET", "/v0/knowledge-search", "admin", nil); code != 200 || field(out, "state") != "on" || field(out, "read") != 100.0 || field(out, "with") != "mistral/embed" {
		t.Errorf("the setting: %d %v", code, out)
	}
	for _, c := range []struct{ token, q, want string }{
		{"viewer", "sick leave", "~Form,~Absence"},
		{"viewer", "Heizung", "Boiler"},
		{"viewer", "heating", "~Boiler"},
		// An exact number is first and means itself alone; what is for
		// others does not show, not even as missing.
		{"viewer", "INV-2042", "Invoice INV-2042"},
		{"viewer", "INV-2041", ""},
		{"viewer", "complaint INV-2042", "Invoice INV-2042,~Ticket 5"},
		// The app's own check holds here too (E-241).
		{"viewer", "Beschwerde", "~Ticket 5,~Invoice INV-2042"},
		{"none", "Beschwerde", "~Invoice INV-2042"},
		{"viewer", "something else entirely", ""},
		// Who says which words gets those alone.
		{"viewer", "heating -boiler", ""},
		{"viewer", "\"sick leave\"", ""},
	} {
		if got := l.find(c.token, c.q); got != c.want {
			t.Errorf("%s searches %q: %s, want %s", c.token, c.q, got, c.want)
		}
	}
	// The agent reads for admin-user: the note is theirs, and marks its task.
	if got := l.find("agent", "sick leave"); got != "~Payroll note,~Form,~Absence" {
		t.Errorf("the agent finds %s", got)
	}
	var task cellv1.Task
	if err := l.kube.Get(context.Background(), client.ObjectKey{Name: agentWork}, &task); err != nil || !task.Status.Private {
		t.Errorf("the agent's task is not private: %v", err)
	}

	for _, c := range []struct{ token, title, want string }{
		{"admin", "Absence", "Form,Payroll note"},
		{"viewer", "Absence", "Form"},
		{"viewer", "Payroll note", "404"},
		{"viewer", "Boiler", ""},
		{"viewer", "Invoice INV-2042", "Ticket 5"},
		{"none", "Invoice INV-2042", ""},
	} {
		if got := l.similar(c.token, c.title); got != c.want {
			t.Errorf("%s: may belong to %s: %s, want %s", c.token, c.title, got, c.want)
		}
	}
	if got := l.links("admin", "Absence"); got != "" {
		t.Errorf("linked by itself: %s", got)
	}
	for method, with := range map[string]string{"PUT": "Form", "DELETE": "Payroll note"} {
		if code, out := l.do(method, "/v0/context/"+l.ids["Absence"]+"/links/"+l.ids[with], "admin", nil); code != 204 {
			t.Fatalf("%s: %d %v", method, code, out)
		}
	}
	if got := l.similar("admin", "Absence"); got != "" {
		t.Errorf("still offered once a person said so: %s", got)
	}

	// A changed entry is read anew; a model that fails leaves the words.
	_, out := l.do("GET", "/v0/context/"+l.ids["Boiler"], "admin", nil)
	if code, out := l.do("PUT", "/v0/context/"+l.ids["Boiler"], "admin", map[string]any{"title": "Boiler", "body": "About the Beschwerde.", "readers": []string{"*"}, "updatedAt": field(out, "updatedAt")}); code != 200 {
		t.Fatalf("update: %d %v", code, out)
	}
	if got := l.find("none", "heating"); got != "" {
		t.Errorf("found by what it no longer says: %s", got)
	}
	l.read()
	if got := l.find("none", "parcel"); got != "~Invoice INV-2042,~Boiler" {
		t.Errorf("a changed entry: %s", got)
	}
	f.broken = true
	if got := l.find("viewer", "Krankheit"); got != "Absence" {
		t.Errorf("with a broken model: %s", got)
	}
}

// Without a choice the cell runs its own model once people shared something
// and a machine has plenty of room; an admin's choice wins, and what the
// cell runs for the search goes with it (E-483).
func TestKnowledgeSearchSetting(t *testing.T) {
	ctx := context.Background()
	runs := func(l *linkHarness) *cellv1.Model {
		l.t.Helper()
		m, err := l.server.searchModel(ctx)
		if err != nil {
			l.t.Fatal(err)
		}
		return m
	}
	small, _ := newMeaningHarness(t, 500<<20)
	small.share("admin", "Absence", "Krankheit.", "*")
	small.read()
	if m := runs(small); m != nil {
		t.Errorf("started on a machine with 500 MiB free: %+v", m.Spec)
	}

	l, f := newMeaningHarness(t, 4<<30)
	l.read()
	if m := runs(l); m != nil {
		t.Errorf("started with nothing to find: %+v", m.Spec)
	}
	l.share("admin", "Absence", "Krankheit.", "*")
	l.read()
	m := runs(l)
	if m == nil || !m.Spec.Embeddings || m.Spec.File != cell.SearchModelFile {
		t.Fatalf("not started by itself: %+v", m)
	}
	state := func() string {
		t.Helper()
		code, out := l.do("GET", "/v0/knowledge-search", "admin", nil)
		if code != 200 {
			t.Fatalf("the setting: %d %v", code, out)
		}
		return fmt.Sprint(field(out, "by"), "|", field(out, "with"), "|", field(out, "state"))
	}
	if got := state(); got != "|cell|starting" {
		t.Errorf("while it starts: %s", got)
	}
	// Its model is changed here and nowhere else.
	if code, _ := l.do("DELETE", "/v0/models/cell/"+cell.SearchModel, "admin", nil); code != 409 {
		t.Errorf("the search's model is removed under Models: %d", code)
	}
	if code, _ := l.do("PUT", "/v0/models/cell/"+cell.SearchModel, "admin", map[string]any{"file": cell.SearchModelFile, "memory": "1Gi"}); code != 409 {
		t.Errorf("the search's model is changed under Models: %d", code)
	}
	m.Status.Ready = 1
	if err := l.kube.Update(ctx, m); err != nil {
		t.Fatal(err)
	}
	l.read()
	if got := state(); got != "|cell|on" {
		t.Errorf("once it runs: %s", got)
	}
	if got := l.find("viewer", "sick leave"); got != "~Absence" {
		t.Errorf("with the cell's model: %s", got)
	}

	// While its model is away the search finds words and says so.
	for ready, want := range []string{"|cell|starting", "|cell|on"} {
		m = runs(l)
		m.Status.Ready = int32(ready)
		if err := l.kube.Update(ctx, m); err != nil {
			t.Fatal(err)
		}
		l.read()
		if got := state(); got != want {
			t.Errorf("with %d copies: %s", ready, got)
		}
	}

	for _, by := range []string{"", "on", "claude/embed", "openai/embed", "mistral/", "mistral/unknown"} {
		if code, out := l.do("PUT", "/v0/knowledge-search", "admin", map[string]any{"by": by}); code != 400 {
			t.Errorf("by %q: %d %v", by, code, out)
		}
	}
	for _, token := range []string{"viewer", "agent", "auditor"} {
		if code, _ := l.do("GET", "/v0/knowledge-search", token, nil); code != 403 {
			t.Errorf("%s reads the setting: %d", token, code)
		}
		if code, _ := l.do("PUT", "/v0/knowledge-search", token, map[string]any{"by": "off"}); code != 403 {
			t.Errorf("%s changes it: %d", token, code)
		}
	}

	// A provider's model reads all anew, and the cell's own one goes.
	l.by("mistral/embed")
	l.read()
	if m := runs(l); m != nil {
		t.Error("the cell's model still runs")
	}
	if got := state(); got != "mistral/embed|mistral/embed|on" || !strings.HasPrefix(f.asked[len(f.asked)-1], "mistral/embed ") {
		t.Errorf("with the provider: %s, asked %s", got, f.asked[len(f.asked)-1])
	}
	l.by("off")
	l.read()
	if got := state(); got != "off|off|off" {
		t.Errorf("off: %s", got)
	}
	if got := l.find("viewer", "sick leave"); got != "" {
		t.Errorf("words alone find %s", got)
	}
}

// Without room in the cell an admin is asked once, and a provider's small
// model does it: the cheapest that knows both languages, with its price and
// within its budget (E-483).
func TestKnowledgeSearchAtAProvider(t *testing.T) {
	ctx := context.Background()
	l, f := newMeaningHarness(t, 100<<20)
	setting := func() any {
		t.Helper()
		code, out := l.do("GET", "/v0/knowledge-search", "admin", nil)
		if code != 200 {
			t.Fatalf("the setting: %d %v", code, out)
		}
		return out
	}
	if out := setting(); field(out, "decide") != false {
		t.Errorf("asked with nothing to find: %v", out)
	}
	l.share("admin", "Absence", strings.Repeat("Krankheit. ", 300), "*")
	l.read()
	out := setting()
	if field(out, "decide") != true || field(out, "state") != "off" || len(f.asked) != 0 {
		t.Errorf("without room: %v, asked %v", out, f.asked)
	}
	providers := field(out, "providers").([]any)
	if m, c := providers[0], providers[1]; field(m, "has") != "yes" || fmt.Sprint(field(m, "models")) != "[embed-english embed embed-big]" || field(m, "price") != 0.01 || field(m, "cost").(float64) < 0.00001 ||
		field(c, "has") != "no" || field(c, "host") != "api.anthropic.com" {
		t.Errorf("the providers: %v", providers)
	}

	l.by("mistral")
	out = setting()
	if field(out, "by") != "mistral/embed" || field(out, "decide") != false {
		t.Errorf("a provider alone: %v", out)
	}
	if code, b := l.do("GET", "/v0/models/budget", "admin", nil); code != 200 || fmt.Sprint(field(b, "prices")) != "map[embed:map[input:0.02 output:0]]" {
		t.Errorf("its price: %d %v", code, b)
	}
	l.read()
	if got := l.find("viewer", "sick leave"); got != "~Absence" {
		t.Errorf("with the provider: %s", got)
	}
	if code, _ := l.do("PUT", "/v0/knowledge-search", "admin", map[string]any{"by": "claude"}); code != 400 {
		t.Errorf("a provider without vectors: %d", code)
	}

	// Its budget holds: the gateway counted 2 million tokens, 4 cents. The
	// provider names the model without its maker.
	l.server.Usage = &store.Memory{}
	if err := l.server.Usage.RecordGatewayUsage(ctx, []store.GatewayUsage{{Account: cell.PlatformAccount, Model: "maker/Embed", Tokens: store.Tokens{Input: 2e6}}}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		budget float64
		want   string
	}{{0.04, ""}, {0.05, "~Absence"}} {
		code, b := l.do("PUT", "/v0/models/budget", "admin", map[string]any{"currency": "USD", "knowledge": c.budget, "prices": map[string]any{"embed": map[string]any{"input": 0.02, "output": 0}}})
		if code != 200 || field(b, "spent", "knowledge") != 0.04 || field(b, "spent", "knowledgeNearly") != true {
			t.Fatalf("budget %v: %d %v", c.budget, code, b)
		}
		if got := l.find("viewer", "sick leave"); got != c.want {
			t.Errorf("with 0.04 of %v spent it finds %q", c.budget, got)
		}
	}
	if code, _ := l.do("PUT", "/v0/models/budget", "admin", map[string]any{"currency": "USD", "knowledge": 1, "prices": map[string]any{}}); code != 200 {
		t.Errorf("a budget without the price: %d", code)
	}
}

// The model the cell runs for its search passes admission as the API makes
// it, and the operator serves it: against a real API server (E-482).
func TestSearchModelRuns(t *testing.T) {
	if os.Getenv("KUBEBUILDER_ASSETS") == "" {
		t.Skip("KUBEBUILDER_ASSETS is not set (make test-pkg PKG=./internal/api RUN=TestSearchModelRuns runs this)")
	}
	ctx := context.Background()
	env := &envtest.Environment{CRDDirectoryPaths: []string{"../../deploy/crd"}, ErrorIfCRDPathMissing: true}
	cfg, err := env.Start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = env.Stop() })
	h := newHarness(t)
	kube, err := client.NewWithWatch(cfg, client.Options{Scheme: h.kube.Scheme()})
	if err != nil {
		t.Fatal(err)
	}
	h.server.Kube = kube
	if err := kube.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: cell.SystemNamespace}}); err != nil {
		t.Fatal(err)
	}
	if err := h.server.runSearchModel(ctx); err != nil {
		t.Fatal(err)
	}
	m, err := h.server.searchModel(ctx)
	if err != nil || m == nil || !m.Spec.Embeddings || *m.Spec.Replicas != 1 {
		t.Fatalf("the model: %+v, %v", m, err)
	}
	if _, err := (&controller.ModelReconciler{Client: kube, Image: "llama:1"}).Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(m)}); err != nil {
		t.Fatal(err)
	}
	var sts appsv1.StatefulSet
	if err := kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.ModelPrefix + cell.SearchModel}, &sts); err != nil {
		t.Fatal(err)
	}
	if args := strings.Join(sts.Spec.Template.Spec.Containers[0].Args, " "); !strings.Contains(args, "--embeddings") || !strings.Contains(args, cell.SearchModelFile) {
		t.Errorf("it runs %s", args)
	}
}
