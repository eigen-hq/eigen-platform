// The platform's guide (E-412, E-427), as the API answers it with the
// cell's addresses filled in (lib/guidestate.ts reads it): shown as a docs
// site of its own, as help on every page and as an agent's how-to answer. A body is light Markdown:
// paragraphs, "## " parts, lists, **console labels**, `values`, console
// addresses, "Guide: <title>" references and callout paragraphs. The same
// text goes raw to agents and assistants, so every mark reads as plain text.
import type { components } from "./api/schema";
import { AREAS, CALLOUT, DETAILS, REF, TROUBLE } from "./guidemarks.ts";
import { prose, type Block, type Inline } from "./prose.ts";

export type Guide = components["schemas"]["Guide"];
export type Section = Guide["sections"][number];

/** A paragraph that starts with one of these is drawn as a callout. */
export type Callout = keyof typeof CALLOUT;
const callouts = Object.entries(CALLOUT) as [Callout, string][];
/** A block of a page: the agents' prose blocks, and callouts with the list they introduce. */
export type GuideBlock = Block | { t: "callout"; kind: Callout; parts: Inline[]; list?: Inline[][] };
/** A part of a page: the text before its first subheading, a part under one, the problems, or the depth. */
type Part = { heading?: string; id?: string; kind: "intro" | "part" | "trouble" | "details"; blocks: GuideBlock[] };

/** A heading's anchor: /guide/backups#set-the-target. */
export const anchor = (heading: string) =>
  heading
    .toLowerCase()
    .replace(/[^\p{L}\p{N}]+/gu, "-")
    .replace(/^-|-$/g, "");

function callout(b: Block): GuideBlock {
  const first = b.t === "p" ? b.parts[0] : undefined;
  if (b.t !== "p" || first?.t !== "text") return b;
  const hit = callouts.find(([, mark]) => first.v.startsWith(mark));
  if (!hit) return b;
  // Drawn after its label, the text starts as a sentence.
  const rest = first.v.slice(hit[1].length).replace(/^\p{Ll}/u, (c) => c.toUpperCase());
  return { t: "callout", kind: hit[0], parts: [...(rest ? [{ t: "text" as const, v: rest }] : []), ...b.parts.slice(1)] };
}

/** A body's parts, each with its blocks; a callout that ends with ":" takes the list after it. */
export function parts(body: string): Part[] {
  const out: { heading?: string; lines: string[] }[] = [{ lines: [] }];
  for (const line of body.split("\n")) {
    const h = /^##\s+(.+)$/.exec(line);
    if (h) out.push({ heading: h[1]!.trim(), lines: [] });
    else out.at(-1)!.lines.push(line);
  }
  return out
    .filter((p) => p.heading || p.lines.join("").trim())
    .map((p) => {
      const blocks: GuideBlock[] = [];
      for (const b of prose(p.lines.join("\n")).map(callout)) {
        const prev = blocks.at(-1);
        const last = prev?.t === "callout" ? prev.parts.at(-1) : undefined;
        if (prev?.t === "callout" && !prev.list && b.t === "ul" && last?.t === "text" && last.v.trimEnd().endsWith(":")) prev.list = b.items;
        else blocks.push(b);
      }
      const kind = p.heading === TROUBLE ? "trouble" : p.heading === DETAILS ? "details" : p.heading ? "part" : "intro";
      return { heading: p.heading, id: p.heading ? anchor(p.heading) : undefined, kind, blocks };
    });
}

const count = (list: Inline[]): number => list.reduce((n, x) => n + (x.t === "bold" ? count(x.parts) : x.v.split(/\s+/).filter(Boolean).length), 0);

/**
 * What of a step or paragraph people see at once, and what opens behind "More":
 * its first sentences and each that names something to press or another page stay
 * (docs/site/pages.mjs cuts the public site the same way). Nothing when all of it stays.
 */
