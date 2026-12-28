package api

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// What an app is for, in the words of whoever reads it (E-1135): the
// catalog's own word comes in every language its entry has, and one a person
// chose stays the way they said it.

// languageKey carries the language an answer is read in.
type languageKey struct{}

// readIn is r's context with the language its answer is read in: what the
// client asks for, else what the person's account says.
func readIn(r *http.Request, c *Caller) context.Context {
	lang := cmp.Or(cell.LanguageOf(r.Header.Get("Accept-Language")), languageOf(r.Context()))
	if lang == "" && c != nil {
		lang = c.Language
	}
	return context.WithValue(r.Context(), languageKey{}, lang)
}

// languageOf is the language the answer of a call is read in, "" for none
// somebody named.
func languageOf(ctx context.Context) string {
	lang, _ := ctx.Value(languageKey{}).(string)
	return lang
}

// entryWords is what a catalog entry says it is for, in lang.
func entryWords(e *cellv1.App, lang string) cellv1.Words {
	w := e.Spec.Words[lang]
	return cellv1.Words{UsedFor: cmp.Or(w.UsedFor, e.Spec.UsedFor), Description: cmp.Or(w.Description, e.Annotations[cellv1.AnnotationDescription])}
}

// appWords reads what installed apps are for, by the catalog's entries.
type appWords []cellv1.App

// of are the words a has in other languages: its own, else those of the entry
// it runs while its word is still the entry's.
func (w appWords) of(a *cellv1.App) map[string]cellv1.Words {
	if len(a.Spec.Words) > 0 {
		return a.Spec.Words
	}
	if a.Spec.UsedFor == "" || slices.Contains(a.Chosen(), "usedFor") {
		return nil
	}
	for i := range w {
		if e := &w[i]; e.Spec.UsedFor == a.Spec.UsedFor && sameSource(&e.Spec, &a.Spec) {
			return e.Spec.Words
		}
	}
	return nil
}

// sealed tells whether what a person keeps only for themselves in a is locked
// with a key only they have: as its manifest says, or its entry's by now.
func (w appWords) sealed(a *cellv1.App) bool {
	return a.Spec.Sealed || slices.ContainsFunc(w, func(e cellv1.App) bool { return e.Spec.Sealed && sameSource(&e.Spec, &a.Spec) })
}

// guests is what someone from outside sees in a and may do there, in lang
// (E-1163). a says it itself, since it comes with the version that keeps it;
// its entry has the same sentence in other languages.
func (w appWords) guests(a *cellv1.App, lang string) string {
	says := a.Spec.Words[lang].Guests
	for i := range w {
		if e := &w[i]; says == "" && a.Spec.Guests != "" && e.Spec.Guests == a.Spec.Guests && sameSource(&e.Spec, &a.Spec) {
			says = e.Spec.Words[lang].Guests
		}
	}
	return cmp.Or(says, a.Spec.Guests)
}

// credentials puts what v says of a's keys into lang (E-1135): in the app's own
// words, else in its entry's while both say the same in English.
func (w appWords) credentials(a *cellv1.App, lang string, v *appView) {
	for i := range v.Credentials {
		c := &v.Credentials[i]
		says := a.Spec.Words[lang].Credentials[c.Name]
		for j := range w {
			e := &w[j]
			if says == (cellv1.CredentialWords{}) && sameSource(&e.Spec, &a.Spec) && slices.ContainsFunc(e.Spec.Needs.Credentials, func(k cellv1.Credential) bool {
				return k.Name == c.Name && k.Description == c.Description && k.Without == c.Without
			}) {
				says = e.Spec.Words[lang].Credentials[c.Name]
			}
		}
		if says.Without != "" && c.Without != "" {
			for j := range v.Without {
				if k := &v.Without[j]; k.Need == "credential" && k.Name == c.Name {
					k.Message = strings.Replace(k.Message, c.Without+":", says.Without+":", 1)
				}
			}
			c.Without = says.Without
		}
		c.Description = cmp.Or(says.Description, c.Description)
	}
}

// usedFor is the short word for what a is for, in lang.
func (w appWords) usedFor(a *cellv1.App, lang string) string {
	return cmp.Or(w.of(a)[lang].UsedFor, a.Spec.UsedFor)
}

// tile is the word an app's tile has in place of its title, in lang: what it
// is for ("Passwords"). "" where the title stands there: the company gave it
// one, it is a person's own, or nobody said what it is for.
func (w appWords) tile(a *cellv1.App, lang string) string {
	word := w.usedFor(a, lang)
	if a.Spec.Owner != "" || word == a.Spec.Title || slices.Contains(a.Chosen(), "title") {
		return ""
	}
	return word
}

// all are the short words for what a is for in every language, each once and
// in lower case: people ask for an app by any of them.
func (w appWords) all(a *cellv1.App) []string {
	out := []string{strings.ToLower(a.Spec.UsedFor)}
	for _, x := range w.of(a) {
		out = append(out, strings.ToLower(x.UsedFor))
	}
	slices.Sort(out)
	return slices.DeleteFunc(slices.Compact(out), func(s string) bool { return s == "" })
}

// oneWord is a change of app where a new word for what it is for takes the
// words of the old one along: said once, it holds in every language.
func oneWord(app *cellv1.App, patch []byte) ([]byte, error) {
	var obj map[string]json.RawMessage
	if len(app.Spec.Words) == 0 || json.Unmarshal(patch, &obj) != nil || obj["usedFor"] == nil || obj["words"] != nil {
		return patch, nil // what is wrong with it, checkPatch says
	}
	obj["words"] = json.RawMessage("null")
	return json.Marshal(obj)
}
