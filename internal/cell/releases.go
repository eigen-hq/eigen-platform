package cell

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// Releases is the ConfigMap in SystemNamespace with the releases the
// operator found at the registries of the catalog apps' images (E-640), one
// JSON object of Followed by entry name under ReleasesKey. The operator
// writes it, the API reads it.
const (
	Releases    = "cell-releases"
	ReleasesKey = "releases.json"
)

// Release is a version of a catalog app's image the cell may take.
type Release struct {
	Version string        `json:"version"`
	Digest  cellv1.Digest `json:"digest"`
	// SeenAt is when the cell first saw it: the entry's days count from it,
	// and the digest is the one it had then.
	SeenAt time.Time `json:"seenAt"`
}

// Followed is what the cell knows of the releases of one catalog entry.
type Followed struct {
	LookedAt time.Time `json:"lookedAt"`
	// Error is why the last look failed, "" when it did not.
	Error string `json:"error,omitempty"`
	// Newest is the newest version out, also one the entry's rule leaves to
	// the catalog.
	Newest string `json:"newest,omitempty"`
	// Releases the entry's rule takes, above the entry's own version,
	// oldest first.
	Releases []Release `json:"releases,omitempty"`
}

// How far a catalog entry follows the releases of its image.
const (
	FollowsReleases = "releases"
	FollowsMinor    = "minor"
	FollowsPatch    = "patch"
)

// FollowRule is how a catalog entry follows the releases of its image.
type FollowRule struct {
	// Follows is releases, minor or patch; "" follows none.
	Follows string
	// After is how long a release is out before a cell takes it by itself.
	After time.Duration
}

// FollowRuleOf reads the rule of a catalog entry. A chart follows none: its
// update needs more than a version.
func FollowRuleOf(entry *cellv1.App) (FollowRule, error) {
	r := FollowRule{Follows: entry.Annotations[cellv1.AnnotationFollows]}
	switch r.Follows {
	case "":
		return r, nil
	case FollowsReleases, FollowsMinor, FollowsPatch:
	default:
		return FollowRule{}, fmt.Errorf("catalog entry %s: %s is %q, not releases, minor or patch", entry.Name, cellv1.AnnotationFollows, r.Follows)
	}
	if entry.Spec.Source.Image == nil {
		return FollowRule{}, fmt.Errorf("catalog entry %s: only an image follows its releases", entry.Name)
	}
	if _, _, ok := tagAround(entry); !ok {
		return FollowRule{}, fmt.Errorf("catalog entry %s: its tag %q does not hold the version once", entry.Name, entry.Spec.Source.Image.Tag)
	}
	if d := entry.Annotations[cellv1.AnnotationFollowsAfter]; d != "" {
		days, err := strconv.Atoi(d)
		if err != nil || days < 0 {
			return FollowRule{}, fmt.Errorf("catalog entry %s: %s is %q, not a number of days", entry.Name, cellv1.AnnotationFollowsAfter, d)
		}
		r.After = time.Duration(days) * 24 * time.Hour
	}
	return r, nil
}

// versionInTag is the placeholder of the version in an image's tag.
var versionInTag = regexp.MustCompile(`\{\{-?\s*\.app\.version\s*-?\}\}`)

// tagAround is what stands before and after the version in the tags of the
// entry's image; false when its tag does not hold the version alone.
func tagAround(entry *cellv1.App) (before, after string, ok bool) {
	parts := versionInTag.Split(cmp.Or(entry.Spec.Source.Image.Tag, "{{ .app.version }}"), -1)
	if len(parts) != 2 || strings.Contains(parts[0]+parts[1], "{{") {
		return "", "", false
	}
	return parts[0], parts[1], true
}

// TagOf is the tag of version of the entry's image.
func TagOf(entry *cellv1.App, version string) string {
	before, after, _ := tagAround(entry)
	return before + version + after
}

// plainVersion is a version of numbers alone, as releases have: no
// pre-release, no "latest".
var plainVersion = regexp.MustCompile(`^\d{1,5}(\.\d{1,5})*$`)

