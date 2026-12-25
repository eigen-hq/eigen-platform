// Where the bubbles of a vessel float: apart, inside, off the words.
import assert from "node:assert/strict";
import { test } from "node:test";
import { float, type Place } from "../src/ds/viz/float.ts";

const GB = 2 ** 30;
const apps = [43, 14, 5.6, 5, 4.1, 3.4, 3.4, 3.2, 3].map((g, i) => ({ key: `a${i}`, size: g * GB, sunk: i === 1 || i === 8 }));
const apart = (ps: Place[]) => ps.every((p, i) => ps.slice(i + 1).every((q) => Math.abs(p.x - q.x) >= p.hw + q.hw - 1 || Math.abs(p.y - q.y) >= p.hh + q.hh - 1));

test("bubbles lie apart, inside the vessel and off the words", () => {
  for (const [w, h] of [[1088, 340], [700, 340], [311, 440]] as const) {
    const level = 0.61 * h, words = { x0: 0, y0: h - 50, x1: 200, y1: h }, ps = float(apps, 743 * GB, w, h, level, [words]);
    assert.equal(ps.length, apps.length);
    assert.ok(apart(ps), `apart at ${w}`);
    for (const p of ps) {
      assert.ok(p.x - p.hw >= 0 && p.x + p.hw <= w && p.y + p.hh <= h && p.y - p.hh >= h - level, `inside at ${w}: ${p.key}`);
      assert.ok(p.x - p.hw >= words.x1 || p.y + p.hh <= words.y0, `off the words at ${w}: ${p.key}`);
    }
  }
});

test("on a phone every bubble can be pressed, however full the disk is and whatever is on it", () => {
  // An app that takes most of it among many small ones, down to a disk with hardly anything on it.
  for (const pct of [0.12, 0.2, 0.35, 0.6, 0.9])
    for (const sizes of [[614, 90, 60, 40, 30, 20, 20, 15, 15], [9, 9, 9, 8, 8, 8, 7, 7, 7, 6, 6, 6]]) {
      const used = 1.2 * sizes.reduce((a, b) => a + b), level = pct * 432, words = [{ x0: 0, y0: 0, x1: 190, y1: 84 }, { x0: 0, y0: 380, x1: 190, y1: 440 }];
      const ps = float(sizes.map((size, i) => ({ key: `${i}`, size })), used, 326, 440, level, words);
      assert.ok(apart(ps) && ps.every((p) => p.r >= 13), `apart at ${pct}, ${sizes.length} apps`);
    }
});

test("a bubble's area is its share of the liquid, and what nobody uses lies low", () => {
  const ps = float(apps, 743 * GB, 1088, 340, 207), [big, left] = [ps[0]!, ps[1]!];
  assert.ok(Math.abs((Math.PI * big.r ** 2) / (1088 * 207) - 43 / 743) < 0.001);
  assert.equal(left.y + left.hh, 340 - 6);
});

test("an almost empty disk still shows its apps, and nothing used shows none", () => {
  const ps = float(apps.slice(0, 2), 60 * GB, 600, 340, 12);
  assert.ok(ps[0]!.r >= 26 && ps.every((p) => p.y + p.hh <= 340));
  assert.deepEqual(float([], 0, 600, 340, 12), []);
});

test("all bubbles are named where there is room, else the larger, and a crowd is placed quickly", () => {
  for (const [w, h] of [[1088, 340], [311, 440]] as const) assert.ok(float(apps, 743 * GB, w, h, 0.61 * h).every((p) => p.name), `all at ${w}`);
  const many = Array.from({ length: 40 }, (_, i) => ({ key: `${i}`, size: (40 - i) * GB })), t = performance.now(), ps = float(many, 900 * GB, 311, 440, 268);
  assert.ok(performance.now() - t < 500);
  const named = ps.map((p) => !!p.name);
  assert.equal(ps.length, 40);
  assert.equal(named.lastIndexOf(true) + 1, named.filter(Boolean).length);
});
