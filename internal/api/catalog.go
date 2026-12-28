package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	yamlv3 "go.yaml.in/yaml/v3"
	"k8s.io/apimachinery/pkg/api/resource"
	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	appcatalog "github.com/eigen-hq/eigen-platform/catalog"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/format"
)

// oneYAMLDocument returns the single document of a YAML file as JSON. A
// repeated key or a second document is an error: either would drop part of
// what the person wrote without a word. The yaml.v3 decoder splits the
// stream, whatever its line endings; the document is then converted as
// Kubernetes converts YAML, so a date stays the text it was.
func oneYAMLDocument(file string) ([]byte, error) {
	if err := format.TooLarge([]byte(file)); err != nil {
		return nil, err
	}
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
	// What is there twice, by its line in the file as it was sent.
	var twice any
	if err := doc.Decode(&twice); err != nil {
		return nil, err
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
	return nil, errorf(http.StatusNotFound, "The catalog does not have this app | %q was renamed or taken out. | Search the catalog again (listCatalog)", name)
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
	// Readable: the first setup recommends to have Knowledge read it, what
	// people keep to themselves in it included (E-1672).
	Readable bool `json:"readable,omitempty"`
	// The vendor's apps for people's devices (E-358).
	Downloads []cellv1.Download `json:"downloads"`
	// Capabilities are the jobs it does (E-464).
	Capabilities []job `json:"capabilities"`
	// PerPerson: each person switches their own copy on, under Your
	// assistant; nobody installs it for the company (E-502).
	PerPerson bool `json:"perPerson,omitempty"`
	// Follows is how its installed apps get new versions (E-640), absent for
	// one that takes only the catalog's own.
	Follows  *catalogFollows `json:"follows,omitempty"`
	Manifest json.RawMessage `json:"manifest,omitempty"`
}

// viewEntry is entry a for someone who reads lang (E-1135).
func viewEntry(a *cellv1.App, lang string, full bool) (catalogEntry, error) {
	says := entryWords(a, lang)
	e := catalogEntry{Name: a.Name, Title: a.Spec.Title, UsedFor: says.UsedFor, Version: a.Spec.Version, Source: "image",
		Description: says.Description, Category: a.Annotations[cellv1.AnnotationCategory],
		Auth: a.Spec.Access.Auth.Mode, Subdomain: a.Spec.Access.Subdomain, Bucket: a.Spec.Needs.Bucket, Knowledge: a.Spec.Needs.Context,
		Downloads: append([]cellv1.Download{}, a.Spec.Downloads...), Capabilities: jobsOf(catalogJobs(a)), PerPerson: a.Annotations[cellv1.AnnotationPerPerson] == "true"}
	if a.Spec.Source.Helm != nil {
		e.Source = "helm"
	}
	e.Readable = a.Readable() && a.Annotations[cellv1.AnnotationShared] == "true" && (a.Spec.Knowledge == nil || !a.Spec.Knowledge.Read)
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

// catalogFollows is how far an entry follows the releases of its image and
// what the cell found at its registry.
type catalogFollows struct {
	// Rule: releases, minor or patch; AfterDays how long a release is out
	// before the cell takes it by itself.
	Rule      string `json:"rule"`
	AfterDays int    `json:"afterDays"`
	Image     string `json:"image"`
	// Version is the newest an installed app takes now: the entry's own, or
	// a later release.
	Version string `json:"version"`
	// Waiting is a newer release that is not out long enough yet, and From
	// when the cell takes it.
	Waiting string     `json:"waiting,omitempty"`
	From    *time.Time `json:"from,omitempty"`
	// Newest is the newest version out, also one the rule leaves to the
	// catalog. Absent, as LookedAt, before the first look: the cell looks
	// only for apps it runs.
	Newest   string     `json:"newest,omitempty"`
	LookedAt *time.Time `json:"lookedAt,omitempty"`
	// Unread says why the last look failed.
	Unread string `json:"unread,omitempty" said:"platform"`
}

func viewFollows(a *cellv1.App, f cell.Followed, now time.Time) (*catalogFollows, error) {
	rule, err := cell.FollowRuleOf(a)
	if err != nil || rule.Follows == "" {
		return nil, err
	}
	v := &catalogFollows{Rule: rule.Follows, AfterDays: int(rule.After.Hours() / 24), Image: a.Spec.Source.Image.Repository, Version: a.Spec.Version, Newest: f.Newest, Unread: f.Error}
	if !f.LookedAt.IsZero() {
		v.LookedAt = &f.LookedAt
	}
	if r := rule.Ready(a, f, now); r != nil {
		v.Version = r.Version
	}
	if n := len(f.Releases); n > 0 {
		if last := f.Releases[n-1]; rule.Takes(a.Spec.Version, last.Version) && cell.NewerVersion(last.Version, v.Version) {
			from := last.SeenAt.Add(rule.After)
			v.Waiting, v.From = last.Version, &from
		}
	}
	return v, nil
}

// updatesFrom are the catalog's entries at the newest version the cell's
// apps may take at now (E-640), and how each follows its releases, by name.
// New installs take the entry's own.
func (s *Server) updatesFrom(ctx context.Context, now time.Time) ([]cellv1.App, map[string]*catalogFollows, error) {
	apps, err := s.catalog()
	if err != nil {
		return nil, nil, err
	}
	found, err := cell.ReadReleases(ctx, s.Kube)
	if err != nil {
		return nil, nil, err
	}
	follows := map[string]*catalogFollows{}
	for i := range apps {
		if follows[apps[i].Name], err = viewFollows(&apps[i], found[apps[i].Name], now); err != nil {
			return nil, nil, err
		}
	}
	return cell.WithReleases(apps, found, now), follows, nil
}

func (s *Server) listCatalog(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	apps, err := s.catalog()
	if err != nil {
		return err
	}
	found, err := cell.ReadReleases(r.Context(), s.Kube)
	if err != nil {
		return err
	}
	out := []catalogEntry{}
	for i := range apps {
		e, err := viewEntry(&apps[i], languageOf(r.Context()), false)
		if err != nil {
			return err
		}
		if e.Follows, err = viewFollows(&apps[i], found[apps[i].Name], time.Now()); err != nil {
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
	e, err := viewEntry(app, languageOf(r.Context()), true)
	if err != nil {
		return err
	}
	found, err := cell.ReadReleases(r.Context(), s.Kube)
	if err != nil {
		return err
	}
	if e.Follows, err = viewFollows(app, found[app.Name], time.Now()); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, e)
	return nil
}
