// Unit checks of what fills the disks and how long room lasts after a way to more (E-564), run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { fillOf, roomOn } from "../src/pages/storage/disks.ts";
import { head as machinesHead } from "../src/pages/storage/machines.ts";
import { cleaning, fileFill, fileSteps, head, lastsWith, nextStep, partsOf, span } from "../src/pages/storage/storage.ts";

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

test("every page reads the disks the same way, warns only where somebody has something to do, and always says what helps (E-1333)", () => {
  type Args = Parameters<typeof roomOn>;
  const cap = (used: number, growth: number, size = 100) => ({ disk: { size: size * GB, used: used * GB, images: 0, growth: growth * GB } }) as Args[0];
  const node = (name: string, used: number, growth?: number, more = {}) => ({ name, ready: true, disk: 100 * GB, diskUsed: used * GB, diskGrowth: growth === undefined ? undefined : growth * GB, ...more }) as Args[2][number];
  const read = (c: Args[0], ...nodes: Args[2]) => roomOn(c, [], nodes);
  // A disk that gets emptier takes new apps, and one nobody measured claims no pace: the cell's sum says 0 for both.
  assert.deepEqual(head(read(cap(58, 0), node("web-1", 58, -20)), []), { title: "There is plenty of room.", sub: "58 % used, and it is not growing.", dot: "", acting: false });
  assert.equal(head(read(cap(58, 0), node("web-1", 58)), []).sub, "58 % used.");
  // The machines' pace counts where the sum missed it: Start said "a long time" beside "no new app from today on".
  const soon = read(cap(58, 0), node("web-1", 58, 1.5))!;
  assert.deepEqual([soon.short, soon.shut], [false, false]);
  assert.deepEqual(head(soon, []), { title: "The room lasts about 4 weeks.", sub: "58 % used.", dot: "", acting: false });
  // Past the line for new apps what runs goes on: said, but no alarm.
  assert.deepEqual(head(read(cap(76, 1), node("web-1", 76, 1)), []), { title: "The room lasts about 3 weeks.", sub: "76 % used. What runs goes on; only a new app no longer fits.", dot: "", acting: false });
  assert.equal(read(cap(98, 1, 200), node("web-1", 78, 1), node("web-2", 20, 0))!.shut, false, "another machine takes it");
  assert.equal(read(cap(98, 1, 200), node("web-1", 78, 1), node("web-2", 20, 0, { ready: false }))!.shut, true);
  // While the platform's warning is open, no page says that there is room (E-1472).
  assert.equal(read(cap(82, 0), node("web-1", 82, 0, { diskShort: true }))!.short, true);
  // One machine alone runs short: it is named, on every page.
  const one = read(cap(110, 2, 200), node("web-1", 90, 2), node("web-2", 20, 0))!;
  assert.equal(one.machine?.name, "web-1");
  assert.match(head(one, []).title, /^The disk of .* is running short\.$/);
  assert.equal(head(one, []).sub, "90 % used, full in about 5 days at this pace.");
  assert.equal(machinesHead([node("web-1", 90, 2)], undefined, () => [], [], one).sub, "90 % of its disk is used, full in about 5 days at this pace. Storage shows what helps.");
  assert.equal(head(roomOn(undefined, [{ size: 100 * GB, used: 58 * GB }], []), []).sub, "58 % used.");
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
