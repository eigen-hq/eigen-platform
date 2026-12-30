package cell

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/scrypt"
	"golang.org/x/crypto/ssh"
)

// The kinds of backup target an admin can set (E-121). Each is an rclone
// backend; the gateway serves it to the apps over S3 whatever it is.
const (
	TargetS3     = "s3"
	TargetSFTP   = "sftp"
	TargetWebDAV = "webdav"
	TargetSMB    = "smb"
)

// Where the gateway and the check Job see an SFTP target's files: the host
// keys the operator read and the private key. rclone.conf names them.
const (
	KnownHostsFile = "/ssh/known_hosts"
	SSHKeyFile     = "/ssh/key"
)

var defaultPort = map[string]int{TargetSFTP: 22, TargetSMB: 445}

// TargetRequest is a backup target an admin asks for. The API takes it as
// JSON; Secret BackupTargetRequest holds it, one key per field (Data,
// RequestFrom). The installer writes S3 fields only, without a type.
// Its values end up in rclone.conf, the gateway's auth proxy and a shell,
// so only plain ones pass Check; passwords go in obscured.
type TargetRequest struct {
	Type string `json:"type,omitempty"` // TargetS3 (default) | TargetSFTP | TargetWebDAV | TargetSMB
	// S3. Endpoint is also WebDAV's URL.
	Endpoint  string `json:"endpoint,omitempty"`
	Region    string `json:"region,omitempty"`
	Bucket    string `json:"bucket,omitempty"`
	AccessKey string `json:"accessKey,omitempty"`
	SecretKey string `json:"secretKey,omitempty"`
	// SFTP and SMB.
	Host string `json:"host,omitempty"`
	Port int    `json:"port,omitempty"`
	// SFTP, WebDAV and SMB.
	User     string `json:"user,omitempty"`
	Password string `json:"password,omitempty"`
	// SFTP: an OpenSSH or PEM private key without a passphrase.
	PrivateKey string `json:"privateKey,omitempty"`
	// SMB.
	Share  string `json:"share,omitempty"`
	Domain string `json:"domain,omitempty"`
	// WebDAV: nextcloud, owncloud or other.
	Vendor string `json:"vendor,omitempty"`
	Prefix string `json:"prefix,omitempty"`
	// PrivateNetwork lets plain http through, to an address of a private
	// network only (E-68).
	PrivateNetwork bool `json:"privateNetwork,omitempty"`
}

var (
	bucketName  = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)
	regionName  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
	pathPart    = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	credentials = regexp.MustCompile(`^[\x21-\x7e]{1,256}$`) // printable, no spaces
	userName    = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._@+-]{0,63}$`)
	hostName    = regexp.MustCompile(`^([A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?\.)*[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)
	domainName  = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
)

// NewBucket is the name of a bucket the cell makes for itself (E-1327): after
// its domain, with an end nobody else has, since everyone at a storage
// provider shares the names.
func NewBucket(domain string) string {
	name := strings.Trim(notInBucket.ReplaceAllString(strings.ToLower(domain), "-"), "-")
	if len(name) > 40 {
		name = strings.TrimRight(name[:40], "-")
	}
	return strings.TrimPrefix(name+"-backups-", "-") + strings.ToLower(rand.Text()[:6])
}

var notInBucket = regexp.MustCompile(`[^a-z0-9]+`)

// configSyntax holds what rclone's config parser reads as more than the
// value itself: quotes it strips, %(name)s it fills in, comments.
const configSyntax = "\"'`%\\#;"

// Check refuses a request that is incomplete or holds what does not
// belong in rclone.conf, and fills in defaults (type, region, port,
// vendor). The API and the operator both run it.
func (q *TargetRequest) Check() error {
	if q.Type == "" {
		q.Type = TargetS3
	}
	if q.Port == 0 {
		q.Port = defaultPort[q.Type]
	}
	var err error
	switch q.Type {
	case TargetS3:
		err = q.checkS3()
	case TargetSFTP:
		err = q.checkSFTP()
	case TargetWebDAV:
		err = q.checkWebDAV()
	case TargetSMB:
		err = q.checkSMB()
	default:
		return Unfit("This kind of storage is not known | The cell cannot write there. | Choose one from the list. | raw: type: s3, sftp, webdav or smb")
	}
	if err != nil {
		return err
	}
	if q.Prefix != "" {
		if err := checkPath(q.Prefix); err != nil || len(q.Prefix) > 200 {
			return Unfit("This folder does not work | It takes letters, digits, dots, dashes and slashes. | Try one like backups/cell. | raw: prefix")
		}
	}
	return nil
}

// hostRegion is a part of a storage's address that names its region:
// eu-central-3, us-east-1, fsn1.
var hostRegion = regexp.MustCompile(`^([a-z]{2}(-[a-z]+)+-[0-9]{1,3}|[a-z]{3}[0-9])$`)

