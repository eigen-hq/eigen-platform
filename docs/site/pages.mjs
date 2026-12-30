// Makes the pages of the docs site from docs/setup and docs/guide: one source,
// two readers. For people it writes what Starlight builds pages from, for AI
// the same pages as plain Markdown beside them (<page>.md), an index
// (llms.txt) and all of the setup in one file (llms-full.txt).
import { cpSync, existsSync, mkdirSync, readFileSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

import { draw } from "./draw.mjs";
import { firstSteps } from "./steps.mjs";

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
    shot: (page, label) => `The page ${page} in the console` + (label ? `, with ${label} marked` : ""),
    quiet: ["Before you start: ", "Result: "],
    problems: "If it does not work", know: "Good to know", more: "More", copy: "Copy",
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
    shot: (page, label) => `Die Seite ${page} in der Console` + (label ? `, ${label} ist markiert` : ""),
    quiet: ["Bevor du anfängst: ", "Ergebnis: "],
    problems: "Wenn es nicht klappt", know: "Gut zu wissen", more: "Mehr", copy: "Kopieren",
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

const SHOT = /(<a class="shot".*<\/a>)/;
const PICTURE = /<!-- picture: ([a-z-]+) -->/g;
const SHOWN = /<!-- shot: ([a-z-]+) -->/g;

// The console's page a guide page begins on, taken by shots.mjs. Without its pictures the pages come without them.
const shotList = join(here, "public/console/shots.json");
const SHOTS = existsSync(shotList) ? JSON.parse(readFileSync(shotList, "utf8")) : {};
/** The picture under the step that opens the console's page. Pressed, it opens in full size. */
function withShot(body, page, lang) {
  const shot = page.path.startsWith("guide/") && SHOTS[lang]?.[page.slug];
  if (!shot) return body;
  const step = firstSteps(body)?.line;
  if (!step) throw new Error(`${lang}/${page.path} has a picture, and no step for it`);
  return body.replace(step, () => `${step}\n\n   ${shown(page.slug, shot, lang)}\n`);
}
function shown(name, shot, lang) {
  if (!shot) return "";
  const src = `${BASE}/console/${lang}/${name}.webp`;
  const alt = LANGS[lang].shot(shot.page, shot.label).replaceAll('"', "&quot;");
  return `<a class="shot" href="${src}" target="_blank"><img src="${src}" alt="${alt}" width="1120" height="720" loading="lazy" /></a>`;
}

/** Text of a page inside a tag, where Markdown does not reach. */
const inline = (t) => t.replace(/&/g, "&amp;").replace(/<(?!\/?(?:code|strong)>)/g, "&lt;").replace(/`([^`]+)`/g, "<code>$1</code>").replace(/\*\*([^*]+)\*\*/g, "<strong>$1</strong>");
const fold = (title, text, cls = "") => `<details${cls && ` class="${cls}"`}>\n<summary><span>${inline(title)}</span></summary>\n\n${text}\n\n</details>`;

/**
 * A page for people shows what to do; why, and what else there is to know,
 * opens where it belongs. A step or paragraph keeps its first sentences and
 * every one that names something to press.
 */
function brief(text, more, intro) {
  const cut = (t, least) => {
    const said = t.match(/[^.!?]+(?:[.!?]+(?=[^\s"“)])[^.!?]*)*[.!?]*(?:["“)]+)?\s*/g) ?? [t];
    let keep = 0, words = 0;
    said.forEach((s, i) => {
      if (words < least || (!intro && /\*\*|\]\(/.test(s))) keep = i + 1;
      words += s.split(/\s+/).length;
    });
    const rest = said.slice(keep).join("").trim();
    return rest.split(/\s+/).length < 12 ? undefined : [said.slice(0, keep).join("").trim(), rest];
  };
  return text.split("\n\n").map((block) => {
    if (/^(#|>|```|\||<|:::|\s)/.test(block)) return block;
    const list = /^(\d+\.|-) /.test(block);
    if (!list) {
      const c = block.includes("\n") ? undefined : cut(block, 26);
      return c ? `${c[0]}\n\n${fold(more, c[1], "i")}` : block;
    }
    return block.split("\n").map((l) => {
      const mark = /^(\d+\.|-) /.exec(l)?.[0];
      const c = mark && cut(l.slice(mark.length), 22);
      const pad = " ".repeat(mark?.length ?? 0);
      return c ? `${mark}${c[0]}\n\n${fold(more, c[1], "i").split("\n").map((x) => x && pad + x).join("\n")}\n` : l;
    }).join("\n");
  }).join("\n\n");
}
/** A problem per line, "what one sees: what to do", becomes one to open. */
const problems = (text) => text.replace(/^- (.+)$/gm, (line, t) => {
  const at = /^((?:"[^"]*"|„[^“]*“|`[^`]*`|\*\*[^*]*\*\*|[^:"„`*])+): (.+)$/.exec(t);
  if (!at) return line;
  return `${fold(at[1], at[2][0].toUpperCase() + at[2].slice(1))}\n`;
});
/** A DNS record as the form at the provider asks for it: a field each, ready to copy. */
const records = (text, copy) => text.replace(/^\| (Type|Typ|Address|Adresse) \| (.+) \|\n\|[-| ]+\|\n\| (.+) \|$/gm, (_, first, names, values) => {
  const names_ = [first, ...names.split(" | ")], is = values.split(" | ");
  return `<div class="record not-content">${names_.map((k, i) => `<div><span>${k}</span><code>${is[i].replace(/`/g, "")}</code><button type="button" aria-label="${copy}: ${k}"></button></div>`).join("")}</div>`;
});

/** For people: callouts drawn, details closed. */
function forPeople(page, pages, lang) {
  const L = LANGS[lang];
  let body = linked({ ...page, body: withShot(page.body, page, lang) }, pages, lang, (path) => `${BASE}${L.at}/${path}/`);
  body = body.replace(PICTURE, (_, name) => draw(name, lang, L.domain)).replace(SHOWN, (_, name) => shown(name, SHOTS[lang]?.[name], lang));
  // A page of this site by its address, as the console's guide has it: here a link with its title.
  body = body.replace(/`https:\/\/get\.eigen-platform\.com\/docs\/(?:de\/)?([a-z-]+\/[a-z-]+)\/(#[^`]+)?`/g, (_, path, hash = "") => {
    const p = pages.find((p) => p.path === path);
    if (!p) throw new Error(`${lang}/${page.path} names ${path}, which is no page`);
    return `[${p.title}](${BASE}${L.at}/${path}/${hash})`;
  });
  body = records(body, L.copy);
  // GitHub's callouts, as docs/setup has them.
  body = body.replace(/^> \[!(NOTE|TIP|WARNING)\]\n((?:>.*\n?)+)/gm, (_, kind, text) =>
    `:::${{ NOTE: "note", TIP: "tip", WARNING: "caution" }[kind]}\n${text.replace(/^> ?/gm, "").trim()}\n:::\n`);
  // The guide's: a paragraph that starts with a word of its own.
  body = body.split("\n\n").map((block) => {
    for (const [word, kind] of Object.entries(L.callouts)) {
      if (block.startsWith(word) && page.path.startsWith("guide/") && L.quiet.includes(word)) return `<p class="said"><strong>${word.slice(0, -2)}</strong></p>\n\n${block.slice(word.length)}`;
      if (block.startsWith(word)) return `:::${kind}[${word.slice(0, -2)}]\n${block.slice(word.length)}\n:::`;
    }
    return block;
  }).join("\n\n");
  if (page.path.startsWith("guide/")) {
    const parts = body.split(/\n(?=## )/).map((p) => {
      const title = /^## (.+)/.exec(p)?.[1];
      if (title === L.details) return p;
      const rest = p.slice(p.indexOf("\n") + 1).trim();
      if (title === L.problems) return `## ${title}\n\n${problems(rest)}`;
      if (title === L.know) return fold(title, rest, "more");
      // What follows the result is for whoever wants more than the task.
      const done = p.search(/<p class="said"><strong>(Result|Ergebnis)/);
      const end = done < 0 ? -1 : p.indexOf("\n\n", p.indexOf("\n\n", done) + 2);
      const after = end < 0 ? "" : p.slice(end).trim();
      if (after.split(/\s+/).length > 45 && !/^(\d+\. |### )/m.test(after)) {
        // A warning is never behind a fold, and two folds do not stand one below the other.
        const said = after.split(/\n\n(?!:::$)/), warns = said.filter((b) => b.startsWith(":::caution"));
        const rest = said.filter((b) => !b.startsWith(":::caution")).join("\n\n");
        const now = [brief(p.slice(0, end), L.more), ...warns].join("\n\n");
        const open = "\n\n</details>";
        return !warns.length && now.endsWith(open) ? `${now.slice(0, -open.length)}\n\n${rest}${open}` : `${now}\n\n${fold(L.more, rest, "i")}`;
      }
      return brief(p, L.more, !title);
    });
    // A page with several tasks opens on the first; each other one is a line to open. Steps that follow each other stay, what comes after the last one opens.
    const tasks = parts.map((p, i) => (i && /^## /.test(p) && !p.startsWith(`## ${L.problems}`) && !p.startsWith(`## ${L.details}`) ? i : 0)).filter(Boolean);
    const step = tasks.findLastIndex((i) => /^## (Step|Schritt) /.test(parts[i]));
    if (tasks.length > 2 && /^\d+\. /m.test(body)) {
      for (const i of tasks.slice(step >= 0 ? step + 1 : /^\d+\. /m.test(parts[0]) ? 0 : 1)) {
        const [head, ...rest] = parts[i].split("\n");
        parts[i] = `<details class="task">\n<summary>\n\n${head}\n\n</summary>\n\n${rest.join("\n").trim()}\n\n</details>`;
      }
    }
    body = parts.join("\n\n");
    body = outside(body, (s) => s.split(SHOT).map((s, i) => (i % 2 ? s : s.replace(/<(?!details|summary|strong|code|div|span|p class)(?=[a-zA-ZäöüÄÖÜ])/g, "&lt;"))).join(""));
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
  const words = body.replace(/<!-- (?:picture|shot): [a-z-]+ -->\n\n/g, "")
    // What people open, an AI reads at once.
    .replace(/<details>\n<summary>(.*)<\/summary>\n/g, "**$1**\n").replace(/\n<\/details>\n?/g, "").replaceAll("&lt;", "<");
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
