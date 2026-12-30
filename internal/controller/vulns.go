package controller

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/oci"
	"github.com/eigen-hq/eigen-platform/internal/vulns"
)

// VulnChecker scans the images the apps run for known vulnerabilities
// (E-606): it copies the database into the cell each night, scans every
// image's SBOM against it (the malware check stores one when it reads an
// image, E-463) and writes what it found to each app's status. Jobs only,
// one at a time, in the build namespace's sandbox.
type VulnChecker struct {
	Client client.Client
	// Reader reads ConfigMaps and pods uncached.
	Reader  client.Reader
	Builder *Builder
	Catalog fs.FS
	Now     func() time.Time
	// Report reads an image's last report, nil without one; SBOM says
	// whether an image has an SBOM. Tests replace them.
	Report func(ctx context.Context, tag string) (*vulns.Report, error)
	SBOM   func(ctx context.Context, tag string) (bool, error)

	// reports are what the registry holds, by digest. Between two passes they
	// are without the holes, as MalwareChecker.lists.
	reports map[string]*vulns.Report
	sboms   map[string]bool   // by digest, once one is there
	checked map[string]string // by app UID: what its status says
	busy    bool              // a Job runs
	// failed holds, by digest, the size of the smallest scan that failed
	// with the image in it: the next takes half as many, so one image a
	// scan cannot finish holds back no other.
	failed map[string]int
}

const (
	vulnEvery = 5 * time.Minute
	// vulnAt is when the database is copied each night, in the cell's time
	// zone: after the malware check's refresh (malwareAt).
	vulnAt    = 3 * time.Hour
	vulnDBJob = "cell-vuln-db"
	vulnJob   = "cell-vulns"
	// maxScanImages is the most images one scan takes.
	maxScanImages = 40
)

var (
	// labelVulnJob marks the checker's Jobs: db, or scan.
	labelVulnJob = cellv1.GroupVersion.Group + "/vulns"
	// annotationImages on a scan Job names the digests it scans.
	annotationImages = cellv1.GroupVersion.Group + "/images"
)

func (c *VulnChecker) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

func (c *VulnChecker) Start(ctx context.Context) error {
	return againAfter(ctx, func() time.Duration {
		if c.busy {
			return malwareReading
		}
		return vulnEvery
	}, "vulnerability scan", c.Run)
}

// Run is one pass: the database, the scan, the apps.
func (c *VulnChecker) Run(ctx context.Context) error {
	st, err := cell.ReadVulnState(ctx, c.Reader)
	if err != nil {
		return err
	}
	before, _ := json.Marshal(st)
	c.busy = false
	errs := []error{c.refresh(ctx, &st), c.check(ctx, &st)}
	if after, err := json.Marshal(st); err != nil {
		errs = append(errs, err)
	} else if string(after) != string(before) {
		cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.VulnStatus}, Data: map[string]string{cell.VulnStatusKey: string(after)}}
		err := c.Client.Update(ctx, cm)
		if apierrors.IsNotFound(err) {
			err = c.Client.Create(ctx, cm)
		}
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// done takes the result of the checker's Job name: nil while it runs or
// there is none.
func (c *VulnChecker) done(ctx context.Context, name string) (job *batchv1.Job, msg string, failed error, err error) {
	var j batchv1.Job
	if err := c.Client.Get(ctx, client.ObjectKey{Namespace: buildNamespace, Name: name}, &j); err != nil || j.DeletionTimestamp != nil {
		return nil, "", nil, client.IgnoreNotFound(err)
	}
	ok, msg, jerr := jobResult(ctx, c.Client, &j)
	if !ok && jerr == nil {
		// One that waits too long for room gives up and says so (E-613).
		why, err := waitedForRoom(ctx, c.Client, &j, c.now())
		if err != nil || why == "" {
			c.busy = true
			return nil, "", nil, err
		}
		return &j, "", roomless(&j, why), client.IgnoreNotFound(c.Client.Delete(ctx, &j, client.PropagationPolicy(metav1.DeletePropagationBackground)))
	}
	if jerr != nil {
		failed = errors.New(cmp.Or(lastLines(msg, 3), jerr.Error()))
	}
	return &j, msg, failed, client.IgnoreNotFound(c.Client.Delete(ctx, &j, client.PropagationPolicy(metav1.DeletePropagationBackground)))
}