// dated says whether version v starts with a year, as builds named by their
// day do ("2026.9.24").
func dated(v string) bool {
	y, _, _ := strings.Cut(v, ".")
	return len(y) == 4 && (strings.HasPrefix(y, "19") || strings.HasPrefix(y, "20"))
}

// VersionsIn are the versions the tags of entry's image name, oldest first:
// those written as the entry writes its own, with as many numbers, so
// "3.5" or "3", which move, count for no "3.5.1", nor does a build named by
// its day ("26.12.20261215", "2026.9.24").
func VersionsIn(entry *cellv1.App, tags []string) []string {
	before, after, ok := tagAround(entry)
	if !ok || !plainVersion.MatchString(entry.Spec.Version) {
		return nil
	}
	dots := strings.Count(entry.Spec.Version, ".")
	var out []string
	for _, t := range tags {
		v, isB := strings.CutPrefix(t, before)
		v, isA := strings.CutSuffix(v, after)
		if isB && isA && plainVersion.MatchString(v) && strings.Count(v, ".") == dots && dated(v) == dated(entry.Spec.Version) {
			out = append(out, v)
		}
	}
	slices.SortFunc(out, func(a, b string) int {
		switch {
		case NewerVersion(a, b):
			return 1
		case NewerVersion(b, a):
			return -1
		}
		return strings.Compare(a, b)
	})
	return slices.Compact(out)
}

// Takes says whether the rule takes version v of an entry at version from.
func (r FollowRule) Takes(from, v string) bool {
	if !NewerVersion(v, from) {
		return false
	}
	a, b := strings.Split(from, "."), strings.Split(v, ".")
	switch r.Follows {
	case FollowsReleases:
		return true
	case FollowsMinor:
		return a[0] == b[0]
	case FollowsPatch:
		return len(a) == len(b) && slices.Equal(a[:len(a)-1], b[:len(b)-1])
	}
	return false
}

// Ready is the newest release of f the rule lets a cell take at now, nil
// for none.
func (r FollowRule) Ready(entry *cellv1.App, f Followed, now time.Time) *Release {
	for i := len(f.Releases) - 1; i >= 0; i-- {
		rel := &f.Releases[i]
		// The catalog may have moved on, or its rule changed, since the look.
		if r.Takes(entry.Spec.Version, rel.Version) && now.Sub(rel.SeenAt) >= r.After {
			return rel
		}
	}
	return nil
}

// ReadReleases is what the operator found; empty before its first look.
func ReadReleases(ctx context.Context, c client.Reader) (map[string]Followed, error) {
	out := map[string]Followed{}
	var cm corev1.ConfigMap
	if err := c.Get(ctx, client.ObjectKey{Namespace: SystemNamespace, Name: Releases}, &cm); err != nil {
		return out, client.IgnoreNotFound(err)
	}
	if raw := cm.Data[ReleasesKey]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &out); err != nil {
			return nil, fmt.Errorf("ConfigMap %s: %w", Releases, err)
		}
	}
	return out, nil
}

// WithReleases are the catalog's entries, each at the newest version cells
// may take at now: its own, or the release its rule lets them take (E-640).
// The entries given stay as they are.
func WithReleases(entries []cellv1.App, found map[string]Followed, now time.Time) []cellv1.App {
	out := slices.Clone(entries)
	for i := range out {
		rule, err := FollowRuleOf(&out[i])
		if err != nil || rule.Follows == "" {
			continue // the catalog's test keeps a wrong rule out
		}
		if rel := rule.Ready(&out[i], found[out[i].Name], now); rel != nil {
			e := &out[i]
			e.Spec.Digests = maps.Clone(e.Spec.Digests)
			if e.Spec.Digests == nil {
				e.Spec.Digests = map[string]cellv1.Digest{}
			}
			e.Spec.Version, e.Spec.Digests[rel.Version] = rel.Version, rel.Digest
		}
	}
	return out
}
