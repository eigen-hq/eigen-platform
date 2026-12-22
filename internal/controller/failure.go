package controller

import (
	"cmp"
	"strings"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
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

// The causes of an app whose certificate the cell could not get. No
// manifest fixes them, so a deploy ends on them instead of asking the
// packer (E-519).
const (
	certNotYet    = "its certificate is not there yet"
	certNotIssued = "its certificate was not issued"
)

// notHealthyEither ends the message of a rollback whose previous version
// does not come up either. A certificate holds up both versions alike, so
// restoring a backup would only risk data: the app opens by itself once
// its certificate is there.
func notHealthyEither(msg string) string {
	end := "The previous version is back, but it is not healthy either. Restore the backup from before the change, or ask an agent."
	switch {
	case strings.Contains(msg, certNotYet):
		end = "The previous version is back and opens by itself once its certificate is there: nothing needs to be done."
	case strings.Contains(msg, certNotIssued):
		end = "The previous version is back and waits for its certificate too, so a restore would not help: the app's page says what holds the certificate up."
	}
	return strings.Replace(msg, rollingBack, end, 1)
}

// plainCause says the cause in an app's health message in plain words
// (E-519): the part of the app that is not ready, and the part's own text
// as raw where it is a tool's, not ours.
func plainCause(msg string) (why, raw string) {
	part, rest, _ := strings.Cut(msg, ": ")
	if sandboxStops.MatchString(rest) {
		return "its program cannot run in the sandbox. " + rest, ""
	}
	if strings.HasPrefix(rest, "Let's Encrypt") {
		// Already said for people (issueProblem).
		return certNotYet + ": " + rest, ""
	}
	switch part {
	case "certificate":
		return certNotIssued, rest
	case "workload":
		return "its program did not start", rest
	case "database":
		return "its database did not start", rest
	case "cache":
		return "its cache did not start", rest
	case "mail", "mailboxes", "mail server":
		return "the cell's mail server did not set up its mail", rest
	case "access groups":
		return "its sign-in could not be set up", rest
	case "credentials":
		return "keys it needs are missing: " + rest, ""
	case "login proxy":
		return "the sign-in in front of it did not start", rest
	case "":
		return "it did not report healthy", ""
	}
	return "it did not report healthy", msg
}
