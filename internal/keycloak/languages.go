package keycloak

import (
	"cmp"
	"context"
	"html"
	"net/http"
	"reflect"
	"slices"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// localeAttr is a person's language on their account (E-1130). It is
// Keycloak's own attribute: its pages and mails follow it, it changes when
// somebody picks another language on the sign-in page, and apps get it as
// the claim locale of OpenID Connect.
const localeAttr = "locale"

func (u kuser) language() string { return cell.LanguageOf(first(u.Attributes[localeAttr])) }

// companyRealm is what the realm knows of the company.
type companyRealm struct {
	Languages bool     `json:"internationalizationEnabled"`
	Supported []string `json:"supportedLocales"`
	Default   string   `json:"defaultLocale"`
	// Name is shown as HTML; the pages show the cell's domain without one.
	Name string `json:"displayNameHtml"`
}

// EnsureCompany has the sign-in pages and their mails speak for the company:
// its name on the pages, and the platform's languages, a person's own, else
// their browser's, and where neither is known, as in the first mail to
// someone, the company's. It changes only what is not so yet.
func (c *Client) EnsureCompany(ctx context.Context, name, language string) error {
	var is companyRealm
	if err := c.do(ctx, http.MethodGet, "", nil, &is); err != nil {
		return err
	}
	slices.Sort(is.Supported)
	want := companyRealm{Languages: true, Supported: slices.Sorted(slices.Values(cell.Languages)), Default: cmp.Or(language, cell.Languages[0]), Name: html.EscapeString(name)}
	if reflect.DeepEqual(is, want) {
		return nil
	}
	return c.do(ctx, http.MethodPut, "", want, nil)
}

// SetLanguage keeps the language a person reads on their account.
func (c *Client) SetLanguage(ctx context.Context, username, language string) error {
	u, err := c.user(ctx, username)
	if err != nil {
		return err
	}
	if u.machine() || u.language() == language {
		return nil
	}
	return c.update(ctx, u.ID, func(rep map[string]any) { attributes(rep, map[string]string{localeAttr: language}) })
}