// regionOf reads the region out of the address, where most companies have it:
// who enters it need not know what a region is (E-1870).
func regionOf(endpoint string) string {
	u, err := url.Parse(endpoint)
	if err != nil {
		return DefaultRegion
	}
	labels := strings.Split(u.Hostname(), ".")
	for _, l := range labels[:max(0, len(labels)-2)] {
		if hostRegion.MatchString(l) {
			return l
		}
	}
	return DefaultRegion
}

func (q *TargetRequest) checkS3() error {
	if err := checkURL(q.Endpoint, false, q.PrivateNetwork); err != nil {
		return err
	}
	q.Endpoint = strings.TrimSuffix(q.Endpoint, "/")
	if q.Region == "" {
		q.Region = regionOf(q.Endpoint)
	}
	if !regionName.MatchString(q.Region) {
		return Unfit("This region does not work | It takes small letters, digits and dashes. | Copy it from your provider's page. It looks like fsn1. | raw: region")
	}
	if !bucketName.MatchString(q.Bucket) || strings.Contains(q.Bucket, "..") {
		return Unfit("This bucket's name does not work | It has 3 to 63 small letters, digits, dots and dashes. | Copy it from your provider's page. | raw: bucket")
	}
	if !credentials.MatchString(q.AccessKey) || !credentials.MatchString(q.SecretKey) ||
		strings.ContainsAny(q.AccessKey+q.SecretKey, configSyntax) {
		return Unfit("This key does not work | It is empty, or something came along when it was copied. | Copy both parts of the key again. | raw: accessKey and secretKey: 1 to 256 printable characters without spaces or any of %s", configSyntax)
	}
	return nil
}

func (q *TargetRequest) checkSFTP() error {
	if err := checkHost(q.Host); err != nil {
		return err
	}
	if err := q.checkLogin(); err != nil {
		return err
	}
	if q.Password == "" && q.PrivateKey == "" {
		return Unfit("The password or key is missing | The storage lets nobody in without one. | Enter one of the two.")
	}
	if q.PrivateKey == "" {
		return nil
	}
	if len(q.PrivateKey) > 16<<10 {
		return Unfit("This is no private key | It is far too long for one. | Choose the key's file again. | raw: privateKey: at most 16 KiB")
	}
	_, err := ssh.ParsePrivateKey([]byte(q.PrivateKey))
	var protected *ssh.PassphraseMissingError
	switch {
	case errors.As(err, &protected):
		return Unfit("This key asks for a password of its own | At night nobody is there to type it. | Make a key without one, only for the backups. | raw: privateKey with a passphrase")
	case err != nil:
		return Unfit("This is no private key | The cell cannot read it. | Paste the whole file, from the first line to the last. | raw: privateKey: OpenSSH or PEM")
	}
	return nil
}

func (q *TargetRequest) checkWebDAV() error {
	if err := checkURL(q.Endpoint, true, q.PrivateNetwork); err != nil {
		return err
	}
	if q.Vendor == "" {
		q.Vendor = "other"
	}
	if q.Vendor != "nextcloud" && q.Vendor != "owncloud" && q.Vendor != "other" {
		return Unfit("This kind of cloud is not known | It can be Nextcloud, ownCloud or another. | Choose one. | raw: vendor")
	}
	if q.Password == "" {
		return Unfit("The password is missing | The storage lets nobody in without one. | Enter it.")
	}
	return q.checkLogin()
}

// SMB carries the files in the clear unless both sides turn on encryption,
// and its port is no place for the internet: a private address only, as
// plain http (E-68).
func (q *TargetRequest) checkSMB() error {
	ip, err := netip.ParseAddr(q.Host)
	if err != nil || !privateAddr(ip) {
		return Unfit("This address does not work for a network drive | The cell goes only to one in your own network, as the way there is not safe on the internet. | Enter its number, such as 192.168.1.20. | raw: host: SMB only to a private IP address (10/8, 172.16/12, 192.168/16, loopback, link-local, 100.64/10, fc00::/7)")
	}
	if q.Password == "" {
		return Unfit("The password is missing | The storage lets nobody in without one. | Enter it.")
	}
	if err := q.checkLogin(); err != nil {
		return err
	}
	if q.Domain != "" && !domainName.MatchString(q.Domain) {
		return Unfit("This Windows domain does not work | It takes letters, digits, dots and dashes. | Leave it empty if you are not sure. | raw: domain")
	}
	if len(q.Share) > 80 || !pathPart.MatchString(q.Share) || q.Share == "." || q.Share == ".." {
		return Unfit("This name of the shared folder does not work | It takes letters, digits, dots and dashes. | Enter only its name, not the whole path. | raw: share")
	}
	return nil
}

