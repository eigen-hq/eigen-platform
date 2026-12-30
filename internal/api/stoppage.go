package api

import (
	"html/template"
	"net/http"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/say"
)

// stopped is a page for someone the cell had to stop in the browser, outside
// the console: what happened, why, and what to do.
type stopped struct {
	Title string
	Why   string
	Text  []string
	// Code is something to copy (showCode).
	Code string
	// Language is the page's, "" for English.
	Language string
}

// The look of the sign-in pages (deploy/base/identity-theme, E-586) in one
// file that loads nothing. The ingress's own page for a blocked address
// (ban.html in deploy/base/ingress-address.yaml) is the same.
var stoppedPage = template.Must(template.New("stopped").Parse(`<!DOCTYPE html>
<html lang="{{or .Language "en"}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex"><title>{{.Title}}</title>
<style>
*{box-sizing:border-box}
:root{color-scheme:dark light;--bg:#0c0d0f;--ink:#f1f1f3;--mute:#a4a5a9;--glow:#27354d}
@media (prefers-color-scheme:light){:root{--bg:#fdfdff;--ink:#0e0f12;--mute:#595b60;--glow:#dcebfa}}
body{margin:0;min-height:100vh;display:grid;align-content:center;background:radial-gradient(60% 70% at 72% 50%,var(--glow),transparent 72%),var(--bg);color:var(--ink);font:400 1.125rem/1.5 "Plus Jakarta Sans",system-ui,sans-serif}
main{width:min(35rem,100vw - 3rem);margin-left:clamp(1.5rem,7.5vw,8rem);padding:3rem 0}
svg{display:block;width:7.5rem;height:7.5rem;margin:0 0 1.75rem -0.5rem}
h1{margin:0 0 1.25rem;font-size:clamp(2.25rem,4.4vw,3.75rem);line-height:1.05;letter-spacing:-.035em;text-wrap:balance}
code{display:block;margin:0 0 1.25rem;padding:1rem 1.125rem;border-radius:.75rem;background:color-mix(in srgb,var(--ink) 8%,transparent);font:500 1rem/1.6 ui-monospace,monospace;overflow-wrap:anywhere;user-select:all}
p{margin:0 0 0.875rem;color:var(--mute);overflow-wrap:anywhere}.why{color:var(--ink);font-weight:500}
</style></head><body><main>
<svg viewBox="0 0 160 160" aria-hidden="true"><defs><linearGradient id="g" gradientUnits="userSpaceOnUse" x1="20" y1="0" x2="140" y2="0"><stop stop-color="#4fb0e8"/><stop offset=".45" stop-color="#b68be8"/><stop offset=".75" stop-color="#ee7f9c"/><stop offset="1" stop-color="#f0a03c"/></linearGradient></defs><g fill="url(#g)" transform="rotate(-9 80 80)"><rect x="37" y="40" width="26" height="45" rx="13"/><rect x="93" y="40" width="26" height="45" rx="13"/><path d="M44 140 78 131 112 139" fill="none" stroke="url(#g)" stroke-width="15" stroke-linecap="round" stroke-linejoin="round"/></g></svg>
<h1>{{.Title}}</h1>
{{with .Why}}<p class="why">{{.}}</p>{{end}}
{{with .Code}}<code tabindex="0">{{.}}</code>{{end}}
{{range .Text}}<p>{{.}}</p>{{end}}
</main></body></html>
`))

// answer sends the page in the language of the browser (E-1130).
func (p stopped) answer(w http.ResponseWriter, r *http.Request, status int) error {
	if l := cell.LanguageOf(r.Header.Get("Accept-Language")); say.Knows(l, p.Title) {
		text := make([]string, 0, len(p.Text)+1)
		for _, t := range p.Text {
			text = append(text, say.In(l, t))
		}
		why := say.In(l, p.Why)
		if p.Why != "" && !say.Knows(l, p.Why) {
			text, why = append(text, say.In(l, "For technicians:")+" "+p.Why), ""
		}
		p = stopped{Title: say.In(l, p.Title), Why: why, Text: text, Code: p.Code, Language: l}
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	saidIn(w, p.Language)
	w.WriteHeader(status)
	return stoppedPage.Execute(w, p)
}
