package api

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Which open model to run (E-1560): the ones the platform knows, picked by
// name, or any other by the link a person has, to a model's page or its file.
// The platform finds the file, pins it and works out the memory.

type openModelView struct {
	Name    string `json:"name"`
	Title   string `json:"title"`
	Maker   string `json:"maker,omitempty"`
	Says    string `json:"says,omitempty" said:"platform"`
	License string `json:"license,omitempty"`
	Page    string `json:"page,omitempty"`
	File    string `json:"file"`
	// Size is the file's in bytes; Memory and Storage are what setCellModel
	// takes without them.
	Size    int64  `json:"size"`
	Memory  string `json:"memory"`
	Storage string `json:"storage"`
	// Copies fit on the machines now; absent before the operator told.
	Copies *int64 `json:"copies,omitempty"`
	// Running: the cell has a model of this name.
	Running     bool `json:"running"`
	Recommended bool `json:"recommended"`
}

func (s *Server) listOpenModels(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ctx := r.Context()
	known := cell.OpenModels
	link := strings.TrimSpace(r.URL.Query().Get("link"))
	if link != "" {
		m, err := s.readModelLink(ctx, link)
		if err != nil {
			return err
		}
		known = []cell.OpenModel{m}
	}
	machines, err := s.modelRoom(ctx)
	if err != nil {
		return err
	}
	var models cellv1.ModelList
	if err := s.Kube.List(ctx, &models); err != nil {
		return err
	}
	free, _ := mostFree(machines)
	best := cell.RecommendedModel(free)
	out := []openModelView{}
	for _, m := range known {
		v := openModelView{Name: m.Name, Title: m.Title, Maker: m.Maker, Says: m.Says, License: m.License, Page: m.Page, File: m.File, Size: m.Size,
			Memory: sizeOf(m.Memory).String(), Storage: sizeOf(cell.ModelStorage(m.Size)).String(), Recommended: link == "" && m.Name == best.Name,
			Running: slices.ContainsFunc(models.Items, func(x cellv1.Model) bool { return x.Name == m.Name })}
		if len(machines) > 0 {
			v.Copies = copiesRoom(machines, m.Memory, "").Copies
		}
		out = append(out, v)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func sizeOf(n int64) *resource.Quantity { return resource.NewQuantity(n, resource.BinarySI) }

// fillModel completes what a caller left out of a model named name (E-1560):
// the file of one the platform knows, the file behind the link to a model's
// page, and the memory and storage that file needs. One there keeps its own.
func (s *Server) fillModel(ctx context.Context, name string, was *cellv1.Model, file, memory, storage *string) error {
	*file = strings.TrimSpace(*file)
	var m *cell.OpenModel
	switch {
	case *file == "" && was != nil:
		*file = was.Spec.File
		if *memory == "" {
			*memory = was.Spec.Resources.Requests.Memory().String()
		}
		return nil
	case *file == "":
		if m = cell.OpenModelOf(name); m == nil {
			return errorf(http.StatusBadRequest, "I do not know a model called %s | I run it once I know where its file is. | Pick one from the list, or send the link to its page (listOpenModels)", name)
		}
	case *memory != "" && ggufLink(*file):
		return nil // all said: it runs as asked
	default:
		read, err := s.readModelLink(ctx, *file)
		if err != nil {
			return err
		}
		m = &read
	}
	*file = m.File
	if *memory == "" {
		*memory = sizeOf(m.Memory).String()
	}
	if *storage == "" && was == nil {
		*storage = sizeOf(cell.ModelStorage(m.Size)).String()
	}
	return nil
}

// ensureOpenModel makes sure the cell runs the model a provider of type cell
// names, by its gateway name: one there already, or one the platform knows,
// which starts now.
func (s *Server) ensureOpenModel(ctx context.Context, model string) error {
	name := strings.TrimPrefix(model, cell.LocalModelPrefix)
	var there cellv1.Model
	err := s.Kube.Get(ctx, client.ObjectKey{Name: name}, &there)
	if err == nil {
		if there.Spec.Embeddings {
			return errorf(http.StatusBadRequest, "This model finds documents and answers nothing | The agents need one that can talk. | Pick another one from the list (listOpenModels)")
		}
		return nil
	}
	if !apierrors.IsNotFound(err) {
		return err
	}
	m := cell.OpenModelOf(name)
	if m == nil {
		return errorf(http.StatusBadRequest, "Your cell does not run a model called %s | The agents would wait for it forever. | Pick one from the list, or add this one first (setCellModel)", name)
	}
	affects(ctx, "model/"+name)
	if err := s.Kube.Create(ctx, m.Model()); err != nil && !apierrors.IsAlreadyExists(err) {
		return err
	}
	return nil
}

// modelHub is where open models are published. There is no standard for a
// model's page, so this file is the one adapter (guardrail 9); a file at any
// other address works by its own link.
const modelHub = "https://huggingface.co"

var hubPath = regexp.MustCompile(`^/([\w.-]+)/([\w.-]+)(?:/(?:resolve|blob|tree)/([\w.-]+)(?:/(.*))?)?/?$`)

func ggufLink(link string) bool {
	u, err := url.Parse(link)
	return err == nil && u.Scheme == "https" && strings.HasSuffix(u.Path, ".gguf") && !strings.Contains(u.Path, "/blob/")
}

// readModelLink finds the model behind the link a person has.
func (s *Server) readModelLink(ctx context.Context, link string) (m cell.OpenModel, err error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if !strings.Contains(link, "://") {
		link = "https://" + link
	}
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || len(link) > 2048 {
		return m, errorf(http.StatusBadRequest, "This is no link to a model | It has to lead to the model's page or its file. | Copy it from the address bar. It looks like https://huggingface.co/google/gemma-4-E4B-it.")
	}
	hub, _ := url.Parse(cmp.Or(s.ModelHub, modelHub))
	host := strings.TrimPrefix(strings.ToLower(u.Host), "www.")
	atHub := host == hub.Host || host == "huggingface.co"
	if ok, err := s.mayFollow(ctx, link, u, atHub); err != nil {
		return m, err
	} else if !ok {
		return m, notNamed("a model at " + u.Host)
	}
	if !atHub {
		return s.readModelFile(ctx, u)
	}
	p := hubPath.FindStringSubmatch(u.Path)
	if p == nil {
		return m, errorf(http.StatusBadRequest, "This page shows no single model | I need the page of the one you want. | Open the model there and copy the address of its page.")
	}
	owner, repo, rev, file := p[1], p[2], p[3], p[4]
	if known := knownModel(owner+"/"+repo, file); known != nil {
		return *known, nil
	}
	// A page of the maker often holds the original, which only machines with
	// graphics cards run; the smaller files are in a page beside it.
	pages := []string{owner + "/" + repo}
	if !strings.HasSuffix(strings.ToLower(repo), "gguf") {
		pages = append(pages, owner+"/"+repo+"-GGUF", "ggml-org/"+repo+"-GGUF", "unsloth/"+repo+"-GGUF")
	}
	for i, page := range pages {
		if i > 0 {
			rev, file = "", ""
		}
		found, err := s.hubModel(ctx, hub, page, rev)
		if err != nil {
			return m, err
		}
		if found == nil {
			if i == 0 {
				return m, errorf(http.StatusBadRequest, "I cannot open this model's page | It does not exist, or only people with an account may read it. | Check the link, or pick a model from the list (listOpenModels)")
			}
			continue
		}
		if first, size := found.pick(file); first != "" {
			title := strings.NewReplacer("-GGUF", "", "-gguf", "").Replace(path.Base(page))
			return cell.OpenModel{Name: modelName(title), Title: title, Maker: owner, License: found.Card.license(), Page: modelHub + "/" + page,
				File: hub.String() + "/" + page + "/resolve/" + found.SHA + "/" + first, Size: size, Memory: cell.ModelMemory(size)}, nil
		}
		if file != "" {
			break
		}
	}
	return m, errorf(http.StatusBadRequest, "There is no file here that your machines can run | The model comes only in a form for large graphics cards. | Look for the same model with GGUF in its name and send me that link.")
}

// mayFollow tells whether the agent's task may ask the server of link for a
// model: the link itself carries what it says out of the cell (E-862). An
// agent finds a model's page by its name, so only a task that read what its
// person alone reads needs their word for one; for any other server it always
// does. What the list or a model here names already is no news to anyone.
func (s *Server) mayFollow(ctx context.Context, link string, u *url.URL, atHub bool) (bool, error) {
	task := taskOf(ctx)
	if task.Name == "" || slices.ContainsFunc(cell.OpenModels, func(m cell.OpenModel) bool { return link == m.Page || link == m.File }) {
		return true, nil
	}
	var here cellv1.ModelList
	if err := s.Kube.List(ctx, &here); err != nil {
		return false, err
	}
	if slices.ContainsFunc(here.Items, func(m cellv1.Model) bool { return link == m.Spec.File }) {
		return true, nil
	}
	if atHub {
		if private, err := s.readPrivately(ctx, task.Name); err != nil || !private {
			return err == nil, err
		}
	}
	return s.cameUp(ctx, link, u.Host+u.Path)
}

// knownModel is the one of the list a link leads to: to its maker's page, or
// to the page its file comes from, unless the link names another file there.
func knownModel(page, file string) *cell.OpenModel {
	for i, m := range cell.OpenModels {
		from, own, _ := strings.Cut(strings.TrimPrefix(m.File, modelHub+"/"), "/resolve/")
		if (strings.EqualFold(m.Page, modelHub+"/"+page) || strings.EqualFold(from, page)) && (file == "" || strings.HasSuffix(own, "/"+file)) {
			return &cell.OpenModels[i]
		}
	}
	return nil
}

type hubPage struct {
	SHA   string  `json:"sha"`
	Card  hubCard `json:"cardData"`
	Files []struct {
		Name string `json:"rfilename"`
		Size int64  `json:"size"`
	} `json:"siblings"`
}

type hubCard struct {
	License any `json:"license"`
}

func (c hubCard) license() string {
	l, _ := c.License.(string)
	return l
}

// hubModel reads a model's page at rev; nil when there is none for everyone.
func (s *Server) hubModel(ctx context.Context, hub *url.URL, page, rev string) (*hubPage, error) {
	at := hub.String() + "/api/models/" + page
	if rev != "" {
		at += "/revision/" + url.PathEscape(rev)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, at+"?blobs=true", nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.modelHubClient().Do(req)
	if err != nil {
		return nil, hubSilent(err.Error())
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode == http.StatusUnauthorized, resp.StatusCode == http.StatusForbidden, resp.StatusCode == http.StatusNotFound:
		return nil, nil
	case resp.StatusCode != http.StatusOK:
		return nil, hubSilent(resp.Status)
	}
	var p hubPage
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&p); err != nil || p.SHA == "" {
		return nil, hubSilent(fmt.Sprintf("no answer I can read: %v", err))
	}
	return &p, nil
}

func hubSilent(raw string) error {
	return errorf(http.StatusBadGateway, "The model's page does not answer | The other side is busy or cannot be reached from here. Nothing has changed. | Try again in a few minutes. | raw: %s", raw)
}

func (s *Server) modelHubClient() *http.Client {
	if s.ModelHubClient != nil {
		return s.ModelHubClient
	}
	return pageClient
}

// The precisions to take, the best trade of size and quality on processors
// first: about 4 bits.
var quants = []string{"q4_k_m", "q4_0", "q4_k_s", "q4_k_xl", "iq4_xs", "mxfp4", "q5_k_m", "q3_k_m", "q8_0"}

var splitPart = regexp.MustCompile(`-(\d{5})-of-\d{5}\.gguf$`)

// pick is the file to run, the first of its parts, and the size of all of
// them: the one asked for, else the one of the first precision there.
func (p *hubPage) pick(asked string) (first string, size int64) {
	whole := map[string]int64{}
	var names []string
	for _, f := range p.Files {
		n := strings.ToLower(f.Name)
		// The parts that see pictures or guess ahead are no models.
		if !strings.HasSuffix(n, ".gguf") || strings.Contains(n, "mmproj") || strings.HasPrefix(path.Base(n), "mtp") || strings.Contains(n, "mtp/") || strings.Contains(n, "dflash") || strings.Contains(n, "eagle") || strings.Contains(n, "draft") || strings.Contains(n, "imatrix") {
			continue
		}
		key := f.Name
		if m := splitPart.FindStringSubmatch(f.Name); m != nil {
			key = strings.Replace(f.Name, "-"+m[1]+"-of-", "-00001-of-", 1)
		}
		if _, there := whole[key]; !there {
			names = append(names, key)
		}
		whole[key] += f.Size
	}
	if asked != "" {
		if whole[asked] == 0 {
			return "", 0
		}
		return asked, whole[asked]
	}
	for _, q := range quants {
		for _, n := range names {
			if strings.Contains(strings.ToLower(path.Base(n)), q) {
				return n, whole[n]
			}
		}
	}
	if len(names) == 1 {
		return names[0], whole[names[0]]
	}
	return "", 0
}

// readModelFile asks any other server how large the file at u is.
func (s *Server) readModelFile(ctx context.Context, u *url.URL) (m cell.OpenModel, err error) {
	if !strings.HasSuffix(u.Path, ".gguf") {
		return m, errorf(http.StatusBadRequest, "This link leads to no model I can run | The file's name has to end with .gguf. | Copy the link to the file itself, or to the model's page on Hugging Face.")
	}
	u.RawQuery, u.Fragment = "", ""
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, u.String(), nil)
	if err != nil {
		return m, err
	}
	resp, err := s.modelHubClient().Do(req)
	if err != nil {
		return m, hubSilent(err.Error())
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.ContentLength <= 0 {
		return m, errorf(http.StatusBadRequest, "There is no file behind this link | It moved, or not everyone may read it. | Open the link in your browser: a download has to start. | raw: %s, %d bytes", resp.Status, resp.ContentLength)
	}
	title := strings.TrimSuffix(path.Base(u.Path), ".gguf")
	return cell.OpenModel{Name: modelName(title), Title: title, Page: u.String(), File: u.String(), Size: resp.ContentLength, Memory: cell.ModelMemory(resp.ContentLength)}, nil
}

var notInModelName = regexp.MustCompile(`[^a-z0-9]+`)

// modelName makes a Model's name of a title: Qwen3.5-4B is qwen3-5-4b.
func modelName(title string) string {
	n := strings.Trim(notInModelName.ReplaceAllString(strings.ToLower(title), "-"), "-")
	n = strings.TrimLeft(n, "0123456789-")
	return cmp.Or(strings.TrimRight(n[:min(len(n), 40)], "-"), "model")
}

// whyStopped is a copy's problem in a person's words: what stopped it and
// what helps. "" while nothing did.
func whyStopped(raw, memory string) string {
	low := strings.ToLower(raw)
	switch {
	case raw == "":
		return ""
	case raw == "OOMKilled":
		return "It ran out of memory at " + memory + ". Give each copy more, or pick a smaller model."
	case strings.Contains(low, "unknown model architecture"), strings.Contains(low, "unsupported model"), strings.Contains(low, "unknown pre-tokenizer"):
		return "This model is newer than what your cell can run. Pick another one; an update of the platform may bring it."
	case strings.Contains(low, "no space left"):
		return "The disk is too small for its file. Remove the model and add it again with more storage."
	case strings.Contains(low, "download"), strings.Contains(low, "http"), strings.Contains(low, "resolve host"), strings.Contains(low, "no such file"):
		return "Its file does not come. The link may be wrong, or the other side does not answer. I keep trying; if it stays like this, check the link."
	}
	return "It stops right after it starts. The file may be broken or no model that talks. Pick another one."
}
