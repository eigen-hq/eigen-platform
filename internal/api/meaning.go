package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// The knowledge found by its meaning (E-482 to E-484): a model turns every
// entry into vectors, in the background, and a search finds what is near.
// The model is one the cell runs or one of a provider, both behind the
// model gateway. Without one the search finds words, as it always did.

// meaning is the model in use and how near counts.
type meaning struct {
	// model is its name at the gateway, and what its vectors are kept under.
	model string
	// near and alike are cosine distances: up to near an entry is what a
	// search means, up to alike two entries may belong together.
	near, alike float64
}

const (
	// askAtOnce is how many passages go to the model in one call: a search
	// waits behind at most these.
	askAtOnce = 4
	// searchWaits is how long a search waits for its vector; then it finds
	// words alone.
	searchWaits = 2 * time.Second
	// maxAlike is how many entries "may belong to this" offers.
	maxAlike = 3
)

var meaningClient = &http.Client{Timeout: time.Minute}

// embed has model turn texts into vectors.
func (s *Server) embed(ctx context.Context, model string, texts []string) ([][]float32, error) {
	body, err := json.Marshal(map[string]any{"model": model, "input": texts})
	if err != nil {
		return nil, err
	}
	base := s.Models
	if base == "" {
		base = cell.ModelsURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/embeddings", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+s.ModelKey)
	res, err := meaningClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("the model gateway does not answer: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	if err != nil {
		return nil, fmt.Errorf("the model's answer: %w", err)
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the model answered %d: %s", res.StatusCode, cut(strings.TrimSpace(string(raw)), 300))
	}
	var out struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("the model's answer: %w", err)
	}
	vs := make([][]float32, len(texts))
	for _, d := range out.Data {
		if d.Index >= 0 && d.Index < len(vs) {
			vs[d.Index] = d.Embedding
		}
	}
	for _, v := range vs {
		if len(v) == 0 || len(v) != len(vs[0]) {
			return nil, fmt.Errorf("the model answered no vector for some of %d texts", len(texts))
		}
	}
	return vs, nil
}

// pairs are known ones: what someone types, a text it means, and another
// text about the same, each in other words and half of them in the other language. How
// near those are, against the ones that have nothing to do with each other,
// says for any model where its near begins, so nobody has to set a number.
var pairs = [][3]string{
	{"pancakes", "Mehl, Eier und Milch werden zu einem glatten Teig, den man in der Pfanne backt.", "Whisk the batter, let it rest and fry it in butter until it is golden."},
	{"Wettervorhersage", "Rain spreads from the west on Saturday, and a few showers reach the south.", "Am Wochenende wird es nass und windig, erst am Montag kommt die Sonne wieder."},
	{"growing vegetables", "Tomaten brauchen viel Sonne, Wasser und einen windstillen Platz im Beet.", "Sow carrots in rows and keep the soil moist until the first leaves show."},
	{"Zugverbindung zum Flughafen", "A train to the airport leaves every twenty minutes from platform four.", "Die Bahn zum Terminal kommt dreimal pro Stunde, die Fahrt dauert eine Viertelstunde."},
	{"art exhibition", "Das Museum zeigt Bilder und Skulpturen aus drei Jahrhunderten.", "The gallery hangs forty paintings by young artists until the end of May."},
	{"Haustiere", "Cats sleep for most of the day and hunt at dusk.", "Der Hund muss zweimal am Tag nach draussen und braucht frisches Wasser."},
	{"medieval castle", "Die Burg wurde im dreizehnten Jahrhundert gebaut und brannte im Krieg ab.", "Knights held the fortress on the hill for two hundred years."},
	{"Sonnensystem", "The planet needs almost twelve years to travel once around the sun.", "Der Mond umkreist die Erde in gut siebenundzwanzig Tagen."},
	{"cinema programme", "Der Film startet am Donnerstag und dauert zwei Stunden.", "Tickets for the late screening are cheaper, and the trailer is online."},
	{"Musikinstrumente", "She tuned the violin before the concert and waited for the conductor.", "Das Klavier steht im Saal, die Trompeten liegen noch im Koffer."},
	{"relaxation exercises", "Beim Yoga atmet man ruhig und bleibt einige Zeit in jeder Haltung.", "Lie down, close your eyes and let every muscle go loose, one after the other."},
	{"Wie ging das Spiel aus", "The team scored twice in the last ten minutes and won the match.", "Nach der Pause fielen drei Tore, am Ende stand es unentschieden."},
}

