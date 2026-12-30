// Every link of the built site and of its Markdown leads to a page, and every
// anchor to a heading. External addresses are not asked.
import { existsSync, readFileSync, readdirSync, statSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const dist = join(dirname(fileURLToPath(import.meta.url)), "dist");
const files = readdirSync(dist, { recursive: true }).map(String).filter((f) => /\.(html|md|txt)$/.test(f) && statSync(join(dist, f)).isFile());
const pages = new Map(files.map((f) => [f, readFileSync(join(dist, f), "utf8")]));
const ids = new Map();
const wrong = new Set();
let n = 0;
for (const [f, text] of pages) {
  const links = f.endsWith(".html") ? text.matchAll(/href="([^"]+)"/g) : text.matchAll(/(?:\]\(|: )(https:\/\/get\.eigen-platform\.com\/docs[^)\s]*)/g);
  for (const [, href] of links) {
    const [path, hash] = href.replaceAll("&amp;", "&").replace("https://get.eigen-platform.com", "").split("#");
    if ((path && !path.startsWith("/docs")) || path.endsWith("/404/")) continue;
    n++;
    let to = path ? decodeURI(path.slice("/docs".length).replace(/^\//, "").split("?")[0]) : f;
    if (to === "" || to.endsWith("/")) to += "index.html";
    if (!existsSync(join(dist, to))) wrong.add(`${f}: ${href}`);
    else if (hash && to.endsWith(".html")) {
      if (!ids.has(to)) ids.set(to, new Set([...pages.get(to).matchAll(/\sid="([^"]+)"/g)].map((m) => m[1])));
      if (!ids.get(to).has(decodeURIComponent(hash))) wrong.add(`${f}: ${href} (no such heading)`);
    }
  }
}
for (const [f, text] of pages) if (/\{\{\w+\}\}|undefined\]/.test(text)) wrong.add(`${f}: a placeholder is left`);
if (wrong.size) {
  console.error([...wrong].slice(0, 40).join("\n"));
  process.exit(1);
}
console.log(`links: ${n} checked in ${pages.size} files`);
