package controller

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/oci"
)

// lastBuilds is how many builds, and how many changes, of an app keep their
// images: what the change before the last put in place, and some to compare.
const lastBuilds = 5

// ImageKeeper lets go of what the cell built and nothing can bring back any
// more (E-1057): the images of own apps and the sources they came from. The
// registry frees their room by itself, an hour after nothing names it.
type ImageKeeper struct {
	Client client.Client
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
// runs, a change that is open or one of its app's last names, and the last
// builds of an app stay, the latter also for a removed app that a backup can
// bring back.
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
	seen := map[string]int{}
	for i := range changes.Items {
		c := &changes.Items[i]
		if seen[c.Spec.App]++; c.Status.Phase.Ended() && (seen[c.Spec.App] > lastBuilds || !back[c.Spec.App]) {
			continue
		}
		if err := name(c); err != nil {
			return nil, err
		}
	}
	slices.SortFunc(deploys.Items, func(a, b cellv1.Deploy) int { return b.CreationTimestamp.Compare(a.CreationTimestamp.Time) })
	var old []*cellv1.Deploy
	built := map[string]int{}
	for i := range deploys.Items {
		d, app := &deploys.Items[i], ""
		if d.Spec.Start != nil {
			app = d.Spec.Start.Name
		}
		if d.Status.Image != "" {
			built[app]++
		}
		over := slices.Contains([]string{cellv1.DeployReady, cellv1.DeployFailed, cellv1.DeployCancelled}, d.Status.Stage)
		if over && now.Sub(d.CreationTimestamp.Time) > 24*time.Hour && (built[app] > lastBuilds || !back[app]) {
			old = append(old, d)
		} else if err := name(d); err != nil {
			return nil, err
		}
	}
	all := named.String()
	return slices.DeleteFunc(old, func(d *cellv1.Deploy) bool {
		_, digest, _ := strings.Cut(d.Status.Image, "@")
		return strings.Contains(all, d.Name) || digest != "" && strings.Contains(all, digest)
	}), nil
}
