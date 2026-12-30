// A test that no run starts is no test (E-1447): 28 of them once stood in
// tests/ for a month, and nobody noticed that nothing ran them.
import assert from "node:assert/strict";
import { existsSync, globSync, readFileSync } from "node:fs";
import { test } from "node:test";

const root = new URL("../../", import.meta.url).pathname;
const read = (path: string) => readFileSync(root + path, "utf8");
/** What runs, without what a comment says of it. */
const steps = (path: string) => read(path).replace(/^\s*#.*\n/gm, "");

/** What only a person starts, and why. */
const byHand: Record<string, string> = { problems: "somebody sits at the problem (make problems)", look: "it takes pictures for whoever builds, and judges nothing (make look)" };

// The image is built from the console's folder alone.
const alone = !existsSync(root + "Makefile") && "only in the repo";

test("a workflow starts every kind of browser test", { skip: alone }, () => {
  const { scripts } = JSON.parse(read("console/package.json")) as { scripts: Record<string, string> };
  const make = steps("Makefile"), stories = /^STORIES = (.*)$/m.exec(make)![1]!;
  // Each target with what it runs, in the words of the end.
  const targets = [...make.matchAll(/^([\w-]+):(?!=).*\n((?:\t.*\n)+)/gm)].map(([, name, runs]) => ({ name: name!, runs: runs!.replaceAll("$(call STORIES", stories).replace(/\btest\/[\w-]+\.sh\b/g, steps).replace(/npm run (?:--silent )?([\w-]+)/g, (_, script: string) => scripts[script] ?? "") }));
  const workflows = globSync(".github/workflows/*.yml", { cwd: root }).map(steps).join("\n");
  const kinds = globSync("console/**/playwright.config.ts", { cwd: root, exclude: (path) => path.endsWith("node_modules") }).map((path) => path.replace("console/", ""));
  assert.ok(kinds.length > 5, "the configurations are found");
  for (const kind of kinds) {
    if (kind.split("/")[0]! in byHand) continue;
    const by = targets.filter((t) => t.runs.includes(` ${kind}`)).map((t) => t.name);
    assert.ok(by.some((name) => new RegExp(`run: make( [\\w-]+)* ${name}(?![\\w-])`).test(workflows)), `console/${kind} is started by ${by.length ? `make ${by.join(", make ")}, which no workflow runs` : "no target of the Makefile"}`);
  }
});

// A Go test that needs a real neighbour skips itself without its address, and a run with it skipped is green.
test("a run sets everything the Go tests ask for", { skip: alone }, () => {
  const asks = new Map<string, string>();
  for (const path of globSync("{internal,deploy,cmd}/**/*_test.go", { cwd: root }))
    for (const [, get, name] of read(path).matchAll(/(Getenv\(|LookupEnv\()?"([A-Z][A-Z0-9]*_[A-Z0-9_]+)"/g)) if (get || name!.includes("_TEST_")) asks.set(name!, path);
  assert.ok(asks.size > 15, "the settings are found");
  const runs = ["Makefile", ...globSync("test/*.sh", { cwd: root })].map(steps).join("\n");
  for (const [name, path] of asks) assert.match(runs, new RegExp(`\\b${name}=`), `${path} asks for ${name}, which neither the Makefile nor a script in test/ sets: its tests skip themselves`);
});
