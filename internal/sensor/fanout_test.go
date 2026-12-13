package sensor

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestFanOut(t *testing.T) {
	var f fan
	for i := range FanOutReport + 20 {
		f.saw(Hit{Rule: RuleFanOut, Container: "scanner", Connection: fmt.Sprintf("203.0.%d.%d:443", i/250, i%250+1)})
	}
	for i := range 50 {
		f.saw(Hit{Rule: RuleFanOut, Container: "shop", Connection: fmt.Sprintf("198.51.100.%d", i+1)})
	}
	// Inside the cell and private networks never count.
	f.saw(Hit{Rule: RuleFanOut, Container: "shop", Connection: "10.42.0.7:5432"})
	if hits := f.due(time.Now()); hits != nil {
		t.Fatalf("before a minute: %v", hits)
	}
	hits := f.due(time.Now().Add(time.Minute))
	if len(hits) != 1 || hits[0].Container != "scanner" || hits[0].Count != FanOutReport+20 || !strings.HasPrefix(hits[0].Connection, "120 servers") {
		t.Fatalf("hits: %+v", hits)
	}
	if hits := f.due(time.Now().Add(2 * time.Minute)); hits != nil {
		t.Fatalf("a new minute starts empty: %v", hits)
	}
}

func TestSockaddr(t *testing.T) {
	v4 := []byte{2, 0, 1, 187, 203, 0, 113, 9, 0, 0, 0, 0, 0, 0, 0, 0}
	if got := sockaddr(v4); got != "203.0.113.9" {
		t.Errorf("v4: %q", got)
	}
	v6 := append([]byte{10, 0, 1, 187, 0, 0, 0, 0}, 0x20, 1, 0x0d, 0xb8, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0)
	if got := sockaddr(v6); got != "2001:db8::1" {
		t.Errorf("v6: %q", got)
	}
	if got := sockaddr([]byte{1, 0, '/', 't'}); got != "" {
		t.Errorf("unix: %q", got)
	}
}
