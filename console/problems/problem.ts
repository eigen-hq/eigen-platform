// What a problem of docs/problems.md is, how one is told, and how well it was
// solved. The document says whose it is and what counts as solved; a file
// here makes the situation and looks at the cell afterwards. Who builds a
// surface does not measure it (docs/testing.md).
import { readFileSync } from "node:fs";
import type { Browser, Page } from "@playwright/test";

/** knows: the person knows what they want. feels: only that something is off. nothing: the product has to come to it by itself. */
export type Start = "knows" | "feels" | "nothing";
export type Entry = { id: string; says: string; who: string; device: "desk" | "phone"; start: Start; target: number; solved: string };

const head = /^### ([A-Z]\d+) (.+)$/;
const facts = /^(\w+), (desk|phone)\. (Knows|Feels|Nothing)\. Target ([0-4])\.(?: Story .+\.)?$/;

/** Every problem of docs/problems.md by its number; more is the text of another such document. */
export function read(text = readFileSync(new URL("../../docs/problems.md", import.meta.url), "utf8")): Map<string, Entry> {
  const all = new Map<string, Entry>();
  let now: Entry | undefined;
  for (const line of text.split("\n")) {
    const [, id, says] = head.exec(line) ?? [];
    if (id) all.set(id, (now = { id, says: says!, who: "", device: "desk", start: "knows", target: -1, solved: "" }));
    else if (line.startsWith("#")) now = undefined;
    else if (now) {
      const f = facts.exec(line);
      if (f) Object.assign(now, { who: f[1]!.toLowerCase(), device: f[2], start: f[3]!.toLowerCase(), target: Number(f[4]) });
      else if (line.startsWith("- Solved: ")) now.solved = line.slice("- Solved: ".length);
    }
  }
  for (const p of all.values()) if (p.target < 0 || !p.solved) throw new Error(`docs/problems.md: ${p.id} lacks its line of facts or what counts as solved`);
  return all;
}

export type Given = {
  browser: Browser;
  /** Does this after the run, also when it failed. Leave the cell as you found it. */
  undo(what: () => Promise<unknown>): void;
};
/** How the person ended. */
export type End = {
  /** What they say came out of it, in their words. */
  answer: string;
  /** What they did, up to there. */
  steps: Step[];
  /** The page they were on last. */
  page: Page;
  /** The files they have on their computer now, by name. */
  loaded: string[];
};

export type Problem<F> = {
  /** Where the person is when it begins, such as app("crm"). */
  at: () => string;
  /** Makes the situation. What it returns, the others below get. */
  given: (hands: Given) => Promise<F>;
  /** Just before the person sits down: what their browser has to know, such as a page of somebody else's. */
  arrive?: (page: Page, facts: F) => Promise<unknown>;
  /** They are not signed in, and that is the problem. */
  out?: boolean;
  /** What the person has in their head besides the sentence, in German, in their words: names, amounts, days. Never a word of our screens. */
  knows?: (facts: F) => string;
  /** Files on the person's computer: name and path. */
  files?: (facts: F) => Record<string, string>;
  /** Looks at the cell, not at what the person believes: true, or what is missing. Only where the problem is a question does the answer count, held against the truth. Asked again for half a minute. */
  solved: (facts: F, end: End) => Promise<true | string>;
  /** Whether the product did it by itself, for target 4. */
  itself?: (facts: F) => Promise<boolean>;
  /** How many presses and entries the shortest way takes today. */
  way: number;
  /** What a right first press says, or the address it leads to. */
  first: RegExp;
};

export const problems = new Map<string, Problem<unknown>>();
/** Tells how one problem of docs/problems.md is set up and checked. */
export function problem<F>(id: string, how: Problem<F>) {
  if (problems.has(id)) throw new Error(`${id} is told twice`);
  problems.set(id, how as Problem<unknown>);
}

/** One thing the person did. */
export type Step = {
  n: number;
  /** press, type, choose, file, key, scroll, back, home, mail, code, unclear, done, giveup. */
  did: string;
  /** What stood on the thing they pressed, or what they typed or said. */
  what: string;
  why: string;
  url: string;
  picture: string;
  /** Seconds until the page was there. */
  took: number;
};
export type Counted = { presses: number; entries: number; back: number; unclear: string[]; firstRight: boolean; ended: "done" | "giveup" | "limit" };

/** Pure counting of what the person did. */
export function count(steps: Step[], first: RegExp, solved: boolean): Counted {
  const of = (...did: string[]) => steps.filter((s) => did.includes(s.did));
  const back = of("back", "home").length;
  const one = of("press", "type", "choose", "file")[0];
  const last = steps.at(-1)?.did;
  return {
    presses: of("press", "choose", "file", "key", "mail").length,
    entries: of("type").length,
    back,
    unclear: of("unclear").map((s) => s.what),
    // A way nobody thought of is right too when it led there without turning round.
    firstRight: !one || first.test(one.what) || first.test(one.url) || (solved && back === 0),
    ended: last === "done" || last === "giveup" ? last : "limit",
  };
}

/** What easy and prepared mean in numbers. Set once after the trial run (E-1300), the same before and after a change. */
export const limits = { detour: 1.5, sentences: 1, yeses: 4 };

/** The level of one run, 0 to 4, and why it is not higher. */
export function level(c: Counted, solved: boolean, itself: boolean, way: number): { level: number; because: string } {
  // Who gives up does not have it, whatever stands there by then.
  if (c.ended === "giveup") return { level: 0, because: "gave up" };
  if (!solved) return { level: 0, because: c.ended === "limit" ? "25 steps and not there" : "believes it is solved, and it is not" };
  const steps = c.presses + c.entries, most = Math.max(way + 1, Math.ceil(way * limits.detour));
  const hard = [
    !c.firstRight && "the first press was wrong",
    c.back > 0 && `turned round ${c.back} times`,
    c.unclear.length > 0 && `did not understand: ${c.unclear.join(", ")}`,
    steps > most && `${steps} steps where ${way} do`,
  ].filter(Boolean);
  if (hard.length) return { level: 1, because: hard.join("; ") };
  if (c.entries > limits.sentences || c.presses > limits.yeses) return { level: 2, because: `${c.entries} entries and ${c.presses} presses of their own` };
  return itself ? { level: 4, because: "the product did it by itself" } : { level: 3, because: "one sentence or a yes was enough" };
}

/** The level of a problem over its runs: the middle one, the lower of two. */
export const middle = (levels: number[]) => [...levels].sort((a, b) => a - b)[Math.floor((levels.length - 1) / 2)]!;
