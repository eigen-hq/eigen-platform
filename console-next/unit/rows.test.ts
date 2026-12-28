// The rows everything stands on, and the rows of tabs that go sideways.
import assert from "node:assert/strict";
import { test } from "node:test";
import { missing } from "../src/lib/grid.ts";
import { along } from "../src/lib/sideways.ts";

test("what is one row or several whole ones high leaves nothing out", () => {
  for (const high of [32, 68, 104]) assert.equal(missing(high, 32), 0);
  for (const high of [36, 76, 116]) assert.equal(missing(high, 36), 0);
});
test("a text of two lines takes two rows, an empty row below a group stays one", () => {
  assert.equal(missing(52, 32), 16);
  assert.equal(missing(52, 36), 24);
  assert.equal(missing(32 + 36, 32), 0);
});
test("a mouse's wheel goes along the row, and so do two fingers that began a little askew", () => {
  assert.equal(along({ deltaX: 0, deltaY: 100, deltaMode: 0 }, 300), 100);
  assert.equal(along({ deltaX: 1, deltaY: 40, deltaMode: 0 }, 300), 40);
  assert.equal(along({ deltaX: -30, deltaY: 2, deltaMode: 0 }, 300), -30);
  assert.equal(along({ deltaX: 0, deltaY: 3, deltaMode: 1 }, 300), 48);
  assert.equal(along({ deltaX: 0, deltaY: 1, deltaMode: 2 }, 300), 300);
});
