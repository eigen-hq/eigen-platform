package cell

import "testing"

func TestParseSize(t *testing.T) {
	for in, want := range map[string]string{"8 GB": "8Gi", "8gb": "8Gi", " 512 MB ": "512Mi", "1.5 GB": "1536Mi", "2 TiB": "2Ti", "8Gi": "8Gi", "100k": "100k"} {
		q, err := ParseSize(in)
		if err != nil || q.String() != want {
			t.Errorf("%q: %v %v, want %s", in, q.String(), err, want)
		}
	}
	for _, in := range []string{"", "eight", "0 GB", "-1Gi", "8 PB"} {
		if _, err := ParseSize(in); err == nil {
			t.Errorf("%q: no error", in)
		}
	}
}
