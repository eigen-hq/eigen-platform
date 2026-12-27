// A month of AI spend in words and steps (E-533), run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { cover, month, monthDays, projection, step, who } from "../src/lib/spend.ts";

test("the month's length is the zone's: December 1st in Berlin starts on November 30th in UTC", () => {
  assert.equal(monthDays("2026-11-30T23:00:00Z", "Europe/Berlin"), 31);
  assert.equal(monthDays("2026-11-30T23:00:00Z", "UTC"), 30);
  assert.equal(monthDays("2028-02-01T00:00:00Z", ""), 29);
});

test("the projection goes by the full days and waits for three of them", () => {
  assert.equal(projection([2, 2, 5], 30), undefined);
  // Three full days at 2 a day, today 1 so far: today counts 2, then 26 days more.
  assert.equal(projection([2, 2, 2, 1], 30), 6 + 2 + 52);
  // A day already above the pace counts as it is.
  assert.equal(projection([2, 2, 2, 9], 4), 15);
});

test("a month reads all that AI costs, not the agents alone", () => {
  const day = (d: number, agents: number, all: number) => ({ day: `2026-12-0${d}T00:00:00Z`, agents, all });
  const m = month({ currency: "EUR", timeZone: "UTC", monthly: 0, unpriced: [], models: [], thisMonth: [day(1, 1, 3), day(2, 1, 3)], lastMonth: [day(1, 2, 2)] });
  assert.deepEqual(m.sofar, [3, 6]);
  assert.deepEqual(m.last, [2]);
  assert.equal(m.length, 31);
  assert.equal(m.end, undefined);
});

test("a budget steps in tens, fifties and hundreds, and down to none", () => {
  assert.equal(step(0, true), 10);
  assert.equal(step(195, true), 200);
  assert.equal(step(200, true), 250);
  assert.equal(step(1000, true), 1100);
  assert.equal(step(200, false), 190);
  assert.equal(step(205, false), 200);
  assert.equal(step(7, false), 0);
  assert.equal(step(0, false), 0);
  assert.equal(cover(83), 90);
  assert.equal(cover(0), 10);
});

test("an account names who spent", () => {
  assert.deepEqual(who("cell-agent-ops"), { kind: "agent", name: "ops" });
  assert.deepEqual(who("own-anna/quote-calc"), { kind: "own", name: "anna" });
  assert.deepEqual(who("cell-api"), { kind: "search", name: "" });
  assert.deepEqual(who("client-laptop"), { kind: "key", name: "laptop" });
});
