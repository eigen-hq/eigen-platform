package cell

import (
	"slices"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// A catalog app follows the releases of its image as far as its entry says,
// once they are out long enough (E-640).
func TestFollowReleases(t *testing.T) {
	entry := func(version, tag, follows, days string) *cellv1.App {
		return &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "files", Annotations: map[string]string{cellv1.AnnotationFollows: follows, cellv1.AnnotationFollowsAfter: days}},
			Spec: cellv1.AppSpec{Version: version, Digests: map[string]cellv1.Digest{version: "sha256:own"}, Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "o/files", Tag: tag}}}}
	}
	for _, c := range []struct {
		version, tag string
		tags, want   []string
	}{
		{"3.5.1", "", []string{"3", "3.5", "3.5.10", "3.5.9", "3.5.2-rc.1", "latest", "v3.5.3", "sha256-ab.sig", "3.5.9"}, []string{"3.5.9", "3.5.10"}},
		{"34.0.6", "{{ .app.version }}-apache", []string{"34.0.7-apache", "34.0.8-fpm", "34.0.8", "35.0.1-apache"}, []string{"34.0.7", "35.0.1"}},
		{"1.0.2", "v{{ .app.version }}", []string{"v1.0.3", "1.0.4", "v2026.9.24"}, []string{"1.0.3"}},
		{"26.09.3", "", []string{"26.12.20261215", "26.10.1", "version-26.10.2"}, []string{"26.10.1"}},
	} {
		if got := VersionsIn(entry(c.version, c.tag, FollowsMinor, ""), c.tags); !slices.Equal(got, c.want) {
			t.Errorf("%s %q: %v, want %v", c.version, c.tag, got, c.want)
		}
	}
	for _, c := range []struct {
		rule, v string
		want    bool
	}{
		{FollowsPatch, "3.5.2", true}, {FollowsPatch, "3.6.0", false}, {FollowsMinor, "3.6.0", true}, {FollowsMinor, "4.0.0", false},
		{FollowsReleases, "4.0.0", true}, {FollowsReleases, "3.5.1", false}, {FollowsReleases, "3.4.9", false}, {"", "3.5.2", false},
	} {
		if got := (FollowRule{Follows: c.rule}).Takes("3.5.1", c.v); got != c.want {
			t.Errorf("%s takes %s: %v", c.rule, c.v, got)
		}
	}
	for why, e := range map[string]*cellv1.App{"rule": entry("1.0", "", "all", ""), "days": entry("1.0", "", FollowsMinor, "soon"), "tag": entry("1.0", "stable", FollowsMinor, "")} {
		if _, err := FollowRuleOf(e); err == nil {
			t.Errorf("a wrong %s passes", why)
		}
	}

	now := time.Date(2026, 12, 22, 1, 0, 0, 0, time.UTC)
	found := map[string]Followed{"files": {Releases: []Release{
		{Version: "3.5.2", Digest: "sha256:two", SeenAt: now.Add(-80 * time.Hour)}, {Version: "3.5.3", Digest: "sha256:three", SeenAt: now.Add(-time.Hour)}}}}
	own := []cellv1.App{*entry("3.5.1", "", FollowsMinor, "3")}
	at := func(when time.Time) string {
		e := WithReleases(own, found, when)[0].Spec
		return e.Version + " " + string(e.Digests[e.Version])
	}
	if got := at(now); got != "3.5.2 sha256:two" {
		t.Errorf("now: %s", got)
	}
	if got := at(now.Add(72 * time.Hour)); got != "3.5.3 sha256:three" {
		t.Errorf("three days on: %s", got)
	}
	if own[0].Spec.Version != "3.5.1" || len(own[0].Spec.Digests) != 1 {
		t.Errorf("the catalog's own entry changed: %+v", own[0].Spec)
	}
	own[0].Spec.Version = "3.6.0"
	if got := WithReleases(own, found, now.Add(72*time.Hour))[0].Spec.Version; got != "3.6.0" {
		t.Errorf("the catalog moved past the releases found, and the cell goes back to %s", got)
	}
}
