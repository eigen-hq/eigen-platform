package cell

import (
	"context"
	"slices"
	"time"

	"golang.org/x/text/language"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// Languages are the ones the platform speaks to people (E-1130), as BCP 47
// tags. The first is spoken where nobody said another.
var Languages = []string{"en", "de"}

// languageNames are Languages as an agent's instructions name them.
var languageNames = map[string]string{"en": "English", "de": "German"}

// LanguageName is a language's name in English, "" for one the platform
// does not speak.
func LanguageName(tag string) string { return languageNames[tag] }

// LanguageOf is the one of Languages that suits somebody best, by what
// their browser says they read (Accept-Language, RFC 9110), their account
// (locale) or anything else with BCP 47 tags; "" for none of them.
func LanguageOf(reads string) string {
	tags, _, err := language.ParseAcceptLanguage(reads)
	if err != nil {
		return ""
	}
	for _, t := range tags {
		if base, _ := t.Base(); slices.Contains(Languages, base.String()) {
			return base.String()
		}
	}
	return ""
}

// languageKey keeps the company's language in Company.
const languageKey = "language"

// Reads is how the company reads what nobody in particular gets: its language
// (E-1130), "" while nobody chose one, and its zone (E-426).
func Reads(ctx context.Context, c client.Reader) (language string, zone *time.Location, err error) {
	if language, err = ReadCompanyLanguage(ctx, c); err == nil {
		zone, err = Zone(ctx, c)
	}
	return language, zone, err
}

// ReadCompanyLanguage is the language of a company's mails to people who
// have none of their own yet, of what the agents write to nobody in
// particular, and of its apps ({{ .cell.language }}); "" while nobody chose
// one.
func ReadCompanyLanguage(ctx context.Context, c client.Reader) (string, error) {
	var cm corev1.ConfigMap
	if err := c.Get(ctx, client.ObjectKey{Namespace: SystemNamespace, Name: Company}, &cm); err != nil && !apierrors.IsNotFound(err) {
		return "", err
	}
	// The installer writes it unchecked: one we do not speak is none.
	return LanguageOf(cm.Data[languageKey]), nil
}
