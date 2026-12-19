// An app's title is someone's free text (a manifest's, or any agent's PATCH):
// what the console hands an agent names the app by its name, and outside
// text only as quoted data (E-579). Run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

const pages = [
  "backups/Backups.svelte",
  "start/Changes.svelte",
  "security/Updates.svelte",
  "security/Security.svelte",
  "security/Place.svelte",
  "security/AppEdge.svelte",
  "security/NewPlaces.svelte",
  "apps/app/Way.svelte",
  "apps/app/Waits.svelte",
  "apps/app/reach/Reach.svelte",
];

test("a hand-off to an agent names the app, never its title", () => {
  for (const p of pages) {
    const src = readFileSync(new URL(`../src/pages/${p}`, import.meta.url), "utf8");
    // Each call that starts an agent's task, with what it says up to the end of the line,
    // and flopAsk, the text one of them hands over.
    const calls = src.split("\n").flatMap((l) => [...l.matchAll(/(?:ask\.(?:open|after)|handOver\.open|failureAsk|render asking|const flopAsk = )\(.*$/g)].map((m) => m[0]));
    const multi = [...src.matchAll(/handOver\.open\([\s\S]*?\n\s*\);/g)].map((m) => m[0]);
    for (const c of [...calls, ...multi]) {
      assert.doesNotMatch(c, /\$\{[^}]*(?:\.title\b|\btitle\()/, `${p}: ${c.slice(0, 120)}`);
    }
  }
});
