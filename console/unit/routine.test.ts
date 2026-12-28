import { test } from "node:test";
import assert from "node:assert/strict";
import { often } from "../src/lib/routine.ts";

test("a schedule reads like a person says it", () => {
  for (const [cron, said] of [
    ["0 7 * * 1-5", "Monday to Friday at 07:00"],
    ["0 15 * * 5", "Friday at 15:00"],
    ["30 8 * * *", "Every day at 08:30"],
    ["0 9,17 * * mon,thu", "Monday, Thursday at 09:00, 17:00"],
    ["0 9 * * 0-6", "Every day at 09:00"],
    ["0 9 * * 6-7", "Saturday, Sunday at 09:00"],
    ["0 9 1 * *", "On day 1 of each month at 09:00"],
    ["every 30m", "Every 30 minutes"],
    ["every 60m", "Every hour"],
    ["every 1440m", "Every 24 hours"],
    ["*/5 * * * *", ""],
    ["0 9 * 3 *", ""],
    ["nonsense", ""],
  ] as const) assert.equal(often(cron), said, cron);
});
