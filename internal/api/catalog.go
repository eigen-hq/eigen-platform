package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	yamlv3 "go.yaml.in/yaml/v3"
	"k8s.io/apimachinery/pkg/api/resource"
	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	appcatalog "github.com/eigen-hq/eigen-platform/catalog"
)

// oneYAMLDocument returns the single document of a YAML file as JSON. A
// repeated key or a second document is an error: either would drop part of
// what the person wrote without a word. The yaml.v3 decoder splits the
// stream, whatever its line endings; the document is then converted as
// Kubernetes converts YAML, so a date stays the text it was.
func oneYAMLDocument(file string) ([]byte, error) {
	dec := yamlv3.NewDecoder(strings.NewReader(file))
	var doc yamlv3.Node
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return []byte("null"), nil
		}
		return nil, err
	}
	var more yamlv3.Node
	if err := dec.Decode(&more); !errors.Is(err, io.EOF) {
		if err != nil {
			return nil, err
		}
		return nil, errors.New("one YAML document only")
	}
	one, err := yamlv3.Marshal(&doc)
	if err != nil {
		return nil, err
	}
	return yaml.YAMLToJSONStrict(one)
}

// --- catalog ---------------------------------------------------------------

func (s *Server) catalog() ([]cellv1.App, error) { return appcatalog.Entries(s.Catalog) }

func (s *Server) catalogEntry(name string) (*cellv1.App, error) {
	apps, err := s.catalog()
	if err != nil {
		return nil, err
	}
	for i := range apps {
		if apps[i].Name == name {
			return &apps[i], nil
		}
	}
	return nil, errorf(http.StatusNotFound, "the catalog has no app %q", name)
}

type catalogEntry struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	UsedFor     string `json:"usedFor,omitempty"`
	Description string `json:"description"`
	Category    string `json:"category"`
	Version     string `json:"version"`
	Source      string `json:"source"`
	Auth        string `json:"auth"`
	Subdomain   string `json:"subdomain"`
	// What the cell gives the app, for a person to read before installing:
	// its database engine, the size of its volumes, a bucket.
	Database string `json:"database,omitempty"`
	Storage  string `json:"storage,omitempty"`
	Bucket   bool   `json:"bucket,omitempty"`
	// Knowledge: its content arrives in the cell's Knowledge (E-479).
	Knowledge bool `json:"knowledge,omitempty"`
	// The vendor's apps for people's devices (E-358).
	Downloads []cellv1.Download `json:"downloads"`
	// Capabilities are the jobs it does (E-464).
	Capabilities []job `json:"capabilities"`
	// PerPerson: each person switches their own copy on, under Your
	// assistant; nobody installs it for the company (E-502).
	PerPerson bool            `json:"perPerson,omitempty"`
	Manifest  json.RawMessage `json:"manifest,omitempty"`
}

func viewEntry(a *cellv1.App, full bool) (catalogEntry, error) {
	e := catalogEntry{Name: a.Name, Title: a.Spec.Title, UsedFor: a.Spec.UsedFor, Version: a.Spec.Version, Source: "image",
		Description: a.Annotations[cellv1.AnnotationDescription], Category: a.Annotations[cellv1.AnnotationCategory],
		Auth: a.Spec.Access.Auth.Mode, Subdomain: a.Spec.Access.Subdomain, Bucket: a.Spec.Needs.Bucket, Knowledge: a.Spec.Needs.Context,
		Downloads: append([]cellv1.Download{}, a.Spec.Downloads...), Capabilities: jobsOf(catalogJobs(a)), PerPerson: a.Annotations[cellv1.AnnotationPerPerson] == "true"}
	if a.Spec.Source.Helm != nil {
		e.Source = "helm"
	}
	if d := a.Spec.Needs.Database; d != nil {
		e.Database = d.Engine
	}
	var size resource.Quantity
	for _, v := range a.Spec.Needs.Volumes {
		size.Add(v.Size)
	}
	if !size.IsZero() {
		e.Storage = size.String()
	}
	if full {
		raw, err := json.Marshal(a.Spec)
		if err != nil {
			return e, err
		}
		e.Manifest = raw
	}
	return e, nil
}

func (s *Server) listCatalog(w http.ResponseWriter, _ *http.Request, _ *Caller) error {
	apps, err := s.catalog()
	if err != nil {
		return err
	}
	out := []catalogEntry{}
	for i := range apps {
		e, err := viewEntry(&apps[i], false)
		if err != nil {
			return err
		}
		out = append(out, e)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) getCatalogEntry(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	app, err := s.catalogEntry(r.PathValue("name"))
	if err != nil {
		return err
	}
	e, err := viewEntry(app, true)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, e)
	return nil
}
