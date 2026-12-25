package api

import (
	"net/http"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/say"
)

// inLanguage is an answer to somebody whose page is not in English (E-1134):
// what the platform says in it, the fields marked `said`, goes out in their
// language. Agents, assistants and apps get the platform's own words, which
// their instructions and the rest of the API speak too.
type inLanguage struct {
	http.ResponseWriter
	language string
}

func (w *inLanguage) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Flush passes on, so that streams stream.
func (w *inLanguage) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// speaking is w for a request whose page is in another language than English,
// w itself for all others. The language ends with who asks (forWhom).
func speaking(w http.ResponseWriter, r *http.Request) http.ResponseWriter {
	reads := r.Header.Get("Accept-Language")
	if reads == "" || insider(r.Context()) != nil {
		return w
	}
	if l := cell.LanguageOf(reads); say.Speaks(l) {
		return &inLanguage{w, l}
	}
	return w
}

// forWhom takes the language back when no person reads the answer.
func forWhom(w http.ResponseWriter, c *Caller) {
	if s, ok := w.(*inLanguage); ok && (c.Via != "" || c.Role == RoleAgent) {
		s.language = ""
	}
}

// saysIn is the language the platform's own sentences go out in, "" for
// English. What an app is for comes in the reader's language to everyone, also
// through an agent (languageOf).
func saysIn(w http.ResponseWriter) string {
	for {
		if s, ok := w.(*inLanguage); ok {
			return s.language
		}
		in, ok := w.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			return ""
		}
		w = in.Unwrap()
	}
}

// saidIn tells whoever asked, and what keeps answers on the way, which
// language this one is in, and gives it.
func saidIn(w http.ResponseWriter, language string) string {
	w.Header().Add("Vary", "Accept-Language")
	if language != "" {
		w.Header().Set("Content-Language", language)
	}
	return language
}

// wholly is language if all that an error says to a person can be said in it,
// else "". A page that has words of its own for a failure shows these only if
// the answer names its language.
func (b errorBody) wholly(language string) string {
	says := []string{b.Error}
	if b.Detail != "" {
		says = append(says, b.Detail)
	}
	for _, n := range b.Next {
		says = append(says, n.Text)
	}
	for _, s := range says {
		if !say.Knows(language, s) {
			return ""
		}
	}
	return language
}