// Where near begins, between how near the unrelated are (0) and how near
// the related are (1), on average. Set on a German and English sample of a
// company's texts (E-482): most that belongs is found, little else. Two
// entries are offered to each other only when they are as near as texts
// about the same usually are.
const (
	nearFrom  = 0.7
	alikeFrom = 1
)

// measure asks model for the known pairs and says where its near begins.
func (s *Server) measure(ctx context.Context, model string) (*meaning, error) {
	var said [3][][]float32
	for i := range said {
		var texts []string
		for _, p := range pairs {
			texts = append(texts, p[i])
		}
		for part := range slices.Chunk(texts, askAtOnce) {
			vs, err := s.embed(ctx, model, part)
			if err != nil {
				return nil, err
			}
			said[i] = append(said[i], vs...)
		}
	}
	return &meaning{model: model, near: begins(said[0], said[1], nearFrom), alike: begins(said[1], said[2], alikeFrom)}, nil
}

// begins is the distance at which a[i] and b[i], which belong together,
// part from those that do not.
func begins(a, b [][]float32, from float64) float64 {
	var related, unrelated float64
	for i := range a {
		for j := range b {
			if i == j {
				related += distance(a[i], b[j])
			} else {
				unrelated += distance(a[i], b[j])
			}
		}
	}
	n := float64(len(a))
	related, unrelated = related/n, unrelated/(n*(n-1))
	return unrelated + from*(related-unrelated)
}

func distance(a, b []float32) float64 {
	var ab, aa, bb float64
	for i := range a {
		x, y := float64(a[i]), float64(b[i])
		ab, aa, bb = ab+x*y, aa+x*x, bb+y*y
	}
	return 1 - ab/math.Sqrt(aa*bb)
}

// means is what a search for text looks near to, or nil to find its words
// alone: no model, one that does not answer in time, a text of numbers,
// which mean themselves, or one that says which words with quotes or a minus.
func (s *Server) means(ctx context.Context, text string) *store.Meaning {
	m := s.meaning.Load()
	exact := strings.Contains(text, `"`) || slices.ContainsFunc(strings.Fields(text), func(w string) bool { return len(w) > 1 && w[0] == '-' })
	if m == nil || exact || !slices.ContainsFunc(strings.Fields(text), func(w string) bool {
		return len([]rune(w)) > 2 && !strings.ContainsFunc(w, unicode.IsNumber)
	}) {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, searchWaits)
	defer cancel()
	vs, err := s.embed(ctx, m.model, []string{text})
	if err != nil {
		s.log().Warn("knowledge: a search found words alone", "error", err)
		return nil
	}
	return &store.Meaning{Model: m.model, Vector: store.Vector(vs[0]), Within: m.near}
}

// readableEntries are the first limit entries of q that its app's check lets the
// reader read (E-241). While a check leaves some out it looks on, once and
// through all a graph would: how many there are says nothing of those, and
// an app that hangs is waited for twice at most.
func (s *Server) readableEntries(ctx context.Context, ix ContextIndex, q store.ContextQuery, as *asker, limit int) ([]store.ContextEntry, error) {
	for q.Limit = 3 * limit; ; q.Limit = maxScan {
		found, err := ix.ContextEntries(ctx, q)
		if err != nil {
			return nil, err
		}
		all := len(found) < q.Limit || q.Limit >= maxScan
		if es := s.checked(ctx, found, as); len(es) >= limit || all {
			return es[:min(len(es), limit)], nil
		}
	}
}

