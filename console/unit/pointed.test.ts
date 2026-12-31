import assert from "node:assert/strict";
import { test } from "node:test";
import { pointed, spotOf, type Box } from "../src/ds/viz/view.ts";

const box = (key: string, x: number, z: number, w: number, high: number): Box => ({ key, min: [x - w / 2, 10, z - w / 2], max: [x + w / 2, 10 + high, z + w / 2] });

test("the pointer finds the part it is at, the front one first", () => {
  const all = [box("back", 0, -40, 40, 60), box("front", 0, 20, 40, 60), box("far", 300, 0, 40, 20)], MID = 20;
  const at = (x: number, up: number, z: number, hot?: string, lift?: number) => pointed(all, ...spotOf(x, up, z, MID), MID, hot, lift);
  assert.equal(at(0, 70, 20), "front");
  assert.equal(at(300, 30, 0), "far");
  assert.equal(at(0, 70, -40), "back");
  // The front one hides the foot of the one behind it.
  assert.equal(at(0, 14, -20), "front");
  assert.equal(at(150, 10, 0), "");
  // Just above it is nothing, until it has risen there; its foot stays its own, so it does not fall from under the pointer.
  assert.equal(at(319, 36, -19), "");
  assert.equal(at(319, 36, -19, "far", 12), "far");
  assert.equal(at(281, 11, 19, "far", 12), "far");
});