// refresh copies the database each night, at once while the cell has none,
// and an hour after a copy that failed. Without an app to scan it does
// neither: the database is 150 MB a night (E-1229).
func (c *VulnChecker) refresh(ctx context.Context, st *cell.VulnState) error {
	job, msg, failed, err := c.done(ctx, vulnDBJob)
	if err != nil || c.busy {
		return err
	}
	if job != nil {
		var meta vulns.Meta
		if failed == nil {
			failed = json.Unmarshal([]byte(msg), &meta)
		}
		if failed != nil {
			st.Error = failed.Error()
		} else {
			st.Database, st.Error = meta.UpdatedAt.UTC(), ""
		}
		return nil
	}
	var apps cellv1.AppList
	if err := c.Client.List(ctx, &apps); err != nil {
		return err
	}
	if !slices.ContainsFunc(apps.Items, func(a cellv1.App) bool { return cell.VulnScanned(&a) }) {
		// The next one starts as on a new cell.
		*st = cell.VulnState{}
		return nil
	}
	now := c.now()
	loc, err := cell.Zone(ctx, c.Client)
	if err != nil {
		return err
	}
	night := lastAt(now, loc, vulnAt)
	if !st.Tried.Before(night) && (st.Error == "" || now.Sub(st.Tried) < time.Hour) {
		return nil
	}
	db := c.Builder.job("", vulnDBJob, 1800, nil, c.Builder.source("vulndb", "vulndb", "/work"))
	db.Labels[labelVulnJob] = "db"
	if err := c.Client.Create(ctx, db); client.IgnoreAlreadyExists(err) != nil {
		return err
	}
	st.Tried, c.busy = now.UTC(), true
	return nil
}

