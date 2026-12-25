package signin

import (
	"os"
	"testing"
)

// The end-to-end tests run on a real cell only, so a page of the theme that
// loses a field they fill in shows here first.
func TestPagesOfTheTheme(t *testing.T) {
	for file, want := range map[string]struct {
		by     string
		fields []string
	}{
		"login.consent.ftl": {"accept", []string{"code"}},
		"login.totp.ftl":    {"totpSecret", []string{"totp", "totpSecret", "userLabel"}},
	} {
		page, err := os.ReadFile("../../../deploy/base/identity-theme/" + file)
		if err != nil {
			t.Fatal(err)
		}
		f := With(string(page), want.by)
		if f == nil || f.Action == "" {
			t.Errorf("%s has no form with %s: %+v", file, want.by, f)
			continue
		}
		for _, name := range want.fields {
			if !f.Fields.Has(name) {
				t.Errorf("%s: no field %s in %v", file, name, f.Fields)
			}
		}
	}
}

func TestWith(t *testing.T) {
	const page = `<form action="/search"><input name="q"></form>
		<form method="post" action="/act?a=1&amp;b=2"><div><input type="hidden" name="code" value="x&quot;y"></div>
		<input type="checkbox" name="stay" value="on"><input type="submit" name="accept" value="Yes"><button name="cancel">No</button></form>`
	f := With(page, "accept")
	if f == nil || f.Action != "/act?a=1&b=2" || f.Fields.Encode() != "code=x%22y" {
		t.Errorf("the form with accept: %+v", f)
	}
	if f := With(page, "password"); f != nil {
		t.Errorf("a form nobody asked for: %+v", f)
	}
}
