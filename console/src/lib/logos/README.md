# App logos

Shown in the console next to an app or container of the same Helm chart,
image or name (`src/lib/logos.ts`). A file here wins over the project's mark
from simple-icons (CC0-1.0 drawings; the marks stay their owners'
trademarks), which `logos.ts` imports by name for a curated list of apps and services. The
languages, frameworks, base images, tools and file types a repository names
(E-410) are in `logos-tools.ts` (color and name) and `logos-drawn.ts` (the
drawings, loaded when the first one is drawn, E-595). They are the projects' own marks, used to name their
software, and stay under their projects' terms:

| File | Project | Source |
|---|---|---|
| forgejo.svg | Forgejo | codeberg.org/forgejo/governance (CC BY-SA 4.0) |
| nextcloud.svg | Nextcloud | nextcloud.com/brand (trademark of Nextcloud GmbH) |
| bookstack.svg, etherpad.svg, hedgedoc.svg, memos.svg, uptimekuma.svg, vikunja.svg | the project of the name | github.com/homarr-labs/dashboard-icons, `svg/<name>.svg` (the drawings Apache-2.0, the marks their projects'), fetched 2026-12-05 |
| rspamd.svg | Rspamd | github.com/rspamd/rspamd, `interface/safari-pinned-tab.svg` (Apache-2.0, the mark Rspamd's), fetched 2026-12-07; its two parts filled with the orange and blue of Rspamd's logo |
| openai.svg, grok.svg | OpenAI (ChatGPT, Codex), Grok (Grok Build) | github.com/homarr-labs/dashboard-icons, `svg/openai.svg` and `svg/grok.svg` (the drawings Apache-2.0, the marks OpenAI's and xAI's), fetched 2026-12-08 |
| vscode.svg, microsoftcopilot.svg | Visual Studio Code, Microsoft 365 Copilot | github.com/homarr-labs/dashboard-icons, `svg/visual-studio-code.svg` and `svg/microsoft-copilot.svg` (the drawings Apache-2.0, the marks Microsoft's), fetched 2026-12-08 |
| microsoft.svg | Microsoft (Microsoft 365) | github.com/homarr-labs/dashboard-icons, `svg/microsoft.svg` (the drawing Apache-2.0, the mark Microsoft's), fetched 2026-12-24; its four squares, without the grey card behind them |
| devin.svg | Devin Desktop | devin.ai, `favicon.svg` (the mark Cognition's), fetched 2026-12-08 |
| langdock.svg | Langdock | langdock.com/brand-kit, `images/brand-blue.svg` (the mark Langdock's), fetched 2026-12-08; only its symbol, in its blue, without the card and the word |
| langfuse.svg | Langfuse | github.com/langfuse/langfuse, `web/public/icon.svg` at v4.103.0 (MIT, the mark Langfuse's), fetched 2026-12-22 |
| hermes.svg | Hermes Agent | github.com/NousResearch/hermes-agent, `assets/icon-master.svg` (MIT, the mark Nous Research's), fetched 2026-12-12; coordinates rounded to a thousandth of its width |

Changed here: inline `style` attributes and `<style>` class rules became
presentation attributes (`fill`, `stroke`), and CSS variables without an
attribute form were dropped, so the console's CSP (`style-src 'self'`) has
nothing to refuse. The drawing is unchanged.