// check takes the scan's result, starts the next one for the images whose
// report is older than the database, and writes each app's status once all
// it runs has a report.
func (c *VulnChecker) check(ctx context.Context, st *cell.VulnState) error {
	if c.reports == nil {
		c.reports, c.sboms, c.checked, c.failed = map[string]*vulns.Report{}, map[string]bool{}, map[string]string{}, map[string]int{}
	}
	job, _, failed, err := c.done(ctx, vulnJob)
	if err != nil {
		return err
	}
	now := c.now()
	if job != nil {
		tags := strings.Fields(job.Annotations[annotationImages])
		for _, tag := range tags {
			delete(c.reports, tag)
			delete(c.failed, tag)
		}
		st.Scanned, st.ScanError = now.UTC(), ""
		if failed != nil {
			st.ScanError = failed.Error()
			for _, tag := range tags {
				if len(tags) > 1 {
					c.failed[tag] = len(tags)
					continue
				}
				// Alone it failed too: it says why until the next
				// database.
				c.reports[tag] = &vulns.Report{Database: st.Database, Scanned: now.UTC(), Unread: "the scan of this image failed: " + failed.Error()}
			}
		}
	}
	var deploys cellv1.DeployList
	var apps cellv1.AppList
	var pods corev1.PodList
	if err := errors.Join(c.Client.List(ctx, &apps), c.Client.List(ctx, &deploys), c.Reader.List(ctx, &pods)); err != nil {
		return err
	}
	entries, err := followedEntries(ctx, c.Reader, c.Catalog, now)
	if err != nil {
		return err
	}
	run, starting := runningImages(pods.Items)
	// An image the malware check could not read has no SBOM either: why
	// is that check's word (E-613).
	mst, err := cell.ReadMalwareState(ctx, c.Reader)
	if err != nil {
		return err
	}
	var errs []error
	seen := map[string]bool{}
	defer c.letGo(seen)
	scan := []string{}
	for i := range apps.Items {
		app := &apps.Items[i]
		if !cell.VulnScanned(app) || starting[Namespace(app.Name)] {
			continue
		}
		refs := run[Namespace(app.Name)]
		if len(refs) == 0 {
			continue
		}
		reports := map[string]vulns.Report{}
		key, whole := "", true
		for _, ref := range refs {
			hex := hexOf(ref)
			if hex == "" {
				reports[ref] = vulns.Report{Unread: "the machine does not say which image it runs"}
				continue
			}
			seen[hex] = true
			rep, need, err := c.state(ctx, hex, st.Database)
			if err != nil {
				errs = append(errs, err)
				whole = false
				continue
			}
			if need && !slices.Contains(scan, hex) {
				scan = append(scan, hex)
			}
			if u, ok := mst.Unread[ref]; ok && rep == nil && !need {
				rep = &vulns.Report{Unread: u.Why, Scanned: u.At}
			}
			if rep == nil {
				whole = false
				continue
			}
			reports[ref] = *rep
			key += fmt.Sprintf(" %s %s", hex, rep.Scanned.Format(time.RFC3339))
		}
		update := ""
		if a := app.DeepCopy(); a.Spec.Source.Image != nil {
			a.Spec.AutoUpdate, a.Status.Phase = true, cellv1.PhaseReady
			if e := cell.CatalogUpdate(a, deploys.Items, entries); e != nil {
				update = e.Spec.Version
			}
		}
		key += " " + update
		if !whole || c.checked[string(app.UID)] == key {
			continue
		}
		if err := c.withHoles(ctx, reports); err != nil {
			errs = append(errs, err)
			continue
		}
		base := app.DeepCopy()
		app.Status.Vulnerabilities = vulnCheck(reports, update)
		if err := c.Client.Status().Patch(ctx, app, client.MergeFrom(base)); err != nil {
			errs = append(errs, client.IgnoreNotFound(err))
			continue
		}
		c.checked[string(app.UID)] = key
	}
	if len(scan) > 0 && !c.busy && !st.Database.IsZero() && (st.ScanError == "" || now.Sub(st.Scanned) >= time.Hour) {
		// Those no scan failed with first; after a failure, half as many.
		slices.SortFunc(scan, func(a, b string) int { return cmp.Or(cmp.Compare(c.failed[a], c.failed[b]), strings.Compare(a, b)) })
		first, n := c.failed[scan[0]], maxScanImages
		if first > 0 {
			n = max(1, first/2)
		}
		end := 0
		for end < len(scan) && end < n && (first > 0 || c.failed[scan[end]] == 0) {
			end++
		}
		errs = append(errs, c.startScan(ctx, scan[:end]))
	}
	return errors.Join(errs...)
}

// withHoles reads the reports again that an earlier pass read and let go of.
func (c *VulnChecker) withHoles(ctx context.Context, reports map[string]vulns.Report) error {
	for ref, r := range reports {
		hex := hexOf(ref)
		if hex == "" || r.Unread != "" || r.Found != nil {
			continue
		}
		rep, err := c.report(ctx, hex)
		if err != nil {
			return err
		}
		if rep == nil {
			delete(c.reports, hex)
			return fmt.Errorf("the vulnerability report of %s is gone", ref)
		}
		reports[ref], c.reports[hex] = *rep, rep
	}
	return nil
}

// letGo keeps of the reports of the images seen when they were made, and
// nothing of the others.
func (c *VulnChecker) letGo(seen map[string]bool) {
	maps.DeleteFunc(c.reports, func(hex string, r *vulns.Report) bool {
		c.reports[hex] = &vulns.Report{Database: r.Database, Scanned: r.Scanned, OS: r.OS, Unread: r.Unread}
		// Why a scan failed stands nowhere else.
		return !seen[hex] && r.Unread == ""
	})
	maps.DeleteFunc(c.sboms, func(hex string, _ bool) bool { return !seen[hex] })
}

