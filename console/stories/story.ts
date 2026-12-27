// The helper every story is told with. What a story is and what its person
// must see stands in docs/stories.md, in words anybody reads; a test here
// walks it in a real browser and quotes each of those lines where it proves
// it. A line nobody proves fails the story, and so does one the document
// does not have.
import { readFileSync } from "node:fs";
import { test as base, type Browser, type Page } from "@playwright/test";
import { byKeys } from "@cell/ui/a11y";
import { open, type Device, type Person } from "./people.ts";

/** One line of a story. later says why no test here proves it: only a real cell can show it, or the product does not keep it yet. */
export type Line = { text: string; later?: "real cell" | "not yet" };
export type Told = { id: string; title: string; must: Line[] };

/** Every story of docs/stories.md by its number. */
export function read(): Map<string, Told> {
  const all = new Map<string, Told>();
  let now: Told | undefined;
  for (const line of readFileSync(new URL("../../docs/stories.md", import.meta.url), "utf8").split("\n")) {
    const head = /^### ([A-Z]\d+) (.+)$/.exec(line);
    if (head) all.set(head[1]!, (now = { id: head[1]!, title: head[2]!, must: [] }));
    else if (line.startsWith("#")) now = undefined;
    else if (now && line.startsWith("- ")) {
      const [, text, later] = /^- (.*?)(?: \((real cell|not yet)\))?$/.exec(line)!;
      now.must.push({ text: text!, later: later as Line["later"] });
    }
  }
  return all;
}

/** A test after which every browser is closed again: a page left open goes on asking the cell. With KEYS=1 nobody in it has a mouse. */
export const test = base.extend<{ closing: void; undo: Hands["undo"] }>({
  closing: [
    async ({ browser }, use, now) => {
      if (process.env.KEYS) await byKeys(browser);
      const make = browser.newContext, wrong: string[] = [];
      browser.newContext = async (of) => {
        const context = await make.call(browser, of);
        context.on("console", (m) => m.type() === "error" && wrong.push(`${m.page()?.url() ?? ""} ${m.text()}`));
        context.on("weberror", (e) => wrong.push(`${e.page()?.url() ?? ""} ${e.error().stack ?? e.error().message}`));
        return context;
      };
      await use();
      browser.newContext = make;
      await Promise.all(browser.contexts().map((c) => c.close()));
      // Where a story failed on GitHub, its log is all there is to see.
      if (now.status !== now.expectedStatus && wrong.length) console.log(`What the pages of ${now.title} wrote down as wrong:\n${wrong.slice(-20).join("\n")}`);
    },
    { auto: true },
  ],
  // It has time of its own, also after a story that ran out of its, and one
  // thing that does not go back keeps none of the others from it.
  undo: [
    async ({ closing: _ }, use) => {
      const all: (() => Promise<unknown>)[] = [];
      await use((what) => all.unshift(what));
      const failed: unknown[] = [];
      for (const what of all) await what().catch((e) => failed.push(e));
      if (failed.length) throw failed[0];
    },
    { timeout: 180_000 },
  ],
});

const stories = read();

export type Hands = {
  /** Proves one line of the story, word for word as docs/stories.md has it. */
  must(line: string, see: () => Promise<unknown>): Promise<void>;
  /** A page of this person's own browser, signed in. */
  as(who: Person, device?: Device): Promise<Page>;
  browser: Browser;
  /** Leaves the story out where this cell cannot tell it, with the reason. */
  skip(when: boolean, why: string): void;
  /** Gives the story three times the time of the others, for what takes long by itself. */
  long(): void;
  /** Does this after the story, also when it failed: what the others must not meet. */
  undo(what: () => Promise<unknown>): void;
};

/** Tells one story of docs/stories.md. */
export function story(id: string, tell: (hands: Hands) => Promise<void>) {
  const told = stories.get(id);
  if (!told) throw new Error(`docs/stories.md has no story ${id}`);
  test(`${id} ${told.title}`, async ({ browser, undo }) => {
    const left = new Set(told.must.filter((l) => !l.later).map((l) => l.text));
    await tell({
      browser,
      skip: (when, why) => test.skip(when, why),
      long: () => test.slow(),
      undo,
      as: (who, device) => open(browser, who, device),
      async must(line, see) {
        if (!told.must.some((l) => l.text === line)) throw new Error(`story ${id} in docs/stories.md does not say: ${line}`);
        await test.step(line, see);
        left.delete(line);
      },
    });
    if (left.size) throw new Error(`story ${id} says more than its test proves:\n- ${[...left].join("\n- ")}`);
  });
}
