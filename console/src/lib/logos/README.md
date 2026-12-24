# App logos

Shown in the console next to an app or container of the same Helm chart,
image or name (`src/lib/logos.ts`). A file here wins over the project's mark
from simple-icons (CC0-1.0 drawings; the marks stay their owners'
trademarks), which `logos.ts` imports by name for a curated list of apps and services. The
languages, frameworks, base images, tools and file types a repository names
(E-410) are in `logos-tools.ts` (color and name) and `logos-drawn.ts` (the
drawings, loaded when the first one is drawn, E-595). The logos of the apps people open are in
`@cell/ui` (`src/app/logos` there). They are the projects' own marks, used to name their
software, and stay under their projects' terms:

| File | Project | Source |
|---|---|---|
| rspamd.svg | Rspamd | github.com/rspamd/rspamd, `interface/safari-pinned-tab.svg` (Apache-2.0, the mark Rspamd's), fetched 2026-12-07; its two parts filled with the orange and blue of Rspamd's logo |
| grok.svg | Grok (Grok Build) | github.com/homarr-labs/dashboard-icons, `svg/grok.svg` (the drawing Apache-2.0, the mark xAI's), fetched 2026-12-08 |
| vscode.svg, microsoftcopilot.svg | Visual Studio Code, Microsoft 365 Copilot | github.com/homarr-labs/dashboard-icons, `svg/visual-studio-code.svg` and `svg/microsoft-copilot.svg` (the drawings Apache-2.0, the marks Microsoft's), fetched 2026-12-08 |
| microsoft.svg | Microsoft (Microsoft 365) | github.com/homarr-labs/dashboard-icons, `svg/microsoft.svg` (the drawing Apache-2.0, the mark Microsoft's), fetched 2026-12-24; its four squares, without the grey card behind them |
| kaneo.svg | Kaneo | `favicon.svg` in the image ghcr.io/usekaneo/kaneo:2.53.0 (MIT, the mark Kaneo's), taken 2026-12-24 |
| documenso.svg | Documenso | the drawing of its sign in the web app of the image documenso/documenso:v2.23.1 (AGPL-3.0, the mark Documenso's), taken 2026-12-24; in its green |
| devin.svg | Devin Desktop | devin.ai, `favicon.svg` (the mark Cognition's), fetched 2026-12-08 |
| langdock.svg | Langdock | langdock.com/brand-kit, `images/brand-blue.svg` (the mark Langdock's), fetched 2026-12-08; only its symbol, in its blue, without the card and the word |

Changed here: inline `style` attributes and `<style>` class rules became
presentation attributes (`fill`, `stroke`), and CSS variables without an
attribute form were dropped, so the console's CSP (`style-src 'self'`) has
nothing to refuse. The drawing is unchanged.
