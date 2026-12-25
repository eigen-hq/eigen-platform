package cell

import (
	"strings"
	"testing"
)

// What storages answer becomes something a person can act on, and keeps the
// evidence (E-907).
func TestStorageCause(t *testing.T) {
	long := "Failed to rcat with 2 errors: last error was: failed to prepare upload: operation error S3: PutObject, https response error StatusCode: 403, RequestID: E3FB9A86D6C2AC02, HostID: " +
		strings.Repeat("RTNGQjlBODZE", 10) + "==, api error SignatureDoesNotMatch: The request signature we calculated does not match the signature you provided."
	for said, want := range map[string]string{
		long: "does not accept the access key",
		"Failed to rcat: InvalidAccessKeyId: The AWS Access Key Id you provided does not exist in our records.": "does not accept the access key",
		"ssh: handshake failed: ssh: unable to authenticate, attempted methods [none password]":                 "does not accept the access key",
		"ssh: handshake failed: knownhosts: key mismatch":                                                       "different server",
		"Failed to rcat: NoSuchBucket: The specified bucket does not exist":                                     "is not there",
		"Failed to rcat: AccessDenied: Access Denied.":                                                          "may not write",
		"the test object is missing from the listing: the key may not list the bucket":                          "not list",
		"Failed to rcat: QuotaExceeded: storage quota exceeded":                                                 "It is full",
		"write /x: no space left on device":                                                                     "It is full",
		"dial tcp: lookup s3.example.com: no such host":                                                         "does not answer",
		"dial tcp 10.0.0.5:22: i/o timeout":                                                                     "does not answer",
		"tls: failed to verify certificate: x509: certificate has expired":                                      "certificate is not valid",
		"something new": "cannot place",
	} {
		why, raw, _ := strings.Cut(StorageCause(said), CauseDetails)
		if !strings.Contains(why, want) || !strings.HasSuffix(said, strings.TrimPrefix(raw, "...")) || len(raw) > 303 || raw != said && said != long {
			t.Errorf("%q: %q, raw %q", said, why, raw)
		}
	}
}
