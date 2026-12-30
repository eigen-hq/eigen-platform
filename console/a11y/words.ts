// How much a place asks one to read before anything is pressed (E-1834):
// the words in sight without scrolling, and each text longer than a breath.
// Counting finds a wall of text; whether a page is made with care it does not.
import { readFileSync } from "node:fs";
import type { Page } from "@playwright/test";
import { LANG, type Place } from "./places";

/** In sight at most: a window, a page on a computer, a page on a phone. */
const MOST = { window: 80, desktop: 150, phone: 90 };
/** A text longer than this waits behind Details. */
const BREATH = 25;
/** Made to be read, or written by somebody: the guide, conversations, whole tasks. */
const READ = /^(Guide|A task|A plan|Talking to the agent|Refused visitor)/;

export type Words = { key: string; words: number; most: number; long: string[] };
export type Wordy = Record<string, { words: number; long: number }>;
/** What was too much when the rule came: it only gets shorter. */
export const KNOWN = new URL("words.json", import.meta.url);
export const known = () => JSON.parse(readFileSync(KNOWN, "utf8")) as Wordy;

export async function wordsOf(page: Page, place: Place, phone: boolean): Promise<Words | undefined> {
  if (READ.test(place.name) || LANG !== "en") return;
  const got = await page.evaluate(
    ([scope, breath]) => {
      const root = [...document.querySelectorAll(scope)].at(-1);
      const count = (t: string) => (t.match(/\p{L}[\p{L}\p{N}.'’-]*/gu) ?? []).length;
      const blocks = new Map<Element, string>();
      let words = 0;
      const walk = document.createTreeWalker(root ?? document.body, NodeFilter.SHOW_TEXT);
      while (walk.nextNode()) {
        const node = walk.currentNode as Text, el = node.parentElement!, range = document.createRange();
        range.selectNode(node);
        const at = range.getBoundingClientRect();
        if (at.width < 2 || at.height < 2 || at.bottom <= 0 || at.top >= innerHeight || at.right <= 0 || at.left >= innerWidth || !el.checkVisibility({ checkOpacity: true, checkVisibilityCSS: true })) continue;
        words += count(node.data);
        let block = el;
        while (getComputedStyle(block).display.startsWith("inline") && block.parentElement) block = block.parentElement;
        blocks.set(block, (blocks.get(block) ?? "") + node.data);
      }
      return { words, long: [...blocks.values()].map((t) => t.replace(/\s+/g, " ").trim()).filter((t) => count(t) > breath) };
    },
    [place.scope ?? "main", BREATH] as const,
  );
  return { key: `${place.name}, ${phone ? "phone" : "desktop"}`, most: place.scope && place.scope !== "main" ? MOST.window : phone ? MOST.phone : MOST.desktop, ...got };
}

/** What is more than allowed: the limit, or what the list still grants, with room for a name that is a little longer today. */
export const tooMuch = (all: Words[], list: Wordy) => all.filter((w) => w.words > Math.max(w.most, Math.ceil((list[w.key]?.words ?? 0) * 1.05)) || w.long.length > (list[w.key]?.long ?? 0));

/** The list after today: shorter where it got better, never longer. */
export const shrunk = (all: Words[], list: Wordy): Wordy =>
  Object.fromEntries(
    Object.entries(list).flatMap(([key, was]) => {
      const now = all.find((w) => w.key === key);
      if (!now) return [];
      const left = { words: now.words > now.most ? Math.min(was.words, now.words) : 0, long: Math.min(was.long, now.long.length) };
      return left.words || left.long ? [[key, left]] : [];
    }),
  );
