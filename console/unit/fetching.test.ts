import assert from "node:assert/strict";
import { test } from "node:test";

const store: Record<string, string> = {};
Object.assign(globalThis, { localStorage: { getItem: (k: string) => store[k] ?? null, setItem: (k: string, v: string) => void (store[k] = v), removeItem: (k: string) => void delete store[k] } });
const { fetched, fetches, fetching, pasted } = await import("../src/lib/fetching.ts");

test("who went for a key finds the fields open for a day, until it is here or put off", () => {
  const now = Date.parse("2026-12-27T20:00:00Z");
  assert.equal(fetching("storage", now), false);
  fetches("storage", now);
  assert.deepEqual([fetching("storage", now + 3600_000), fetching("anthropic", now), fetching("storage", now + 25 * 3600_000)], [true, false, false]);
  fetched("storage", "anthropic");
  assert.equal(fetching("storage", now), false);
});

test("a pasted key is told from a typed one", () => {
  assert.deepEqual([pasted("", "wJalrXUtnFEMI"), pasted("wJalrXU", "wJalrXUt"), pasted("", "w"), pasted("wJalrXUtnFEMI", "")], [true, false, false, false]);
});
