// Unit checks of what fills the disks and how long room lasts after a way to more (E-564), run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { goes, lastsWith, partsOf, span } from "../src/pages/storage/storage.ts";

const GB = 2 ** 30;
const fill = { pct: 50, used: 100 * GB, size: 200 * GB, growth: 1 * GB, days: 100 };

test("the parts add up to what is used, the rest last", () => {
  const use = { measured: true, apps: [{ app: "a", files: 60 * GB, database: 10 * GB }], leftovers: [{ app: "b", size: 5 * GB }] };
  const p = partsOf(use, fill);
  assert.deepEqual(p.map((x) => [x.key, x.bytes / GB]), [["files", 60], ["db", 10], ["left", 5], ["rest", 25]]);
  assert.equal(p.at(-1)!.rest, true);
  assert.equal(goes(p), "60 % of what is used is the apps' files. The rest is the system and programs, databases and data removed apps left. Backups lie outside the cell.");
});

test("nothing measured, nothing to show", () => {
  assert.deepEqual(partsOf({ measured: false, apps: [], leftovers: [] }, fill), []);
  assert.deepEqual(partsOf(undefined, fill), []);
  assert.equal(goes([]), "");
});

test("room lasts longer by what a way frees or adds", () => {
  assert.equal(lastsWith(fill, 50 * GB), 150);
  assert.ok(Number.isNaN(lastsWith(fill, undefined)));
  assert.equal(span(150, 300), 50);
  assert.equal(span(2000, 3000), 100);
});
