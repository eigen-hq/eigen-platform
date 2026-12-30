package cell

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/s3"
)

// The backup target (E-47). Bootstrap or the operator writes it into Secret
// BackupTargetSecret, which only the backup gateway mounts. An admin asks
// for a new one through the API (Secret BackupTargetRequest); the operator
// checks it and tells what the target is, without its secrets, in
// ConfigMap BackupTargetStatus (key BackupTargetStatusKey), which the API
// serves. The API reads BackupTargetSecret only for the emergency sheet
// (E-905).
const (
	BackupTargetSecret = "backup-target"
	// ExportsKeySecret holds the API's key at the backup gateway to the
	// exports folder beside the cell's own (E-507), whose id is
	// ExportsKeyID; the operator writes it while the cell has a target.
	ExportsKeySecret = "cell-exports-key"
	ExportsKeyID     = "cell-exports"
	// GatewayURL is the backup gateway's S3 endpoint; GatewayRegion the
	// region clients sign for (the gateway takes any).
	GatewayURL            = "http://backup-gateway." + SystemNamespace + ".svc:8080"
	GatewayRegion         = "us-east-1"
	BackupTargetRequest   = "backup-target-request"
	BackupTargetStatus    = "backup-target-status"
	BackupTargetStatusKey = "target.json"
	// The UID of the request the check in BackupTargetStatusKey answers:
	// whoever asked (the installer does) tells its own result by it.
	BackupTargetStatusRequestKey = "request"

	CheckRunning = "checking"
	CheckPassed  = "passed"
	CheckFailed  = "failed"
	// CheckSwitching starts the message of a running check whose target
	// passed and waits to switch: it fails no more.
	CheckSwitching = "the check passed; "

	// DefaultRegion is what bootstrap sets when none is given; S3 clients
	// want one, most providers take any.
	DefaultRegion = "us-east-1"
)

// How long backups are kept (E-174): ConfigMap BackupSettings, key
// RetentionKey, in days; the API writes it, the operator reads it. At
// least a week, the longest schedule, so a weekly app always has one; at
// most a year, which bounds the Backups an hourly app piles up.
const (
	BackupSettings   = "backup-settings"
	RetentionKey     = "retentionDays"
	RetentionDefault = 30
	RetentionMin     = 7
	RetentionMax     = 365
)

// When and by whom the emergency sheet was last made (E-905), in ConfigMap
// BackupSettings; the API writes both.
const (
	SheetAtKey = "sheetAt"
	SheetByKey = "sheetBy"
	// SheetForKey tells what the sheet leads to: the cell's address and the
	// place of the backups with its login. Another of either needs a new sheet.
	SheetForKey = "sheetFor"
	// MovePageKey is what the last page for a move leads to, the same way, and
	// the DNS entries it names, one a line.
	MovePageKey = "movePage"
)

// EmergencySheet tells whether the cell has the page that brings it back.
type EmergencySheet struct {
	// At is when it was last made, nil while nobody did.
	At *time.Time `json:"at,omitempty"`
	By string     `json:"by,omitempty"`
	// Current: it still leads to this cell and its backups.
	Current bool `json:"current"`
}

// How many of an app's newest completed backups stay however old (E-268):
// key KeepCopiesKey of ConfigMap BackupSettings. One at least: the newest
// completed backup may be all an app has while newer ones fail.
const (
	KeepCopiesKey     = "keepCopies"
	KeepCopiesDefault = 3
	KeepCopiesMin     = 1
	KeepCopiesMax     = 100
)

// RetentionDays is the cell's retention in days: RetentionDefault when
// none is set. A value out of bounds fails: pruning must not guess.
func RetentionDays(ctx context.Context, c client.Reader) (int, error) {
	cm, err := backupSettings(ctx, c)
	if err != nil {
		return 0, err
	}
	return backupSetting(cm, RetentionKey, RetentionDefault, RetentionMin, RetentionMax)
}

