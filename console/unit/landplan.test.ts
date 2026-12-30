// Unit checks of where everything stands on the map (E-1830), run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { away, between, fromDoor, land, outward, past, spot, toShared, way } from "../src/pages/start/landplan.ts";

const cell = (servers: [memory: number, apps: number][], more: object = {}) =>
  land({ servers: servers.map(([size, n], i) => ({ key: `s${i}`, size, apps: Array.from({ length: n }, (_, j) => `${i}-${j}`) })), shared: ["db", "files", "mail", "ai"], wide: 1128, ...more });
const cells = { one: cell([[8, 1]]), usual: cell([[32, 11], [32, 7], [16, 4], [16, 0]]), full: cell([[64, 60]]), many: cell(Array.from({ length: 8 }, (_, i) => [32, i * 3])), crowded: cell([[4, 10], [64, 3]]), phone: cell([[32, 11], [16, 4]], { wide: 356, narrow: true, shared: ["db", "files", "mail", "ai", "know"] }) };

test("a server is as wide as its memory, and all stand in the picture", () => {
  const [a, b, c, d] = cells.usual.servers;
  assert.equal(a!.a, b!.a);
  assert.equal(c!.a, d!.a);
  assert.ok(a!.a > c!.a * 1.5);
  for (const [name, l] of Object.entries(cells))
    for (const v of [...l.servers, ...(l.base ? [l.base] : [])])
      for (const sx of [-1, 1]) for (const sz of [-1, 1]) {
        const [x, y] = spot(v.x + (sx * v.a) / 2, 0, v.z + (sz * v.b) / 2);
        assert.ok(Math.abs(x) <= l.width / 2 + 0.01 && Math.abs(y) <= l.high / 2 + 12, `${name}: ${v.key} leaves the picture`);
      }
});

test("every app stands on its own server and touches no other", () => {
  for (const [name, l] of Object.entries(cells)) {
    for (const a of l.apps) {
      const v = l.servers[a.on]!;
      assert.ok(Math.abs(a.x - v.x) + l.tile / 2 <= v.a / 2 + 0.01 && Math.abs(a.z - v.z) + l.tile / 2 <= v.b / 2 + 0.01, `${name}: ${a.key} is over the edge`);
    }
    l.apps.forEach((a, i) => l.apps.slice(i + 1).forEach((b) => assert.ok(Math.abs(a.x - b.x) > l.tile || Math.abs(a.z - b.z) > l.tile, `${name}: ${a.key} stands in ${b.key}`)));
  }
});

test("a way runs beside the apps, never through one, and can always be drawn", () => {
  for (const [name, l] of Object.entries(cells)) {
    const ways = l.apps.flatMap((a) => [...l.shared.map((s, i) => toShared(a, s, l, i)), fromDoor(a, l), past(a, l), past(a, l, outward(-60, l, 60).at(-1)), ...l.apps.slice(0, 5).filter((b) => b !== a).map((b) => between(a, b, l))]);
    for (const w of ways)
      w.slice(1).forEach(([x, up, z], i) => {
        const [px, pup, pz] = w[i]!;
        // Only the last piece, into the app itself, meets a tile, and at its edge.
        for (const t of l.apps) if (up && pup) for (let k = 0.05; k < 1; k += 0.05) assert.ok(Math.abs(px + (x - px) * k - t.x) > l.tile / 2 - 0.5 || Math.abs(pz + (z - pz) * k - t.z) > l.tile / 2 - 0.5, `${name}: a way runs through ${t.key}`);
      });
    for (const w of [...ways, outward(0, l, 60), away(l.shared[0]!, l, 60)]) assert.match(way(w, l), /^M[-\d.]+ [-\d.]+(?:[LQ][-\d. ]+)+$/);
  }
});

test("what one app has with another never runs along what all share", () => {
  for (const l of Object.values(cells))
    for (const a of l.apps) for (const b of l.apps) if (a !== b) for (const [, , z] of between(a, b, l)) assert.ok(z < Math.max(...l.servers.map((v) => v.z + v.b / 2)));
});
