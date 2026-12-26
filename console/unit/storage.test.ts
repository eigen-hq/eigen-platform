// Unit checks of what fills the disks and how long room lasts after a way to more (E-564), run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { cleaning, fileFill, fileSteps, fillOf, head, lastsWith, nextStep, partsOf, span } from "../src/pages/storage/storage.ts";

const GB = 2 ** 30;
const fill = { pct: 50, used: 100 * GB, images: 0, size: 200 * GB, growth: 1 * GB, days: 100 };

test("the parts add up to what is used, the rest last", () => {
  const use = { measured: true, apps: [{ app: "a", files: 60 * GB, database: 10 * GB }], leftovers: [{ app: "b", size: 5 * GB }] };
  const p = partsOf(use, fill);
  assert.deepEqual(p.map((x) => [x.key, x.bytes / GB]), [["files", 60], ["db", 10], ["left", 5], ["rest", 25]]);
  assert.equal(p.at(-1)!.rest, true);
});

test("nothing measured, nothing to show", () => {
  assert.deepEqual(partsOf({ measured: false, apps: [], leftovers: [] }, fill), []);
  assert.deepEqual(partsOf(undefined, fill), []);
});

test("room lasts longer by what a way frees or adds", () => {
  assert.equal(lastsWith(fill, 50 * GB), 150);
  assert.ok(Number.isNaN(lastsWith(fill, undefined)));
  assert.equal(span(150, 300), 50);
  assert.equal(span(2000, 3000), 100);
});

test("the page says of a disk what the machines' page says, and claims no pace nobody measured", () => {
  const disk = { size: 100 * GB, used: 58 * GB, images: 0, growth: 0 };
  const node = { name: "web-1", disk: 100 * GB, diskUsed: 58 * GB, diskGrowth: 20 * GB } as Parameters<typeof head>[2];
  const calm = fillOf({ disk } as Parameters<typeof fillOf>[0], []);
  assert.equal(head(calm, []).sub, "58 % used, and it is not growing.");
  assert.match(head(calm, [], node).title, /^The disk of .* is filling up\.$/);
  assert.equal(head(calm, [], node).sub, "58 % of its disk is used. From today on no new app fits there; what runs there goes on.");
  // The only machine's disk is the storage: one number says how long it lasts, and nothing warns (E-1330).
  const grows = fillOf({ disk: { ...disk, growth: 2 * GB } } as Parameters<typeof fillOf>[0], []);
  assert.deepEqual(head(grows, [], node, true), { title: "The room lasts about 3 weeks.", sub: "58 % used. What runs goes on; only a new app no longer fits.", dot: "", acting: false });
  assert.equal(head(grows, [], { ...node!, diskGrowth: 2 * GB }, true).sub, "58 % used. You need not do anything now.", "no second number beside the weeks (E-1332)");
  assert.equal(head(fillOf(undefined, [disk]), []).sub, "58 % used.");
});

test("cleaning up is recommended where it ends the shortage and a backup holds what goes (E-1330)", () => {
  const of = (used: number, growth = GB) => fillOf({ disk: { size: 100 * GB, used: used * GB, images: 0, growth } } as Parameters<typeof fillOf>[0], []);
  const use = (size: number, backup?: string) => ({ measured: true, apps: [], leftovers: [{ app: "wiki", size: size * GB, backup }] });
  assert.deepEqual(cleaning(of(90), use(20, "2026-12-25T02:00:00Z")), { apps: ["wiki"], bytes: 20 * GB, days: 30, backup: "2026-12-25T02:00:00Z" });
  assert.equal(cleaning(of(90), use(20)), null, "no backup holds it");
  assert.equal(cleaning(of(95), use(2, "2026-12-25T02:00:00Z")), null, "too little to matter");
  assert.equal(cleaning(of(40), use(20, "2026-12-25T02:00:00Z")), null, "there is room");
});

test("the room for files says what really fits, and its sizes are round", () => {
  const gb = 2 ** 30;
  assert.deepEqual(fileFill({ limit: 100 * gb, used: 40 * gb, free: 60 * gb }), { pct: 40, warn: false, text: "60 GB are free." });
  assert.equal(fileFill({ limit: 100 * gb, used: 95 * gb, free: 5 * gb }).warn, true);
  assert.match(fileFill({ limit: 100 * gb, used: 40 * gb, free: 10 * gb }).text, /filling up with other things/);
  assert.match(fileFill({ limit: 100 * gb, used: 40 * gb, free: 0 }).text, /disk is too full/);
  assert.deepEqual(fileSteps(120 * gb).slice(-3), [75 * gb, 100 * gb, 120 * gb]);
  assert.equal(nextStep(fileSteps(120 * gb), 60 * gb, 1), 75 * gb);
  assert.equal(nextStep(fileSteps(120 * gb), 60 * gb, -1), 50 * gb);
});
