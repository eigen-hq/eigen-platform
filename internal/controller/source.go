package controller

import (
	"context"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// sourceApplies says whether deploy d brings its app a new build that
// applies itself: one a person ran again themselves, whose click is the yes
// (E-690; only an admin starts a company app's), or a run the commit watch
// started for what the app follows (E-385), when the app says apply, or
// leaves it to the cell, whose update settings say apply. Only the API
// writes a deploy, and only the commit watch as the operator.
func sourceApplies(ctx context.Context, c client.Reader, d *cellv1.Deploy) (bool, error) {
	if st := d.Spec.Start; d.Spec.Requester.Kind == "Human" && st != nil && st.Follows != "" && !st.Assistant {
		return true, nil
	}
	u := d.Spec.Updates
	if d.Spec.Requester.Kind != "Operator" || u == nil || u.Apply == cell.SourceWait {
		return false, nil
	}
	if u.Apply == cell.SourceApply {
		return true, nil
	}
	win, err := cell.ReadUpdateWindow(ctx, c)
	return win.SourceUpdates == cell.SourceApply, err
}

// sourceFresh is how long a decision by policy:source holds: the watch
// runs it again with the next commit.
const sourceFresh = time.Hour

// sourcePolicy says why change cr, decided by policy:source, may not run on
// app; "" when it may. The deploy it came from is checked by the caller.
func sourcePolicy(cr *cellv1.ChangeRequest, gone bool, app *cellv1.App, now time.Time) string {
	by := cellv1.PolicySource
	switch {
	case gone || cr.Spec.Action != actionUpdate || cr.Labels[cellv1.LabelDeploy] == "":
		return by + " only updates an installed app from its deploy"
	case app.Spec.Owner != "" || app.Spec.CopyOf != nil:
		return "app " + cr.Spec.App + " is personal or a copy: " + by + " updates company apps"
	case cr.Spec.Approval.AppUID != string(app.UID):
		return "app " + cr.Spec.App + " was installed again after " + by + " decided"
	case cr.Spec.BuildOnly(app) != "":
		return "decided by " + by + ", but " + cr.Spec.BuildOnly(app) + ": an admin decides"
	case cr.Spec.Approval.At == nil || now.Sub(cr.Spec.Approval.At.Time) > sourceFresh:
		return by + " decided too long ago: run it again"
	}
	return ""
}
