package source

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-platform/catalog"
	"github.com/eigen-hq/eigen-platform/internal/malware"
)

// An app the platform offers must not be cut off for a false alarm, nor
// bring a malicious package: each image of the catalog goes through what a
// cell does with it, the same scanner, rule and public database (E-463).
// make catalog-malware runs this; it downloads every image.
func TestCatalogBringsNoMalware(t *testing.T) {
	work, arch := os.Getenv("CATALOG_MALWARE"), os.Getenv("CATALOG_ARCH")
	if work == "" {
		t.Skip("CATALOG_MALWARE is not set (make catalog-malware runs this)")
	}
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}
	lock, err := os.ReadFile("../../../deploy/images.lock")
	if err != nil {
		t.Fatal(err)
	}
	scanner := regexp.MustCompile(`(?m)^ghcr\.io/google/osv-scanner:\S+$`).FindString(string(lock))
	index := filepath.Join(work, "index.gz")
	// One index does for a day, as in a cell.
	if i, err := os.Stat(index); err != nil || time.Since(i.ModTime()) > 24*time.Hour {
		var b bytes.Buffer
		head, err := buildIndex(t.Context(), work, &b)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("the index has %d packages known as malicious", head.Entries)
		if err := os.WriteFile(index, b.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	apps, err := catalog.Entries(catalog.FS)
	if err != nil || len(apps) == 0 {
		t.Fatalf("%d apps, %v", len(apps), err)
	}
	pinned := regexp.MustCompile(`[\w./-]+(?::[\w.-]+)?@sha256:[0-9a-f]{64}`)
	for _, app := range apps {
		t.Run(app.Name, func(t *testing.T) {
			raw, err := catalog.FS.ReadFile(app.Name + "/manifest.yaml")
			if err != nil {
				t.Fatal(err)
			}
			digest := string(app.Spec.Digests[app.Spec.Version])
			// What a chart's values name, or the app's own image and its further
			// containers', each named by repository and digest.
			var refs []string
			if img := app.Spec.Source.Image; img != nil {
				refs = append(refs, img.Repository+"@"+digest)
				for _, c := range img.Containers {
					_, own, ok := strings.Cut(c.Tag, "@")
					switch {
					case c.Repository == "":
					case ok:
						refs = append(refs, c.Repository+"@"+own)
					default:
						t.Errorf("container %s runs an image that is not pinned", c.Name)
					}
				}
			} else {
				refs = pinned.FindAllString(strings.NewReplacer("{{ .app.version }}", app.Spec.Version, "{{ .app.digest }}", digest).Replace(string(raw)), -1)
			}
			slices.Sort(refs)
			if refs = slices.Compact(refs); len(refs) == 0 {
				t.Fatal("no image found in its manifest")
			}
			for _, ref := range refs {
				checkImage(t, scanner, index, ref, arch)
			}
		})
	}
}

// checkImage is what a cell's image Job and its match do.
func checkImage(t *testing.T, scanner, index, ref, arch string) {
	dir, err := os.MkdirTemp(os.Getenv("CATALOG_MALWARE"), "image-")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if dir, err = filepath.Abs(dir); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Minute)
	defer cancel()
	if err := image(ctx, ref, arch, filepath.Join(dir, "image.tar")); err != nil {
		t.Fatalf("%s: %v", ref, err)
	}
	args := append([]string{"run", "--rm", "--network", "none", "--user", strconv.Itoa(os.Getuid()), "-v", dir + ":/work", "--entrypoint", "sh", scanner, "-c", malware.ScanScript, "scan"}, malware.ScanImage...)
	if out, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", ref, err, out)
	}
	l, err := imageList(dir)
	if err != nil || l.Unread != "" {
		t.Fatalf("%s was not read: %v %s", ref, err, l.Unread)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "packages.json"))
	if err != nil {
		t.Fatal(err)
	}
	all, err := malware.FromScanner(raw, "")
	if err != nil {
		t.Fatal(err)
	}
	linked, _, err := malware.ReadImage(filepath.Join(dir, "image.tar"))
	if err != nil {
		t.Fatal(err)
	}
	all = append(all, linked...)
	find := func(pkgs []malware.Package) (names []string) {
		f, err := os.Open(index)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = f.Close() }()
		hits, _, err := malware.Check(f, pkgs)
		if err != nil {
			t.Fatal(err)
		}
		for _, h := range hits {
			names = append(names, h.Key()+" in "+strings.Join(h.Files, ", "))
		}
		return names
	}
	bad := find(l.Packages)
	// What the rule leaves out, for a person to look at: the app's own parts.
	var own []malware.Package
	for _, p := range all {
		same := func(q malware.Package) bool {
			return q.Ecosystem == p.Ecosystem && q.Name == p.Name && q.Version == p.Version
		}
		if !slices.ContainsFunc(l.Packages, same) && !slices.ContainsFunc(own, same) {
			own = append(own, p)
		}
	}
	t.Logf("%s (%s): %d packages from a registry, %d finds; %d own parts", ref, arch, len(l.Packages), len(bad), len(own))
	for _, name := range find(own) {
		t.Logf("  no find, its own part: %s", name)
	}
	for i, p := range own[:min(len(own), 25)] {
		t.Logf("  own part %d: %s %s (%s) in %s", i+1, p.Name, p.Version, p.Ecosystem, p.Files[0])
	}
	for _, b := range bad {
		t.Errorf("%s brings a package known as malicious: %s", ref, b)
	}
}
