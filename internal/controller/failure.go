package controller

import (
	"cmp"
	"strings"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The state a change leaves while it puts the previous version back; the
// end of the rollback says where the app is then (E-519).
const rollingBack = "The platform puts the previous version back."

// subject names what a change does to which app, as a failure's headline
// starts: "The update of Nextcloud".
func subject(cr *cellv1.ChangeRequest, app *cellv1.App) string {
	title := cr.Spec.App
	if app != nil {
		title = cmp.Or(app.Spec.Title, app.Name)
	}
	action := cmp.Or(cr.Spec.Action, actionUpdate)
	if noun, ok := actionNouns[action]; ok {
		action = noun
	}
	return "The " + action + " of " + title
}

// actionNouns are the actions whose name is no noun.
var actionNouns = map[string]string{"remove": "removal", "isolate": "cut-off", "reconnect": "reconnection", "direct": "direct access", "password": "new admin password"}

// notHealthyEither ends the message of a rollback whose previous version
// does not come up either. A certificate holds up both versions alike, so
// restoring a backup would only risk data: the app opens by itself once
// its certificate is there. restored: its data from before came back too,
// so another restore would change nothing.
func notHealthyEither(msg string, restored bool) string {
	end := "The previous version is back, but it is not healthy either. Restore the backup from before the change, or ask an agent."
	if restored {
		end = "The previous version is back with its data from before, but it is not healthy either. Another restore would bring back the same: ask an agent to find out why."
	}
	switch {
	case strings.Contains(msg, cell.CertNotYet):
		end = "The previous version is back and opens by itself once its certificate is there: nothing needs to be done."
	case strings.Contains(msg, cell.CertNotIssued):
		end = "The previous version is back and waits for its certificate too, so a restore would not help: the app's page says what holds the certificate up."
	}
	return strings.Replace(msg, rollingBack, end, 1)
}
