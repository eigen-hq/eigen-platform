// Unit checks of the room helpers and the treemap, run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { daysLeft, lasts, roomOf, sizeOf, together } from "../src/lib/room.ts";
import { treemap } from "../src/lib/treemap.ts";

test("a quantity is bytes, binary or decimal", () => {
  assert.equal(roomOf("10Gi"), 10 * 2 ** 30);
  assert.equal(roomOf("512Mi"), 512 * 2 ** 20);
  assert.equal(roomOf("2G"), 2e9);
  assert.equal(roomOf("1.5Ti"), 1.5 * 2 ** 40);
  assert.equal(roomOf("lots"), 0);
  assert.equal(roomOf(undefined), 0);
});

test("the machines' disks add up step by step, aligned at the newest point", () => {
  const a = [{ at: "2026-12-14T10:00:00Z", disk: 10, diskSize: 100 }, { at: "2026-12-14T11:00:00Z", disk: 20, diskSize: 100 }];
  const b = [{ at: "2026-12-14T11:00:00Z", disk: 5, diskSize: 50 }];
  assert.deepEqual(together([a, b]), [{ at: Date.parse("2026-12-14T11:00:00Z"), used: 25, size: 150 }]);
  assert.deepEqual(together([]), []);
  assert.deepEqual(together([[{ at: "2026-12-14T11:00:00Z" }]]), []);
});

test("room lasts as long as the pace says, forever while it shrinks", () => {
  assert.equal(daysLeft(100, 40, 10), 6);
  assert.equal(daysLeft(100, 40, 0), Infinity);
  assert.equal(lasts(6), "about 6 days");
  assert.equal(lasts(120), "about 4 months");
  assert.equal(lasts(Infinity), "");
  assert.equal(lasts(0.2), "less than a day");
});

test("the treemap fills the rectangle, largest first, and skips empty values", () => {
  const boxes = treemap([{ key: "a", value: 6 }, { key: "b", value: 6 }, { key: "c", value: 4 }, { key: "d", value: 3 }, { key: "e", value: 2 }, { key: "f", value: 2 }, { key: "g", value: 1 }, { key: "z", value: 0 }], 6, 4);
  assert.equal(boxes.length, 7);
  assert.equal(boxes[0]!.key, "a");
  const area = boxes.reduce((s, b) => s + b.w * b.h, 0);
  assert.ok(Math.abs(area - 24) < 1e-9);
  for (const b of boxes) assert.ok(b.x >= -1e-9 && b.y >= -1e-9 && b.x + b.w <= 6 + 1e-9 && b.y + b.h <= 4 + 1e-9);
  assert.deepEqual(treemap([{ key: "x", value: 0 }], 10, 10), []);
});

test("a size reads as a disk does", () => {
  assert.equal(sizeOf(1.2 * 2 ** 40), "1.2 TB");
  assert.equal(sizeOf(80 * 2 ** 30), "80 GB");
  assert.equal(sizeOf(1.5 * 2 ** 30), "1.5 GB");
  assert.equal(sizeOf(512 * 2 ** 20), "512 MB");
  assert.equal(sizeOf(10), "1 MB");
  assert.equal(sizeOf(0), "0 MB");
});
