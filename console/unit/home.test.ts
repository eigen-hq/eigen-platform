// Unit checks of plain helpers, run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { appState, doneLately, faults, hero, isDown, lastBackup, looked, reach } from "../src/lib/home.ts";

const app = (name: string, phase = "Ready", groups: string[] = [], mode = "oidc", up = phase === "Ready") =>
  ({ name, phase, groups, runningVersion: "1", open: mode === "none", spec: { access: { auth: { mode } } }, conditions: [{ type: "Ready", status: up ? "True" : "False" }] }) as never;
const change = (app: string, phase = "WaitingForApproval") => ({ app, phase }) as never;
const title = (n: string) => n[0]!.toUpperCase() + n.slice(1);

test("planned work explains what waits on its machine, nothing else (E-421)", () => {
  const planned = { machine: "m3", apps: ["notes"], line: "Until 14:00, set by anna." };
  assert.deepEqual(hero([app("notes", "NeedsAttention"), app("wiki")], [], title, 0, planned), { lines: ["Notes waits for planned work on m3.", "Until 14:00, set by anna."], mood: "busy" });
  assert.deepEqual(hero([app("wiki")], [], title, 0, planned).lines[0], "Planned work on m3.");
  assert.deepEqual(hero([app("notes", "NeedsAttention"), app("wiki", "NeedsAttention")], [], title, 0, planned).lines[0], "Wiki is down.");
  assert.deepEqual(hero([app("wiki")], [], title, 1, planned).lines[0], "The cell has a problem.");
});

test("the headline names a down app and whether a fix waits", () => {
  assert.deepEqual(hero([app("notes", "NeedsAttention"), app("wiki")], [change("notes")], title), { lines: ["Notes is down.", "A fix is waiting for your OK."], mood: "you" });
  assert.deepEqual(hero([app("notes", "NeedsAttention")], [], title).lines, ["Notes is down.", "Ops can find out why."]);
  // One that never ran did not go down.
  assert.equal(hero([{ ...(app("notes", "NeedsAttention") as object), runningVersion: undefined } as never], [], title).lines[0], "Notes did not start.");
  assert.deepEqual(hero([app("a", "NeedsAttention"), app("b", "NeedsAttention")], [], title).lines[0], "2 apps are down.");
  assert.deepEqual(hero([app("wiki")], [change("wiki"), change("chat")], title).lines, ["Everything is running.", "2 changes wait for your OK."]);
  assert.deepEqual(hero([app("wiki")], [change("wiki", "Succeeded")], title), { lines: ["Everything is running.", "Nothing waits for you."], mood: "good", well: true });
  assert.equal(hero([], [], title).lines[1], "Add the first app.");
  assert.deepEqual(hero([app("wiki")], [], title, 1), { lines: ["The cell has a problem.", "See what the checks found."], mood: "you" });
  assert.deepEqual(hero([], [change("wiki")], title, 2).lines, ["The cell has 2 problems.", "1 change waits for your OK."]);
});

test("a question counts as waiting for the person", () => {
  assert.deepEqual(hero([app("wiki")], [], title, 0, undefined, 1), { lines: ["Everything is running.", "1 thing waits for you."], mood: "you", well: true });
  assert.equal(hero([app("wiki")], [change("wiki")], title, 0, undefined, 2).lines[1], "3 things wait for you.");
});

test("what agents looked into: one row per cause, for a day or while it lasts (E-460)", () => {
  const now = Date.parse("2026-12-11T08:00:00Z");
  const t = (name: string, more: object) =>
    ({ name, kind: "diagnose", app: "", requester: { kind: "Operator", name: "cell-operator" }, phase: "Succeeded", createdAt: "2026-12-11T01:00:00Z", finishedAt: "2026-12-11T02:00:00Z", result: "", answer: null, todos: [], rights: [], ...more }) as never;
  const tasks = [
    t("solved", { app: "wiki", finding: "memory/app-wiki", answer: { summary: "Raised the limit to **1 GiB**.\n\nMore." } }),
    t("lasting", { finding: "disk/m2", finishedAt: "2026-12-07T02:00:00Z" }),
    t("old", { finding: "disk/m1", finishedAt: "2026-12-09T02:00:00Z" }),
    t("decides", { app: "notes", finding: "oom/app-notes" }),
    t("leaves", { finding: "disk/m3", todos: [{ id: 1, state: "open" }] }),
    t("wants", { finding: "disk/m4", rights: [{ id: 1, state: "open" }] }),
    t("working", { phase: "Running" }),
    t("asked", { kind: "ask", requester: { kind: "Human", name: "anna" } }),
    t("outage", { app: "chat", finishedAt: "2026-12-11T03:00:00Z", phase: "Failed" }),
  ];
  const got = looked(tasks, [{ task: "decides", phase: "WaitingForApproval" } as never], [{ id: "disk/m2", task: "lasting" } as never], [app("chat", "NeedsAttention")], title, now);
  assert.deepEqual(got.map((l) => [l.task.name, l.text, l.state]), [
    ["outage", "Chat needed a look", "failed"], ["solved", "Wiki near its memory limit", "solved"], ["lasting", "Disk of m2 fills up", "open"]]);
  assert.equal(got[1]!.why, "Raised the limit to 1 GiB.");
});

test("a night's backups are one line, a failed one its own", () => {
  const b = (app: string, phase = "Completed", reason = "scheduled") => ({ name: `${app}-1`, app, phase, reason, createdAt: "2026-12-11T02:00:00Z", completedAt: `2026-12-11T02:0${app.length}:00Z` }) as never;
  assert.deepEqual(doneLately([], [b("wiki"), b("notes"), b("chat", "Failed"), b("code", "Completed", "manual, by anna")], title, () => "").map((d) => d.text), ["Backed up 2 apps", "Backed up Chat", "Backed up Code"]);
});

