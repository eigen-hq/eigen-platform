package api

import (
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"strings"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// deployService is a service of the Compose file an app comes from and
// what the app the manifest makes does with it (E-414), by rules over the
// scan and the manifest: never the packer's words.
type deployService struct {
	Name  string `json:"name"`
	Image string `json:"image,omitempty"`
	Build string `json:"build,omitempty"`
	// Runs is app (a container of the app), cell (the cell gives the app
	// what it did, By says what) or out (the app runs without it).
	Runs string `json:"runs"`
	By   string `json:"by,omitempty"`
	// Of is the left-out service it only served, left out with it.
	Of string `json:"of,omitempty"`
	// Loses says what people go without; empty when no rule knows it.
	Loses string `json:"loses,omitempty" said:"platform"`
	// Blocked says why the cell cannot run it yet.
	Blocked string `json:"blocked,omitempty" said:"platform"`
	// Profiles: its Compose file runs it only with one, as an optional part.
	Profiles []string `json:"profiles,omitempty"`
}

// words matches one of names as a whole word of a key (livekit-server,
// slider-rembg), not inside another (dex in index).
func words(names string) *regexp.Regexp {
	return regexp.MustCompile(`(^|[^a-z0-9])(` + names + `)([^a-z0-9]|$)`)
}

// cellKind is what the cell runs instead of a service, when the manifest
// asks for it.
type cellKind struct {
	by   string
	re   *regexp.Regexp
	used func(*cellv1.AppSpec) bool
}

var cellKinds = []cellKind{
	{"database", words(`postgres|postgresql|postgis|timescaledb|pgvector|mysql|mariadb`), func(s *cellv1.AppSpec) bool { return s.Needs.Database != nil || s.Needs.SharedDatabase != "" }},
	{"cache", words(`redis|valkey|keydb|dragonfly`), func(s *cellv1.AppSpec) bool { return s.Needs.Cache != nil }},
	{"bucket", words(`minio|seaweedfs|garage`), func(s *cellv1.AppSpec) bool { return s.Needs.Bucket }},
	{"mail", words(`stalwart|postfix|mailserver|mailu|maddy|mailpit|mailhog|opensmtpd|exim`), func(s *cellv1.AppSpec) bool { return s.Needs.Mail }},
	{"turn", words(`coturn|eturnal|stunner`), func(s *cellv1.AppSpec) bool { return s.Needs.Turn }},
	{"sfu", words(`livekit|livekit-server`), func(s *cellv1.AppSpec) bool { return s.Needs.SFU != nil }},
	{"malwareScan", words(`clamav|clamd`), func(s *cellv1.AppSpec) bool { return s.Needs.MalwareScan }},
	{"models", words(`ollama|vllm|localai|llama-cpp|llamacpp`), func(s *cellv1.AppSpec) bool { return len(s.Needs.Models) > 0 }},
	{"login", words(`keycloak|authentik|zitadel|dex|authelia|oauth2-proxy`), func(s *cellv1.AppSpec) bool { return s.Access.Auth.Mode != "none" }},
	// The cell's entrance takes every address and its HTTPS.
	{"entrance", words(`caddy|traefik|nginx|nginx-proxy|haproxy|envoy|certbot|acme-companion`), func(*cellv1.AppSpec) bool { return true }},
}

// What people go without when a known product is left out.
var products = []struct {
	re             *regexp.Regexp
	loses, blocked string
}{
	{words(`jvb|jitsi-videobridge|janus|janus-gateway`), "Calls run straight between the browsers instead, which holds up for a few people at a time.", "The cell's call server is LiveKit; this app's calls need another one."},
	{words(`rspamd|spamassassin`), "Incoming mail is not checked for spam.", ""},
	{words(`rembg`), "Pictures cannot have their background removed.", ""},
	{words(`collabora|onlyoffice|documentserver`), "Office documents do not open for editing in the browser.", ""},
	{words(`elasticsearch|opensearch|meilisearch|typesense|manticore|solr`), "Searching the app's content is slower or not there.", ""},
	{words(`gotenberg`), "Documents do not turn into PDFs.", ""},
	{words(`tika`), "The text inside documents is not read for search and previews.", ""},
	{words(`imgproxy|imaginary|thumbor`), "Pictures show without previews or smaller copies.", ""},
	{words(`whisper|faster-whisper`), "Recordings are not turned into text.", ""},
}

// interpolation is a Compose variable; ${VAR:-default} reads as its default.
var interpolation = regexp.MustCompile(`\$\{[A-Za-z_][A-Za-z0-9_]*(?::?[-?]([^${}]*))?\}`)

// repo is an image reference without tag, digest and Docker Hub's prefixes.
func repo(ref string) string {
	for {
		next := interpolation.ReplaceAllString(ref, "$1")
		if next == ref {
			break
		}
		ref = next
	}
	ref, _, _ = strings.Cut(strings.ToLower(strings.TrimSpace(ref)), "@")
	if i := strings.LastIndex(ref, ":"); i > strings.LastIndex(ref, "/") {
		ref = ref[:i]
	}
	for _, p := range []string{"docker.io/", "index.docker.io/", "registry-1.docker.io/"} {
		ref = strings.TrimPrefix(ref, p)
	}
	return strings.TrimPrefix(ref, "library/")
}

// appServices is what the app of manifest raw does with each service of
// the Compose file deploy d comes from; nil without a manifest, a scan of
// services, a Compose file the app comes from, or a service that is the
// app's own container: the app is never told it runs without itself.
func appServices(d *cellv1.Deploy, raw json.RawMessage) []deployService {
	det := d.Status.Detected
	var spec cellv1.AppSpec
	if det == nil || det.Scan == nil || len(det.Scan.Services) == 0 || len(raw) == 0 || string(raw) == "null" || json.Unmarshal(raw, &spec) != nil {
		return nil
	}
	// The scan's paths are from the app's folder, detection's from the top.
	full := func(p string) string { return path.Join(d.Spec.Input.Path, p) }
	files, built := map[string]bool{}, ""
	switch det.Kind {
	case "compose":
		files[det.Path] = true
	case "dockerfile", "language":
		// A build: the Compose files whose service builds its folder.
		built = path.Dir(det.Path)
		for _, s := range det.Scan.Services {
			if s.Build != "" && full(s.Build) == built {
				files[full(s.File)] = true
			}
		}
	}

	// The keys a service is known by: its name, its build folder and the
	// last part of every image the scan names for it, in any Compose file;
	// a product's also the image's other parts (collabora/code), which say
	// nothing of what the cell replaces (redis/redisinsight).
	own, keys, images := map[string][]string{}, map[string][]string{}, map[string][]string{}
	for _, s := range det.Scan.Services {
		own[s.Name] = append(own[s.Name], s.Name, path.Base(s.Build))
		if r := repo(s.Image); r != "" {
			images[s.Name] = append(images[s.Name], r)
			own[s.Name] = append(own[s.Name], path.Base(r))
			keys[s.Name] = append(keys[s.Name], strings.Split(r, "/")...)
		}
	}
	match := func(list []string, re *regexp.Regexp) bool {
		return slices.ContainsFunc(list, func(k string) bool { return k != "." && re.MatchString(strings.ToLower(k)) })
	}
	is := func(name string, re *regexp.Regexp) bool { return match(own[name], re) }
	product := func(name string, re *regexp.Regexp) bool { return is(name, re) || match(keys[name], re) }

	// What the manifest runs: its containers by name, their images.
	names, repos, main := map[string]bool{}, map[string]bool{}, ""
	if img := spec.Source.Image; img != nil {
		main = repo(img.Repository)
		repos[main] = true
		for _, c := range img.Containers {
			names[c.Name] = true
			if c.Repository != "" {
				repos[repo(c.Repository)] = true
			}
		}
	}

	var out []deployService
	at, deps, mainFound := map[string]int{}, map[string][]string{}, false
	for _, s := range det.Scan.Services {
		if _, seen := at[s.Name]; seen || !files[full(s.File)] {
			continue
		}
		at[s.Name], deps[s.Name] = len(out), s.DependsOn
		v := deployService{Name: s.Name, Image: s.Image, Build: s.Build, Profiles: s.Profiles, Runs: "out"}
		isMain := slices.Contains(images[s.Name], main) || built != "" && main != "" && s.Build != "" && full(s.Build) == built
		mainFound = mainFound || isMain
		switch {
		case isMain || names[s.Name] || slices.ContainsFunc(images[s.Name], func(r string) bool { return repos[r] }):
			v.Runs = "app"
		default:
			for _, k := range cellKinds {
				if is(s.Name, k.re) && k.used(&spec) {
					v.Runs, v.By = "cell", k.by
					break
				}
			}
		}
		out = append(out, v)
	}
	// The app's own container runs an image no service names (one the
	// packer found elsewhere): which service it is, no rule can tell.
	if len(out) == 0 || main != "" && !mainFound {
		return nil
	}

	// One only left-out services depend on is left out with them.
	for changed := true; changed; {
		changed = false
		for i := range out {
			s := &out[i]
			if s.Runs == "app" || s.Of != "" {
				continue
			}
			var users []string
			for _, o := range out {
				if slices.Contains(deps[o.Name], s.Name) {
					users = append(users, o.Name)
				}
			}
			if len(users) == 0 || slices.ContainsFunc(users, func(u string) bool { return out[at[u]].Runs != "out" }) {
				continue
			}
			root := users[0]
			if of := out[at[root]].Of; of != "" {
				root = of
			}
			if root == s.Name {
				continue
			}
			s.Runs, s.By, s.Of = "out", "", root
			changed = true
		}
	}

	for i := range out {
		s := &out[i]
		if s.Runs != "out" || s.Of != "" {
			continue
		}
		for _, p := range products {
			if product(s.Name, p.re) {
				s.Loses, s.Blocked = p.loses, p.blocked
				break
			}
		}
		if s.Loses == "" && slices.ContainsFunc(cellKinds, func(k cellKind) bool { return is(s.Name, k.re) }) {
			s.Loses = "The cell can run one for the app, but its manifest does not ask for it."
		}
	}
	return out
}

// itsImages are the images deploy d brings for app: the one it was asked
// for, those its source names and the one the cell builds of it. An agent can
// write any other one into its manifest.
func itsImages(d *cellv1.Deploy, app string) []string {
	out := []string{repo(cell.AppRegistry + "/apps/" + app)}
	if d.Spec.Input.Kind == "image" {
		out = append(out, repo(d.Spec.Input.URL))
	}
	if det := d.Status.Detected; det != nil && det.Scan != nil {
		for _, s := range det.Scan.Services {
			out = append(out, repo(s.Image))
		}
		for _, f := range det.Scan.Files {
			for _, image := range f.Images {
				out = append(out, repo(image))
			}
		}
	}
	return out
}