// checkLogin checks the user and the password of a login, and the port
// where there is one. rclone.conf holds the password obscured, so any
// character but control characters may be in it.
func (q *TargetRequest) checkLogin() error {
	if q.Type != TargetWebDAV && (q.Port < 1 || q.Port > 65535) {
		return Unfit("This port does not work | It is a number from 1 to 65535. | Leave it empty for the usual one.")
	}
	if !userName.MatchString(q.User) {
		return Unfit("This user name does not work | It takes letters, digits and the signs . _ @ + - . | Copy it from your storage's page. | raw: user")
	}
	if q.Password != "" && (utf8.RuneCountInString(q.Password) > 256 || !utf8.ValidString(q.Password) ||
		strings.ContainsFunc(q.Password, func(r rune) bool { return r < ' ' || r == 0x7f })) {
		return Unfit("This password does not work | It is too long, or something came along when it was copied. | Type it again. | raw: password: at most 256 characters, without control characters")
	}
	return nil
}

// checkURL lets an http or https URL through without user, query or
// fragment, and with a path only if path is set; plain http only as
// CheckBackupEndpoint allows it.
func checkURL(raw string, path, privateNetwork bool) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (!path && u.Path != "" && u.Path != "/") ||
		len(raw) > 256 || strings.ContainsFunc(raw, func(r rune) bool { return r <= ' ' || r >= 0x7f }) || strings.ContainsAny(raw, configSyntax) {
		if path {
			return Unfit("This address does not work | It is no address of a cloud folder. | Copy it from your cloud's settings. It looks like https://cloud.example.com/remote.php/dav/files/backup/. | raw: endpoint")
		}
		return Unfit("This address does not work | It is no address of a storage, or has too much behind it. | Copy it from your provider's page. It looks like https://fsn1.your-objectstorage.com. | raw: endpoint")
	}
	return CheckBackupEndpoint(raw, privateNetwork)
}

func checkHost(h string) error {
	if ip, err := netip.ParseAddr(h); err == nil && ip.Zone() == "" {
		return nil
	}
	if len(h) > 253 || !hostName.MatchString(h) {
		return Unfit("This address does not work | It is no name of a server. | Copy it from your provider's page. It looks like u123456.your-storagebox.de. | raw: host")
	}
	return nil
}

func checkPath(p string) error {
	for _, part := range strings.Split(p, "/") {
		if !pathPart.MatchString(part) || part == "." || part == ".." {
			return fmt.Errorf("bad path part %q", part)
		}
	}
	return nil
}

// BackupFolder is the folder of the cell with this backup key: name, its domain
// or what a person typed, and a mark of the key (E-1784). A cell that moved has
// the domain of the one before but another key, which opens nothing of the
// other's, so each needs a folder; a lost cell's key leads back to its own. The
// mark costs a guess of the key as much as a file in there does. The installer
// makes the same one (own_backup_folder); both test testdata/folders.txt.
func BackupFolder(name, key string) (string, error) {
	mark, err := scrypt.Key([]byte(key), []byte("cell-backup-folder"), 1<<14, 8, 1, 3)
	return name + "-" + hex.EncodeToString(mark), err
}

// Root is where in the target the cell's backups go, below prefix.
func (q TargetRequest) Root(prefix string) string {
	base := ""
	switch q.Type {
	case TargetS3, "":
		base = q.Bucket
	case TargetSMB:
		base = q.Share
	}
	return strings.Trim(base+"/"+prefix, "/")
}

// Where tells people where root of the target is, without user or secret.
func (q TargetRequest) Where(root string) string {
	switch q.Type {
	case TargetSFTP, TargetSMB:
		return q.Type + "://" + net.JoinHostPort(q.Host, strconv.Itoa(q.Port)) + "/" + root
	}
	// The operator shows it also for a request that failed Check.
	return strings.TrimSuffix(publicURL(q.Endpoint), "/") + "/" + root
}

// Conf is the target's rclone.conf, for a request that passed Check. The
// same request gives the same bytes, so a repeated reconcile changes
// nothing.
func (q TargetRequest) Conf() string {
	opts := []string{"type = " + q.Type}
	switch q.Type {
	case TargetSFTP:
		opts = append(opts, "host = "+q.Host, "user = "+q.User, "port = "+strconv.Itoa(q.Port))
		if q.Password != "" {
			opts = append(opts, "pass = "+Obscure(q.Password))
		}
		if q.PrivateKey != "" {
			opts = append(opts, "key_file = "+SSHKeyFile)
		}
		// Only the host keys the operator read. No remote shell: rclone
		// would probe for one and for checksum commands and keep what it
		// found in its (read-only) conf, so the check and the gateway could
		// differ.
		opts = append(opts, "known_hosts_file = "+KnownHostsFile, "shell_type = none")
	case TargetWebDAV:
		opts = append(opts, "url = "+q.Endpoint, "vendor = "+q.Vendor, "user = "+q.User, "pass = "+Obscure(q.Password))
	case TargetSMB:
		opts = append(opts, "host = "+q.Host, "user = "+q.User, "port = "+strconv.Itoa(q.Port), "pass = "+Obscure(q.Password))
		if q.Domain != "" {
			opts = append(opts, "domain = "+q.Domain)
		}
	default:
		// Byte for byte bootstrap's (no final line break), so that a rerun
		// of it changes nothing.
		opts = append(opts, "provider = Other", "endpoint = "+q.Endpoint, "access_key_id = "+q.AccessKey,
			"secret_access_key = "+q.SecretKey, "region = "+q.Region, "directory_markers = true")
	}
	return "[target]\n" + strings.Join(opts, "\n")
}

