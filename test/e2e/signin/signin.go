// Package signin reads the identity's pages for the tests that sign in
// without a browser: by the names of their fields, which are Keycloak's, never
// by how they look, which is the theme's (deploy/base/identity-theme).
package signin

import (
	"net/url"
	"strings"

	"golang.org/x/net/html"
)

// Form is a form of a page: where it goes, and its fields with the values the
// page gives them. What a person presses or ticks is not in it.
type Form struct {
	Action string
	Fields url.Values
}

// With is the page's form that has a field or a button of this name; nil when
// none has.
func With(page, name string) *Form {
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		return nil
	}
	for form := range doc.Descendants() {
		if form.Type != html.ElementNode || form.Data != "form" {
			continue
		}
		f, has := &Form{Action: attr(form, "action"), Fields: url.Values{}}, false
		for n := range form.Descendants() {
			field := attr(n, "name")
			if n.Type != html.ElementNode || field == "" || n.Data != "input" && n.Data != "button" {
				continue
			}
			has = has || field == name
			switch kind := attr(n, "type"); {
			case n.Data == "button", kind == "submit", kind == "button", kind == "image", kind == "checkbox", kind == "radio":
			default:
				f.Fields.Set(field, attr(n, "value"))
			}
		}
		if has {
			return f
		}
	}
	return nil
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}