export function brief(item: Inline[], least: number): { now: Inline[]; more: Inline[] } | null {
  const said: Inline[][] = [[]];
  for (const x of item) {
    if (x.t !== "text") {
      said.at(-1)!.push(x);
      continue;
    }
    x.v.split(/(?<=[.!?]["”“)]?\s)/).forEach((v, i) => {
      if (i) said.push([]);
      if (v) said.at(-1)!.push({ t: "text", v });
    });
  }
  let keep = 0, n = 0;
  said.forEach((s, i) => {
    if (n < least || s.some((x) => x.t === "bold" || x.t === "page" || (x.t === "text" && x.v.includes(REF)))) keep = i + 1;
    n += count(s);
  });
  const more = said.slice(keep).flat();
  return count(more) < 12 ? null : { now: said.slice(0, keep).flat(), more };
}

/** An address of the public docs, which opens beside the console. */
export const docsPage = (v: string) => /^https:\/\/[^/\s]+\/docs\/\S+$/.test(v);

/** A part's blocks up to its result, and the paragraphs after it when they are long: for whoever wants more than the task. */
export function untilResult(blocks: GuideBlock[]): { now: GuideBlock[]; more: GuideBlock[] } {
  const at = blocks.findIndex((b) => b.t === "callout" && b.kind === "result") + 1;
  // A warning is never behind a fold.
  const warns = (b: GuideBlock) => b.t === "callout" && b.kind === "warning";
  const after = at ? blocks.slice(at) : [];
  const more = after.filter((b) => !warns(b));
  const n = more.reduce((n, b) => n + ("parts" in b ? count(b.parts) : 0), 0);
  return n > 45 && more.every((b) => b.t !== "ol") ? { now: [...blocks.slice(0, at), ...after.filter(warns)], more } : { now: blocks, more: [] };
}

/** An item of "If it does not work": the symptom before the first ": ", and what to do after it. */
export function problem(item: Inline[]): { symptom: Inline[]; fix: Inline[] } | null {
  const i = item.findIndex((x) => x.t === "text" && x.v.includes(": "));
  if (i < 0) return null;
  const x = item[i] as { t: "text"; v: string };
  const at = x.v.indexOf(": ");
  const head = x.v.slice(0, at);
  const tail = x.v.slice(at + 2).replace(/^\p{Ll}/u, (c) => c.toUpperCase());
  // A symptom is short: a long text before the colon is an explanation.
  if (head.length > 90) return null;
  return {
    symptom: [...item.slice(0, i), ...(head ? [{ t: "text" as const, v: head }] : [])],
    fix: [...(tail ? [{ t: "text" as const, v: tail }] : []), ...item.slice(i + 1)],
  };
}

/** An area's name as people read it. */
export const areaName = (area: string) => AREAS[area] ?? area;

/** The title of an entry of the knowledge as people read it: a page of the guide without its mark. */
export const bare = (title: string) => (title.startsWith(REF) ? title.slice(REF.length) : title);

/** What kind of page an area holds (Diataxis): the start path, a concept, a task or a reference. */
const KINDS: Record<string, string> = { "Get started": "Start", "How it works": "Concept", Reference: "Reference" };
export const kindOf = (area: string) => KINDS[area] ?? "Task";

/** A page's size as a reader feels it: its steps and its reading time, without the problems and the depth. */
export function measure(s: Section): { steps: number; minutes: number } {
  const seen = s.body.split(new RegExp(`^## (?:${TROUBLE}|${DETAILS})\\s*$`, "m"))[0]!;
  const steps = (seen.match(/^\d+\.\s/gm) ?? []).length;
  return { steps, minutes: Math.max(1, Math.round(seen.split(/\s+/).length / 220)) };
}

/** The page before and after one, in the guide's order. */
export function neighbours(g: Guide, slug: string): { prev?: Section; next?: Section } {
  const i = g.sections.findIndex((s) => s.slug === slug);
  return i < 0 ? {} : { prev: g.sections[i - 1], next: g.sections[i + 1] };
}

/** The steps of the start path: the numbered steps of the page start that open another page. */
export function startPath(g: Guide): { section: Section; why: string }[] {
  const start = g.sections.find((s) => s.slug === "start");
  if (!start) return [];
  return [...start.body.matchAll(new RegExp(`^\\d+\\.\\s+${REF}(.+)$`, "gm"))].flatMap((m) => {
    const s = [...g.sections].sort((a, b) => b.title.length - a.title.length).find((x) => m[1]!.startsWith(x.title));
    return s ? [{ section: s, why: m[1]!.slice(s.title.length).replace(/^[.,;]\s*/, "").trim() }] : [];
  });
}

/** The console's pages by path, as the guide names them. */
const pages: Record<string, string> = {
  "/": "Start",
  "/setup": "Set up your cell",
  "/apps": "Apps",
  "/jobs": "What they do",
  "/deploys": "Installs",
  "/catalog": "Catalog",
  "/malware": "Malware protection",
  "/machines": "Machines",
  "/backups": "Backups",
  "/changes": "Changes",
  "/knowledge": "Knowledge",
  "/agents": "Agents",
  "/team": "Team",
  "/access": "Access",
  "/devices": "Devices",
  "/security": "Security",
  "/updates": "Updates",
  "/in-and-out": "Network",
  "/storage": "Storage",
  "/databases": "Databases",
  "/addresses": "Addresses",
  "/mail": "Mail",
  "/ai": "AI",
  "/map": "Map",
  "/me": "Settings",
  "/own": "Your own apps",
  "/audit": "Audit log",
  "/guide": "Guide",
  "/assistant": "Your assistant",
  "/finish": "What only you finish",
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

const words = (t: string) => t.toLowerCase().split(/[^\p{L}\p{N}]+/u).filter(Boolean);
/** Text without the marks, as one line. */
const plain = (t: string) =>
  t
    .replace(/^\s*(?:[-*]|\d+\.)\s+/gm, "")
    .replace(/[*`#]/g, "")
    .replace(/\s+/g, " ")
    .trim();

// Words a question is made of that say nothing about what it is about.
const stop = new Set("a an and are can do does for how i in is it me my of on or our the to we what when where who why with you your".split(" "));
/** The words of a search that matter: all of them when every one is a small word. */
const terms = (q: string) => {
  const all = words(q);
  const some = all.filter((w) => !stop.has(w));
  return some.length ? some : all;
};

/** Words of a search, matched as the starts of the section's words, like the context index does. */
function matches(s: Section, q: string): boolean {
  const have = words(`${s.title} ${s.summary} ${s.body}`);
  return terms(q).every((w) => have.some((h) => h.startsWith(w)));
}

/** Where a word of the search first shows in a text, as one plain line. */
function snippet(text: string, q: string, fallback = ""): string {
  const w = terms(q)[0] ?? "";
  const flat = plain(text);
  const i = w ? flat.toLowerCase().indexOf(w) : -1;
  if (i < 0) return fallback || flat.slice(0, 140);
  const from = Math.max(0, flat.lastIndexOf(" ", Math.max(0, i - 50)));
  const cut = flat.slice(from, from + 150).trim();
  return `${from > 0 ? "..." : ""}${cut}${from + 150 < flat.length ? "..." : ""}`;
}

/** A page a search finds, at the part that answers it best. */
export type Hit = { section: Section; heading?: string; id?: string; snippet: string };
/** The pages that hold every word of a search, the ones that name it in their title first. */
export function search(g: Guide, q: string): Hit[] {
  const qs = terms(q);
  if (!qs.length) return [];
  // A word of the title counts most, a short one only whole ("out" is
  // not "outside"); the words together, as typed, count more.
  const whole = (text: string, w: string) => words(text).some((h) => h === w || (w.length > 3 && h.startsWith(w)));
  const phrase = qs.join(" ");
  const hits: (Hit & { score: number; at: number })[] = [];
  g.sections.forEach((s, at) => {
    if (!matches(s, q)) return;
    let score = 0;
    for (const w of qs) score += whole(s.title, w) ? 6 : whole(s.summary, w) ? 3 : 1;
    if (qs.length > 1) score += words(s.title).join(" ").includes(phrase) ? 10 : words(s.summary).join(" ").includes(phrase) ? 6 : words(s.body).join(" ").includes(phrase) ? 5 : 0;
    // A part whose heading holds every word is where the answer is.
    const part = qs.every((w) => whole(s.title, w)) ? undefined : s.body.split(/^## /m).slice(1).map((c) => ({ heading: c.split("\n")[0]!.trim(), text: c })).find((c) => qs.every((w) => whole(c.heading, w)));
    if (part) score += 2;
    hits.push({
      section: s,
      heading: part?.heading,
      id: part ? anchor(part.heading) : undefined,
      snippet: part ? snippet(part.text.slice(part.heading.length), q, s.summary) : whole(s.title + " " + s.summary, qs[0]!) ? s.summary : snippet(s.body, qs.join(" "), s.summary),
      score,
      at,
    });
  });
  return hits.sort((a, b) => b.score - a.score || a.at - b.at).map(({ score: _s, at: _a, ...h }) => h);
}

/** A text's mentions of other sections ("Guide: <title>"), as pieces with the slug they open. */
export function refs(text: string, sections: Pick<Section, "title" | "slug">[]): { v: string; slug?: string }[] {
  if (!text.includes(REF) || !sections.length) return [{ v: text }];
  const titles = [...sections].sort((a, b) => b.title.length - a.title.length);
  const esc = (t: string) => t.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  const re = new RegExp(`${REF}(${titles.map((s) => esc(s.title)).join("|")})`, "g");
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
