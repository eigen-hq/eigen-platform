package api

import (
	"cmp"
	"context"
	"embed"
	"html/template"
	"net/http"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/say"
)

// The papers a person takes out of the cell and reads without it: the
// emergency sheet and the summary of the audit evidence. Each has its look
// once and its words once per language, whole pages of them, so whoever
// translates one reads it as it is held in hand (E-1134).
//
//go:embed papers/*.html
var papersHTML embed.FS

// paper is papers/<name>.html with its words by language, "" for English.
// Beside funcs its words have say, for what the platform itself wrote. look is
// the page it takes its look from.
func paper(look, name string, funcs func(lang string) template.FuncMap) map[string]*template.Template {
	in := map[string]*template.Template{}
	for _, lang := range append(say.Languages(), "") {
		t := template.New(look + ".html").Funcs(template.FuncMap{
			"lang":   func() string { return cmp.Or(lang, "en") },
			"say":    func(text string) string { return say.In(lang, text) },
			"copied": func() string { return say.In(lang, "Copied") },
		})
		if funcs != nil {
			t.Funcs(funcs(lang))
		}
		in[lang] = template.Must(t.ParseFS(papersHTML, "papers/"+look+".html", "papers/"+name+"."+cmp.Or(lang, "en")+".html"))
	}
	return in
}

// paperLanguage is what a paper is written in: the company's language, since
// somebody else may hold it on the day it is needed, else that of the page
// it is made on. "" is English.
func (s *Server) paperLanguage(ctx context.Context, w http.ResponseWriter) (string, error) {
	lang, err := cell.ReadCompanyLanguage(ctx, s.Kube)
	if err != nil {
		return "", err
	}
	if lang = cmp.Or(lang, saysIn(w)); !say.Speaks(lang) {
		return "", nil
	}
	return lang, nil
}
