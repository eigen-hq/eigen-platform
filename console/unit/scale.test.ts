// Unit checks of what the solid pictures are drawn from (E-1760, E-1820 to
// E-1822), run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { seen } from "../src/ds/viz/view.ts";
import { across } from "../src/lib/scale.ts";
import { insides } from "../src/pages/storage/boardplan.ts";
import { boards } from "../src/pages/storage/drumplan.ts";
import { built } from "../src/pages/apps/app/builtplan.ts";

const GB = 2 ** 30;
const close = (a: number, b: number) => assert.ok(Math.abs(a - b) < 0.02 * b, `${a}, not ${b}`);

test("the cores of a processor stand in whole rows", () => {
  assert.deepEqual([1, 2, 3, 4, 6, 7, 8, 12, 16, 64, 128].map(across), [1, 2, 3, 2, 3, 3, 4, 4, 4, 8, 16]);
});

test("a database is a drum as large as its room, on a plate that holds them all", () => {
  const all = boards([[{ key: "a", room: 40 * GB, used: 10 * GB }, { key: "b", room: 5 * GB }], Array.from({ length: 7 }, (_, i) => ({ key: `c${i}`, room: 10 * GB, used: 0 }))], 340);
  const [a, b] = all[0]!.drums;
  // Volume is amount.
  close((a!.r ** 2 * a!.h) / (b!.r ** 2 * b!.h), 8);
  assert.deepEqual([a!.full, b!.full], [0.25, undefined]);
  for (const p of all) {
    assert.ok(seen(p.a, p.b, 0).w <= 340);
    for (const d of p.drums) {
      assert.ok(Math.abs(d.x) + d.r <= p.a / 2 && Math.abs(d.z) + d.r <= p.b / 2, `${d.key} stands on its plate`);
      for (const o of p.drums) if (o !== d) assert.ok(Math.hypot(o.x - d.x, o.z - d.z) >= d.r + o.r, `${d.key} and ${o.key} stand apart`);
    }
  }
});

test("a server's parts are to one scale and lit as far as they are used", () => {
  const [big, small] = insides([{ cores: 8, coresUsed: 2.5, memory: 32 * GB, memoryUsed: 16 * GB, disk: 480 * GB, diskUsed: 120 * GB }, { cores: 2, memory: 8 * GB, memoryUsed: 7.5 * GB, disk: 240 * GB }], 220);
  assert.deepEqual(big!.cores.map((c) => c.lit), [1, 1, 0.5, 0, 0, 0, 0, 0]);
  assert.equal(big!.sticks.length, 4 * small!.sticks.length);
  assert.equal(big!.sticks.reduce((n, s) => n + s.lit, 0), big!.sticks.length / 2);
  close(big!.disk.w, 2 * small!.disk.w);
  assert.deepEqual([big!.tight, small!.tight], [{ cpu: false, memory: false, disk: false }, { cpu: false, memory: true, disk: false }]);
});

test("an app stands beside its stores, nothing touches and all of it fits", () => {
  const p = built([{ key: "files", room: 80 * GB, used: 20 * GB }, { key: "db", room: 10 * GB, round: true }], 300, 46);
  assert.ok(seen(p.a, p.b, 0).w <= 300);
  const [files, db] = p.stores;
  assert.ok(p.app!.x + p.app!.s / 2 < files!.x - files!.r && files!.x + files!.r < db!.x - db!.r && db!.x + db!.r <= p.a / 2);
  assert.deepEqual([files!.full, db!.full], [0.25, undefined]);
  close((4 * files!.r * files!.d! * files!.h) / 2 / ((Math.PI * db!.r ** 2 * db!.h)), 8);
});
