// Unit checks of the disks to scale (E-1760), run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import type { components } from "../src/lib/api/schema";
import { housed } from "../src/pages/storage/housed.ts";
import { grounds, lying, plan, seen, PAD, RIM, RISE, TURN } from "../src/pages/storage/driveplan.ts";
import { layApps, onDisks } from "../src/pages/storage/disklay.ts";

type S = components["schemas"];
const area = (b: { w: number; h: number }) => b.w * b.h;

test("an app lies on every machine that holds a copy, its objects where the file storage is, and nothing is guessed", () => {
  const nodes = [{ name: "m1", apps: ["chat"] }, { name: "m2", apps: ["files"] }];
  const apps = [{ name: "files", data: { size: "9Gi", volumes: 1, copied: 1, secondCopy: "On", machines: ["m1", "m2"] } }, { name: "chat" }, { name: "lost" }] as Pick<S["App"], "name" | "data">[];
  const taking = [{ app: "files", files: 90, database: 10 }, { app: "chat", files: 5, database: 0 }, { app: "lost", files: 7, database: 0 }];
  const use = { measured: true, apps: taking, leftovers: [{ app: "old", size: 3 }], files: { machine: "m1", apps: [{ app: "files", bytes: 20 }] } } as unknown as S["Storage"];
  const on = onDisks(nodes, apps, use, taking);
  assert.deepEqual(on.get("m1"), [{ key: "app:files", value: 60 }, { key: "app:chat", value: 5 }]);
  assert.deepEqual(on.get("m2"), [{ key: "app:files", value: 40 }]);
  // Where the cell says it, that counts: a database on another machine than its app.
  const said = onDisks(nodes, apps, { ...use, assistants: { on: [{ machine: "m2", bytes: 8 }] } } as S["Storage"], [{ app: "chat", files: 5, database: 9, on: [{ machine: "m1", bytes: 5 }, { machine: "m2", bytes: 9 }] }]);
  assert.deepEqual([...said], [["m1", [{ key: "app:chat", value: 5 }]], ["m2", [{ key: "app:chat", value: 9 }, { key: "assistants", value: 8 }]]]);
  const one = onDisks(nodes.slice(0, 1), apps, use, taking).get("m1")!;
  assert.equal(one.reduce((n, l) => n + l.value, 0), 115);
  assert.ok(one.some((l) => l.key === "left:old"));
});

test("the apps up close: as large as what they take, the small ones together", () => {
  const few = layApps([{ key: "app:a", value: 80 }, { key: "app:b", value: 20 }, { key: "app:c", value: 0.1 }], 300, 150);
  const by = (l: typeof few, k: string) => l.find((x) => x.key === k)!;
  assert.ok(Math.abs(area(by(few, "app:a")) / area(by(few, "app:b")) - 4) < 0.01);
  assert.equal(by(few, "app:c").value, 0.1);
  const many = layApps([{ key: "app:a", value: 80 }, ...Array.from({ length: 60 }, (_, i) => ({ key: `app:s${i}`, value: 0.01 }))], 300, 80);
  assert.ok(many.every((t) => t.w >= 26 && t.h >= 26));
  assert.equal(many.length - 1 + by(many, "small").of!.length, 61);
  // What a removed app left and the assistants stand among them as what they are, or nobody finds them again.
  const mixed = layApps([{ key: "app:a", value: 80 }, { key: "app:b", value: 0.3 }, { key: "left:old", value: 0.2 }, { key: "assistants", value: 0.1 }], 300, 80, 26, 1);
  assert.deepEqual(by(mixed, "small").of, ["app:b", "left:old", "assistants"]);
  assert.deepEqual(layApps([], 300, 150), []);
});

