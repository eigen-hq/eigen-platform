// Makes the pages of the docs site from docs/setup and docs/guide: one source,
// two readers. For people it writes what Starlight builds pages from, for AI
// the same pages as plain Markdown beside them (<page>.md), an index
// (llms.txt) and all of the setup in one file (llms-full.txt).
import { cpSync, mkdirSync, readFileSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const docs = join(here, "..");
export const SITE = "https://get.eigen-platform.com";
export const BASE = "/docs";

// The words around the pages, by language. English lives at the root.
const LANGS = {
  en: {
    dir: "", at: "", domain: "cell.example.com", mark: "Guide: ", setup: "Install", details: "Details",
    callouts: { "Note: ": "note", "Tip: ": "tip", "Warning: ": "caution", "Before you start: ": "note", "Result: ": "tip" },
    head: "Eigen runs a company's apps, sign-in, mail, backups and updates on its own server, looked after by AI agents. Free and open source.",
    ai: [
      "Installing Eigen on a server for someone? Follow [skill.md](%/skill.md).",
      "Moving it to another server, or ending it? Follow [move-or-leave.md](%/guide/move-or-leave.md), not skill.md.",
      "Every page is also Markdown: put `.md` behind its address.",
      "Pages use `cell.example.com` and `203.0.113.10` as examples. Replace them with the person's domain and server.",
      "Eigen is already running? Work through its MCP server, `https://mcp.<domain>/mcp`, not over SSH.",
      "These pages describe the newest release. Do not guess commands or settings that are not here.",
    ],
    index: "Index of all pages", reference: "Reference",
  },
  de: {
    dir: "de/", at: "/de", domain: "cloud.example.com", mark: "Anleitung: ", setup: "Installieren", details: "Details",
    callouts: { "Hinweis: ": "note", "Tipp: ": "tip", "Achtung: ": "caution", "Bevor du anfängst: ": "note", "Ergebnis: ": "tip" },
    head: "Eigen betreibt Apps, Anmeldung, Mail, Backups und Updates einer Firma auf ihrem eigenen Server, betreut von KI-Agenten. Kostenlos und Open Source.",
    ai: [
      "Du installierst Eigen für jemanden? Folge [skill.md](%/skill.md) (Englisch).",
      "Du ziehst es auf einen anderen Server um oder beendest es? Folge [move-or-leave.md](%/de/guide/move-or-leave.md), nicht skill.md.",
      "Jede Seite gibt es auch als Markdown: Häng `.md` an ihre Adresse.",
      "Die Seiten nutzen `cloud.example.com` und `203.0.113.10` als Beispiele. Setze Domain und Server der Person ein.",
      "Eigen läuft schon? Arbeite über den MCP-Server, `https://mcp.<Domain>/mcp`, nicht über SSH.",
      "Die Seiten beschreiben das neueste Release. Rate keine Befehle oder Einstellungen, die hier nicht stehen.",
    ],
    index: "Verzeichnis aller Seiten", reference: "Nachschlagen",
  },
};
// The areas of docs/guide/guide.go, in its order, and their German names.
const AREAS = {
  "Get started": "Loslegen", "How it works": "So funktioniert es", "People and sign-in": "Team und Anmeldung", Apps: "Apps",
  "Data and backups": "Daten und Backups", "Machines and health": "Server und Zustand", Mail: "Mail", "AI models": "KI-Modelle",
  "Agents and changes": "Agenten und Änderungen", Reference: "Nachschlagen",
};

const read = (f) => readFileSync(join(docs, f), "utf8");
function write(f, text) {
  mkdirSync(dirname(join(here, f)), { recursive: true });
  writeFileSync(join(here, f), text);
}
/** A page's fields and its body. Every field is one line. */
function split(text, name) {
  const m = /^---\n([\s\S]*?)\n---\n([\s\S]*)$/.exec(text);
  if (!m) throw new Error(`${name}: no fields between --- lines at its start`);
  const front = {};
  for (const line of m[1].split("\n")) {
    const i = line.indexOf(": ");
    const v = line.slice(i + 2).trim();
    front[line.slice(0, i)] = v.startsWith('"') ? JSON.parse(v) : v;
  }
  return { ...front, body: m[2].trim() };
}
const slugs = (dir) => readdirSync(join(docs, dir)).filter((f) => f.endsWith(".md") && !["README.md", "skill.md"].includes(f)).map((f) => f.slice(0, -3));

/** What stands outside code, changed by f. */
const outside = (text, f) => text.split(/(```[\s\S]*?```|`[^`\n]+`)/).map((s, i) => (i % 2 ? s : f(s))).join("");
const plain = (s) => s.replace(/[`*]/g, "").replace(/\[([^\]]+)\]\([^)]+\)/g, "$1");

