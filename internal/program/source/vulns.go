package source

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/oci"
	"github.com/eigen-hq/eigen-platform/internal/vulns"
)

// The scan for known vulnerabilities (E-606) in four steps of the build
// Jobs: the nightly copy of the database (vulndb), the SBOM the scanner
// made of an image beside its package list (storeSBOM), the database and
// the SBOMs to scan (vulnfetch), and the reports of the scan (vulns).

const (
	// maxVulnDB is the largest database: 150 MB packed in 2026-12.
	maxVulnDB = 1 << 30
	// maxSBOM is the largest SBOM: a large image's has a few MB.
	maxSBOM = 128 << 20
	// maxVulnReport is the largest report of the scanner read.
	maxVulnReport = 512 << 20
)

// vulnDBSource is where the database comes from; tests set it.
var vulnDBSource = cell.VulnDBSource

// vulndb copies the database into the cell's registry and reports when it
// was built.
func vulndb(ctx context.Context, r *oci.Registry, dir string) error {
	file := filepath.Join(dir, "db.tar.gz")
	f, err := os.Create(file)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(file) }()
	err = (&oci.Resolver{}).Layer(ctx, vulnDBSource, cell.VulnDBLayerType, f, maxVulnDB)
	if err = errors.Join(err, f.Close()); err != nil {
		return fmt.Errorf("fetching the database from %s: %w", vulnDBSource, err)
	}
	meta, err := dbMeta(file)
	if err != nil {
		return err
	}
	f, err = os.Open(file)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	if _, err := r.PushSource(ctx, cell.VulnDB, "latest", cell.VulnDBType, "application/gzip", f, maxVulnDB); err != nil {
		return err
	}
	return report(meta)
}

// dbMeta reads metadata.json of the packed database.
func dbMeta(file string) (vulns.Meta, error) {
	var meta vulns.Meta
	f, err := os.Open(file)
	if err != nil {
		return meta, err
	}
	defer func() { _ = f.Close() }()
	z, err := gzip.NewReader(f)
	if err != nil {
		return meta, fmt.Errorf("the database: %w", err)
	}
	tr := tar.NewReader(z)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return meta, errors.New("the database has no metadata.json")
		}
		if err != nil {
			return meta, fmt.Errorf("the database: %w", err)
		}
		if filepath.Base(h.Name) == "metadata.json" {
			if err := json.NewDecoder(io.LimitReader(tr, maxJSON)).Decode(&meta); err != nil {
				return meta, fmt.Errorf("the database's metadata.json: %w", err)
			}
			if meta.UpdatedAt.IsZero() {
				return meta, errors.New("the database's metadata.json names no build time")
			}
			return meta, nil
		}
	}
}