test("every disk is drawn to one scale, and what is in it covers its share", () => {
  const [a, b, tiny] = grounds([480, 240, 1], 400);
  assert.ok(Math.abs(area({ w: a!.a, h: a!.b }) / area({ w: b!.a, h: b!.b }) - 2) < 0.01);
  assert.ok(seen(a!.a + 2 * RIM, a!.b + 2 * RIM, 0).w <= 400 && tiny!.a === 48);
  const lies = [{ key: "app:a", value: 60 }, { key: "app:b", value: 40 }];
  const p = plan(a!.a, a!.b, 480, 240, lies);
  assert.ok(Math.abs((p.level + PAD) / a!.a - 0.5) < 0.001);
  assert.ok(Math.abs((p.level - p.own) / a!.a - 100 / 480) < 0.001);
  // Whatever stands in it, nothing leaves the lit part or the disk.
  for (const g of grounds([2000, 480, 40], 300))
    for (const used of [0, 1, 20, 50, 97, 100, 130])
      for (const n of [0, 1, 3, 60]) {
        const q = plan(g.a, g.b, 100, used, Array.from({ length: n }, (_, i) => ({ key: `app:${i}`, value: used / n / (i + 1) })));
        assert.ok(q.level <= g.a - 2 * PAD + 0.01 && q.own >= 0 && q.own <= q.level + 0.01, `${g.a} ${used} ${n}`);
        assert.ok(q.tiles.every((t) => t.x >= q.own - 0.01 && t.y >= -0.01 && t.x + t.w <= q.level + 0.01 && t.y + t.h <= g.b - 2 * PAD + 0.01));
      }
});

test("what is written on a disk lies on it: the page and the picture share one perspective", () => {
  const at = (x: number, up: number, z: number) => lying(TURN, x, up, z, 0, 0).slice(7, -1).split(",").map(Number);
  const [a, b, c, d, x, y] = at(0, 0, 0) as [number, number, number, number, number, number];
  assert.deepEqual([x, y], [0, 0]);
  // One step along the disk moves the word as its own first axis does.
  const right = at(1, 0, 0), front = at(0, 0, 1), up = at(0, 1, 0);
  assert.ok(Math.abs(right[4]! - a) < 1e-3 && Math.abs(right[5]! - b) < 1e-3 && Math.abs(front[4]! - c) < 1e-3 && Math.abs(front[5]! - d) < 1e-3);
  assert.ok(Math.abs(up[5]! + Math.cos(RISE)) < 1e-3 && up[4] === 0);
});

test("a database stands on the machine its app runs on, with everyone who keeps or reads data in it", () => {
  const db = (app: string, room: string, size: number | null) => ({ app, title: app, engine: "postgres", room, size, sizeAt: null, growth: null, growthSince: null, restore: [] }) as S["Database"];
  const apps = [
    { name: "files", spec: { source: { image: {} } }, data: { size: "9Gi", volumes: 1, copied: 1, secondCopy: "On", machines: ["m1", "m2"] } },
    { name: "own", spec: { source: {} }, data: { size: "5Gi", volumes: 1, copied: 0, secondCopy: "Off", machines: ["m2"] } },
    { name: "wiki", spec: { source: { image: {} }, needs: { sharedDatabase: "own" } } },
  ] as unknown as S["App"][];
  const houses = housed([db("own", "5Gi", null), db("files", "10Gi", 2 ** 30)], apps, [{ app: "own", name: "bi" }] as S["DatabaseClient"][], [{ name: "m1", apps: [] }, { name: "m2", apps: ["files"] }]);
  assert.deepEqual(houses.map((h) => [h.machine, h.dbs.map((d) => d.db.app), h.second]), [["m2", ["files", "own"], []], ["m1", [], ["files"]]]);
  assert.equal(houses[0]!.dbs[0]!.room, 10 * 2 ** 30);
  assert.deepEqual(houses[0]!.dbs[1]!.users, ["wiki"]);
  assert.equal(houses[0]!.dbs[1]!.tools[0]!.name, "bi");
  // One machine: everything is on it, whoever says so or not.
  assert.equal(housed([db("lost", "1Gi", 1)], [], [], [{ name: "m1", apps: [] }])[0]!.machine, "m1");
});
