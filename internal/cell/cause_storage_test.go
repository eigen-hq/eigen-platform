package cell

import (
	"strings"
	"testing"
)

// What storages answer becomes something a person can act on, and keeps the
// evidence (E-907).
func TestStorageCause(t *testing.T) {
	for said, want := range map[string]string{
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
		if !strings.Contains(why, want) || raw != said {
			t.Errorf("%q: %q, raw %q", said, why, raw)
		}
	}
}
