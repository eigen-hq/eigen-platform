// Unit checks of plain helpers, run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { city, find, isUTC, offset, span, zones } from "../src/lib/zone.ts";

const winter = new Date("2026-12-08T12:00:00Z");
const summer = new Date("2026-07-01T12:00:00Z");

test("zones read as their cities, UTC while none is set", () => {
  assert.equal(city("America/Argentina/Buenos_Aires"), "Buenos Aires");
  assert.equal(city(""), "UTC");
  assert.ok(isUTC("Etc/UTC") && isUTC("UTC") && !isUTC("Europe/London"));
  assert.equal(offset("Asia/Kolkata", winter), 330);
  assert.equal(offset("America/New_York", winter), -300);
  assert.equal(offset("Europe/Berlin", summer), 120);
});

test("the window in the company's hours, and the reader's when theirs differ", () => {
  assert.deepEqual(span(1, 4, "Europe/Berlin", "Europe/Berlin", winter), { there: "01:00 to 05:00 Berlin time", from: "01:00", yours: "", night: true });
  assert.equal(span(1, 4, "Europe/Berlin", "America/New_York", winter).yours, "19:00 to 23:00 your time");
  assert.equal(span(1, 4, "Australia/Sydney", "Asia/Kolkata", winter).yours, "19:30 to 23:30 your time");
  assert.equal(span(1, 4, "", "UTC", winter).there, "01:00 to 05:00 UTC");
  assert.equal(span(12, 2, "Europe/Berlin", "Europe/Berlin", winter).night, false);
  assert.equal(span(0, 24, "Europe/Berlin", "Europe/Berlin", winter).there, "around the clock");
});

test("a search finds zones by city, words of their name and letters without accents", () => {
  const all = zones(winter);
  assert.equal(find(all, "new york")[0]?.id, "America/New_York");
  assert.equal(find(all, "São Paulo")[0]?.id, "America/Sao_Paulo");
  assert.ok(find(all, "central european").some((z) => z.id === "Europe/Berlin"));
  assert.equal(find(all, "berl")[0]?.id, "Europe/Berlin");
  assert.deepEqual(find(all, "munich"), []);
  assert.deepEqual(find(all, "  "), []);
});

test("stamps from the platform read in the browser's time, UTC beside", async () => {
  process.env.TZ = "America/New_York";
  const { localTimes } = await import("../src/lib/time.ts");
  assert.equal(localTimes("expires 2026-12-10 14:00 UTC, in 2 days"), "expires 2026-12-10 09:00 (14:00 UTC), in 2 days");
  assert.equal(localTimes("ended at 2026-12-08 01:30 UTC"), "ended at 2026-12-07 20:30 (2026-12-08 01:30 UTC)");
  assert.equal(localTimes("killed at 2026-12-08T15:04:00Z"), "killed at 2026-12-08T15:04:00Z");
  process.env.TZ = "UTC";
  assert.equal(localTimes("ended at 2026-12-08 01:30 UTC"), "ended at 2026-12-08 01:30 UTC");
});
