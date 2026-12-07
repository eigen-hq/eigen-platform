# App logos

Shown in the console next to an app or container of the same Helm chart,
image or name (`src/lib/logos.ts`). A file here wins over the project's mark
from simple-icons (CC0-1.0 drawings; the marks stay their owners'
trademarks), which `logos.ts` imports by name for a curated list: apps, and the
languages, frameworks, base images, tools and file types a repository names
(E-410). They are the projects' own marks, used to name their
software, and stay under their projects' terms:

| File | Project | Source |
|---|---|---|
| forgejo.svg | Forgejo | codeberg.org/forgejo/governance (CC BY-SA 4.0) |
| nextcloud.svg | Nextcloud | nextcloud.com/brand (trademark of Nextcloud GmbH) |
| bookstack.svg, etherpad.svg, hedgedoc.svg, memos.svg, uptimekuma.svg, vikunja.svg | the project of the name | github.com/homarr-labs/dashboard-icons, `svg/<name>.svg` (the drawings Apache-2.0, the marks their projects'), fetched 2026-12-05 |
| rspamd.svg | Rspamd | github.com/rspamd/rspamd, `interface/safari-pinned-tab.svg` (Apache-2.0, the mark Rspamd's), fetched 2026-12-07; its two parts filled with the orange and blue of Rspamd's logo |

Changed here: inline `style` attributes and `<style>` class rules became
presentation attributes (`fill`, `stroke`), and CSS variables without an
attribute form were dropped, so the console's CSP (`style-src 'self'`) has
nothing to refuse. The drawing is unchanged.
