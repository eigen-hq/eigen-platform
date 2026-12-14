// The glossary the console explains words from (E-552): the guide's page
// "Words used in the cell", one "- Word: sentence" line per word, read once
// through the API. Each word is marked once per page: the first piece of
// text that shows it marks it, later ones stay plain.
import { api, must } from "./api/client";

export type Term = { word: string; says: string; re: RegExp };
let terms = $state<Term[]>([]);
let loaded = false;
let page = "";
const seen = new Set<string>();

/** Turns the guide's glossary lines into terms. */
export function parse(md: string): Term[] {
  const out: Term[] = [];
  for (const line of md.split("\n")) {
    const m = /^- ([^:]{2,40}): (.+)$/.exec(line.trim());
    if (!m) continue;
    const says = m[2]!.replace(/\s*\(Guide: [^)]*\)/, "").replace(/`/g, "");
    const w = m[1]!.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
    out.push({ word: m[1]!, says, re: new RegExp(`\\b${w}s?\\b`, "i") });
  }
  return out;
}

export const glossary = {
  get terms() {
    if (!loaded) {
      loaded = true;
      void load();
    }
    return terms;
  },
};

async function load() {
  try {
    const g = must(await api.GET("/v0/guide"));
    const words = g.sections.find((p) => p.slug === "glossary");
    if (words) terms = parse(words.body);
  } catch (e) {
    console.error("the glossary did not load; words stay plain", e);
  }
}

/** A new page: every word may be marked once again. */
export function newPage(path: string) {
  if (path === page) return;
  page = path;
  seen.clear();
}

/** Splits text into plain pieces and the first mention of each term. */
export function pieces(text: string, list: Term[]): { text: string; term?: Term }[] {
  for (const t of list) {
    if (seen.has(t.word)) continue;
    const m = t.re.exec(text);
    if (!m) continue;
    seen.add(t.word);
    return [{ text: text.slice(0, m.index) }, { text: m[0], term: t }, ...pieces(text.slice(m.index + m[0].length), list)].filter((p) => p.text);
  }
  return [{ text }];
}
