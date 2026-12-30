// The boxes of Installs and the rooms of a person's own apps, as numbers.
import assert from "node:assert/strict";
import test from "node:test";
import { yard } from "../src/pages/deploy/crateplan.ts";
import { room } from "../src/pages/own/roomplan.ts";
import { seen } from "../src/ds/viz/view.ts";

test("every box is on its plate, none in another, and the picture fits its room", () => {
  for (const n of [1, 4, 5, 9]) {
    const y = yard(Array.from({ length: n }, (_, i) => ({ key: `a${i}`, full: i / n })), 320);
    assert.ok(seen(y.a, y.b, 0).w <= 320, `${n}`);
    for (const a of y.crates) {
      assert.ok(Math.abs(a.x) + a.r < y.a / 2 && Math.abs(a.z) + a.r < y.b / 2 && a.full > 0, `${n} ${a.key}`);
      for (const b of y.crates) assert.ok(a === b || Math.abs(a.x - b.x) > 2 * a.r || Math.abs(a.z - b.z) > 2 * a.r, `${n} ${a.key} ${b.key}`);
    }
  }
});

test("what an app reaches stands outside its glass and on the plate", () => {
  for (const n of [0, 1, 3, 5]) {
    const r = room(Array.from({ length: n }, (_, i) => String(i)), 300);
    for (const p of r.pads) assert.ok(p.x - r.pad / 2 > r.glass.x + r.glass.w / 2 && p.x + r.pad / 2 < r.a / 2 && Math.abs(p.z) + r.pad / 2 <= r.b / 2 - 4, `${n} ${p.key}`);
    assert.ok(seen(r.a, r.b, 0).w <= 301);
  }
});