// Data is the request as Secret BackupTargetRequest holds it.
func (q TargetRequest) Data() map[string]string {
	port := ""
	if q.Port != 0 {
		port = strconv.Itoa(q.Port)
	}
	return map[string]string{
		"type": q.Type, "endpoint": q.Endpoint, "region": q.Region, "bucket": q.Bucket, "accessKey": q.AccessKey, "secretKey": q.SecretKey,
		"host": q.Host, "port": port, "user": q.User, "password": q.Password, "privateKey": q.PrivateKey,
		"share": q.Share, "domain": q.Domain, "vendor": q.Vendor, "prefix": q.Prefix, "privateNetwork": strconv.FormatBool(q.PrivateNetwork),
	}
}

// RequestFrom reads a request from Secret BackupTargetRequest, whoever
// wrote it; Check comes next.
func RequestFrom(data map[string][]byte) TargetRequest {
	d := func(k string) string { return string(data[k]) }
	q := TargetRequest{
		Type: d("type"), Endpoint: d("endpoint"), Region: d("region"), Bucket: d("bucket"), AccessKey: d("accessKey"), SecretKey: d("secretKey"),
		Host: d("host"), User: d("user"), Password: d("password"), PrivateKey: d("privateKey"),
		Share: d("share"), Domain: d("domain"), Vendor: d("vendor"), Prefix: d("prefix"), PrivateNetwork: d("privateNetwork") == "true",
	}
	if p := d("port"); p != "" {
		var err error
		if q.Port, err = strconv.Atoi(p); err != nil {
			q.Port = -1 // Check refuses it
		}
	}
	return q
}

// obscureKey is rclone's (fs/config/obscure, rclone 1.76.0).
var obscureKey = []byte{
	0x9c, 0x93, 0x5b, 0x48, 0x73, 0x0a, 0x55, 0x4d, 0x6b, 0xfd, 0x7c, 0x63, 0xc8, 0x86, 0xa9, 0x2b,
	0xd3, 0x90, 0x19, 0x8e, 0xb8, 0x12, 0x8a, 0xfb, 0xf4, 0xde, 0x16, 0x2b, 0x8b, 0x95, 0xf6, 0x38,
}

// Obscure is rclone's obscure, the form rclone.conf holds passwords in.
// Anyone with rclone reads them back, so it hides nothing: the conf stays
// a Secret. The IV comes from the value instead of chance, so the same
// request always gives the same conf; rclone takes any IV.
func Obscure(s string) string {
	h := sha256.Sum256([]byte("cell-obscure:" + s))
	return obscure(s, h[:aes.BlockSize])
}

func obscure(s string, iv []byte) string {
	block, err := aes.NewCipher(obscureKey)
	if err != nil {
		panic(err) // a fixed key of a valid size
	}
	out := make([]byte, aes.BlockSize+len(s))
	copy(out, iv)
	cipher.NewCTR(block, iv).XORKeyStream(out[aes.BlockSize:], []byte(s))
	return base64.RawURLEncoding.EncodeToString(out)
}

// Reveal reads back what Obscure wrote; "" for what it did not.
func Reveal(s string) string {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil || len(raw) < aes.BlockSize {
		return ""
	}
	block, err := aes.NewCipher(obscureKey)
	if err != nil {
		panic(err) // a fixed key of a valid size
	}
	out := make([]byte, len(raw)-aes.BlockSize)
	cipher.NewCTR(block, raw[:aes.BlockSize]).XORKeyStream(out, raw[aes.BlockSize:])
	return string(out)
}

// hostKeys tells the SSH host keys in a known_hosts file as type and
// SHA256 fingerprint, the form providers publish them in.
func hostKeys(raw []byte) []string {
	var out []string
	for len(raw) > 0 {
		_, _, key, _, rest, err := ssh.ParseKnownHosts(raw)
		if err != nil {
			break // io.EOF past the last key
		}
		out = append(out, key.Type()+" "+ssh.FingerprintSHA256(key))
		raw = rest
	}
	return out
}
