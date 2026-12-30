// Unit checks of the nights and their places (E-1831), run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { NAME, nightsAt, on, sent } from "../src/pages/backups/nightplan.ts";

const all = [[1, 1, 0], [1, 1, 1], [3, 7, 2], [20, 7, 4], [60, 7, 3], [0, 2, 1]].flatMap(([apps, tiers, places]) => [680, 1060].map((wide) => ({ apps: apps!, tiers: tiers!, places: places!, free: wide > 700, wide })));

test("the nights, their apps and every place stand in the picture", () => {
  for (const q of all) {
    const l = nightsAt(q), say = JSON.stringify(q);
    assert.ok(l.k > 0.4 && Number.isFinite(l.high), say);
    const boxes = [{ x: l.x, z: l.z, a: l.a, b: l.b, h: (q.tiers - 1) * l.step + l.thick }, ...l.places.map((p) => ({ ...p, a: l.plate, b: l.plate, h: 0 }))];
    for (const o of boxes)
      for (const sx of [-1, 1]) for (const sz of [-1, 1]) for (const y of [0, o.h]) {
        const [x, py] = on(l, o.x + (sx * o.a) / 2, y, o.z + (sz * o.b) / 2);
        assert.ok(x >= 0 && x <= q.wide && py >= 0 && py <= l.high - NAME, `${say}: ${x} ${py}`);
      }
  }
});

test("on a phone the nights leave room for their days", () => {
  for (const apps of [1, 3, 20, 60]) {
    const l = nightsAt({ apps, tiers: 5, places: 0, narrow: true, wide: 326 });
    for (const [x, z] of [[-1, -1], [-1, 1], [1, -1], [1, 1]] as const) for (const y of [0, 4 * l.step + l.thick]) {
      const [px] = on(l, l.x + (x * l.a) / 2, y, l.z + (z * l.b) / 2);
      assert.ok(px >= 0 && px <= 326 - 62, `${apps}: ${px}`);
    }
  }
});

test("each app stands on the night and beside the others, and each way can be drawn", () => {
  for (const q of all) {
    const l = nightsAt(q);
    assert.equal(l.apps.length, q.apps);
    l.apps.forEach((a, i) => {
      assert.ok(Math.abs(a.x - l.x) + l.tile / 2 <= l.a / 2 && Math.abs(a.z - l.z) + l.tile / 2 <= l.b / 2);
      for (const b of l.apps.slice(i + 1)) assert.ok(Math.abs(a.x - b.x) > l.tile || Math.abs(a.z - b.z) > l.tile);
    });
    l.places.forEach((_, i) => assert.match(sent(l, i), /^M[-\d.]+ [-\d.]+(?:[LQ][-\d. ]+)+$/));
  }
});
