// Whose assistant does the agents' work, in words (E-893).
import assert from "node:assert/strict";
import { test } from "node:test";
import { dutySays, often } from "../src/lib/duty.ts";

test("how often it comes reads like a person says it", () => {
  assert.deepEqual([0, 1, 3, 24, 48, 168].map(often), ["every hour", "every hour", "about every 3 hours", "once a day", "about every 2 days", "about once a week"]);
});

test("the state names whose it is, its last visit and its work", () => {
  const now = Date.parse("2026-12-23T12:00:00Z"), last = "2026-12-23T11:20:00Z";
  const own = dutySays({ by: "anna", yours: true, last, hours: 3, done: 23, waits: 1, ask: "", needed: false }, now);
  assert.equal(own.statement, "Your assistant comes by about every 3 hours");
  assert.match(own.last, /^Last here 40 min/);
  assert.equal(own.work, "23 things done so far, 1 waits for its next visit.");
  const away = dutySays({ by: "anna", last, late: true, done: 23, waits: 4, ask: "", needed: false }, now);
  assert.equal(away.statement, "Anna's assistant stays away");
  assert.equal(away.work, "4 things wait for it.");
});
