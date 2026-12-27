package deploy

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"sigs.k8s.io/yaml"
)

// Every third-party image the platform deploys is pinned by digest (E-52,
// E-76). Our own image (OPERATOR_IMAGE, BRIDGE_IMAGE) is named by the
// installer, a release's by digest (E-216), and is not in images.lock.

var (
	pinnedRe = regexp.MustCompile(`@sha256:[0-9a-f]{64}$`)
	sumRe    = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	// An image field, or the value that follows an env var named *_IMAGE.
	imageRe = regexp.MustCompile(`(?m)^\s*(?:-\s+)?image(?:Name)?:[ \t]+"?([^"\s#]+)|^\s*-?\s*name:\s+[A-Z0-9_]*_IMAGE[ \t]*\n\s*value:[ \t]+"?([^"\s#]+)`)
	varRe   = regexp.MustCompile(`\$\{([A-Z][A-Z0-9_]*)\}`)
	fromRe  = regexp.MustCompile(`(?m)^FROM\s+(?:--\S+\s+)*(\S+)`)
	ours    = "registry.cell.internal/cell-operator:test"
)

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func versionEnv(t *testing.T) map[string]string {
	t.Helper()
	env := map[string]string{"OPERATOR_IMAGE": ours, "BRIDGE_IMAGE": ours}
	for _, l := range strings.Split(read(t, "versions.env"), "\n") {
		if k, v, ok := strings.Cut(l, "="); ok && !strings.HasPrefix(l, "#") {
			env[k] = v
		}
	}
	return env
}

// lock maps repository:tag to its digest.
func lock(t *testing.T) map[string]string {
	t.Helper()
	m := map[string]string{}
	for _, l := range strings.Split(read(t, "images.lock"), "\n") {
		if l = strings.TrimSpace(l); l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		if !pinnedRe.MatchString(l) {
			t.Errorf("images.lock: %q has no sha256 digest", l)
			continue
		}
		ref, sum, _ := strings.Cut(l, "@")
		m[ref] = sum
	}
	return m
}

func TestBaseImagesAreLocked(t *testing.T) {
	env, locked := versionEnv(t), lock(t)
	files, err := filepath.Glob("base/*.yaml")
	if err != nil || len(files) == 0 {
		t.Fatalf("no manifests in base/: %v", err)
	}
	n := 0
	for _, f := range files {
		text := varRe.ReplaceAllStringFunc(read(t, f), func(v string) string { return env[v[2:len(v)-1]] })
		for _, m := range imageRe.FindAllStringSubmatch(text, -1) {
			ref := m[1] + m[2]
			n++
			if ref == ours {
				continue
			}
			if _, ok := locked[ref]; !ok {
				t.Errorf("%s: image %s is not in images.lock (add it with its digest)", f, ref)
			}
		}
	}
	if n < 8 {
		t.Errorf("found only %d images in base/: the scan no longer matches the manifests", n)
	}
}

func TestDockerfileBasesArePinned(t *testing.T) {
	for _, f := range []string{"../Dockerfile", "mail.Dockerfile"} {
		froms := fromRe.FindAllStringSubmatch(read(t, f), -1)
		if len(froms) == 0 {
			t.Fatalf("no FROM lines in %s", f)
		}
		for _, m := range froms {
			if !pinnedRe.MatchString(m[1]) {
				t.Errorf("%s: base image %s has no digest", f, m[1])
			}
		}
	}
}

func TestCatalogImagesArePinned(t *testing.T) {
	files, _ := filepath.Glob("../catalog/*/manifest.yaml")
	refs, _ := filepath.Glob("../test/apps/*/manifest.yaml")
	files = append(files, refs...)
	if len(files) == 0 {
		t.Fatal("no app manifests found")
	}
	for _, f := range files {
		var m struct {
			Spec struct {
				Version string
				Digests map[string]string
				Source  struct {
					Image *struct{ Repository, Tag string }
					Helm  *struct{ Values map[string]any }
				}
			}
		}
		if err := yaml.Unmarshal([]byte(read(t, f)), &m); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		sp := m.Spec
		// The digest belongs to the version: a literal digest in the tag or
		// the values would outlive a version change.
		if !sumRe.MatchString(sp.Digests[sp.Version]) {
			t.Errorf("%s: no digest for version %s in spec.digests", f, sp.Version)
		}
		switch {
		case sp.Source.Image != nil:
			if strings.Contains(sp.Source.Image.Tag, "@") {
				t.Errorf("%s: the tag carries a literal digest; use spec.digests", f)
			}
		case sp.Source.Helm != nil:
			// Charts take the digest as image.digest; a chart without that
			// value needs its own check here.
			img, _ := sp.Source.Helm.Values["image"].(map[string]any)
			if d, _ := img["digest"].(string); d != "{{ .app.digest }}" {
				t.Errorf("%s: chart values must set image.digest to {{ .app.digest }}, got %q", f, d)
			}
		default:
			t.Errorf("%s: neither an image nor a chart source", f)
		}
	}
}

