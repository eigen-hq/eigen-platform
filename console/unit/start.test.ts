// Unit checks of the Start page's tiles (E-552), run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { appBadge, nights, tiles, waits, type Data } from "../src/pages/start.ts";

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
  assert.equal(n.at(-2)!.label, "Yesterday: failed first, then backed up");
  assert.deepEqual(nights([], now), []);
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
  const cap = (used: number, growth: number) => ({ enough: true, summary: "Fine.", memory: room, cpu: { size: 4, reserved: 1 }, disk: { size: 100e9, used, growth }, reasons: [] }) as never;
  const store = (c: never) => tiles({ apps: [], changes: [], capacity: c }, false, noMark).find((t) => t.key === "store")!;
  assert.equal(store(cap(60e9, 40e9 / 300)).caption, "used, lasts about 10 months");
  assert.equal(store(cap(60e9, 40e9 / 300)).state, undefined);
  const full = store(cap(95e9, 1e9));
  assert.equal(full.caption, "full in about 5 days");
  assert.equal(full.state, "bad");
});

test("what waits leads with what is most urgent, and an admin's alone stays an admin's", () => {
  const cut = app("wiki", "Ready", true, { cutOff: true });
  const misfit = app("crm", "Ready", true, { adapted: { state: "collides", line: "A new version came." } });
  const question = { name: "t1", kind: "ask", app: "", phase: "WaitingForInput", input: "Which plan?", result: "", rights: [], replyClosed: false, createdAt: "2026-12-14T10:00:00Z", finishedAt: null } as never;
  const right = { name: "t2", kind: "diagnose", app: "crm", phase: "Running", input: "", result: "", replyClosed: false, createdAt: "2026-12-14T09:00:00Z", finishedAt: null,
    rights: [{ task: "t2", id: 1, agent: "ops", tool: "logs", app: "crm", taskApp: "crm", what: "Read the logs of crm", why: "To find the cause", state: "open", askedAt: "2026-12-14T11:00:00Z" }] } as never;
  const d: Data = { apps: [cut, misfit], changes: [], tasks: [question, right], alerts: [{ name: "a1", state: "unsure", title: "Wiki", text: { short: "ran a miner" } } as never] };
  assert.deepEqual(waits(d, true).map((w) => w.key), ["cut/wiki", "alert/a1", "misfit/crm", "right/t2/1", "ask/t1"]);
  // Bringing a cut-off app back is an admin's; the rest comes only with data the role reads.
  assert.deepEqual(waits(d, false).map((w) => w.key), ["alert/a1", "misfit/crm", "right/t2/1", "ask/t1"]);
  assert.equal(waits(d, true).find((w) => w.key === "misfit/crm")!.href, "/apps/crm#changes");
});
