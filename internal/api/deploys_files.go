package api

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/format"
	"github.com/eigen-hq/eigen-platform/internal/oci"
)

// The files of a deploy's source, without what is secret in them.

const (
	// maxFileText is the most of one source file an agent reads: its answer,
	// JSON-escaped, fits what the agent keeps of one call (30000 bytes).
	maxFileText = 16 << 10
	// maxFolder is the most entries of a folder listed, for the same.
	maxFolder = 250
	// maxAnswer is the most of a file's answer, as JSON: escaping can grow
	// a text, as XML's < and > to six bytes each.
	maxAnswer = 29000
)

type deployFile struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Size   int64  `json:"size,omitempty"`
	Target string `json:"target,omitempty"`
}

type deployFiles struct {
	Path      string       `json:"path"`
	Files     []deployFile `json:"files,omitempty"`
	Text      *string      `json:"text,omitempty"`
	Binary    bool         `json:"binary,omitempty"`
	Truncated bool         `json:"truncated,omitempty"`
	Withheld  string       `json:"withheld,omitempty" said:"platform"`
}

// What the packer reads reaches the cell's model provider: a file that
// holds credentials by its kind or names them stays back, an env file gives
// only its names, and other files lose the values of names of secrets.
var (
	credentialFile = regexp.MustCompile(`(?i)^(id_(rsa|dsa|ecdsa|ed25519)(_sk)?|\.npmrc|\.pypirc|\.netrc|\.git-credentials|\.pgpass|\.htpasswd)$|\.(pem|key|p12|pfx|jks|keystore)$`)
	// secretPath is a file whose path names secrets, as Compose's secret
	// files mostly do.
	secretPath = regexp.MustCompile(`(?i)secret|credential|passw|token|api[-_]?key|(^|/)\.ssh/|(^|/)\.docker/config\.json$`)
	envFile    = regexp.MustCompile(`(?i)^\.env(\..*)?$|\.env$`)
	envName    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.]*$`)
	// kubeSecret is a Kubernetes Secret, in YAML or JSON: its data holds
	// values under any name, so the whole file is withheld.
	kubeSecret = regexp.MustCompile(`(?m)^\s*(?:-\s*)?kind:\s*["']?Secret["']?\s*(?:#.*)?$|"kind"\s*:\s*"Secret"`)
)

// envNames is the names an env file sets, each as NAME=, without values;
// lines of a quoted value that goes on over lines are no names.
func envNames(text string) string {
	var names []string
	var open byte
	for _, line := range strings.Split(text, "\n") {
		if open != 0 {
			if strings.IndexByte(line, open) >= 0 {
				open = 0
			}
			continue
		}
		k, v, ok := strings.Cut(strings.TrimPrefix(strings.TrimSpace(line), "export "), "=")
		if v = strings.TrimSpace(v); v != "" && (v[0] == '"' || v[0] == '\'') && strings.IndexByte(v[1:], v[0]) < 0 {
			open = v[0]
		}
		if k = strings.TrimSpace(k); ok && envName.MatchString(k) {
			names = append(names, k+"=")
		}
	}
	return strings.Join(names, "\n")
}

