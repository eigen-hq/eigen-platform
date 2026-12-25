// A list's key tells its entries apart, and two alike stop Svelte from drawing
// it. What a person reads can be the same twice: two apps of one title, two
// notes of one text (E-1246). Such a list goes by an id, or without a key.
import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { test } from "node:test";

const src = new URL("../src/", import.meta.url);
const EACH = /\{#each .+? as .+? \((.+?)\)\}/g;
const READ = /\b(title|label|text|word|what|says|note|subject)\b/;

test("no list tells its entries apart by words a person reads", () => {
  const bad = readdirSync(src, { recursive: true, encoding: "utf8" })
    .filter((f) => f.endsWith(".svelte"))
    .flatMap((f) => [...readFileSync(new URL(f, src), "utf8").matchAll(EACH)].filter((m) => READ.test(m[1]!)).map((m) => `${f}: ${m[0].slice(0, 120)}`));
  assert.deepEqual(bad, []);
});
