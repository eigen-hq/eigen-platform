// What stands on a page, line by line, and what of it nobody should read
// there: a code, or words in another language than the page's.
import { globSync, readFileSync } from "node:fs";
import type { Page } from "@playwright/test";

/** What a person reads and a screen reader says, without what is marked as code or as another language. */
export const lines = (page: Page): Promise<string[]> =>
  page.evaluate(() => {
    const mine = document.documentElement.lang;
    const shown = (e: Element | null) =>
      !!e && !e.closest("pre, code, kbd, samp, script, style, textarea") && (e.closest("[lang]")?.getAttribute("lang") || mine) === mine && e.checkVisibility({ checkOpacity: true, checkVisibilityCSS: true });
    const all = new Set<string>([document.title]);
    const walk = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    for (let n = walk.nextNode(); n; n = walk.nextNode()) if (n.nodeValue!.trim() && shown(n.parentElement)) all.add(n.nodeValue!);
    for (const name of ["aria-label", "title", "placeholder", "alt"]) for (const e of document.querySelectorAll(`[${name}]`)) if (shown(e)) all.add(e.getAttribute(name)!);
    return [...all].map((l) => l.replace(/\s+/g, " ").trim()).filter(Boolean);
  });

// Words that begin small and go on large are names of the API's operations;
// these are not.
const NAMES = /^(iPhones?|iPads?|macOS|iOS|iCloud|iCal|eBay|sevDesk|agentgateway)$/;
const CODES = [
  /\b(?:undefined|null|NaN)\b|\[object \w+/, // a value that was not there
  /\$\{|\{\{|\{\w+\}/, // a gap nobody filled
  /\bHTTP \d{3}\b/,
  /\b\d{4}-\d\d-\d\dT\d\d:/,
  /\b[\da-f]{8}-[\da-f]{4}-[\da-f]{4}-[\da-f]{4}-[\da-f]{12}\b/i,
  /\bcell-(?:system|api|operator|mail|db|mcp|console|files|metrics|logs|\w+-\w+)\b/, // what the platform's parts are called inside
  /\b(?:failed to|unexpected|invalid)\b/i,
];
/** The code in a line that is meant for programs, "" for none. */
export const code = (line: string) =>
  CODES.map((c) => c.exec(line)?.[0]).find(Boolean) ?? line.match(/(?<![\w./@-])[a-z]+(?:[A-Z][a-z]+)+(?![\w./@-])/g)?.find((w) => !NAMES.test(w)) ?? "";

const root = new URL("../../", import.meta.url).pathname;
const escape = (s: string) => s.replace(/[.*+?^$(){}|[\]\\]/g, "\\$&");
/** Every English sentence of ours that has its German: the console's (i18n/de) and the platform's (internal/say/de). */
const ours = globSync(["console/i18n/de/**/*.txt", "internal/say/de/**/*.txt"], { cwd: root }).flatMap((file) => {
  const said = readFileSync(root + file, "utf8").split("\n");
  return said.flatMap((english, i) => {
    const german = said[i + 1];
    if (!english || /^( |\/\/)/.test(english) || !german?.startsWith("  ") || /^\s*[?=]?\s*$/.test(german) || german.trim() === english) return [];
    // What fills its gaps can be anything; what is left has to be enough to know it by.
    const fixed = english.split(/\{[^}]*\}/);
    // It stands by itself: "Name and address" is no beginning of a sentence an app says.
    return Math.max(...fixed.map((f) => f.trim().length)) < 12 ? [] : [new RegExp(`(?<!\\p{L} ?)${fixed.map(escape).join(".*?")}(?! ?\\p{Ll})`, "u")];
  });
});

// The words an English sentence cannot do without, but for those German has too.
const ENGLISH = /(?<![\p{L}\d_-])(?:the|and|of|your|you|is|are|were|with|for|from|this|that|not|can|has|have|nothing|when|what|which|who|its|been|by|than|there|here|every|everyone|only|more|less|days?|hours?|ago|since|until|weeks?|months?|years?|people|show|see|add|remove|change|new|next|today|yesterday|done|running|ready|works|used|free|full|files|nobody|yet)(?![\p{L}\d_-])/iu;
/** Whether a line on a German page is one of ours in English. theirs is what the API sent for the page: people, apps and agents say things in their own language. */
export function english(line: string, theirs: string[]): boolean {
  if (!ENGLISH.test(line)) return false;
  if (ours.some((o) => o.test(line))) return true;
  // A page may begin their words with a capital.
  const bare = line.replace(/[.…]+$/, "").toLowerCase();
  if (theirs.some((t) => t.toLowerCase().includes(bare))) return false;
  return ENGLISH.test(theirs.reduce((rest, t) => (t.length > 2 ? rest.replaceAll(t, " ") : rest), line));
}

/** All words in an answer of the API, however deep. */
export function strings(answer: unknown): string[] {
  if (typeof answer === "string") return [answer.replace(/\s+/g, " ").trim()].filter(Boolean);
  return answer && typeof answer === "object" ? Object.values(answer).flatMap(strings) : [];
}