// Retention is RetentionDays, and how many of each app's newest completed
// backups the cell keeps however old: KeepCopiesDefault when none is set.
func Retention(ctx context.Context, c client.Reader) (days, copies int, err error) {
	cm, err := backupSettings(ctx, c)
	if err != nil {
		return 0, 0, err
	}
	if days, err = backupSetting(cm, RetentionKey, RetentionDefault, RetentionMin, RetentionMax); err != nil {
		return 0, 0, err
	}
	copies, err = backupSetting(cm, KeepCopiesKey, KeepCopiesDefault, KeepCopiesMin, KeepCopiesMax)
	return days, copies, err
}

// backupSettings is ConfigMap BackupSettings, empty while nobody set anything.
func backupSettings(ctx context.Context, c client.Reader) (*corev1.ConfigMap, error) {
	var cm corev1.ConfigMap
	err := c.Get(ctx, client.ObjectKey{Namespace: SystemNamespace, Name: BackupSettings}, &cm)
	return &cm, client.IgnoreNotFound(err)
}

func backupSetting(cm *corev1.ConfigMap, key string, def, lo, hi int) (int, error) {
	if cm.Data[key] == "" {
		return def, nil
	}
	n, err := strconv.Atoi(cm.Data[key])
	if err != nil || n < lo || n > hi {
		return 0, fmt.Errorf("ConfigMap %s: %s is %q, not a number from %d to %d", BackupSettings, key, cm.Data[key], lo, hi)
	}
	return n, nil
}

// BackupTarget is what the cell tells about its backup target.
type BackupTarget struct {
	Configured bool   `json:"configured"`
	Kind       string `json:"kind,omitempty"`     // s3 | sftp | webdav | smb
	Where      string `json:"where,omitempty"`    // for people
	Endpoint   string `json:"endpoint,omitempty"` // S3, or WebDAV's URL
	Region     string `json:"region,omitempty"`
	Bucket     string `json:"bucket,omitempty"`
	Host       string `json:"host,omitempty"` // SFTP, SMB
	Port       int    `json:"port,omitempty"`
	User       string `json:"user,omitempty"` // SFTP, WebDAV, SMB
	Share      string `json:"share,omitempty"`
	Domain     string `json:"domain,omitempty"`
	Vendor     string `json:"vendor,omitempty"`
	// HostKeys are the SSH host keys the cell trusts, as type and SHA256
	// fingerprint: the ones it read at the check (E-121).
	HostKeys []string `json:"hostKeys,omitempty"`
	// Prefix is the path in the target, also without one (the default for
	// the next).
	Prefix    string       `json:"prefix,omitempty"`
	AccessKey string       `json:"accessKey,omitempty"`
	Check     *BackupCheck `json:"check,omitempty"`
	// Recheck is the last check of the target in use, every hour and after
	// a new one passed (E-262); while one runs, the one before.
	Recheck *BackupCheck `json:"recheck,omitempty"`
	// Places hold a copy of the target's backups (E-565); PlaceCheck is
	// the last check of a place an admin added.
	Places     []BackupPlace `json:"places,omitempty"`
	PlaceCheck *BackupCheck  `json:"placeCheck,omitempty"`
	// Sheet is the emergency sheet (E-905), which the API adds; nil while
	// the cell needs none.
	Sheet *EmergencySheet `json:"sheet,omitempty"`
}

// ReadBackupTarget reads what the operator tells about the target; empty
// until it told anything.
func ReadBackupTarget(ctx context.Context, rd client.Reader) (BackupTarget, error) {
	var t BackupTarget
	var cm corev1.ConfigMap
	err := rd.Get(ctx, client.ObjectKey{Namespace: SystemNamespace, Name: BackupTargetStatus}, &cm)
	if raw := cm.Data[BackupTargetStatusKey]; err == nil && raw != "" {
		if err := json.Unmarshal([]byte(raw), &t); err != nil {
			return t, fmt.Errorf("backup target status: %w", err)
		}
	}
	return t, client.IgnoreNotFound(err)
}

// Answered tells whether the target in use passed its last check, and that
// check ended after t.
func (b BackupTarget) Answered(t time.Time) bool {
	c := b.Recheck
	return c != nil && c.State == CheckPassed && c.Target == b.Where && c.At.After(t)
}

