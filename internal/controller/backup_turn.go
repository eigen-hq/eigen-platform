package controller

import (
	"context"
	"strings"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// How long a backup keeps others from starting beside it (E-1256). Most take
// seconds. One that takes longer reads and sends for hours, and neither the
// rest of the night waits for it nor, much sooner, a person.
const (
	turnFor        = 10 * time.Minute
	turnForAwaited = 2 * time.Minute
)

// inTurn starts what a backup says while it waits for another one.
const inTurn = "waiting for the backup of "

// awaited tells whether somebody waits for the backup: a change that begins
// with it, or who pressed Back up now on the app's page. The rest is the
// schedule's, or one of many started together.
func awaited(b *cellv1.Backup) bool {
	return b.Spec.Reason == preChange || strings.HasPrefix(b.Spec.Reason, cellv1.BackupByHand) && b.Labels[cellv1.LabelBatch] == ""
}

// turn says which backup this one waits for before it starts, "" for none.
// Each one makes its database write out what changed and close its log, and
// starts a pod: all of a cell's apps at once kept its first disk so busy that
// Kubernetes lost its own database for a moment (E-1255). One starts after the
// other, and what somebody waits for stands in a line of its own.
func (p *backupPass) turn(ctx context.Context) (string, error) {
	var all cellv1.BackupList
	if err := p.List(ctx, &all, client.UnsafeDisableDeepCopy); err != nil {
		return "", err
	}
	limit := turnFor
	if awaited(p.b) {
		limit = turnForAwaited
	}
	for i := range all.Items {
		o := &all.Items[i]
		if o.Name == p.b.Name || awaited(o) != awaited(p.b) {
			continue
		}
		since := time.Time{}
		switch {
		case o.Status.Phase == cellv1.RunRunning && o.Status.StartedAt != nil:
			since = o.Status.StartedAt.Time
		case o.Status.Phase == "" || o.Status.Phase == cellv1.RunPending:
			// It started a moment ago, and the list does not say so yet.
			since = p.began[o.UID]
		}
		if p.now().Sub(since) < limit {
			return inTurn + called(ctx, p, o.Spec.App), nil
		}
	}
	return "", nil
}

// waitsForTurn tells whether the backup starts as soon as another one ended.
func waitsForTurn(b *cellv1.Backup) bool {
	return b.Status.Phase == cellv1.RunPending && strings.HasPrefix(b.Status.Message, inTurn)
}

// outdated tells whether nobody wants the backup any more now that it could
// start: its app was paused meanwhile, with a backup before, and its database
// sleeps; or the schedule asked for it, and the app fell over while it waited
// for its turn. The schedule asks again once the app runs.
func (p *backupPass) outdated() bool {
	reason := p.b.Spec.Reason
	return reason != preChange && p.app.Spec.Paused || (reason == onSchedule || reason == cellv1.BackupRetry) && waitsForTurn(p.b) && !isReady(p.app)
}
