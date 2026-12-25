// Unit checks of the Start page's tiles (E-552), run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { appBadge, inOrder, nights, tiles, waits, type Data, type Wait } from "../src/pages/start.ts";

const DAY = 864e5;
const now = Date.parse("2026-12-14T12:00:00Z");
const app = (name: string, phase = "Ready", up = phase === "Ready", extra = {}) =>
  ({ name, phase, groups: [], open: false, cutOff: false, lastBackup: null, conditions: [{ type: "Ready", status: up ? "True" : "False" }], ...extra }) as never;
const backup = (daysAgo: number, phase = "Completed") => {
  const at = new Date(now - daysAgo * DAY).toISOString();
  return { name: `b${daysAgo}${phase}`, app: "wiki", phase, createdAt: at, completedAt: at } as never;
};
const noMark = () => undefined;

test("a night is backed up, failed first, or missed, from the first backup on", () => {
  const n = nights([backup(0), backup(1, "Failed"), backup(1), backup(3, "Failed")], now, 5);
  assert.deepEqual(
    n.map((x) => x.state),
    ["miss", "miss", "late", "ok"],
  );
  assert.equal(n.at(-1)!.label, "Today: backed up");
  assert.equal(n.at(-2)!.label, "Yesterday: backed up, after a second try");
  assert.deepEqual(nights([], now), []);
  // An app that never made it that night, by a failure or because nothing ran, is not "backed up".
  const crm = (daysAgo: number, phase?: string) => ({ ...(backup(daysAgo, phase) as object), app: "crm" }) as never;
  const wiki = [0, 1, 2, 3, 4].map((d) => backup(d));
  const apps = [{ name: "wiki", title: "Wiki" }, { name: "crm", title: "CRM" }] as never[];
  const two = nights([...wiki, crm(4), crm(3), crm(2, "Failed"), crm(0)], now, 5, apps);
  assert.deepEqual(two.map((x) => x.state), ["ok", "ok", "part", "part", "ok"]);
  assert.equal(two[2]!.label, "2 days ago: backed up, except CRM");
  // One backed up now and then, and one that is gone, are not missing.
  assert.deepEqual(nights([...wiki, crm(4)], now, 5, apps).map((x) => x.state), ["ok", "ok", "ok", "ok", "ok"]);
  assert.deepEqual(nights([...wiki, crm(1, "Failed")], now, 5, apps.slice(0, 1)).map((x) => x.state), ["ok", "ok", "ok", "ok", "ok"]);
});

test("an app's badge says what goes on, none when all is well", () => {
  assert.equal(appBadge(app("wiki")), "");
  assert.equal(appBadge(app("wiki", "Installing", false)), "new");
  assert.equal(appBadge(app("wiki", "Updating")), "upd");
  assert.equal(appBadge(app("wiki", "NeedsAttention", false)), "need");
  assert.equal(appBadge(app("wiki", "NeedsAttention", false), [{ app: "wiki", phase: "Running" } as never]), "work");
});

test("a tile whose data did not come is left out, and the map is for admins", () => {
  const d: Data = { apps: [app("wiki"), app("notes", "NeedsAttention", false)], changes: [] };
  assert.deepEqual(tiles(d, false, noMark).map((t) => t.key), ["apps", "log"]);
  assert.deepEqual(tiles(d, true, noMark).map((t) => t.key), ["apps", "log", "map"]);
  const apps = tiles(d, false, noMark)[0]!;
  assert.equal(apps.state, "bad");
  assert.equal(apps.caption, "1 running, 1 needs you");
});

test("storage says how long it lasts, and turns red when it is nearly full", () => {
  const room = { size: 8e9, reserved: 4e9 };
  const cap = (used: number, growth: number) => ({ enough: true, summary: "Fine.", memory: room, cpu: { size: 4, reserved: 1 }, disk: { size: 100e9, used, images: 0, growth }, reasons: [] }) as never;
  const store = (c: never) => tiles({ apps: [], changes: [], capacity: c }, false, noMark).find((t) => t.key === "store")!;
  assert.equal(store(cap(60e9, 40e9 / 300)).caption, "used, lasts about 10 months");
  assert.equal(store(cap(60e9, 40e9 / 300)).state, undefined);
  const full = store(cap(95e9, 1e9));
  assert.equal(full.caption, "full in about 5 days");
  assert.equal(full.state, "bad");
  // The page's one answer says it too, to who can do something about it.
  const waiting = (c: never, admin: boolean) => waits({ apps: [], changes: [], capacity: c }, admin).map((w) => w.question);
  assert.deepEqual(waiting(cap(95e9, 1e9), true), ["The storage is full in about 5 days"]);
  assert.deepEqual([...waiting(cap(95e9, 1e9), false), ...waiting(cap(60e9, 40e9 / 300), true)], []);
});

test("an AI provider that refuses is an admin's to solve, and says what waits (E-1055)", () => {
  const f = { id: "models/anthropic", layer: "platform", component: "anthropic", severity: "warn", detail: "It has no credit left. The agents wait. What to do: add credit there.", since: "", confirmed: false };
  const d = { apps: [], changes: [], spend: { thisMonth: [], currency: "EUR" }, findings: { problems: [], warnings: [], all: [f] } } as unknown as Data;
  assert.deepEqual(waits(d, true).map((w) => [w.question, w.sub, w.href]), [["The AI provider anthropic refuses the cell", "It has no credit left. The agents wait.", "/ai"]]);
  assert.deepEqual(waits(d, false), []);
  const tile = tiles(d, true, noMark).find((t) => t.key === "ai")!;
  assert.deepEqual([tile.state, tile.caption], ["bad", "The AI provider anthropic refuses the cell"]);
});

test("without a place for backups the tile says so, whatever failed for want of one", () => {
  const steps = (state: string) => ({ steps: [{ id: "backups", state }] }) as never;
  const tile = (state: string, backups: never[]) => tiles({ apps: [app("wiki")], changes: [], backups, setup: steps(state) }, false, noMark).find((t) => t.key === "backup")!;
  assert.deepEqual([tile("later", [backup(1, "Failed")]).hero, tile("later", [backup(1, "Failed")]).tone, tile("open", []).hero], ["No place yet", undefined, "No place yet"]);
  assert.equal(tile("done", [backup(1, "Failed")]).caption, "the last backup failed");
});

test("what waits leads with what is most urgent, and an admin's alone stays an admin's", () => {
  const cut = app("wiki", "Ready", true, { cutOff: true });
  const misfit = app("crm", "Ready", true, { adapted: { state: "collides", line: "A new version came." } });
  const d: Data = { apps: [cut, misfit], changes: [] };
  assert.deepEqual(waits(d, true).map((w) => w.key), ["cut/wiki", "misfit/crm"]);
  // Bringing a cut-off app back is an admin's.
  assert.deepEqual(waits(d, false).map((w) => w.key), ["misfit/crm"]);
  assert.equal(waits(d, true).find((w) => w.key === "misfit/crm")!.href, "/apps/crm#changes");
});

test("what stops the cell before long stands before the everyday matters of its apps", () => {
  const item = (id: string, kind: string, priority?: number) => ({ id, kind, priority }) as never, w = (key: string, soon?: boolean) => ({ key, soon }) as Wait;
  const l = inOrder([item("form", "app", 5), item("change", "change"), item("fire", "app", 1)], [w("cut/wiki"), w("storage", true), w("setup/backups")]);
  assert.deepEqual(l.map((c) => c.key), ["cut/wiki", "change", "fire", "storage", "form", "setup/backups"]);
});
