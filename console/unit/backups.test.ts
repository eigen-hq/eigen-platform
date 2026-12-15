// Unit checks of the Backups page's headline (E-552), run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { copiesLine, head, nightsOf, placeName, placeTag } from "../src/pages/backups/backups.ts";

const now = Date.parse("2026-12-14T12:00:00Z");
const wiki = { name: "wiki", title: "Wiki" } as never;
const done = { name: "wiki-1", app: "wiki", phase: "Completed", createdAt: "2026-12-14T02:00:00Z", completedAt: "2026-12-14T02:05:00Z" } as never;
const target = { configured: true, where: "s3://bucket" } as never;

test("the worst news wins the headline", () => {
  assert.equal(head({ apps: [wiki], backups: [done], target: { configured: false } as never }, now).dot, "bad");
  const failing = { ...(target as object), recheck: { state: "failed", target: "s3://bucket", message: "refused" } } as never;
  assert.equal(head({ apps: [wiki], backups: [done], target: failing }, now).title, "The backups cannot reach their target.");
  const gap = { app: "wiki", state: "failed", running: false } as never;
  assert.equal(head({ apps: [wiki], backups: [done], target, gaps: [gap] }, now).title, "Wiki is not backed up.");
});

test("a running backup or restore is the agent at work", () => {
  const running = { ...(done as object), phase: "Running", completedAt: null } as never;
  assert.equal(head({ apps: [wiki], backups: [running], target }, now).acting, true);
  const restore = { action: "restore", phase: "Running", app: "wiki" } as never;
  assert.equal(head({ apps: [wiki], backups: [done], target, changes: [restore] }, now).title, "Wiki comes back from a backup.");
});

test("all well says so, with how many places hold the copies", () => {
  const h = head({ apps: [wiki], backups: [done], target, gaps: [] }, now);
  assert.equal(h.title, "Everything is backed up.");
  assert.match(h.sub, /in one place outside the cell\.$/);
});

test("tonight's backup that has not run yet is no missed night", () => {
  // 01:00, the last backup ran at 02:05 the day before.
  const early = Date.parse("2026-12-15T01:00:00Z");
  const n = nightsOf([done], early);
  assert.equal(n.at(-1)!.state, "ok");
  assert.equal(new Date(n.at(-1)!.at).toDateString(), new Date(Date.parse("2026-12-14T12:00:00Z")).toDateString());
  // Two days without one: today is missed.
  assert.equal(nightsOf([done], Date.parse("2026-12-16T13:00:00Z")).at(-1)!.state, "miss");
});

test("the copies say where the backups are and which place needs a look (E-565)", () => {
  assert.equal(copiesLine({ configured: false } as never).need, true);
  assert.equal(copiesLine(target).statement, "A copy outside the cell");
  const ok = { state: "copied", started: "2026-12-14T03:04:00Z", copied: "2026-12-14T03:10:00Z", holds: "2026-12-14T03:04:00Z", current: true };
  const office = { name: "office", title: "Office NAS", where: "http://10.0.0.5/c", root: "c", added: "", local: true, copy: ok };
  const hel = { name: "hel", title: "Helsinki", where: "https://hel1/c", root: "c", added: "", copy: ok };
  const two = copiesLine({ ...(target as object), places: [office, hel] } as never);
  assert.equal(two.statement, "In 3 places outside the cell");
  assert.match(two.caption, /^Three copies outside the cell, encrypted/);
  assert.match(two.caption, /Office NAS stands with you/);
  assert.match(two.caption, /If one place fails, 2 remain\./);
  const broken = copiesLine({ ...(target as object), places: [office, { ...hel, copy: { ...ok, state: "failed" } }] } as never);
  assert.equal(broken.statement, "The copy to Helsinki failed");
  assert.equal(broken.need, true);
  assert.equal(placeTag({ ...hel, copy: undefined } as never).tag, "first copy soon");
  assert.equal(placeTag({ ...hel, copy: { ...ok, current: false } } as never).behind, true);
  assert.match(placeTag(hel as never, now).tag, /^complete, today at/);
});

test("a place's name comes from its title and never takes one in use", () => {
  assert.equal(placeName("Office NAS", []), "office-nas");
  assert.equal(placeName("Office NAS", ["office-nas"]), "office-nas-2");
  assert.equal(placeName("Zweiter Anbieter, Helsinki!", []), "zweiter-anbieter-helsinki");
  assert.equal(placeName("   ", []), "place");
});