function guidePages(lang) {
  const L = LANGS[lang];
  const all = slugs("guide").map((slug) => {
    const en = split(read(`guide/${slug}.md`), slug);
    const said = lang === "en" ? en : split(read(`guide/${lang}/${slug}.md`), `${lang}/${slug}`);
    if (!(en.area in AREAS)) throw new Error(`${slug}: the site has no area ${en.area}`);
    return { ...en, title: said.title, summary: said.summary, body: said.body.replaceAll("{{domain}}", L.domain), slug, path: `guide/${slug}` };
  });
  const order = Object.keys(AREAS);
  all.sort((a, b) => order.indexOf(a.area) - order.indexOf(b.area) || a.order - b.order);
  return all;
}
function setupPages(lang) {
  return slugs("setup").map((slug) => {
    const en = split(read(`setup/${slug}.md`), slug);
    const said = lang === "en" ? en : split(read(`setup/${lang}/${slug}.md`), `${lang}/${slug}`);
    return { ...en, title: said.title, summary: said.summary, body: said.body, slug, path: `setup/${slug}` };
  }).sort((a, b) => a.order - b.order);
}

/** The pages with links that hold wherever they stand: to(path) is another page's address. */
function linked(page, pages, lang, to) {
  const L = LANGS[lang];
  const titles = pages.filter((p) => p.path.startsWith("guide/")).sort((a, b) => b.title.length - a.title.length);
  return outside(page.body, (s) => {
    s = s.replace(/\]\((?!https?:|#|mailto:)([^)#\s]+)\.md(#[^)]*)?\)/g, (_, file, hash = "") => {
      const slug = file.split("/").pop();
      const kind = slug === "installation" ? "reference" : /guide\//.test(file) ? "guide" : /setup\//.test(file) ? "setup" : page.path.split("/")[0];
      const known = pages.find((p) => p.path === `${kind}/${slug}`);
      if (!known) throw new Error(`${lang}/${page.path} links to ${file}.md, which is no page`);
      // The one page that stays English names the English headings.
      return `](${to(known.path)}${lang !== "en" && kind !== page.path.split("/")[0] && page.path.startsWith("reference/") ? "" : hash})`;
    });
    // Another page of the guide by its title: the longest one that fits.
    for (const p of titles) s = s.replaceAll(`[${L.mark}${p.title}]`, `[${p.title}]`).replaceAll(L.mark + p.title, `[${p.title}](${to(p.path)})`);
    return s;
  });
}

// Drawn for people where a page says <!-- picture: name -->. The text around it says the same.
const PICTURES = {
  "reverse-dns": {
    en: ["DNS", "leads to", "Reverse DNS", "belongs to", "set where your domain is", "set where your server is"],
    de: ["DNS", "führt zu", "Reverse DNS", "gehört zu", "beim Domain-Anbieter", "beim Serveranbieter"],
  },
};
function picture(name, lang) {
  const w = PICTURES[name]?.[lang];
  if (!w) throw new Error(`no picture ${name}`);
  const row = (what, from, verb, to, where) => `<div class="way"><b>${what}</b><code>${from}</code><span><i>${verb}</i></span><code>${to}</code><small>${where}</small></div>`;
  const host = `mail.${LANGS[lang].domain}`, ip = "203.0.113.10";
  return `<figure class="rdns not-content">${row(w[0], host, w[1], ip, w[4])}${row(w[2], ip, w[3], host, w[5])}</figure>`;
}
const PICTURE = /<!-- picture: ([a-z-]+) -->/g;

