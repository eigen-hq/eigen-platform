// Unit checks of what is planned and the locks in the week (E-567), run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import type { components } from "../src/lib/api/schema";
import { notesOf, planned } from "../src/lib/planned.ts";
import { nextOpen } from "../src/lib/zone.ts";

type S = components["schemas"];
const now = Date.UTC(2026, 11, 14, 10, 0);
const app = (name: string, more: Partial<S["App"]> = {}) => ({ name, title: name, version: "1", ...more }) as S["App"];

test("finds the next opening of the window in the cell's zone, now while it is open", () => {
  // 01:00 Berlin is 00:00 UTC in December.
  assert.equal(nextOpen(1, 4, "Europe/Berlin", new Date(now)).at.toISOString(), "2026-12-15T00:00:00.000Z");
  const inside = nextOpen(1, 4, "Europe/Berlin", new Date(Date.UTC(2026, 11, 14, 1, 0)));
  assert.equal(inside.open, true);
  // A half-hour zone: 01:00 in Kolkata is 19:30 UTC the day before.
  assert.equal(nextOpen(1, 2, "Asia/Kolkata", new Date(now)).at.toISOString(), "2026-12-14T19:30:00.000Z");
});

test("plans backups from the schedule, restore tests from the weekly rule, and leaves out what has none", () => {
  const day = 864e5;
  const apps = [
    app("wiki", { lastBackup: { name: "b", at: new Date(now - 20 * 3600e3).toISOString() } }),
    app("chat", { lastBackup: { name: "b", at: new Date(now - 18 * 3600e3).toISOString() }, restoreTest: { at: new Date(now - 6 * day).toISOString(), backup: "b", passed: true } }),
    app("hourly", { lastBackup: { name: "b", at: new Date(now).toISOString() }, spec: { backup: { schedule: "none" } } }),
    app("nodata"),
  ];
  const plans = planned({ apps, catalog: [], changes: [], nodes: [], now });
  const backups = plans.filter((p) => p.kind === "backup");
  assert.equal(backups.length, 1);
  assert.equal(backups[0]!.title, "Backups of 2 apps");
  assert.equal(backups[0]!.at, new Date(now + 4 * 3600e3).toISOString());
  const test = plans.filter((p) => p.kind === "test");
  assert.equal(test.length, 1);
  assert.equal(test[0]!.title, "Restore test of chat");
  assert.equal(test[0]!.at, new Date(now + day).toISOString());
});

test("plans an update for the window and a machine's planned work", () => {
  const apps = [app("wiki", { version: "1", spec: { autoUpdate: true } })];
  const catalog = [{ name: "wiki", version: "2" }] as S["CatalogEntry"][];
  const nodes = [{ name: "m3", planned: { kind: "window", until: new Date(now + 3600e3).toISOString(), by: "anna" } }] as S["Node"][];
  const window = { start: 1, hours: 4, timeZone: "Europe/Berlin", sourceUpdates: "wait" } as S["UpdateSettings"];
  const plans = planned({ apps, catalog, changes: [], window, nodes, now });
  assert.deepEqual(plans.map((p) => p.title), ["Planned work on m3", "Update wiki to 2"]);
  assert.equal(plans[1]!.at, "2026-12-15T00:00:00.000Z");
});

test("reads locks and unlocks from the action record", () => {
  const a = (id: string, action: string, more: Partial<S["Action"]> = {}) => ({ id, actorKind: "person", actor: "anna", action, targets: ["user/tom"], startedAt: new Date(now).toISOString(), outcome: "succeeded", ...more }) as S["Action"];
  const n = notesOf([a("1", "lockUser"), a("2", "unlockUser"), a("3", "createUser"), a("4", "lockUser", { outcome: "failed" })]);
  assert.deepEqual(n.map((x) => x.title), ["anna locked tom out", "anna let tom back in"]);
});
