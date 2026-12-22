package controller

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/url"
	"slices"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/catalog"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/oci"
)

// lookEvery is how often the operator asks a registry for the releases of
// an app's image.
const lookEvery = time.Hour

// followedEntries are the catalog's entries at the newest version the cell
// may take at now (E-640).
func followedEntries(ctx context.Context, c client.Reader, fsys fs.FS, now time.Time) ([]cellv1.App, error) {
	entries, err := catalog.Entries(fsys)
	if err != nil {
		return nil, err
	}
	found, err := cell.ReadReleases(ctx, c)
	if err != nil {
		return nil, err
	}
	return cell.WithReleases(entries, found, now), nil
}

// look asks the registries for new releases of the images of the catalog's
// apps the cell runs (E-640), each once an hour. A tag at the registry is
// the release: it is there once its image is, whatever the project does in
// its repository. One that fails keeps what was found and says why.
func (u *Updater) look(ctx context.Context, now time.Time) error {
	entries, err := catalog.Entries(u.Catalog)
	if err != nil {
		return err
	}
	var apps cellv1.AppList
	if err := u.Client.List(ctx, &apps); err != nil {
		return err
	}
	found, err := cell.ReadReleases(ctx, u.Reader)
	if err != nil {
		return err
	}
	before, err := json.Marshal(found)
	if err != nil {
		return err
	}
	for i := range entries {
		e := &entries[i]
		rule, err := cell.FollowRuleOf(e)
		if err != nil {
			return err
		}
		used := slices.ContainsFunc(apps.Items, func(a cellv1.App) bool {
			img := a.Spec.Source.Image
			return e.Spec.Source.Image != nil && img != nil && img.Repository == e.Spec.Source.Image.Repository && img.Tag == e.Spec.Source.Image.Tag
		})
		if rule.Follows == "" || !used {
			delete(found, e.Name)
			continue
		}
		if f := found[e.Name]; now.Sub(f.LookedAt) >= lookEvery {
			found[e.Name] = u.lookAt(ctx, e, rule, f, now)
		}
	}
	after, err := json.Marshal(found)
	if err != nil || string(after) == string(before) {
		return err
	}
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Releases}, Data: map[string]string{cell.ReleasesKey: string(after)}}
	err = u.Client.Update(ctx, cm)
	if apierrors.IsNotFound(err) {
		err = u.Client.Create(ctx, cm)
	}
	return err
}

// lookAt is what the registry says about the releases of entry e now, f
// what it said before.
func (u *Updater) lookAt(ctx context.Context, e *cellv1.App, rule cell.FollowRule, f cell.Followed, now time.Time) cell.Followed {
	next := cell.Followed{LookedAt: now.UTC(), Newest: f.Newest, Releases: f.Releases}
	tags, resolve := u.Tags, u.Resolve
	if tags == nil {
		tags = (&oci.Resolver{}).Tags
	}
	if resolve == nil {
		resolve = (&oci.Resolver{}).Resolve
	}
	repo := e.Spec.Source.Image.Repository
	list, err := tags(ctx, repo)
	if err != nil {
		next.Error = registryWords(repo, err)
		return next
	}
	versions := cell.VersionsIn(e, list)
	next.Newest = ""
	if n := len(versions); n > 0 {
		next.Newest = versions[n-1]
	}
	// A release its project took back is none any more.
	next.Releases = slices.DeleteFunc(slices.Clone(f.Releases), func(r cell.Release) bool {
		return !rule.Takes(e.Spec.Version, r.Version) || !slices.Contains(versions, r.Version)
	})
	// What came before the one cells take now is behind them.
	if ready := rule.Ready(e, next, now); ready != nil {
		v := ready.Version
		next.Releases = slices.DeleteFunc(next.Releases, func(r cell.Release) bool { return cell.NewerVersion(v, r.Version) })
	}
	for _, v := range slices.Backward(versions) {
		if !rule.Takes(e.Spec.Version, v) {
			continue
		}
		if slices.ContainsFunc(next.Releases, func(r cell.Release) bool { return r.Version == v }) {
			break
		}
		img, err := resolve(ctx, repo+":"+cell.TagOf(e, v))
		if err != nil {
			next.Error = registryWords(repo, err)
			break
		}
		// Not built for every machine yet: the next look asks again.
		if !everywhere(e, img.Platforms) {
			break
		}
		next.Releases = append(next.Releases, cell.Release{Version: v, Digest: cellv1.Digest(img.Digest), SeenAt: now.UTC()})
		break // the newest is enough; the ones between it skips
	}
	return next
}

// registryWords is err of a registry without the address asked, which may be
// a signed one.
func registryWords(repo string, err error) string {
	var u *url.Error
	if errors.As(err, &u) {
		return "the registry of " + repo + " does not answer: " + u.Err.Error()
	}
	return err.Error()
}

// everywhere says whether an image of platforms runs on every architecture
// entry e names.
func everywhere(e *cellv1.App, platforms []string) bool {
	archs := e.Spec.Architectures
	if len(archs) == 0 {
		archs = []cellv1.Architecture{"amd64", "arm64"}
	}
	return !slices.ContainsFunc(archs, func(a cellv1.Architecture) bool { return !slices.Contains(platforms, "linux/"+string(a)) })
}
