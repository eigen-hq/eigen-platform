package perf

import (
	"strings"
	"testing"
)

// What is over its limit, has none, or is no longer measured fails the run
// and says where to look.
func TestJudge(t *testing.T) {
	file := []byte(`{"measures": [{"key": "cluster", "says": "calls to the cluster", "look": "kept.go"}, {"key": "median", "says": "ms"}],
		"sections": [{"key": "routes", "all": {"max": {"median": 100}}, "each": {"/a": {"max": {"cluster": 1}, "why": "from memory"}, "/b": {"max": {"cluster": 2}}}}]}`)
	row := func(name string, cluster, median float64) Row {
		return Row{Section: "routes", Name: name, Got: map[string]float64{"cluster": cluster, "median": median}}
	}
	for name, c := range map[string]struct {
		rows []Row
		says []string
	}{
		"within":       {[]Row{row("/a", 1, 100), row("/b", 0, 1)}, nil},
		"over":         {[]Row{row("/a", 3, 1), row("/b", 2, 250)}, []string{"/a calls to the cluster: 3, at most 1 allowed (2 too many). from memory", "/b ms: 250, at most 100 allowed"}},
		"without one":  {[]Row{row("/a", 1, 1), row("/b", 1, 1), row("/c", 4, 1)}, []string{"/c calls to the cluster: 4, and no limit yet"}},
		"not measured": {[]Row{row("/a", 1, 1)}, []string{"/b : has a limit in " + LimitsPath + " but was not measured"}},
		"nowhere":      {[]Row{{Section: "elsewhere", Name: "/a"}}, []string{"the run : 0 of 1 measurements"}},
		"nothing":      {nil, []string{"the run : 0 of 0 measurements"}},
	} {
		r, err := judge(file, c.rows)
		if err != nil {
			t.Fatal(err)
		}
		if r.OK != (len(c.says) == 0) || len(r.Broken) != len(c.says) {
			t.Errorf("%s: %v %q", name, r.OK, r.Broken)
			continue
		}
		for i, want := range c.says {
			b := r.Broken[i]
			if got := b.Name + " " + b.Measure + ": " + b.Says; !strings.HasPrefix(got, want) {
				t.Errorf("%s: says %q, want %q", name, got, want)
			}
		}
	}
	// The real limits are read, and the pages they are for.
	if _, err := Judge(nil); err != nil {
		t.Error(err)
	}
	if _, err := Reads("../.."); err != nil {
		t.Error(err)
	}
}
