// Unit checks of plain helpers, run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { convert, listed, prefill } from "../src/lib/prices.ts";

const list = { claude: { "claude-x": { input: 3, output: 15 } }, mine: { "gpt-y": { input: 2.5, output: 10 } } };

test("a model is found by its name or by the name without its date", () => {
  assert.deepEqual(listed(list, "claude-x"), { input: 3, output: 15 });
  assert.deepEqual(listed(list, "claude-x-20251001"), { input: 3, output: 15 });
  assert.deepEqual(listed(list, "gpt-y"), { input: 2.5, output: 10 });
  assert.equal(listed(list, "gpt-z"), undefined);
  assert.equal(listed(undefined, "claude-x"), undefined);
});

test("prefill fills only empty prices, in the currency", () => {
  const form = () => ({ "claude-x": { input: null as number | null, output: null as number | null }, "gpt-y": { input: null, output: null }, set: { input: 1, output: 2 } });
  const f = form();
  assert.deepEqual(prefill(f, "USD", list), ["claude-x", "gpt-y"]);
  assert.deepEqual(f["claude-x"], { input: 3, output: 15 });
  assert.deepEqual(f.set, { input: 1, output: 2 });
  const own = { "claude-x": { input: 9 as number | null, output: null as number | null } };
  assert.deepEqual(prefill(own, "USD", list), []);
  assert.deepEqual(own["claude-x"], { input: 9, output: null });
  assert.deepEqual(prefill(form(), "EUR", list), []);
  const eur = form();
  assert.deepEqual(prefill(eur, "EUR", list, { USD: 1, EUR: 1.028 }), ["claude-x", "gpt-y"]);
  assert.deepEqual(eur["claude-x"], { input: 3.084, output: 15.42 });
  convert(eur, "EUR", "USD", { USD: 1, EUR: 1.028 });
  assert.deepEqual(eur["claude-x"], { input: 3, output: 15 });
});
