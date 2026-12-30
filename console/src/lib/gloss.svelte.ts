// The glossary the console explains words from (E-552): the guide's page
// "Words used in the cell", one "- Word: sentence" line per word, read once
// through the API. Each word is marked once per page: the first piece of
// text that shows it marks it, later ones stay plain.
import { api, must } from "./api/client";

import { parse, pieces as split, type Term } from "./glossary";

let terms = $state<Term[]>([]);
let loaded = false;
let page = "";
const seen = new Map<string, object>();

export const glossary = {
  get terms() {
    if (!loaded) {
      loaded = true;
      // Nobody asks what a word means in the first seconds: what the page shows goes first.
      setTimeout(() => void load(), Math.max(0, 5000 - performance.now()));
    }
    return terms;
  },
};

async function load() {
  try {
    const g = must(await api.GET("/v0/guide", { params: { query: { section: "glossary" } } }));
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

/** Splits text into plain pieces and the first mention on this page of each term. */
export const pieces = (text: string, list: Term[], owner: object) => split(text, list, seen, owner);
