// A test that no run starts is no test (E-1447): 28 of them once stood in
// tests/ for a month, and nobody noticed that nothing ran them.
import assert from "node:assert/strict";
import { existsSync, globSync, readFileSync } from "node:fs";
import { test } from "node:test";

const root = new URL("../../", import.meta.url).pathname;
const read = (path: string) => readFileSync(root + path, "utf8");

/** What only a person starts, and why. */
const byHand: Record<string, string> = { problems: "somebody sits at the problem (make problems)" };

// The image is built from the console's folder alone.
const alone = !existsSync(root + "Makefile") && "only in the repo";

test("a workflow starts every kind of browser test", { skip: alone }, () => {
  const { scripts } = JSON.parse(read("console/package.json")) as { scripts: Record<string, string> };
  const make = read("Makefile"), stories = /^STORIES = (.*)$/m.exec(make)![1]!;
  // Each target with what it runs, in the words of the end.
  const targets = [...make.matchAll(/^([\w-]+):(?!=).*\n((?:\t.*\n)+)/gm)].map(([, name, runs]) => ({ name: name!, runs: runs!.replaceAll("$(call STORIES", stories).replace(/\btest\/[\w-]+\.sh\b/g, read).replace(/npm run (?:--silent )?([\w-]+)/g, (_, script: string) => scripts[script] ?? "") }));
  const workflows = globSync(".github/workflows/*.yml", { cwd: root }).map(read).join("\n");
  const kinds = globSync("console/**/playwright.config.ts", { cwd: root, exclude: (path) => path.endsWith("node_modules") }).map((path) => path.replace("console/", ""));
  assert.ok(kinds.length > 5, "the configurations are found");
  for (const kind of kinds) {
    if (kind.split("/")[0]! in byHand) continue;
    const by = targets.filter((t) => t.runs.includes(` ${kind}`)).map((t) => t.name);
    assert.ok(by.some((name) => new RegExp(`run: make( [\\w-]+)* ${name}\\b`).test(workflows)), `console/${kind} is started by ${by.length ? `make ${by.join(", make ")}, which no workflow runs` : "no target of the Makefile"}`);
  }
});