// withheldNames is the files of a deploy's source that read as secrets and
// as env files beside those their own names make so: what its Compose file
// names so, and where links named so lead, each where it really is.
func (s *Server) withheldNames(ctx context.Context, d *cellv1.Deploy) (secrets, envs map[string]bool, err error) {
	// The Compose file, and an override file beside it, which Compose
	// merges by itself. Beside an app found by another file, a Compose
	// file there names its secrets all the same.
	// ponytail: Compose files in other folders are not read; the names
	// that read as secrets still hold there.
	var want []string
	compose := false
	if det := d.Status.Detected; det != nil {
		cp := path.Clean("/" + det.Path)
		if compose = det.Kind == "compose"; compose {
			want = []string{cp}
		}
		for _, o := range []string{"compose.yaml", "compose.yml", "docker-compose.yaml", "docker-compose.yml",
			"compose.override.yaml", "compose.override.yml", "docker-compose.override.yaml", "docker-compose.override.yml"} {
			if p := path.Join(path.Dir(cp), o); !slices.Contains(want, p) {
				want = append(want, p)
			}
		}
	}
	texts := map[string][]byte{}
	links := map[string]string{}
	walk := func(names []string) error {
		return s.Registry.Walk(ctx, d.Status.Source.Artifact, func(name string, h *tar.Header, rd io.Reader) (err error) {
			switch {
			case h.Typeflag == tar.TypeReg && slices.Contains(names, name):
				texts[name], err = io.ReadAll(io.LimitReader(rd, 1<<20))
			case h.Typeflag == tar.TypeSymlink:
				links[name] = h.Linkname
			}
			return err
		})
	}
	if err := walk(want); err != nil {
		return nil, nil, unreadSource(d, err)
	}
	// A file, or its folder, behind a link: read where it really is.
	reals, real := map[string]string{}, []string{}
	for _, n := range want {
		if texts[n] != nil {
			continue
		}
		r, err := oci.Resolve(links, n)
		if err != nil {
			return nil, nil, errorf(http.StatusConflict, "A file of this app cannot be read | It points to something outside, or is damaged. | Fix it where the app comes from, then run it again. | raw: %s: %v", d.Name, err)
		}
		if r != n {
			reals[n], real = r, append(real, r)
		}
	}
	if len(real) > 0 {
		if err := walk(real); err != nil {
			return nil, nil, unreadSource(d, err)
		}
		for n, r := range reals {
			texts[n] = texts[r]
		}
	}
	secrets, envs = map[string]bool{}, map[string]bool{}
	for i, n := range want {
		if (i > 0 || !compose) && texts[n] == nil {
			continue
		}
		if err := composeNames(texts[n], path.Dir(n), secrets, envs); err != nil {
			return nil, nil, errorf(http.StatusConflict, "The Compose file cannot be read | There is a mistake in %s, or it is written in a way the platform does not know. | Correct it where the app comes from, then read it again. | raw: deploy %s: %v", n[1:], d.Name, err)
		}
	}
	for l := range links {
		switch {
		case credentialFile.MatchString(path.Base(l)) || secretPath.MatchString(l):
			secrets[l] = true
		case envFile.MatchString(path.Base(l)):
			envs[l] = true
		}
	}
	for _, set := range []map[string]bool{secrets, envs} {
		for n := range set {
			real, err := oci.Resolve(links, n)
			if err != nil {
				return nil, nil, errorf(http.StatusConflict, "A file of this app cannot be read | It points to something outside, or is damaged. | Fix it where the app comes from, then run it again. | raw: %s: %v", d.Name, err)
			}
			set[real] = true
		}
	}
	return secrets, envs, nil
}

// within says whether p, or a folder it is in, is in set: a folder a link
// named as secrets leads to keeps all its files back.
func within(set map[string]bool, p string) bool {
	for ; p != "/" && p != "."; p = path.Dir(p) {
		if set[p] {
			return true
		}
	}
	return false
}

// composeNames puts the files Compose file text in folder dir names as
// secrets and as env files into secrets and envs; it fails for a Compose
// file whose names the platform cannot know: one behind a link, one that
// does not parse, includes others, extends a service of another file or
// names a file by a variable.
func composeNames(text []byte, dir string, secrets, envs map[string]bool) error {
	if text == nil {
		return errors.New("is no file the platform can read")
	}
	if err := format.TooLarge(text); err != nil {
		return err
	}
	var c struct {
		Include  any `json:"include"`
		Services map[string]struct {
			EnvFile any `json:"env_file"`
			Extends any `json:"extends"`
		} `json:"services"`
		Secrets map[string]struct {
			File string `json:"file"`
		} `json:"secrets"`
	}
	if err := yaml.Unmarshal(text, &c); err != nil {
		return fmt.Errorf("does not parse: %w", err)
	}
	if c.Include != nil {
		return errors.New("includes other Compose files, whose secrets the platform does not read")
	}
	name := func(set map[string]bool, f any) error {
		if f, ok := f.(string); ok && f != "" {
			if strings.Contains(f, "$") {
				return fmt.Errorf("names %s by a variable, which the platform does not resolve", f)
			}
			set[path.Join(dir, f)] = true
		}
		return nil
	}
	for _, sec := range c.Secrets {
		if err := name(secrets, sec.File); err != nil {
			return err
		}
	}
	for _, svc := range c.Services {
		if ext, ok := svc.Extends.(map[string]any); ok && ext["file"] != nil {
			return errors.New("extends a service of another Compose file, whose secrets the platform does not read")
		}
		// env_file is a path, a list of paths or a list of {path: ...}.
		list, ok := svc.EnvFile.([]any)
		if !ok {
			list = []any{svc.EnvFile}
		}
		for _, e := range list {
			if m, ok := e.(map[string]any); ok {
				e = m["path"]
			}
			if err := name(envs, e); err != nil {
				return err
			}
		}
	}
	return nil
}

