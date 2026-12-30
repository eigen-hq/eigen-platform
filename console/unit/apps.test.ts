// Unit checks of the apps area in words (E-552), run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { appsHead, hardlyUsed, outage, pausedLine, pauseMeans, perDay, purposeName, took } from "../src/lib/apps.ts";
import type { components } from "../src/lib/api/schema";

const now = new Date(2026, 11, 14, 12).getTime();
const at = (daysAgo: number, hour: number) => new Date(2026, 11, 14 - daysAgo, hour).toISOString();
const app = (name: string, phase = "Ready", up = phase === "Ready", extra = {}) =>
  ({ name, runningVersion: "1", title: name, phase, cutOff: false, conditions: [{ type: "Ready", status: up ? "True" : "False" }], ...extra }) as never;
const job = (title: string) => ({ capability: "wiki", title }) as never;

test("an app's purpose comes from its jobs, the first two and a word for the rest", () => {
  assert.equal(purposeName(undefined), "");
  assert.equal(purposeName([job("Mail"), job("AI assistant")], "Passwords"), "Passwords");
  assert.equal(purposeName([job("Wiki and handbook")]), "Wiki and handbook");
  assert.equal(purposeName([job("Calendar"), job("Contacts"), job("Files and sharing")]), "Calendar, contacts and more");
  assert.equal(purposeName([job("Mail"), job("AI assistant")]), "Mail, AI assistant");
});

test("requests add up per local day over the last seven, today last", () => {
  const u = { step: 600, points: [{ at: at(7, 10), requests: 9 }, { at: at(6, 10), requests: 1 }, { at: at(6, 11), requests: 0.5 }, { at: at(0, 9), requests: 2 }, { at: at(0, 10) }] } as never;
  assert.deepEqual(perDay(u, now), [900, 0, 0, 0, 0, 0, 1200]);
});

test("an outage is the share of failed checks times their step, per day", () => {
  const u = { step: 600, points: [{ at: at(2, 10), available: 0.95 }, { at: at(1, 10), available: 0.5 }, { at: at(1, 11), available: 1 }, { at: at(0, 9) }] } as never;
  // 30 seconds two days ago is under the floor; 300 seconds yesterday is an outage.
  assert.deepEqual(outage(u, now), [0, 0, 0, 0, 0, 300, 0]);
  // Everything was away, the checks too: the record knows it, and what else broke is no outage of this app.
  const shut = (target: string, from: number, to: number) => ({ action: "noticeOutage", targets: [target], startedAt: new Date(from).toISOString(), endedAt: new Date(to).toISOString() }) as components["schemas"]["Action"];
  assert.deepEqual(outage(u, now, [shut("part/entrance", now - 420_000, now), shut("app/other", now - 900_000, now)]), [0, 0, 0, 0, 0, 300, 420]);
  assert.equal(took(20), "under a minute");
  assert.equal(took(300), "5 minutes");
  assert.equal(took(7500), "2 h 5 min");
});

test("hardly used: nobody, or under a fifth of who may open it; unknown is not hardly used", () => {
  assert.equal(hardlyUsed({ signedIn: 0, open: false, storage: 0, installedAt: "" }), true);
  assert.equal(hardlyUsed({ signedIn: 0, open: false, storage: 0, installedAt: new Date(Date.now() - 864e5).toISOString() }), false, "a new app waits for its people");
  assert.equal(hardlyUsed({ signedIn: 3, mayOpen: 23, open: false, storage: 0, installedAt: "" }), true);
  assert.equal(hardlyUsed({ signedIn: 8, mayOpen: 23, open: false, storage: 0, installedAt: "" }), false);
  assert.equal(hardlyUsed({ open: false, storage: 0, installedAt: "" }), false);
});

test("the head says the worst first: disconnected, down, repairing, coming, then all is well", () => {
  const t = (a: { name: string }) => a.name;
  assert.equal(appsHead([], [], t).title, "No apps yet.");
  assert.equal(appsHead([app("wiki"), app("files", "Ready", true, { cutOff: true })], [], t).dot, "bad");
  const down = app("vault", "NeedsAttention", false);
  assert.equal(appsHead([app("wiki"), down], [], t).title, "vault is down.");
  assert.doesNotMatch(appsHead([app("wiki"), down], [], t, false).sub, /ask me/);
  assert.match(appsHead([app("files", "Ready", true, { cutOff: true })], [], t, false).sub, /an admin decides/);
  const fixing = appsHead([app("wiki"), down], [{ app: "vault", phase: "Running" } as never], t);
  assert.equal(fixing.title, "vault does not start.");
  assert.equal(fixing.acting, true);
  // It runs and still says that it needs somebody: the head says it too.
  const hung = appsHead([app("wiki"), app("office", "NeedsAttention", true)], [], t);
  assert.deepEqual([hung.title, hung.sub, hung.dot], ["office needs a look.", "A change did not go through; it still runs.", "warn"]);
  assert.equal(appsHead([app("wiki"), app("crm", "Installing", false)], [], t).title, "crm is on the way.");
  assert.equal(appsHead([app("wiki"), app("files")], [], t).title, "All your apps are running.");
  assert.equal(appsHead([app("wiki"), app("files", "Ready", false)], [], t).title, "files does not answer.");
  assert.equal(appsHead([app("wiki"), app("files", "Updating", false)], [], t).sub, "1 running, 1 changing.");
});

test("a paused app is said as paused, never as down or silent, with who paused it (E-569)", () => {
  const survey = app("survey", "Paused", true);
  const head = appsHead([app("wiki"), survey], [], (a: { name: string }) => a.name);
  assert.equal(head.title, "Your apps are running.");
  assert.equal(head.sub, "1 running, survey is paused.");
  assert.equal(head.dot, "");
  assert.equal(pausedLine({ by: "jonas", since: at(3, 9), reason: "No survey runs." }, now), "Paused by jonas, 11\u00a0Dec: No survey runs. It keeps its data and settings and uses no memory until it starts again.");
  assert.equal(pausedLine({}, now), "Paused. It keeps its data and settings and uses no memory until it starts again.");
  assert.equal(pauseMeans("Survey", 210 * 2 ** 20), "Pausing stops Survey until you start it again. Its data and settings stay, and it frees about 210 MB of memory.");
  assert.equal(pauseMeans("Survey"), "Pausing stops Survey until you start it again. Its data and settings stay.");
});

test("outages of a week are one sentence: each day by name, from three on their sum", () => {
  const days = ["Thursday", "Friday", "Saturday", "Sunday", "Monday", "Tuesday", "today"];
});
