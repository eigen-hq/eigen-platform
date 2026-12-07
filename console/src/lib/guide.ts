// The platform's guide (E-409): read once from the API, which fills in the
// cell's addresses, and shown on its own page, as help on every page and as
// an agent's how-to answer. A body is light Markdown: paragraphs, "## "
// subheadings, lists, **console labels**, `values` and console addresses.
import { api, must } from "./api/client";
import type { components } from "./api/schema";
import { prose, type Block } from "./prose";

export type Guide = components["schemas"]["Guide"];
export type Section = Guide["sections"][number];

let loaded: Promise<Guide> | null = null;
/** The guide, read once per page load; a failed read is tried again next time. */
export function readGuide(): Promise<Guide> {
  loaded ??= api.GET("/v0/guide").then(must).catch((e: unknown) => {
    loaded = null;
    throw e;
  });
  return loaded;
}

/** A body's parts: the text before the first subheading, then each subheading with its text. */
export function parts(body: string): { heading?: string; blocks: Block[] }[] {
  const out: { heading?: string; lines: string[] }[] = [{ lines: [] }];
  for (const line of body.split("\n")) {
    const h = /^##\s+(.+)$/.exec(line);
    if (h) out.push({ heading: h[1]!.trim(), lines: [] });
    else out.at(-1)!.lines.push(line);
  }
  return out.filter((p) => p.heading || p.lines.join("").trim()).map((p) => ({ heading: p.heading, blocks: prose(p.lines.join("\n")) }));
}

/** The console's pages by path, as the guide names them. */
export const pages: Record<string, string> = {
  "/": "Overview",
  "/apps": "Apps",
  "/catalog": "Catalog",
  "/machines": "Machines",
  "/backups": "Backups",
  "/changes": "Changes",
  "/knowledge": "Knowledge",
  "/agents": "Agents",
  "/organization": "Organization",
  "/audit": "Audit log",
  "/guide": "Guide",
  "/assistant": "Your assistant",
};

/** A console address in the text, as the console's own path: https://console.<domain>/backups is /backups. */
export function consolePath(value: string): string | null {
  const m = /^https:\/\/console\.[^/\s]+(\/[^\s]*)?$/.exec(value);
  return m ? m[1] || "/" : null;
}

/** The page's name for a path, by its first part. */
export const pageName = (path: string) => pages[`/${path.split("/")[1] ?? ""}`] ?? path;

/** A value worth copying: an address, a command, a name with dots; not an operation's name. */
export const copyable = (value: string) => /[\s/:@.]/.test(value) && value.length > 3;

/** Words of a search, matched as the starts of the section's words, like the context index does. */
export function matches(s: Section, q: string): boolean {
  const words = (t: string) => t.toLowerCase().split(/[^\p{L}\p{N}]+/u).filter(Boolean);
  const have = words(`${s.title} ${s.summary} ${s.body}`);
  return words(q).every((w) => have.some((h) => h.startsWith(w)));
}

/** Where a word of the search first shows in the body, as one plain line. */
export function snippet(s: Section, q: string): string {
  const w = q.trim().toLowerCase().split(/\s+/)[0] ?? "";
  const plain = s.body.replace(/[*`#]/g, "").replace(/\s+/g, " ");
  const i = w ? plain.toLowerCase().indexOf(w) : -1;
  if (i < 0) return s.summary;
  const from = Math.max(0, plain.lastIndexOf(" ", Math.max(0, i - 50)));
  return `${from > 0 ? "..." : ""}${plain.slice(from, from + 160).trim()}...`;
}

/** A text's mentions of other sections ("Guide: <title>"), as pieces with the slug they open. */
export function refs(text: string, sections: Pick<Section, "title" | "slug">[]): { v: string; slug?: string }[] {
  if (!text.includes("Guide: ") || !sections.length) return [{ v: text }];
  const titles = [...sections].sort((a, b) => b.title.length - a.title.length);
  const esc = (t: string) => t.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  const re = new RegExp(`Guide: (${titles.map((s) => esc(s.title)).join("|")})`, "g");
  const out: { v: string; slug?: string }[] = [];
  let at = 0;
  for (const m of text.matchAll(re)) {
    if (m.index > at) out.push({ v: text.slice(at, m.index) });
    out.push({ v: m[1]!, slug: titles.find((s) => s.title === m[1])!.slug });
    at = m.index + m[0].length;
  }
  if (at < text.length) out.push({ v: text.slice(at) });
  return out;
}

/** The section for a console page: the one whose page it is, the given slug first. */
export function sectionFor(g: Guide, slug: string): Section | undefined {
  return g.sections.find((s) => s.slug === slug);
}
