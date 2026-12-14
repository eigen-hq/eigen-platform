package cell

import "testing"

func TestCompanyName(t *testing.T) {
	if n, why := CompanyName("  Mueller Bau GmbH "); n != "Mueller Bau GmbH" || why != "" {
		t.Errorf("%q, %q", n, why)
	}
	for _, bad := range []string{"a\nb", string(make([]rune, 101))} {
		if _, why := CompanyName(bad); why == "" {
			t.Errorf("%q passed", bad)
		}
	}
}