test("reach counts the people who can open an app", () => {
  const people = [{ username: "ann" }, { username: "bo" }, { username: "cy" }] as never[];
  const groups = [{ name: "eng", members: ["ann", "bo", "ops-agent"] }, { name: "hr", members: ["bo", "cy"] }] as never[];
  assert.equal(reach(app("wiki"), people, groups), 3);
  assert.equal(reach(app("code", "Ready", ["eng"]), people, groups), 2); // agents are no people
  assert.equal(reach(app("code", "Ready", ["eng", "hr"]), people, groups), 3);
  assert.equal(reach(app("site", "Ready", ["eng"], "none"), people, groups), 3);
});

test("the last backup is the newest one that ended", () => {
  const b = (phase: string, at: string) => ({ phase, createdAt: at, completedAt: phase === "Running" ? null : at }) as never;
  assert.equal(lastBackup([]), null);
  assert.deepEqual(lastBackup([b("Completed", "2026-11-24T02:00:00Z"), b("Running", "2026-11-25T02:00:00Z")]), { at: "2026-11-24T02:00:00Z", ok: true });
  assert.deepEqual(lastBackup([b("Completed", "2026-11-24T02:00:00Z"), b("Failed", "2026-11-25T02:00:00Z")]), { at: "2026-11-25T02:00:00Z", ok: false });
});

test("a failed change on a running app is no outage, and busy apps are not called running", () => {
  const stuck = app("notes", "NeedsAttention", [], "oidc", true);
  assert.equal(isDown(stuck), false);
  assert.equal(isDown(app("notes", "NeedsAttention")), true);
  assert.equal(isDown(app("notes", "Installing")), false);
  assert.deepEqual(hero([stuck], [], title), { lines: ["Notes needs a look.", "A change did not go through; it still runs."], mood: "you" });
  assert.deepEqual(hero([app("wiki", "Installing")], [], title), { lines: ["Wiki is installing.", "The platform is on it."], mood: "busy" });
  assert.deepEqual(hero([app("wiki", "Restoring"), app("code", "Updating")], [change("x")], title), { lines: ["2 apps are changing.", "1 change waits for your OK."], mood: "you" });
});

test("a ready app that fails its health check is not called running", () => {
  const silent = app("chat", "Ready", [], "oidc", false);
  assert.deepEqual(hero([silent, app("wiki")], [], title), { lines: ["Chat does not answer.", "The platform keeps checking and acts if this goes on."], mood: "busy" });
  assert.equal(hero([silent], [change("chat")], title).mood, "you");
});

test("the app state comes from the health check where the phase is not enough", () => {
  assert.deepEqual(appState(app("chat", "Ready", [], "oidc", false)), { label: "Not answering", tone: "wait" });
  assert.deepEqual(appState(app("chat", "NeedsAttention")), { label: "Down", tone: "bad" });
  assert.deepEqual(appState(app("chat", "NeedsAttention", [], "oidc", true)).label, "Needs attention");
  assert.deepEqual(appState(app("chat")), { label: "Running", tone: "ok" });
});

test("an app that only waits for its certificate is not down (E-477)", () => {
  const late = { ...(app("pad", "NeedsAttention") as object), conditions: [{ type: "Ready", status: "False", reason: "CertificateWaits" }] } as never;
  assert.equal(isDown(late), false);
  assert.deepEqual(appState(late), { label: "Waits for certificate", tone: "wait" });
  assert.deepEqual(hero([late, app("wiki")], [], title), { lines: ["Pad waits for its certificate.", "Its address opens once the platform has it."], mood: "busy" });
  assert.equal(hero([late, app("notes", "NeedsAttention")], [], title).lines[0], "Notes is down.");
});

test("two backups finished at the same time stay two lines", () => {
  const b = (name: string) => ({ name, app: "wiki", phase: "Completed", createdAt: "2026-11-27T02:00:00Z", completedAt: "2026-11-27T02:01:00Z" }) as never;
  const done = doneLately([], [b("wiki-1"), b("wiki-2")], title, () => "");
  assert.equal(new Set(done.map((d) => d.key)).size, 2);
});

test("a change still running is not done yet", () => {
  const c = (name: string, phase: string) => ({ name, app: "wiki", action: "restart", phase, requester: { kind: "Human", name: "a" }, approval: { required: true, at: null }, createdAt: "2026-11-27T02:00:00Z", startedAt: null, finishedAt: null }) as never;
  assert.deepEqual(doneLately([c("a", "Running"), c("b", "Succeeded")], [], title, () => "").map((d) => d.key), ["change/b"]);
});

test("a restart is no fault, and nothing waits for the person", () => {
  const door = (phase: string, reason = "LoginProxyPending") => ({ name: "notes", phase, groups: [], conditions: [{ type: "Ready", status: "False", reason, message: "login proxy: starting" }] }) as never;
  assert.deepEqual(faults(door("Ready")), []);
  assert.deepEqual(faults(door("Updating")), []);
  assert.equal(faults(door("NeedsAttention")).length, 1, "it took longer than it may");
  assert.equal(faults(door("Ready", "CertificatePending")).length, 1, "a certificate held up says so at once");
  assert.equal(appState(door("Ready")).label, "Starting again");
  assert.deepEqual(hero([door("Ready")], [], title), { lines: ["Notes is starting again.", "Usually done within a minute or two."], mood: "busy" });
});