/** For people: callouts drawn, details closed. */
function forPeople(page, pages, lang) {
  const L = LANGS[lang];
  let body = linked(page, pages, lang, (path) => `${BASE}${L.at}/${path}/`);
  body = body.replace(PICTURE, (_, name) => picture(name, lang));
  // GitHub's callouts, as docs/setup has them.
  body = body.replace(/^> \[!(NOTE|TIP|WARNING)\]\n((?:>.*\n?)+)/gm, (_, kind, text) =>
    `:::${{ NOTE: "note", TIP: "tip", WARNING: "caution" }[kind]}\n${text.replace(/^> ?/gm, "").trim()}\n:::\n`);
  // The guide's: a paragraph that starts with a word of its own.
  body = body.split("\n\n").map((block) => {
    for (const [word, kind] of Object.entries(L.callouts)) {
      if (block.startsWith(word)) return `:::${kind}[${word.slice(0, -2)}]\n${block.slice(word.length)}\n:::`;
    }
    return block;
  }).join("\n\n");
  if (page.path.startsWith("guide/")) {
    body = outside(body, (s) => s.replace(/<(?=[a-zA-ZäöüÄÖÜ])/g, "&lt;"));
    const [main, more] = body.split(`\n## ${L.details}\n`);
    if (more) body = `${main}\n<details class="more">\n<summary>${L.details}</summary>\n\n${more.trim()}\n\n</details>\n`;
  }
  return `---\ntitle: ${JSON.stringify(page.title)}\ndescription: ${JSON.stringify(plain(page.summary))}\n---\n\n${body}\n`;
}

/** For AI: the same words, links that lead to Markdown, and where the rest is. */
function forAI(page, pages, lang) {
  const L = LANGS[lang];
  const body = linked(page, pages, lang, (path) => `${SITE}${BASE}${L.at}/${path}.md`);
  // Pictures say nothing the text does not.
  const words = body.replace(/<!-- picture: [a-z-]+ -->\n\n/g, "");
  return `> ${L.index}: ${SITE}${BASE}${L.at}/llms.txt\n\n# ${page.title}\n\n${page.summary}\n\n${words}\n`;
}

for (const old of ["src/content/docs", "public/setup", "public/guide", "public/de", "public/reference"]) rmSync(join(here, old), { recursive: true, force: true });

const sidebar = [];
const both = {};
for (const lang of Object.keys(LANGS)) {
  const L = LANGS[lang];
  const setup = setupPages(lang), guide = guidePages(lang);
  const install = read("installation.md").replace(/^# .*\n/, "");
  const reference = {
    path: "reference/installation", slug: "installation", area: "Reference",
    title: lang === "de" ? "Installation im Detail" : "Installation in detail",
    summary: lang === "de" ? "Installieren ohne Person, alle Ports und alle Einstellungen. Auf Englisch." : "Install without a person, every port and every setting.",
    body: install.trim(),
  };
  const pages = [...setup, ...guide, reference];
  both[lang] = { setup, guide, reference };
  for (const p of pages) {
    write(`src/content/docs/${L.dir}${p.path}.md`, forPeople(p, pages, lang));
    write(`public/${L.dir}${p.path}.md`, forAI(p, pages, lang));
  }
  const root = `${SITE}${BASE}${L.at}`;
  const line = (p) => `- [${p.title}](${root}/${p.path}.md): ${plain(p.summary)}`;
  const areas = Object.keys(AREAS).map((area) => {
    const own = guide.filter((p) => p.area === area);
    if (area === "Reference") own.push(reference);
    return `## ${lang === "de" ? AREAS[area] : area}\n\n${own.map(line).join("\n")}`;
  });
  write(`public/${L.dir}llms.txt`, `# Eigen\n\n> ${L.head}\n\n${L.ai.map((s) => `- ${s.replace("%", SITE + BASE)}`).join("\n")}\n\n## ${L.setup}\n\n${setup.map(line).join("\n")}\n\n${areas.join("\n\n")}\n`);
  write(`public/${L.dir}llms-full.txt`, `# Eigen: ${L.setup}\n\n> ${L.head}\n\n${setup.map((p) => forAI(p, pages, lang).split("\n").slice(2).join("\n")).join("\n---\n\n")}`);
}
cpSync(join(docs, "setup/skill.md"), join(here, "public/skill.md"));

const item = (p) => ({ label: both.en.all.get(p).title, translations: { de: both.de.all.get(p).title }, link: `/${p}/` });
for (const b of Object.values(both)) b.all = new Map([...b.setup, ...b.guide, b.reference].map((p) => [p.path, p]));
sidebar.push({ label: "Install", translations: { de: "Installieren" }, items: both.en.setup.map((p) => item(p.path)) });
for (const [area, de] of Object.entries(AREAS)) {
  const own = both.en.guide.filter((p) => p.area === area).map((p) => item(p.path));
  if (area === "Reference") own.push(item("reference/installation"));
  sidebar.push({ label: area, translations: { de }, collapsed: true, items: own });
}
write("src/sidebar.json", JSON.stringify(sidebar, null, 1));
console.log(`pages: ${both.en.all.size} in English and German`);
