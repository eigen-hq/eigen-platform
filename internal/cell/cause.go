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

// chartFence is the rule of the cluster that says what a Helm chart may not do
// (E-1075); a release it refuses names it.
const chartFence = "cell-chart-fence"

// CauseDetails parts a cause in plain words from a tool's own text.
const CauseDetails = " Details: "

var SandboxStops = regexp.MustCompile(strings.Replace(regexp.QuoteMeta(CannotRun), "%s", ".*", 1))

// Part is what of an app is not ready. It starts the app's health message, and
// PlainCause goes by it: one written out by hand there is one people read
// nothing about.
type Part string

const (
	PartCertificate     Part = "certificate"
	PartWorkload        Part = "workload"
	PartHealth          Part = "health check"
	PartDatabase        Part = "database"
	PartCache           Part = "cache"
	PartComputer        Part = "computer"
	PartBucket          Part = "bucket"
	PartMail            Part = "mail"
	PartMailboxes       Part = "mailboxes"
	PartLogin           Part = "login"
	PartLoginProxy      Part = "login proxy"
	PartFront           Part = "in front"
	PartCredentials     Part = "credentials"
	PartAddress         Part = "further address"
	PartCalls           Part = "call server"
	PartCallCertificate Part = "call server certificate"

	// How the clients of the file storage and of the mail server start their errors.
	partStorage    Part = "object storage"
	partMailServer Part = "mail server"
)

// Waits is the health message of an app whose part p is not ready for the
// reason why.
func (p Part) Waits(why string) string { return string(p) + ": " + why }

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
	switch Part(part) {
	case PartCertificate:
		if rest == "being issued" {
			return CertNotYet, ""
		}
		return CertNotIssued, rest
	case PartWorkload:
		if strings.Contains(rest, chartFence) {
			return "its chart wants something of the cell that no app gets, and its settings have to do without", rest
		}
		if why, raw, ok := strings.Cut(rest, CauseDetails); ok {
			return why, raw
		}
		return "its program did not start", rest
	case PartHealth:
		if strings.HasPrefix(rest, "HTTP ") {
			return "its program runs, but answers with an error", rest
		}
		return "its program does not answer", rest
	case PartDatabase:
		if strings.HasPrefix(rest, DatabaseFull) {
			return "its database is full: " + rest, ""
		}
		return "its database did not start", rest
	case PartCache:
		return "its cache did not start", rest
	case PartComputer:
		return "its computer did not start", rest
	case PartBucket, partStorage:
		return "the cell's file storage does not answer", rest
	case PartMail, PartMailboxes, partMailServer:
		return "the cell's mail server did not set up its mail", rest
	case PartLogin:
		return "its sign-in could not be set up", rest
	case PartCredentials:
		return "keys it needs are missing: " + rest, ""
	case PartLoginProxy:
		return "the sign-in in front of it did not start", rest
	case PartFront:
		return "what checks people in front of it did not start", rest
	case PartAddress:
		return "one of its further addresses does not lead to it yet", rest
	case PartCalls:
		return "its server for calls did not start", rest
	case PartCallCertificate:
		return "its server for calls has no certificate yet", rest
	case "":
		return "it did not get ready", ""
	}
	return "it did not get ready", msg
}

// storageCauses are why a place for backups refuses, by what rclone and the
// S3 and SFTP servers answer, the most telling first (E-907).
var storageCauses = []struct {
	is  *regexp.Regexp
	why string
}{
	{regexp.MustCompile(`(?i)AccountProblem|AllAccessDisabled|account.{0,20}(suspended|disabled|blocked)`), "The provider has closed the account there, often because of an unpaid bill. Sign in at the provider and see what it asks for."},
	{regexp.MustCompile(`(?i)QuotaExceeded|quota.{0,20}exceeded|no space left|InsufficientStorage|insufficient storage|disk full|storage ?full`), "It is full. Book more room at the provider, or make some."},
	{regexp.MustCompile(`another cell goes on`), "Another cell goes on with the backups there, so nothing is copied over them. Remove this place, or choose another one."},
	{regexp.MustCompile(`(?i)may not list`), "The key may write there but not list what is there. Give it the right to read, write, list and delete."},
	{regexp.MustCompile(`(?i)InvalidAccessKeyId|SignatureDoesNotMatch|unable to authenticate|401 Unauthorized|InvalidToken|ExpiredToken|logon failure|permission denied \(`), "It does not accept the access key or password. It may have been renewed or deleted there: make a new one at the provider and enter it here."},
	{regexp.MustCompile(`(?i)knownhosts|host key`), "A different server answers there than the one you chose. If it was set up anew, enter it here again; if nobody did that, ask who looks after it."},
	{regexp.MustCompile(`(?i)NoSuchBucket|bucket does not exist|directory not found|no such file or directory|share.{0,20}not found|BAD_NETWORK_NAME`), "The bucket or folder is not there. Check its name, or make it anew at the provider."},
	{regexp.MustCompile(`(?i)AccessDenied|403 Forbidden|permission denied|access is denied`), "The key is known there, but may not write. Give it the right to read, write, list and delete."},
	{regexp.MustCompile(`(?i)x509|certificate`), "The connection to it is not safe: its certificate is not valid. Whoever runs it has to renew that."},
	{regexp.MustCompile(`(?i)no such host|connection refused|connection reset|no route to host|network is unreachable|time(d)? ?out|deadline exceeded|no answer`), "It does not answer. Check that its address is right, that it is switched on and that the cell can reach it."},
}

// StorageCause is why a place for backups did not pass, in words a person can
// act on, then what the tool said as evidence: its end, where the reason
// stands, after a provider's long numbers for the request.
func StorageCause(said string) string {
	why := "It answered with something I cannot place. What it said is in the details."
	for _, c := range storageCauses {
		if c.is.MatchString(said) {
			why = c.why
			break
		}
	}
	if r := []rune(said); len(r) > 300 {
		said = "..." + string(r[len(r)-300:])
	}
	return why + CauseDetails + said
}
