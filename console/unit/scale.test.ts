// Unit checks of drawing sizes to scale (E-1760), run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { side, square, toScale, across, fitting } from "../src/lib/scale.ts";

const GB = 2 ** 30;

test("area is amount, and what is too small to see keeps the least size", () => {
  const [a, b, c] = toScale([40 * GB, 10 * GB, 0.01 * GB], 200, 160);
  assert.deepEqual([a!.w, a!.h], [200, 160]);
  assert.deepEqual([b!.w, b!.h], [100, 80]);
  assert.deepEqual(c, { w: 20, h: 16, least: true });
  assert.deepEqual(toScale([], 200, 160), []);
  assert.equal(toScale([0], 200, 160)[0]!.least, true);
});

test("one square of the scale is a round amount, the largest store some 20 to 50 of them", () => {
  for (const [top, want] of [[2048, 50], [500, 10], [32, 1], [8, 0.25], [0.5, 1 / 64]] as const) assert.equal(square(top * GB), want * GB);
  for (let gb = 0.1; gb < 1e5; gb *= 1.37) {
    const n = (gb * GB) / square(gb * GB);
    assert.ok(n >= 19.9 && n <= 50.1, `${gb} GB: ${n}`);
  }
  assert.ok(square(0) > 0);
  assert.equal(side(10 * GB, 40 * GB, 200, 200), 100);
});

test("the cores of a processor stand in whole rows and fit their room", () => {
  assert.deepEqual([1, 2, 3, 4, 6, 7, 8, 12, 16, 64, 128].map(across), [1, 2, 3, 2, 3, 3, 4, 4, 4, 8, 16]);
  for (const n of [1, 4, 8, 48, 128, 256]) {
    const { side, gap } = fitting(n, 84, 64), rows = Math.ceil(n / across(n));
    assert.ok(across(n) * (side + gap) - gap <= 84 && rows * (side + gap) - gap <= 64, `${n} cores`);
  }
});
