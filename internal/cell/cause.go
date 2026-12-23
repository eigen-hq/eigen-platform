package cell

import (
	"regexp"
	"strings"
)

// The causes of an app whose certificate the cell could not get. No
// manifest fixes them, so a deploy ends on them instead of asking the
// packer (E-519).
const (
	CertNotYet    = "its certificate is not there yet"
	CertNotIssued = "its certificate was not issued"
)

// CannotRun is what people read of an app the sandbox cannot run, with the
// program's words in it, and the way out. No other manifest helps, so a
// deploy ends with it: SandboxStops finds it in a change's message.
const CannotRun = `The app needs something of the machine that own apps do not get, as they run in a sandbox ("%s"). An admin can run this one as a company app`

// CauseDetails parts a cause in plain words from a tool's own text.
const CauseDetails = " Details: "

var SandboxStops = regexp.MustCompile(strings.Replace(regexp.QuoteMeta(CannotRun), "%s", ".*", 1))

// PlainCause says the cause in an app's health message in plain words
// (E-519): the part of the app that is not ready, and the part's own text
// as raw where it is a tool's, not ours.
func PlainCause(msg string) (why, raw string) {
	part, rest, _ := strings.Cut(msg, ": ")
	if SandboxStops.MatchString(rest) {
		return "its program cannot run in the sandbox. " + rest, ""
	}
	if strings.HasPrefix(rest, "Let's Encrypt") {
		// Already said for people (issueProblem).
		return CertNotYet + ": " + rest, ""
	}
	switch part {
	case "certificate":
		return CertNotIssued, rest
	case "workload":
		if why, raw, ok := strings.Cut(rest, CauseDetails); ok {
			return why, raw
		}
		return "its program did not start", rest
	case "health check":
		if strings.HasPrefix(rest, "HTTP ") {
			return "its program runs, but answers with an error", rest
		}
		return "its program does not answer", rest
	case "database":
		return "its database did not start", rest
	case "cache":
		return "its cache did not start", rest
	case "bucket", "object storage":
		return "the cell's file storage does not answer", rest
	case "mail", "mailboxes", "mail server":
		return "the cell's mail server did not set up its mail", rest
	case "access groups":
		return "its sign-in could not be set up", rest
	case "credentials":
		return "keys it needs are missing: " + rest, ""
	case "login proxy":
		return "the sign-in in front of it did not start", rest
	case "":
		return "it did not get ready", ""
	}
	return "it did not get ready", msg
}