// getSimilarContext answers what may belong to an entry: the nearest in
// meaning of those the caller reads that are not linked with it. Nothing
// is linked by it; a person says so (E-467).
func (s *Server) getSimilarContext(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ix, err := s.contextIndex()
	if err != nil {
		return err
	}
	id, err := entryID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	q, as, err := s.reader(ctx, c)
	if err != nil {
		return err
	}
	one := q
	one.ID, one.NoBody, one.Limit = id, true, 1
	es, err := ix.ContextEntries(ctx, one)
	if err != nil {
		return err
	}
	if es = s.checked(ctx, es, as); len(es) == 0 {
		return errorf(http.StatusNotFound, "no entry %d that %s may read", id, c.Username)
	}
	out := []relation{}
	m := s.meaning.Load()
	// The guide's pages know each other by their own references.
	if m == nil || es[0].OwnerID == guideOwner {
		writeJSON(w, http.StatusOK, out)
		return nil
	}
	vector, err := ix.ContextMeaning(ctx, id, m.model)
	if err != nil {
		return err
	}
	if vector != "" {
		links, seen, err := s.linked(ctx, ix, q, as, []int64{id})
		if err != nil {
			return err
		}
		linked := relations(links, seen, id)
		q.NoBody, q.Meaning = true, &store.Meaning{Model: m.model, Vector: vector, Within: m.alike, Beside: id}
		near, err := s.readableEntries(ctx, ix, q, as, maxAlike+len(linked))
		if err != nil {
			return err
		}
		for _, e := range near {
			if len(out) < maxAlike && !slices.ContainsFunc(linked, func(l relation) bool { return l.ID == e.ID }) {
				out, es = append(out, relation{ID: e.ID, Title: e.Title, App: e.App, Kind: e.Kind, UpdatedAt: e.UpdatedAt, Why: []string{"About the same"}, By: "meaning"}), append(es, e)
			}
		}
	}
	if err := s.readPrivate(ctx, c, es); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// searchBy reads what an admin chose, "" while nobody did.
func (s *Server) searchBy(ctx context.Context) (string, error) {
	var cm corev1.ConfigMap
	err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.KnowledgeSearch}, &cm)
	return cm.Data[cell.KnowledgeSearchBy], client.IgnoreNotFound(err)
}

var searchModelMemory = resource.MustParse(cell.SearchModelMemory)

// searchModel is the model the cell runs for the search, nil while it runs none.
func (s *Server) searchModel(ctx context.Context) (*cellv1.Model, error) {
	var m cellv1.Model
	if err := s.Kube.Get(ctx, client.ObjectKey{Name: cell.SearchModel}, &m); err != nil {
		return nil, client.IgnoreNotFound(err)
	}
	return &m, nil
}

// searchWith is the gateway's name of the model the search is to use, ""
// for none. Where nobody chose, the cell runs its own as soon as there is
// more to find than the platform's guide and a machine has three times the
// memory it needs; once it runs, it stays.
func (s *Server) searchWith(ctx context.Context, by string, runs bool) (string, error) {
	inCell := cell.LocalModelPrefix + cell.SearchModel
	switch by {
	case cell.SearchOff:
		return "", nil
	case cell.SearchInCell:
		return inCell, nil
	case "":
		if runs {
			return inCell, nil
		}
		_, _, shared, err := s.ContextIndex.ContextRead(ctx, "", guideOwner)
		if err != nil || !shared {
			return "", err
		}
		machines, err := s.modelRoom(ctx)
		if err != nil || len(machines) == 0 || roomFor(machines, 3*searchModelMemory.Value()) != "" {
			return "", err
		}
		return inCell, nil
	}
	return by, nil
}

// KeepMeaning has the vectors of the knowledge follow its entries (E-482)
// and the cell run its own model only while the search uses it. It rests
// as long as it worked, so a first pass over everything takes at most half
// of what the model may use.
func (s *Server) KeepMeaning(ctx context.Context) {
	for said := ""; ; {
		more, err := s.readKnowledge(ctx)
		wait := 10 * time.Second
		now := ""
		if err != nil && ctx.Err() == nil {
			if now = err.Error(); now != said {
				s.log().Warn("knowledge: the search finds words alone for what it has not read", "error", err)
			}
		} else if more {
			wait = 0
		}
		said = now
		s.meaningFails.Store(&now)
		select {
		case <-ctx.Done():
			return
		case <-s.meaningWake():
		case <-time.After(wait):
		}
	}
}

// meaningWake is told when an admin chose another model.
func (s *Server) meaningWake() chan struct{} {
	s.meaningOnce.Do(func() { s.meaningNew = make(chan struct{}, 1) })
	return s.meaningNew
}

