import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { posix } from "node:path";
import { test } from "node:test";

// macOS ignores case in file names: there "./again.svelte" finds Again.svelte
// before again.svelte.ts, and the console stays blank. An import beside such
// a namesake says its whole file name, with .ts.
test("no import finds another file where case does not count", () => {
  const src = new URL("../src/", import.meta.url);
  const files = (readdirSync(src, { recursive: true }) as string[]).map((f) => f.replaceAll("\\", "/"));
  const exact = new Set(files), lower = new Set(files.map((f) => f.toLowerCase()));
  const wrong = files.filter((f) => /\.(svelte|ts)$/.test(f)).flatMap((f) =>
    [...readFileSync(new URL(f, src), "utf8").matchAll(/\b(?:from|import)\s*\(?\s*["'](\.[^"']+)["']/g)]
      .map((m) => m[1]!)
      .filter((to) => {
        const path = posix.join(posix.dirname(f), to);
        return !exact.has(path) && lower.has(path.toLowerCase());
      })
      .map((to) => `${f}: ${to}`),
  );
  assert.deepEqual(wrong, []);
});
