import assert from "node:assert/strict";
import { test } from "node:test";
import { put, tookAt } from "../src/ds/holds.ts";

test("a part's height is remembered for the width it had", () => {
  assert.equal(tookAt([1000, 320], 1010), 320);
  // In a narrower window it lays itself out anew: what it took before says nothing.
  assert.equal(tookAt([1000, 320], 700), undefined);
  assert.equal(tookAt(undefined, 700), undefined);
});

test("only parts seen lately are kept", () => {
  const all = {};
  for (const key of ["a", "b", "c"]) put(all, key, 100, 10, 3);
  put(all, "a", 100, 20, 3); // seen again, so b is the oldest now
  put(all, "d", 100, 10, 3);
  assert.deepEqual(all, { c: [100, 10], a: [100, 20], d: [100, 10] });
});