// readKnowledge has the model in use read the newest entries it has not
// read; more tells that there was one.
func (s *Server) readKnowledge(ctx context.Context) (more bool, err error) {
	by, err := s.searchBy(ctx)
	if err != nil {
		return false, err
	}
	runs, err := s.searchModel(ctx)
	if err != nil {
		return false, err
	}
	with, err := s.searchWith(ctx, by, runs != nil)
	if err != nil {
		return false, err
	}
	m := s.meaning.Load()
	if m != nil && m.model != with {
		s.meaning.Store(nil)
		m = nil
	}
	inCell := with == cell.LocalModelPrefix+cell.SearchModel
	switch {
	case inCell && runs == nil:
		return false, s.runSearchModel(ctx)
	case !inCell && runs != nil:
		if err := s.Kube.Delete(ctx, runs); client.IgnoreNotFound(err) != nil {
			return false, err
		}
	case inCell && runs.Status.Ready == 0:
		s.meaning.Store(nil) // it downloads, waits for room or restarts
		return false, nil
	}
	if with == "" {
		return false, nil
	}
	if m == nil {
		if err := s.ContextIndex.PrepareMeaning(ctx); err != nil {
			return false, err
		}
		if m, err = s.measure(ctx, with); err != nil {
			return false, err
		}
		s.meaning.Store(m)
	}
	es, err := s.ContextIndex.ContextToRead(ctx, m.model, 1)
	if err != nil || len(es) == 0 {
		return false, err
	}
	passages := store.Passages(es[0].Title, es[0].Body)
	var vectors []string
	for part := range slices.Chunk(passages, askAtOnce) {
		start := time.Now()
		texts := make([]string, len(part))
		for i, p := range part {
			texts[i] = p.Text
		}
		vs, err := s.embed(ctx, m.model, texts)
		if err != nil {
			return false, err
		}
		for _, v := range vs {
			vectors = append(vectors, store.Vector(v))
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(time.Since(start)):
		}
	}
	return true, s.ContextIndex.SetMeaning(ctx, es[0], m.model, passages, vectors)
}

// runSearchModel has the cell run its own model for the search.
func (s *Server) runSearchModel(ctx context.Context) error {
	disk := resource.MustParse(cell.SearchModelDisk)
	m := &cellv1.Model{Spec: cellv1.ModelSpec{File: cell.SearchModelFile, Embeddings: true, Storage: &disk,
		Resources: corev1.ResourceRequirements{
			Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("50m"), corev1.ResourceMemory: searchModelMemory},
			Limits:   corev1.ResourceList{corev1.ResourceMemory: resource.MustParse(cell.SearchModelLimit)},
		}}}
	m.Name = cell.SearchModel
	err := s.Kube.Create(ctx, m)
	if apierrors.IsAlreadyExists(err) {
		return nil
	}
	return err
}

// knowledgeSearch is how the search finds things, for the admin who may
// change it.
type knowledgeSearch struct {
	// By is what an admin chose: off, cell or <provider>/<model>; empty
	// while the platform decides.
	By string `json:"by"`
	// With is what it uses: off, cell or <provider>/<model>.
	With string `json:"with"`
	// State is off, starting, reading or on; Read is the share of the
	// knowledge it has read, in percent.
	State string `json:"state"`
	Read  int    `json:"read"`
	// Problem is why it does not go on.
	Problem string `json:"problem,omitempty"`
	// Model, Memory and Free are of the model the cell runs itself: its
	// name, the bytes it takes, and the most a machine has free for it
	// (Machine); Room says why none can take it.
	Model   string `json:"model"`
	Memory  int64  `json:"memory"`
	Free    int64  `json:"free"`
	Machine string `json:"machine,omitempty"`
	Room    string `json:"room,omitempty"`
	// Providers are those that may make vectors, and where their texts go.
	Providers []searchProvider `json:"providers"`
}

type searchProvider struct {
	Name string `json:"name"`
	Host string `json:"host"`
}

