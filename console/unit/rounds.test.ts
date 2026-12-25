// Unit checks of the words of the agent's round (E-891), run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { letterLine, rhythm, unread, type Rounds } from "../src/lib/rounds.ts";

const at = "2026-12-21T05:20:00Z", now = Date.parse("2026-12-22T09:00:00Z");
const letter = { task: "round-20261221", at, summary: "All runs.", recommends: 2 };
const r = (x: Partial<Rounds> = {}): Rounds => ({ every: "week", next: "2026-12-28T05:00:00Z", letter, ...x });

test("a letter is news until it is read, a week at most", () => {
  assert.deepEqual(unread(r(), "", now), { line: "I looked after everything and recommend two things.", task: letter.task });
  assert.equal(unread(r({ letter: { ...letter, recommends: 0 } }), "", now)!.line, "I looked after everything, and all is well.");
  assert.equal(unread(r(), letter.task, now), null);
  assert.equal(unread(r(), "", now + 7 * 864e5), null);
  assert.equal(unread(r({ letter: undefined }), "", now), null);
  assert.equal(letterLine({ ...letter, recommends: 1 }), "I recommend one thing.");
});

test("says when the next one comes, or why none does", () => {
  assert.equal(rhythm(r(), now).statement, "I look after everything each Monday");
  assert.match(rhythm(r(), now).next, /^The next time Mon 28\sDec \d\d:00\. A warning never waits for it\.$/);
  assert.equal(rhythm(r({ next: undefined, why: "No AI is connected yet, so nobody can make a round." }), now).next, "No AI is connected yet, so nobody can make a round.");
  assert.equal(rhythm(r({ every: "off", next: undefined, why: "The rounds are off." }), now).next, "Warnings I handle at once in any case.");
});
