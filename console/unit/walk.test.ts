import assert from "node:assert/strict";
import { test } from "node:test";
import { walk } from "../src/ds/viz/walk.ts";

test("points lie at equal steps along lines and bends", () => {
  const l = walk("M0 0L30 0L30 40")!;
  assert.equal(l.long, 70);
  assert.deepEqual(l.steps(8).map((p) => p.map(Math.round)), [[0, 0], [10, 0], [20, 0], [30, 0], [30, 10], [30, 20], [30, 30], [30, 40]]);
  // A quarter of a circle as a bend: nearly as long as the arc, its middle on it, from the first to the last point.
  const c = walk("M100 0C100 55.23 55.23 100 0 100")!, q = c.steps(3);
  assert.ok(Math.abs(c.long - 157.1) < 0.3, String(c.long));
  assert.ok(Math.abs(Math.hypot(...q[1]!) - 100) < 0.5 && Math.abs(q[1]![0] - q[1]![1]) < 0.5);
  assert.deepEqual([q[0], q[2]!.map(Math.round)], [[100, 0], [0, 100]]);
  assert.ok(walk("M10.5-3.2L20 1e1Q20 20 30 20")!.long > 30);
  // One point has no way; anything else is the browser's to answer.
  assert.deepEqual(walk("M5 5L5 5")!.steps(3), [[5, 5], [5, 5], [5, 5]]);
  assert.equal(walk("M0 0A5 5 0 0 1 10 0"), undefined);
  assert.equal(walk("m0 0l5 5"), undefined);
});
