package cell

import (
	"fmt"
	"regexp"
	"strings"

	"k8s.io/apimachinery/pkg/api/resource"
)

// sizeWords is a size as people write it: a number and KB, MB, GB or TB.
var sizeWords = regexp.MustCompile(`(?i)^(\d+(?:\.\d+)?)\s*([kmgt])i?b$`)

// ParseSize reads a size as people write it ("8 GB", "512 MB") or as a
// Kubernetes quantity ("8Gi"), so every client may send either. A GB is a
// GiB, as the console shows 8Gi as 8 GB.
func ParseSize(s string) (resource.Quantity, error) {
	t := strings.TrimSpace(s)
	if m := sizeWords.FindStringSubmatch(t); m != nil {
		t = m[1] + strings.ToUpper(m[2]) + "i"
	}
	q, err := resource.ParseQuantity(t)
	if err != nil || q.Sign() <= 0 {
		return resource.Quantity{}, fmt.Errorf("%q is no size, such as 8 GB", s)
	}
	return q, nil
}
