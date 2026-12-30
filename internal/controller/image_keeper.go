package controller

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/oci"
)

const (
	// lastBuilds is how many builds, and how many changes, of an app keep their
	// images: what the change before the last put in place, and some to compare.
	lastBuilds = 5
	// comesBack is how long a removed app keeps its own: an upload is nowhere
	// else.
	comesBack = 30 * 24 * time.Hour
	// triedAgain is how long a start of an app that never came to be keeps the
	// files it was sent: as long as it stays on the person's list, where they
	// can try it again with them.
	triedAgain = 7 * 24 * time.Hour
)

// ImageKeeper lets go of what the cell built and nothing can bring back any
// more (E-1057): the images of own apps and the sources they came from. The
// registry frees their room by itself, an hour after nothing names it.
type ImageKeeper struct {
	Client client.Client
	// Reader reads a change with all its texts, which may name an image: the
	// cache holds it without the long ones.
	Reader client.Reader
	// Registry signs in as the keeper, the one account that deletes.
	Registry *oci.Registry
}

func (k *ImageKeeper) Start(ctx context.Context) error {
	return again(ctx, 24*time.Hour, "letting go of old images of own apps", func(ctx context.Context) error { return k.Pass(ctx, time.Now()) })
}

// Pass looks once. What went on an earlier day is asked for again and is no
// error.
func (k *ImageKeeper) Pass(ctx context.Context, now time.Time) error {
	old, err := k.old(ctx, now)
	for _, d := range old {
		if err := k.drop(ctx, d); err != nil {
			return err
		}
	}
	return err
}

// drop deletes what deploy d put into the registry: its image and its source,
// the files a person sent included. The names are the deploy's own, so an
// image another deploy made the same stays under that one's.
func (k *ImageKeeper) drop(ctx context.Context, d *cellv1.Deploy) error {
	if d.Spec.Start != nil {
		if err := k.Registry.Delete(ctx, "apps/"+d.Spec.Start.Name, d.Name); err != nil {
			return err
		}
	}
	tags, err := k.Registry.Tags(ctx, "sources/"+d.Name)
	for _, t := range tags {
		if err := k.Registry.Delete(ctx, "sources/"+d.Name, t); err != nil {
			return err
		}
	}
	return err
}