// unreadSource says why the files deploy d fetched cannot be read: they are
// damaged, or the operator let go of them (ImageKeeper, E-1057).
func unreadSource(d *cellv1.Deploy, err error) error {
	switch {
	case errors.Is(err, oci.ErrGone):
		e := errorf(http.StatusGone, "The files of this version are no longer kept | The cell keeps the files of an app's last builds, and those of a removed app for a while. This version is older. Nothing that runs is affected. | Open the app to look into the version it runs now (listApps) | The original is where the files came from: in the repository, or with whoever sent them. | raw: %s: %v", d.Name, err)
		e.Code = "files-gone"
		return e
	case errors.Is(err, oci.ErrPermanent):
		return errorf(http.StatusConflict, "A file of this app cannot be read | It points to something outside, or is damaged. | Fix it where the app comes from, then run it again. | raw: %s: %v", d.Name, err)
	}
	return err
}

// maxTree is the most entries of a source's tree the console gets.
const maxTree = 20000

type treeEntry struct {
	Path string `json:"path"`
	Kind string `json:"kind"`
	Size int64  `json:"size,omitempty"`
}

// getDeployTree lists every file and folder of the source a deploy
// fetched, as paths from its top: the console's file tree. A file's text
// comes one at a time from listDeployFiles.
func (s *Server) getDeployTree(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	d, err := s.deploy(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	if d.Status.Source == nil || d.Status.Source.Artifact == "" {
		return errorf(http.StatusConflict, "There are no files to show | The platform never got the app's files, so it has nothing to look into. | Run it again. | raw: %s", d.Name)
	}
	if s.Registry == nil {
		return errorf(http.StatusServiceUnavailable, "This cell cannot build apps yet | The part that does it is missing. | Whoever set up this cell runs its installer once more: it adds what is missing.")
	}
	out := struct {
		Files     []treeEntry `json:"files"`
		Truncated bool        `json:"truncated,omitempty"`
	}{Files: []treeEntry{}}
	seen := map[string]bool{}
	add := func(p, kind string, size int64) {
		switch {
		case p == "" || p == "." || seen[p]:
		case len(out.Files) == maxTree:
			out.Truncated = true
		default:
			seen[p] = true
			out.Files = append(out.Files, treeEntry{Path: p, Kind: kind, Size: size})
		}
	}
	err = s.Registry.Walk(r.Context(), d.Status.Source.Artifact, func(name string, h *tar.Header, _ io.Reader) error {
		p := strings.Trim(path.Clean("/"+name), "/")
		// Folders an archive names only through their files.
		for dir := path.Dir(p); dir != "." && !seen[dir]; dir = path.Dir(dir) {
			add(dir, "folder", 0)
		}
		switch h.Typeflag {
		case tar.TypeDir:
			add(p, "folder", 0)
		case tar.TypeReg:
			add(p, "file", h.Size)
		case tar.TypeSymlink:
			add(p, "link", 0)
		}
		return nil
	})
	if err != nil {
		return unreadSource(d, err)
	}
	sort.Slice(out.Files, func(i, j int) bool { return out.Files[i].Path < out.Files[j].Path })
	writeJSON(w, http.StatusOK, out)
	return nil
}

// listDeployFiles lists a folder of the source a deploy fetched, or reads
// one file of it: what the packer needs beside the file it packages
// (E-195).
// ponytail: reads the archive from its start on every call.
func (s *Server) listDeployFiles(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	d, err := s.deploy(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	if d.Status.Source == nil || d.Status.Source.Artifact == "" {
		return errorf(http.StatusConflict, "There are no files to show | The platform never got the app's files, so it has nothing to look into. | Run it again. | raw: %s", d.Name)
	}
	if s.Registry == nil {
		return errorf(http.StatusServiceUnavailable, "This cell cannot build apps yet | The part that does it is missing. | Whoever set up this cell runs its installer once more: it adds what is missing.")
	}
	p := path.Clean("/" + r.URL.Query().Get("path"))
	out := deployFiles{Path: strings.TrimPrefix(p, "/")}
	secrets, envs, err := s.withheldNames(r.Context(), d)
	if err != nil {
		return err
	}
	dir := strings.TrimSuffix(p, "/") + "/"
	seen := map[string]bool{}
	found := false
	err = s.Registry.Walk(r.Context(), d.Status.Source.Artifact, func(name string, h *tar.Header, rd io.Reader) error {
		switch {
		case name == p && h.Typeflag == tar.TypeReg && (credentialFile.MatchString(path.Base(p)) || secretPath.MatchString(p) || within(secrets, p)):
			found, out.Withheld = true, "The file may hold credentials, which do not go to the model: ask for what the app needs as credentials."
		case name == p && h.Typeflag == tar.TypeReg:
			// Read past the preview: a Secret can name its kind after a
			// long data block.
			b, err := io.ReadAll(io.LimitReader(rd, 1<<20))
			if err != nil {
				return err
			}
			found = true
			if kubeSecret.Match(b) {
				out.Withheld = "The file is a Kubernetes Secret, whose values do not go to the model: ask for what the app needs as credentials."
				return nil
			}
			// A whole JSON file goes by its keys, before the cut: also a
			// key's list of values.
			isJSON, jsonWithheld := json.Valid(b), false
			if isJSON {
				if t := cell.WithholdJSON(b); bytes.Contains(t, []byte("<withheld")) {
					b, jsonWithheld = t, true
				}
			}
			out.Truncated = len(b) > maxFileText
			b = b[:min(len(b), maxFileText)]
			if out.Truncated {
				// Drop a character the cut split.
				for i := len(b) - 1; i >= 0 && i >= len(b)-utf8.UTFMax; i-- {
					if utf8.RuneStart(b[i]) {
						if !utf8.FullRune(b[i:]) {
							b = b[:i]
						}
						break
					}
				}
			}
			if !utf8.Valid(b) {
				out.Binary = true
				return nil
			}
			text := string(b)
			if envFile.MatchString(path.Base(p)) || envs[p] {
				text, out.Withheld = envNames(text), "Only the names: the values of an env file do not go to the model."
			} else if isJSON {
				if jsonWithheld {
					out.Withheld = "Values set under names of secrets, URL passwords and private keys do not go to the model: ask for what the app needs as credentials."
				}
			} else if t, ok := cell.WithholdSecrets(text); ok {
				text, out.Withheld = t, "Values set under names of secrets, URL passwords and private keys do not go to the model: ask for what the app needs as credentials."
			}
			out.Text = &text
		case name == p && h.Typeflag == tar.TypeSymlink:
			found = true
			out.Files = []deployFile{{Name: path.Base(p), Kind: "link", Target: h.Linkname}}
		case name == p && h.Typeflag == tar.TypeDir:
			found = true
		case strings.HasPrefix(name, dir) && name != p:
			child, deeper, _ := strings.Cut(name[len(dir):], "/")
			f := deployFile{Name: child, Kind: "folder"}
			switch {
			case deeper != "" || h.Typeflag == tar.TypeDir:
			case h.Typeflag == tar.TypeReg:
				f.Kind, f.Size = "file", h.Size
			case h.Typeflag == tar.TypeSymlink:
				f.Kind, f.Target = "link", h.Linkname
			default:
				return nil
			}
			if seen[child] {
				return nil
			}
			seen[child] = true
			if len(out.Files) == maxFolder {
				out.Truncated = true
				return nil
			}
			out.Files = append(out.Files, f)
		}
		return nil
	})
	if err != nil {
		return unreadSource(d, err)
	}
	if !found && len(seen) == 0 && p != "/" {
		return errorf(http.StatusNotFound, "This file is not there | The app's files have no such path. | Go back to the list and pick one. | raw: %s has no %s", d.Name, out.Path)
	}
	sort.Slice(out.Files, func(i, j int) bool { return out.Files[i].Name < out.Files[j].Name })
	for {
		b, err := json.Marshal(out)
		if err != nil {
			return err
		}
		if len(b) <= maxAnswer || out.Text == nil && len(out.Files) == 0 {
			break
		}
		if out.Text == nil {
			// Long names: fewer entries.
			out.Files, out.Truncated = out.Files[:len(out.Files)*(maxAnswer-100)/len(b)], true
			continue
		}
		// Cut in proportion to how much the escaping grew the text.
		t := *out.Text
		keep := min(len(t)*(maxAnswer-100)/len(b), len(t)-1)
		for keep > 0 && !utf8.RuneStart(t[keep]) {
			keep--
		}
		t, out.Truncated = t[:keep], true
		out.Text = &t
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}