// storeSBOM stores what the scanner made of the image in dir under tag:
// its SBOM, or a report that says why there is none.
func storeSBOM(ctx context.Context, r *oci.Registry, dir, tag string) error {
	if why, err := os.ReadFile(filepath.Join(dir, "image.tar.unread")); err == nil {
		return storeReport(ctx, r, tag, vulns.Report{Unread: string(why)})
	}
	f, err := os.Open(filepath.Join(dir, "sbom.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return storeReport(ctx, r, tag, vulns.Report{Unread: "the vulnerability scanner could not read it: " + lastLog(filepath.Join(dir, "sbom.log"))})
	}
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	_, err = r.PushSource(ctx, cell.SBOMs, tag, cell.SBOMType, "application/vnd.cyclonedx+json", f, maxSBOM)
	return err
}

func storeReport(ctx context.Context, r *oci.Registry, tag string, rep vulns.Report) error {
	rep.Scanned = time.Now().UTC()
	if rep.Found == nil {
		rep.Found = []vulns.Find{}
	}
	b, err := json.Marshal(rep)
	if err != nil {
		return err
	}
	_, err = r.PushSource(ctx, cell.VulnReports, tag, cell.VulnReportType, "application/json", bytes.NewReader(b), maxScan)
	return err
}

// lastLog is the end of a scanner's log, for a person to read.
func lastLog(file string) string {
	b, err := os.ReadFile(file)
	if err != nil || len(bytes.TrimSpace(b)) == 0 {
		return "it wrote nothing"
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	return strings.Join(lines[max(0, len(lines)-3):], " ")
}

// vulnfetch puts the database into dir/cache/db, where the scanner reads
// it, and the SBOM of each image tag into dir/sbom/<tag>.json. An image
// without one is left out.
func vulnfetch(ctx context.Context, r *oci.Registry, dir string, tags []string) error {
	db := filepath.Join(dir, "cache", "db")
	for _, d := range []string{db, filepath.Join(dir, "sbom"), filepath.Join(dir, "out")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	f, err := r.File(ctx, cell.VulnDB, "latest", cell.VulnDBType)
	if err != nil {
		return fmt.Errorf("the cell's copy of the vulnerability database: %w", err)
	}
	err = unpackDB(f, db)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	for _, tag := range tags {
		if !oci.ValidDigest("sha256:" + tag) {
			return fmt.Errorf("%q is no image digest", tag)
		}
		if err := fetchSBOM(ctx, r, tag, filepath.Join(dir, "sbom", tag+".json")); err != nil {
			return err
		}
	}
	return nil
}

// unpackDB writes trivy.db and metadata.json of the packed database to dir.
func unpackDB(in io.Reader, dir string) error {
	z, err := gzip.NewReader(in)
	if err != nil {
		return fmt.Errorf("the database: %w", err)
	}
	tr := tar.NewReader(z)
	found := 0
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("the database: %w", err)
		}
		name := filepath.Base(h.Name)
		if h.Typeflag != tar.TypeReg || name != "trivy.db" && name != "metadata.json" {
			continue
		}
		out, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		_, err = io.Copy(out, io.LimitReader(tr, 8*maxVulnDB))
		if err = errors.Join(err, out.Close()); err != nil {
			return err
		}
		found++
	}
	if found != 2 {
		return errors.New("the database lacks trivy.db or metadata.json")
	}
	return nil
}

func fetchSBOM(ctx context.Context, r *oci.Registry, tag, file string) error {
	f, err := r.File(ctx, cell.SBOMs, tag, cell.SBOMType)
	if errors.Is(err, oci.ErrPermanent) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	out, err := os.Create(file)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, io.LimitReader(f, maxSBOM))
	return errors.Join(err, out.Close())
}

// vulnReports stores the scanner's report of each image tag that had an
// SBOM, in the platform's short form, and reports when the database was
// built.
func vulnReports(ctx context.Context, r *oci.Registry, dir string, tags []string) error {
	raw, err := os.ReadFile(filepath.Join(dir, "cache", "db", "metadata.json"))
	if err != nil {
		return err
	}
	var meta vulns.Meta
	if err := json.Unmarshal(raw, &meta); err != nil {
		return fmt.Errorf("the database's metadata.json: %w", err)
	}
	n := 0
	for _, tag := range tags {
		if _, err := os.Stat(filepath.Join(dir, "sbom", tag+".json")); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		var rep vulns.Report
		switch b, err := readCapped(filepath.Join(dir, "out", tag+".json"), maxVulnReport); {
		case errors.Is(err, fs.ErrNotExist):
			rep.Unread = "the vulnerability scanner failed: " + lastLog(filepath.Join(dir, "out", tag+".log"))
		case err != nil:
			rep.Unread = err.Error()
		default:
			if rep, err = vulns.FromTrivy(b); err != nil {
				rep = vulns.Report{Unread: err.Error()}
			}
		}
		rep.Database = meta.UpdatedAt
		if err := storeReport(ctx, r, tag, rep); err != nil {
			return err
		}
		n++
	}
	return report(map[string]any{"database": meta.UpdatedAt, "scanned": n})
}

func readCapped(file string, max int64) ([]byte, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, max+1))
	if err == nil && int64(len(b)) > max {
		err = fmt.Errorf("the scanner's report is larger than %d MiB", max>>20)
	}
	return b, err
}