// Fails tells whether the target in use failed its last check.
func (b BackupTarget) Fails() bool {
	c := b.Recheck
	return c != nil && c.State == CheckFailed && c.Target == b.Where
}

// The places beyond the target (E-565): Secret BackupPlaces holds each
// one's rclone.conf (key <name>.conf, its remote named "target" as in a
// request) and what people read of it (key <name>.json, a BackupPlace
// without its copy). The operator mirrors the target's folder there after
// the backups; the gateway never reads them.
const (
	BackupPlaces = "backup-places"
	// A place's request is a BackupTargetRequest with these keys too.
	PlaceRequestKey = "place"
	// BucketMakeKey: the bucket is the cell's own, and the check makes it (E-1327).
	BucketMakeKey    = "make"
	PlaceTitleKey    = "title"
	PlaceRemoveKey   = "remove"
	CopyRunning      = "copying"
	CopyDone         = "copied"
	CopyFailed       = "failed"
	maxPlaceTitleLen = 60
)

var placeName = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,28}[a-z0-9])?$`)

// CheckPlace refuses a place's name or title that does not fit.
func CheckPlace(name, title string) error {
	if !placeName.MatchString(name) {
		return Unfit("This name does not work | It takes small letters, digits and dashes, 30 at most. | Try one like office-nas.")
	}
	if utf8.RuneCountInString(title) > maxPlaceTitleLen || strings.ContainsFunc(title, unicode.IsControl) {
		return Unfit("This title does not work | %d characters are the most. | Make it shorter, or type it again.", maxPlaceTitleLen)
	}
	return nil
}

// BackupPlace is a place that holds a copy of every backup in the target
// (E-565): an S3 bucket.
type BackupPlace struct {
	Name      string `json:"name"`
	Title     string `json:"title,omitempty"`
	Where     string `json:"where"`
	Endpoint  string `json:"endpoint,omitempty"`
	Region    string `json:"region,omitempty"`
	Bucket    string `json:"bucket,omitempty"`
	AccessKey string `json:"accessKey,omitempty"`
	// Root is the folder in the place the copy goes to.
	Root string `json:"root"`
	// Local: its endpoint is an address of a private network, such as a
	// machine in the office.
	Local bool       `json:"local,omitempty"`
	Added time.Time  `json:"added"`
	By    string     `json:"by,omitempty"`
	Copy  *PlaceCopy `json:"copy,omitempty"`
	// Late is LateSince as the API tells it, so the console and the
	// health warning read one rule (E-570); never stored.
	Late *time.Time `json:"late,omitempty"`
}

// PlaceCopy is how the copies to a place went.
type PlaceCopy struct {
	// State of the last run: CopyRunning, CopyDone or CopyFailed.
	State   string     `json:"state"`
	Started time.Time  `json:"started"`
	Ended   *time.Time `json:"ended,omitempty"`
	Message string     `json:"message,omitempty" said:"platform"`
	// Copied is when the last run that worked ended, Bytes what the place
	// held then, Holds when it started: every backup that had ended by
	// then is in the place.
	Copied *time.Time `json:"copied,omitempty"`
	Holds  *time.Time `json:"holds,omitempty"`
	Bytes  int64      `json:"bytes,omitempty"`
	// Current: the last run that worked started after the newest backup
	// had ended, so the place holds every backup the target holds.
	Current bool `json:"current"`
	// Behind is when the first backup the place lacks ended, while it is
	// not current (E-570).
	Behind *time.Time `json:"behind,omitempty"`
}

// PlaceLateAfter is how long a place may lack a backup: a night's copy
// takes its time; past it, the cell holds fewer copies than the admin set.
const PlaceLateAfter = 24 * time.Hour

// LateSince is when the place began to lack a backup, if it has lacked
// one for longer than PlaceLateAfter, else zero (E-570): never copied,
// from when it was added.
func (p BackupPlace) LateSince(now time.Time) time.Time {
	since := p.Added
	if c := p.Copy; c != nil {
		if c.Current {
			return time.Time{}
		}
		if c.Behind != nil {
			since = *c.Behind
		}
	}
	if now.Sub(since) <= PlaceLateAfter {
		return time.Time{}
	}
	return since
}

// DescribePlace tells a place from its rclone.conf and the root it copies to.
func DescribePlace(conf, root string) BackupPlace {
	c := rcloneSection(conf, "target")
	p := BackupPlace{Endpoint: publicURL(c["endpoint"]), Region: c["region"], AccessKey: c["access_key_id"], Root: root}
	p.Bucket, _, _ = strings.Cut(root, "/")
	p.Where = strings.TrimSuffix(p.Endpoint, "/") + "/" + root
	if u, err := url.Parse(p.Endpoint); err == nil {
		ip, err := netip.ParseAddr(u.Hostname())
		p.Local = err == nil && privateAddr(ip)
	}
	return p
}

// BackupCheck is the last check of a target an admin asked for.
type BackupCheck struct {
	State   string `json:"state"` // CheckRunning | CheckPassed | CheckFailed
	Message string `json:"message,omitempty" said:"platform"`
	// Target is where the checked target points, also when it failed.
	Target string `json:"target"`
	// Place names the place the check is of; empty for the target (E-565).
	Place string `json:"place,omitempty"`
	// Deletes is what a rule of the bucket's own does to the backups, after
	// "the bucket" (E-1064); empty without one, or when nobody may ask.
	Deletes string `json:"deletes,omitempty"`
	// At: asked at while checking, ended at afterwards.
	At time.Time `json:"at"`
	By string    `json:"by"`
}

// DescribeBackupTarget tells what Secret BackupTargetSecret holds. A target
// is configured iff its rclone.conf is not empty. Secrets stay out.
func DescribeBackupTarget(data map[string][]byte) BackupTarget {
	raw := string(data["rclone.conf"])
	root := string(data["root"])
	t := BackupTarget{Prefix: string(data["prefix"])}
	if strings.TrimSpace(raw) == "" {
		return t
	}
	conf := rcloneSection(raw, "target")
	t.Configured = true
	switch typ := conf["type"]; typ {
	case TargetS3:
		t.Kind, t.Endpoint, t.Region, t.AccessKey = typ, publicURL(conf["endpoint"]), conf["region"], conf["access_key_id"]
		t.Bucket, _, _ = strings.Cut(root, "/")
		t.Where = strings.TrimSuffix(t.Endpoint, "/") + "/" + root
	case TargetSFTP, TargetWebDAV, TargetSMB:
		t.Kind, t.Endpoint, t.Host, t.User, t.Domain, t.Vendor = typ, publicURL(conf["url"]), conf["host"], conf["user"], conf["domain"], conf["vendor"]
		t.Port, _ = strconv.Atoi(conf["port"])
		if typ == TargetSMB {
			t.Share, _, _ = strings.Cut(root, "/")
		}
		t.Where = TargetRequest{Type: typ, Endpoint: t.Endpoint, Host: t.Host, Port: t.Port}.Where(root)
		t.HostKeys = hostKeys(data["knownHosts"])
	}
	return t
}

// BucketRule is what a rule of the bucket's own does to the backups on an S3
// target, whose conf and root are given (E-1064); nil without one. An error:
// the store has no such rules, or does not let this key read them.
func BucketRule(ctx context.Context, conf, root string, hc *http.Client) (*s3.Rule, error) {
	c := rcloneSection(conf, "target")
	if c["type"] != TargetS3 || c["endpoint"] == "" {
		return nil, nil
	}
	bucket, prefix, _ := strings.Cut(root, "/")
	if prefix != "" {
		prefix = strings.TrimSuffix(prefix, "/") + "/"
	}
	return (&s3.Client{URL: c["endpoint"], Region: cmp.Or(c["region"], "us-east-1"), KeyID: c["access_key_id"], Secret: c["secret_access_key"], HTTP: hc}).Takes(ctx, bucket, prefix)
}

// publicURL is a target's URL without user info, query or fragment: a
// conf the installer wrote may hold a password there, and viewers read the
// status. A URL that does not parse is left out.
func publicURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	u.User, u.RawQuery, u.ForceQuery, u.Fragment, u.RawFragment = nil, "", false, "", ""
	return u.String()
}

// privateNetworks are the only places a backup target may be reached over
// plain HTTP, and only when asked for on purpose (E-68): RFC 1918,
// loopback, link-local, CGNAT and IPv6 unique local addresses.
var privateNetworks = []netip.Prefix{
	netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("172.16.0.0/12"), netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("169.254.0.0/16"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("::1/128"), netip.MustParsePrefix("fe80::/10"), netip.MustParsePrefix("fc00::/7"),
}

// CheckBackupEndpoint lets an S3 endpoint through if it is https, or http
// with privateNetwork set and an address of a private network as its host.
// A host name never passes over http: what it resolves to is not known
// here and can change. The installer has the same rule (deploy/lib.sh,
// backup_endpoint_ok); both test testdata/endpoints.txt.
func CheckBackupEndpoint(endpoint string, privateNetwork bool) error {
	u, err := url.Parse(endpoint)
	if err != nil {
		return Unfit("This address does not work | It is no web address. | Copy it from your provider's page. | raw: endpoint")
	}
	switch {
	case u.Scheme == "https":
		return nil
	case u.Scheme != "http":
		return Unfit("This address does not work | It has to start with https://. | Copy it from your provider's page. | raw: endpoint")
	case !privateNetwork:
		return Unfit("This address is not safe | It starts with http://, so others could read your backups on the way. | Use the address with https://. Is the storage in your own network? Then say so below. | raw: endpoint: http only with privateNetwork")
	}
	ip, err := netip.ParseAddr(u.Hostname())
	if err == nil && privateAddr(ip) {
		return nil
	}
	return Unfit("This address is not safe | Without https the storage has to be in your own network, and named by its number. | Enter an address like http://192.168.1.20:9000. | raw: endpoint: http only to a private IP address (10/8, 172.16/12, 192.168/16, loopback, link-local, 100.64/10, fc00::/7)")
}

// privateAddr tells whether ip, without a zone, is in privateNetworks.
func privateAddr(ip netip.Addr) bool {
	if ip.Zone() != "" {
		return false
	}
	ip = ip.Unmap()
	for _, n := range privateNetworks {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// rcloneSection reads the options of one section of an rclone.conf.
func rcloneSection(conf, name string) map[string]string {
	out := map[string]string{}
	in := false
	for _, line := range strings.Split(conf, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "#"), strings.HasPrefix(line, ";"):
		case strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]"):
			in = line == "["+name+"]"
		case in:
			if k, v, ok := strings.Cut(line, "="); ok {
				out[strings.TrimSpace(k)] = strings.TrimSpace(v)
			}
		}
	}
	return out
}

// NamesDNS is the naming service's primary DNS server (E-443), a Deployment
// and Service in SystemNamespace of the cell that runs the service.
const NamesDNS = "cell-names-dns"

// NamesAddressStatus is the ConfigMap in SystemNamespace of a cell with its
// name from a naming service: which address that took last (address,
// address6) and when (at), and why it did not take one since (error, E-449).
const NamesAddressStatus = "cell-names-address"

// NamesSecret, in NamesSecretNamespace, holds the cell's name at the naming
// service: its url, the name's label and the token that points it.
const (
	NamesSecret          = "cell-names"
	NamesSecretNamespace = "cert-manager"
)

// NamesHeld is the key in NamesAddressStatus with the time since when
// another server holds the cell's name: the cell moved there (E-632).
const NamesHeld = "held"

// NamesBackupJob labels the Jobs that copy its zone into the backup target;
// they are the backup's state, which the health check reads.
const NamesBackupJob = "names-backup"

// NamesBackupKey is the naming service's name at the backup gateway: its
// copies live at <root>/apps/cell-names (no app can take a cell- name).
const NamesBackupKey = "cell-names"

// ArchiveHoldsBase tells whether a database's archive in the backup target
// holds a finished base backup, as the archiver last read it there: after
// each one, and every half hour (store is its ObjectStore).
func ArchiveHoldsBase(store *unstructured.Unstructured, archive string) bool {
	at, _, _ := unstructured.NestedString(store.Object, "status", "serverRecoveryWindow", archive, "firstRecoverabilityPoint")
	return archive != "" && at != ""
}

// ArchivePaused, an annotation of a database's Cluster, is when its archive
// paused (RFC 3339): the changes the backup target did not take ran its
// volume full (E-1050).
const ArchivePaused = "cell.internal/archive-paused"

// VersionMoving, an annotation of a database's Cluster, is since when it moves
// to a new major version of PostgreSQL (RFC 3339), and VersionHeld why it
// stays on its own instead: the image it was to get, when that was decided and
// one of the reasons below (E-1431). deploy/lib.sh reads it too.
const (
	VersionMoving = "cell.internal/version-moving"
	VersionHeld   = "cell.internal/version-held"

	HeldBack    = "back"    // the move did not work, it is going back to its own
	HeldFailed  = "failed"  // the move did not work, it runs on its own again
	HeldStandby = "standby" // it serves, but its copy on another machine is away
	HeldArchive = "archive" // the backup target does not take its changes now
	HeldNewer   = "newer"   // it is ahead of the cell's release
)

// HoldVersion is the value of VersionHeld.
func HoldVersion(image string, at time.Time, why string) string {
	return image + " " + at.UTC().Format(time.RFC3339) + " " + why
}

// HeldVersion reads VersionHeld, all empty without it.
func HeldVersion(cluster *unstructured.Unstructured) (image string, at time.Time, why string) {
	f := strings.Fields(cluster.GetAnnotations()[VersionHeld])
	if len(f) != 3 {
		return "", time.Time{}, ""
	}
	at, _ = time.Parse(time.RFC3339, f[1])
	return f[0], at, f[2]
}

// StalledAfter is how long a database's changes may not reach the backup
// target before that counts: a target that restarts, or a network that
// drops, is back within it.
const StalledAfter = time.Hour

// PausedAt is when a database's archive paused, zero while it did not.
func PausedAt(cluster *unstructured.Unstructured) time.Time {
	t, _ := time.Parse(time.RFC3339, cluster.GetAnnotations()[ArchivePaused])
	return t
}

// StalledSince is since when a database's changes do not reach the backup
// target, as CloudNativePG tells it, zero while they do or none archives.
func StalledSince(cluster *unstructured.Unstructured) time.Time {
	if plugins, _, _ := unstructured.NestedSlice(cluster.Object, "spec", "plugins"); len(plugins) == 0 {
		return time.Time{}
	}
	conds, _, _ := unstructured.NestedSlice(cluster.Object, "status", "conditions")
	for _, raw := range conds {
		if c, _ := raw.(map[string]any); c["type"] == "ContinuousArchiving" && c["status"] == "False" {
			t, _ := time.Parse(time.RFC3339, fmt.Sprint(c["lastTransitionTime"]))
			return t
		}
	}
	return time.Time{}
}

// DatabaseFull starts what the cell says of a database that stopped full.
const DatabaseFull = "it ran out of room and stopped"

// RanFull tells whether a database stopped because its volume ran full, as
// CloudNativePG (1.30) calls it.
func RanFull(cluster *unstructured.Unstructured) bool {
	phase, _, _ := unstructured.NestedString(cluster.Object, "status", "phase")
	return phase == "Not enough disk space"
}

// What a restore test says when the app's data did not come back, and what
// its restore says when that were the files (a volume's, the bucket's or a
// dump's) or the app's keys, which lie beside them.
const (
	DataNotBack = "the data could not be restored" + CauseDetails
	OfFiles     = "volumes: "
	OfKeys      = "the app's keys: "
)

// FilesNotBack tells whether t failed because the files of the app's backup
// could not be read back from the backup target (E-1064).
func FilesNotBack(t *cellv1.RestoreTest) bool {
	if t == nil || t.Passed {
		return false
	}
	what, ok := strings.CutPrefix(t.Message, DataNotBack)
	return ok && (strings.HasPrefix(what, OfFiles) || strings.HasPrefix(what, OfKeys))
}
