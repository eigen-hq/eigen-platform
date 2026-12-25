// Unit checks of plain helpers, run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { ago, byDay, closings, day, dayField, endOfDay, fieldTime, lastDays, monthEnds, whenAt } from "../src/lib/time.ts";

test("days group what happened and keep the empty ones", () => {
  const now = new Date(2026, 10, 24, 15, 0).getTime();
  const at = (h: number) => new Date(now - h * 3600_000).toISOString();
  const items = [at(1), at(2), at(20), at(70)];
  const groups = byDay(items, (x) => x, now).map((g) => [g.day, g.items.length]);
  assert.deepEqual(groups.slice(0, 2), [["Today", 2], ["Yesterday", 1]]);
  assert.equal(groups.length, 3);
  const days = lastDays(items, (x) => x, 4, now);
  assert.deepEqual(days.map((d) => d.items.length), [1, 0, 1, 2]);
  assert.equal(days.at(-1)?.day, "Today");
  // Out of order (a backup that ended after midnight): every day still once.
  assert.deepEqual(byDay([at(1), at(20), at(2)], (x) => x, now).map((g) => [g.day, g.items.length]), [["Today", 2], ["Yesterday", 1]]);
});

test("yesterday is the calendar day before, also when the clocks change", () => {
  // 00:30 on the day after a 23-hour day (Europe/Berlin) or any other day:
  // 24 hours back may skip a day, one calendar day back never does.
  const now = new Date(2026, 2, 30, 0, 30).getTime();
  assert.equal(day(new Date(2026, 2, 29, 12, 0).toISOString(), now), "Yesterday");
  assert.notEqual(day(new Date(2026, 2, 28, 12, 0).toISOString(), now), "Yesterday");
  assert.match(ago(new Date(2026, 2, 29, 12, 0).toISOString(), now), /^yesterday /);
});

test("ago speaks like a person", () => {
  const now = new Date(2026, 10, 24, 15, 0).getTime();
  const at = (min: number) => new Date(now - min * 60000).toISOString();
  assert.equal(ago(null, now), "never");
  assert.equal(ago(at(0.5), now), "just now");
  assert.equal(ago(at(12), now), "12 min ago");
  assert.equal(ago(at(150), now), "3 h ago");
  assert.match(ago(at(7 * 60), now), /^today /);
  assert.match(ago(at(20 * 60), now), /^yesterday /);
  assert.doesNotMatch(ago(at(3 * 1440), now), /ago|today|yesterday/);
});

test("the same date of another year is a day of its own", () => {
  // 27 Nov was a Friday in 2020 and in 2026.
  const now = new Date(2026, 10, 30, 12, 0).getTime();
  const groups = byDay([new Date(2026, 10, 27, 12, 0).toISOString(), new Date(2020, 10, 27, 12, 0).toISOString()], (x) => x, now);
  assert.equal(groups.length, 2);
  assert.notEqual(groups[0].day, groups[1].day);
  assert.notEqual(groups[0].key, groups[1].key);
});

test("a moment ahead: today, tomorrow, else the day, with another year", () => {
  const now = new Date(2026, 11, 22, 9).getTime();
  assert.equal(whenAt(new Date(2026, 11, 22, 18).getTime(), now), "today 18:00");
  assert.equal(whenAt(new Date(2026, 11, 23, 8, 5).getTime(), now), "tomorrow 08:05");
  assert.equal(whenAt(new Date(2026, 11, 31, 18).getTime(), now), "Thu 31\u00a0Dec 18:00");
  assert.equal(whenAt(new Date(2027, 0, 29, 18).getTime(), now), "Fri 29\u00a0Jan 2027 18:00");
});

test("the end of the week and of the month are always ahead", () => {
  const at = (...d: [number, number, number, number]) => new Date(...d).getTime();
  assert.deepEqual(closings(at(2026, 11, 22, 9)), [at(2026, 11, 25, 18), at(2026, 11, 31, 18)]);
  // Friday evening is over: the next one, and a Friday that ends the month counts once.
  assert.deepEqual(closings(at(2026, 11, 25, 19)), [at(2026, 11, 31, 18), at(2027, 0, 1, 18)]);
  assert.deepEqual(closings(at(2027, 3, 27, 9)), [at(2027, 3, 30, 18)]);
  assert.deepEqual(closings(at(2026, 11, 31, 18)), [at(2027, 0, 1, 18), at(2027, 0, 31, 18)]);
});

test("the browser's field reads back the same minute", () => {
  const t = new Date(2026, 6, 1, 18, 30).getTime();
  assert.equal(fieldTime(t), "2026-07-01T18:30");
  assert.equal(Date.parse(fieldTime(t)), t);
});

test("an end by the day is its last minute, and the ends of months offered are not around the corner", () => {
  const words = (t: number) => fieldTime(t);
  assert.equal(words(endOfDay("2027-01-31")), "2027-01-31T23:59");
  assert.equal(dayField(endOfDay("2027-01-31")), "2027-01-31");
  assert.deepEqual(monthEnds(new Date(2026, 11, 14, 9).getTime()).map(words), ["2026-12-31T23:59", "2027-01-31T23:59"]);
  assert.deepEqual(monthEnds(new Date(2026, 11, 28, 9).getTime()).map(words), ["2027-01-31T23:59", "2027-02-28T23:59"]);
});