// state is what the registry holds of the image with digest hex: its
// report, nil without one, and whether the image needs a scan: it has an
// SBOM and no report from a database as new as db.
func (c *VulnChecker) state(ctx context.Context, hex string, db time.Time) (*vulns.Report, bool, error) {
	rep, ok := c.reports[hex]
	if !ok || rep == nil {
		var err error
		if rep, err = c.report(ctx, hex); err != nil {
			return nil, false, err
		}
		if rep != nil {
			c.reports[hex] = rep
		}
	}
	if rep != nil && !rep.Database.IsZero() && !rep.Database.Before(db) {
		return rep, false, nil
	}
	if !c.sboms[hex] {
		has, err := c.sbom(ctx, hex)
		if err != nil {
			return rep, false, err
		}
		c.sboms[hex] = has
	}
	return rep, c.sboms[hex] && !db.IsZero(), nil
}

func (c *VulnChecker) report(ctx context.Context, tag string) (*vulns.Report, error) {
	if c.Report != nil {
		return c.Report(ctx, tag)
	}
	f, err := c.Builder.Registry.File(ctx, cell.VulnReports, tag, cell.VulnReportType)
	if errors.Is(err, oci.ErrPermanent) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	var r vulns.Report
	if err := json.NewDecoder(f).Decode(&r); err != nil {
		return nil, fmt.Errorf("vulnerability report %s: %w", tag, err)
	}
	return &r, nil
}

func (c *VulnChecker) sbom(ctx context.Context, tag string) (bool, error) {
	if c.SBOM != nil {
		return c.SBOM(ctx, tag)
	}
	f, err := c.Builder.Registry.File(ctx, cell.SBOMs, tag, cell.SBOMType)
	if errors.Is(err, oci.ErrPermanent) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, f.Close()
}

// startScan starts the Job that scans the images with these digests.
func (c *VulnChecker) startScan(ctx context.Context, tags []string) error {
	b := c.Builder
	// The scan of the 1.1 GB assistant image's SBOM took 360 MiB.
	job := withMemory(b.job("", vulnJob, 1800, []corev1.Container{b.source("fetch", append([]string{"vulnfetch", "/work"}, tags...)...), b.trivy("scan", vulns.ScanScript)},
		b.source("store", append([]string{"vulns", "/work"}, tags...)...)), scanMemory, scanMemory)
	job.Labels[labelVulnJob] = "scan"
	job.Annotations = map[string]string{annotationImages: strings.Join(tags, " ")}
	if err := c.Client.Create(ctx, job); client.IgnoreAlreadyExists(err) != nil {
		return err
	}
	c.busy = true
	return nil
}

// vulnCheck is an app's status from the reports of the images it runs.
func vulnCheck(reports map[string]vulns.Report, update string) *cellv1.VulnCheck {
	out := &cellv1.VulnCheck{Update: update}
	for ref, r := range reports {
		if r.Scanned.After(out.At.Time) {
			out.At = metav1.NewTime(r.Scanned)
		}
		if !r.Database.IsZero() && (out.Database == nil || r.Database.Before(out.Database.Time)) {
			out.Database = ptr(metav1.NewTime(r.Database))
		}
		img := cellv1.VulnImage{Image: ref, OS: r.OS, Unread: r.Unread}
		img.Counts, img.Fixable = vulns.Count(vulns.Group(map[string]vulns.Report{ref: r}))
		out.Images = append(out.Images, img)
	}
	slices.SortFunc(out.Images, func(a, b cellv1.VulnImage) int { return strings.Compare(a.Image, b.Image) })
	out.Counts, out.Fixable = vulns.Count(vulns.Group(reports))
	return out
}
