package cell

import (
	"net/netip"
	"regexp"
	"strings"
)

// notFound is how programs say that a name has no address, with the name:
// Node, Go, curl, Python, PHP, Java, Ruby, Rust, glibc.
var notFound = regexp.MustCompile(`(?i)(?:(?:ENOTFOUND|EAI_AGAIN|getaddrinfo(?: for)?|lookup|resolve host(?:name)?:?|failed to resolve|UnknownHostException:|resolving|host='|name or service not known:?|nodename nor servname provided, or not known:?)\s*\(?["'\x60]?)([a-z0-9][a-z0-9.-]*\.[a-z][a-z0-9-]*)`)

// outsideEnds are names no server on the internet has.
var outsideEnds = regexp.MustCompile(`(?i)\.(local|internal|localhost|lan|home|arpa)\.?$`)

// OutsideName is the server on the internet a line of an app's log says it
// did not find, "" when it says no such thing (E-491).
func OutsideName(line string) string {
	for _, m := range notFound.FindAllStringSubmatch(line, -1) {
		host := strings.ToLower(strings.TrimRight(m[1], "."))
		if _, err := netip.ParseAddr(host); err != nil && !outsideEnds.MatchString(host) {
			return host
		}
	}
	return ""
}