// old are the ended deploys whose image and source nothing needs. What an app
// runs, a change that is open, one of its app's last or the one an undo goes
// back from names, and the last builds of an app stay, the latter also for a
// removed app that can come back.
func (k *ImageKeeper) old(ctx context.Context, now time.Time) ([]*cellv1.Deploy, error) {
	var (
		deploys cellv1.DeployList
		apps    cellv1.AppList
		changes cellv1.ChangeRequestList
		backups cellv1.BackupList
	)
	for _, l := range []client.ObjectList{&deploys, &apps, &changes, &backups} {
		if err := k.Client.List(ctx, l); err != nil {
			return nil, err
		}
	}
	back := map[string]bool{} // apps that are there, or can come back
	var named strings.Builder
	name := func(v any) error { return json.NewEncoder(&named).Encode(v) }
	for i := range apps.Items {
		back[apps.Items[i].Name] = true
		if err := name(&apps.Items[i]); err != nil {
			return nil, err
		}
	}
	for _, b := range backups.Items {
		back[b.Spec.App] = true
	}
	slices.SortFunc(changes.Items, func(a, b cellv1.ChangeRequest) int { return b.CreationTimestamp.Compare(a.CreationTimestamp.Time) })
	replaced := map[string]*cellv1.ChangeRequest{} // by app, the last that did
	for i := range changes.Items {
		c := &changes.Items[i]
		if at := c.Status.FinishedAt; c.Spec.Action == actionRemove && (!c.Status.Phase.Ended() || at != nil && now.Sub(at.Time) < comesBack) {
			back[c.Spec.App] = true
		}
		if l := replaced[c.Spec.App]; replaces(c) && (l == nil || c.Status.AppliedAt.After(l.Status.AppliedAt.Time)) {
			replaced[c.Spec.App] = c
		}
	}
	for i := range deploys.Items {
		st := deploys.Items[i].Spec.Start
		if st == nil {
			continue
		}
		if _, known := back[st.Name]; !known {
			var err error
			if back[st.Name], err = k.leftData(ctx, st.Name); err != nil {
				return nil, err
			}
		}
	}
	seen := map[string]int{}
	for i := range changes.Items {
		c := &changes.Items[i]
		if seen[c.Spec.App]++; c.Status.Phase.Ended() && (seen[c.Spec.App] > lastBuilds && replaced[c.Spec.App] != c || !back[c.Spec.App]) {
			continue
		}
		whole, err := wholeChange(ctx, apiReader(k.Reader, k.Client), c)
		if apierrors.IsNotFound(err) {
			continue // it left the cluster since
		}
		if err != nil {
			return nil, err
		}
		if err := name(whole); err != nil {
			return nil, err
		}
	}
	slices.SortFunc(deploys.Items, func(a, b cellv1.Deploy) int { return b.CreationTimestamp.Compare(a.CreationTimestamp.Time) })
	var old []*cellv1.Deploy
	built, same := map[string]int{}, map[string]bool{}
	for i := range deploys.Items {
		d, app := &deploys.Items[i], ""
		if d.Spec.Start != nil {
			app = d.Spec.Start.Name
		}
		// One that failed or made the same again takes no other's place. One
		// without an image of its own still has its source here.
		if digest := imageDigest(d); d.Status.Stage == cellv1.DeployReady && (digest == "" || !same[app+digest]) {
			same[app+digest] = true
			built[app]++
		}
		over := slices.Contains([]string{cellv1.DeployReady, cellv1.DeployFailed, cellv1.DeployCancelled}, d.Status.Stage)
		age := now.Sub(d.CreationTimestamp.Time)
		if over && (built[app] > lastBuilds && age > 24*time.Hour || !back[app] && age > triedAgain) {
			old = append(old, d)
		} else if err := name(d); err != nil {
			return nil, err
		}
	}
	all := named.String()
	return slices.DeleteFunc(old, func(d *cellv1.Deploy) bool {
		digest := imageDigest(d)
		return strings.Contains(all, d.Name) || digest != "" && strings.Contains(all, digest)
	}), nil
}

// imageDigest is the digest of the image d built, "" without one. An image of
// someone else's, which many deploys of an app may run (node:22-alpine), is
// none: it says nothing about the source that d alone has here (E-1251).
func imageDigest(d *cellv1.Deploy) string {
	repo, digest, _ := strings.Cut(d.Status.Image, "@")
	if !strings.HasPrefix(repo, appRegistry+"/") {
		return ""
	}
	return digest
}

// replaces tells whether c put another spec in place of its app's and gave it
// more than room (E-942): an undo goes back from the last one that did.
func replaces(c *cellv1.ChangeRequest) bool {
	st := c.Status
	if st.AppliedAt == nil || st.PreviousSpec == nil || st.AppliedGeneration <= st.BaseGeneration {
		return false
	}
	var before cellv1.AppSpec
	return json.Unmarshal(st.PreviousSpec.Raw, &before) != nil || !c.Spec.OnlyGrows(before)
}

// leftData tells whether a removed app left its data behind, which an install
// of its name takes over.
func (k *ImageKeeper) leftData(ctx context.Context, app string) (bool, error) {
	var ns corev1.Namespace
	if err := k.Client.Get(ctx, client.ObjectKey{Name: Namespace(app)}, &ns); err != nil {
		return false, client.IgnoreNotFound(err)
	}
	return ns.Labels[cellv1.LabelRetained] == "true" && ns.DeletionTimestamp.IsZero(), nil
}
