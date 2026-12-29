// Unit checks of the disks to scale (E-1760), run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import type { components } from "../src/lib/api/schema";
import { housed } from "../src/pages/storage/housed.ts";
import { block, closeUp, drawnDisks, layApps, onDisks } from "../src/pages/storage/disklay.ts";

type S = components["schemas"];
const area = (b: { w: number; h: number }) => b.w * b.h;

test("disks are drawn with area as amount, side by side or in columns", () => {
  const [a, b] = drawnDisks([480, 240], 1020, 170, 20);
  assert.equal(a!.h, b!.h);
  assert.ok(Math.abs(area(a!) / area(b!) - 2) < 0.02);
  const [c, d] = drawnDisks([8000, 4000, 100], 1088, 170, 20);
  assert.equal(c!.w, d!.w);
  assert.equal(area(c!) / area(d!), 2);
  assert.ok(drawnDisks([1, 2, 3, 4], 320, 110, 20).every((x) => x.w === 320));
  assert.deepEqual(drawnDisks([], 320, 110, 20), []);
});

test("an app lies on every machine that holds a copy, its objects where the file storage is, and nothing is guessed", () => {
  const nodes = [{ name: "m1", apps: ["chat"] }, { name: "m2", apps: ["files"] }];
  const apps = [{ name: "files", data: { size: "9Gi", volumes: 1, copied: 1, secondCopy: "On", machines: ["m1", "m2"] } }, { name: "chat" }, { name: "lost" }] as Pick<S["App"], "name" | "data">[];
  const taking = [{ app: "files", files: 90, database: 10 }, { app: "chat", files: 5, database: 0 }, { app: "lost", files: 7, database: 0 }];
  const use = { measured: true, apps: taking, leftovers: [{ app: "old", size: 3 }], files: { machine: "m1", apps: [{ app: "files", bytes: 20 }] } } as unknown as S["Storage"];
  const on = onDisks(nodes, apps, use, taking);
  assert.deepEqual(on.get("m1"), [{ key: "app:files", value: 60 }, { key: "app:chat", value: 5 }]);
  assert.deepEqual(on.get("m2"), [{ key: "app:files", value: 40 }]);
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
  assert.deepEqual(layApps([], 300, 150), []);
  assert.deepEqual(closeUp([100, 50, 0], [300, 300, 300], 190), [190, 95, 0]);
  const b = block(50, 200, 400, 100, 60);
  assert.ok(Math.abs(area(b) - 10000) < 1 && b.h <= 60);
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
