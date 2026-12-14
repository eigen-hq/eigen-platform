// Unit checks of the Backups page's headline (E-552), run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { head } from "../src/pages/backups/backups.ts";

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

test("all well says so, with where the copies go", () => {
  const h = head({ apps: [wiki], backups: [done], target, gaps: [] }, now);
  assert.equal(h.title, "Everything is backed up.");
  assert.match(h.sub, /s3:\/\/bucket/);
});