// searchProviders are the providers whose API has embeddings: the
// OpenAI-compatible ones; the Anthropic API has none.
func searchProviders(v cell.ModelsView) []searchProvider {
	out := []searchProvider{}
	for _, p := range v.Providers {
		if p.Provider != cell.ProviderOpenAI {
			continue
		}
		host := p.BaseURL
		if u, err := url.Parse(p.BaseURL); err == nil && u.Host != "" {
			host = u.Host
		}
		out = append(out, searchProvider{Name: p.Name, Host: host})
	}
	return out
}

func (s *Server) getKnowledgeSearch(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	v, err := s.knowledgeSearch(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

func (s *Server) knowledgeSearch(ctx context.Context) (knowledgeSearch, error) {
	v := knowledgeSearch{Model: cell.SearchModel, Memory: searchModelMemory.Value(), State: "off", With: cell.SearchOff}
	if _, err := s.contextIndex(); err != nil {
		return v, err
	}
	models, _, err := s.models(ctx)
	if err != nil {
		return v, err
	}
	v.Providers = searchProviders(models)
	if v.By, err = s.searchBy(ctx); err != nil {
		return v, err
	}
	runs, err := s.searchModel(ctx)
	if err != nil {
		return v, err
	}
	machines, err := s.modelRoom(ctx)
	if err != nil {
		return v, err
	}
	for _, m := range room(machines, 0, cell.LocalModelPrefix+cell.SearchModel).Machines {
		if m.Open && (v.Machine == "" || m.Free > v.Free) {
			v.Free, v.Machine = m.Free, m.Name
		}
	}
	if runs == nil || runs.Status.Ready == 0 {
		v.Room = roomFor(machines, v.Memory)
	}
	with, err := s.searchWith(ctx, v.By, runs != nil)
	if err != nil || with == "" {
		return v, err
	}
	v.With, v.State = with, "starting"
	if with == cell.LocalModelPrefix+cell.SearchModel {
		v.With = cell.SearchInCell
		if runs != nil && runs.Status.Ready == 0 && runs.Status.Waiting != "" && v.Room == "" {
			v.Problem = runs.Status.Waiting
		}
	}
	if p := s.meaningFails.Load(); p != nil && *p != "" {
		v.Problem = *p
	}
	if m := s.meaning.Load(); m != nil && m.model == with {
		read, all, _, err := s.ContextIndex.ContextRead(ctx, with, guideOwner)
		if err != nil {
			return v, err
		}
		v.State, v.Read = "on", 100
		if read < all {
			v.State, v.Read = "reading", 100*read/all
		}
	}
	return v, nil
}

// setKnowledgeSearch chooses what makes the search understand meaning. A
// provider's model is asked for vectors first, so a name it does not know
// is refused here with its own words.
func (s *Server) setKnowledgeSearch(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ctx := r.Context()
	var req struct {
		By string `json:"by"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if provider, model, ok := strings.Cut(req.By, "/"); ok {
		models, _, err := s.models(ctx)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(searchProviders(models), func(p searchProvider) bool { return p.Name == provider }) || model == "" || len(req.By) > 200 {
			return errorf(http.StatusBadRequest, "by: %q is no model of an OpenAI-compatible provider set under Organization, Models", req.By)
		}
		if _, err := s.embed(ctx, req.By, []string{pairs[0][0]}); err != nil {
			return errorf(http.StatusBadRequest, "%s makes no vectors: %v", req.By, err)
		}
	} else if req.By != cell.SearchOff && req.By != cell.SearchInCell {
		return errorf(http.StatusBadRequest, "by: %s, %s or <provider>/<model>", cell.SearchOff, cell.SearchInCell)
	}
	patch, err := json.Marshal(map[string]any{"data": map[string]string{cell.KnowledgeSearchBy: req.By}})
	if err != nil {
		return err
	}
	cm := &corev1.ConfigMap{}
	cm.Namespace, cm.Name = cell.SystemNamespace, cell.KnowledgeSearch
	if err := s.Kube.Patch(ctx, cm, client.RawPatch(types.MergePatchType, patch)); err != nil {
		return err
	}
	none := ""
	s.meaningFails.Store(&none)
	select {
	case s.meaningWake() <- struct{}{}:
	default:
	}
	v, err := s.knowledgeSearch(ctx)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// errSearchModel is an admin's change to the search's own model.
var errSearchModel = errors.New("the search of the knowledge runs this model: choose another way to search under Knowledge, and it goes")