// exports is what the lines of a script export.
func exports(script string) map[string]bool {
	exported := map[string]bool{}
	for _, l := range strings.Split(script, "\n") {
		if f := strings.Fields(l); len(f) > 1 && f[0] == "export" {
			for _, v := range f[1:] {
				k, _, _ := strings.Cut(v, "=")
				exported[k] = true
			}
		}
	}
	return exported
}

// A version a manifest names must be exported by the script that applies
// it (bootstrap.sh, install.sh): render (lib.sh) sees only the environment,
// and an unset variable stops the install.
func TestManifestVersionsAreExported(t *testing.T) {
	exported := exports(read(t, "bootstrap.sh") + read(t, "install.sh"))
	env := versionEnv(t)
	files, err := filepath.Glob("base/*.yaml")
	if err != nil || len(files) == 0 {
		t.Fatalf("no manifests: %v", err)
	}
	for _, f := range files {
		for _, m := range regexp.MustCompile(`\$\{([A-Z][A-Z0-9_]*)\}`).FindAllStringSubmatch(read(t, f), -1) {
			if _, ok := env[m[1]]; ok && !exported[m[1]] {
				t.Errorf("%s: no script exports %s", f, m[1])
			}
		}
	}
}

// k3s uninstalls a chart whose upgrade failed and installs it anew unless told
// otherwise: with Longhorn go the volumes of every app (E-1052).
func TestChartsAreNotReinstalled(t *testing.T) {
	files, err := filepath.Glob("base/*.yaml")
	if err != nil || len(files) == 0 {
		t.Fatal(files, err)
	}
	seen := 0
	for _, f := range files {
		for doc := range strings.SplitSeq(read(t, f), "\n---\n") {
			if !strings.Contains(doc, "\nkind: HelmChart\n") {
				continue
			}
			seen++
			if !strings.Contains(doc, "\n  failurePolicy: retry\n") {
				t.Errorf("%s: a HelmChart without failurePolicy: retry", f)
			}
		}
	}
	if seen == 0 {
		t.Error("no HelmChart found")
	}
}

// A backup and kept data are read by the major version of PostgreSQL that
// wrote them only (E-1431): the release keeps the last image of each since 18,
// for the apps' databases, the platform's and pgvector.
func TestEveryMajorStaysReadable(t *testing.T) {
	env, locked := versionEnv(t), lock(t)
	major := func(v string) int {
		n, err := strconv.Atoi(strings.Split(v, ".")[0])
		if err != nil {
			t.Fatal(v, err)
		}
		return n
	}
	now := major(env["POSTGRES_VERSION"])
	if !strings.Contains(env["PGVECTOR_VERSION"], "-"+strconv.Itoa(now)+"-") {
		t.Errorf("pgvector %s is not built for PostgreSQL %d", env["PGVECTOR_VERSION"], now)
	}
	m := regexp.MustCompile(`name: POSTGRES_BEFORE\n\s+value: "?([^"\n]*)"?\n`).FindStringSubmatch(read(t, "base/operator.yaml"))
	if m == nil {
		t.Fatal("base/operator.yaml has no POSTGRES_BEFORE")
	}
	before := strings.Fields(m[1])
	for _, image := range before {
		if locked[image] == "" {
			t.Errorf("%s is not in images.lock", image)
		}
	}
	for n := 18; n < now; n++ {
		for _, like := range []string{`/postgresql:%d\.\d+-standard-trixie$`, `/postgresql:%d\.\d+-minimal-trixie$`, `/pgvector:[\d.]+-%d-trixie$`} {
			re := regexp.MustCompile(strings.ReplaceAll(like, "%d", strconv.Itoa(n)))
			if !slices.ContainsFunc(before, re.MatchString) {
				t.Errorf("databases and backups of PostgreSQL %d can no longer be read: put the last image %s into POSTGRES_BEFORE", n, re)
			}
		}
	}
	// MariaDB takes data of any earlier version, MySQL only that of the long
	// term release before. Backups of both are dumps, which every version reads.
	if v := env["MYSQL_VERSION"]; major(v) > 10 || major(v) < 9 {
		t.Errorf("MySQL %s: data kept since 9.7 cannot skip a long term release; lead it over the one between, or say so before it starts (E-1431)", v)
	}
}
