// Unit checks of the Security and Updates pages' counting, run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { gaps, head, layers, mendingSaid, names, signInsSaid, type Parts } from "../src/lib/layers.ts";
import { behind, leftBehind, neverRan, releases, runsIn, stuck, timeline } from "../src/lib/updates.ts";
import type { components } from "../src/lib/api/schema";

type S = components["schemas"];
const user = (username: string, name: string, more: Partial<S["User"]> = {}): S["User"] => ({ username, name, groups: [], active: true, ...more });
const parts: Parts = {
  security: { dormantAfterDays: 30, admins: ["anna"], adminScripts: [], noSecondFactor: ["lea", "paul", "tom"], dormant: [] },
  users: [user("anna", "Anna Weber"), user("lea", "Lea Hoffmann"), user("paul", "Paul Richter"), user("tom", "Tom Brandt", { active: false }), user("bot", "Bot", { machine: true })],
  protection: { off: [], today: { caught: 3, banned: 1, reasons: [{ reason: "Guessed passwords", count: 3 }, { bad: 1 }] } },
  quarantine: { scanner: { mode: "auto", phase: "idle", checking: false, apps: [], mail: false, old: false, maxBytes: 0 } as S["MalwareScanner"], finds: [] },
};

test("layers count people with an account, and a locked or machine account is none", () => {
  const ls = layers(parts);
  assert.deepEqual(ls.map((l) => [l.key, l.done]), [["second", false], ["edge", true], ["files", true]]);
  assert.equal(ls[0]!.value, "1 of 3");
  assert.equal(ls[0]!.gap, "Lea and Paul sign in with a password alone.");
  assert.equal(ls[1]!.value, "3 caught today");
});

test("the head says protected with one gap, asks for a decision first, and never claims what it could not read", () => {
  const ls = layers(parts);
  assert.deepEqual(head(ls, 0), { title: "You are protected.", sub: "Lea and Paul sign in with a password alone.", dot: "" });
  assert.equal(head(ls, 1).title, "I could not check everything.");
  const cut = layers({ ...parts, sensor: { machines: 2, watched: 2, alerts: [{ state: "cut" } as S["Alert"]] } });
  assert.equal(head(cut, 1).title, "Something needs your decision.");
  assert.deepEqual([head(cut, 0, false).title, head(cut, 0, false).dot], ["Something needs an admin's decision.", "warn"]);
  assert.equal(head([], 2).title, "I could not check your protection.");
  assert.equal(head(layers({ quarantine: parts.quarantine }), 0).sub, "The one layer I can read is closed.");
});

test("on the first day, what comes by itself is no gap", () => {
  const ls = layers({
    ...parts,
    users: [user("anna", "Anna Weber", { lastLogin: "2026-12-14T08:00:00Z" }), user("lea", "Lea Hoffmann")],
    policy: { secondFactorRequired: true } as S["LoginPolicy"],
    malware: { index: { entries: 0, stale: true }, apps: [] } as unknown as S["Malware"],
  });
  assert.deepEqual(ls.map((l) => [l.key, l.done, !!l.coming]), [["second", true, false], ["edge", true, false], ["files", true, false], ["packages", false, true]]);
  assert.equal(ls[0]!.value, "1 of 1");
  assert.deepEqual(head(ls, 0), { title: "You are protected.", sub: "3 of 4 layers are closed. Packages joins by itself within a day.", dot: "" });
});

test("what the platform closes by itself is no gap for a person (E-1323)", () => {
  const ls = layers({
    ...parts,
    security: { ...parts.security!, noSecondFactor: [] },
    malware: { index: { entries: 9, stale: true, refreshed: "2026-12-01T00:00:00Z" }, apps: [] } as unknown as S["Malware"],
    sensor: { machines: 2, watched: 1, alerts: [] },
  });
  assert.deepEqual(ls.filter((l) => l.mine).map((l) => l.key), ["sensor", "packages"]);
  assert.deepEqual(gaps(ls), []);
  assert.equal(mendingSaid(ls), "I am closing two small gaps myself.");
  assert.equal(head(ls, 0).dot, "");
  assert.equal(gaps(layers(parts)).length, 1);
});

test("names stay short", () => {
  assert.equal(names(["Lea"]), "Lea");
  assert.equal(names(["Lea", "Paul", "Mia", "Tom"]), "Lea, Paul and 2 more");
});

test("sign-ins are unusual only when far more tries fail than usual", () => {
  const days = (todayFailed: number) => ({ since: "", today: [], days: [...Array.from({ length: 29 }, () => ({ day: "", signIns: 20, people: 4, failed: 2 })), { day: "", signIns: 5, people: 3, failed: todayFailed }] });
  assert.equal(signInsSaid(days(4)).unusual, false);
  assert.equal(signInsSaid(days(9)).unusual, false);
  assert.equal(signInsSaid(days(30)).statement, "More failed sign-ins than usual today");
});

const change = (name: string, app: string, phase: S["ChangeRequest"]["phase"], at: string, patch: Record<string, unknown> = { version: "2" }) =>
  ({ name, app, action: "update", phase, patch, createdAt: at, finishedAt: phase === "Succeeded" || phase === "RolledBack" ? at : null, startedAt: null }) as S["ChangeRequest"];

test("an app is behind the catalog unless an update is asked, and own apps follow their source", () => {
  const app = (name: string, version: string, to?: S["App"]["catalog"], more: Partial<S["App"]> = {}) => ({ name, version, catalog: to, spec: { autoUpdate: name === "wiki" }, ...more }) as S["App"];
  const to = (version: string, newer = true) => ({ version, newer });
  // "office" runs a newer version than the catalog, "tool" comes from its repository (E-636).
  const apps = [app("wiki", "2", to("3")), app("files", "4", to("5")), app("mine", "1", to("9"), { owner: "anna" }), app("office", "0.1.6", to("0.1.5", false)), app("tool", "1")];
  assert.deepEqual(behind(apps, []).map((b) => [b.app, b.to, b.auto]), [["wiki", "3", true], ["files", "5", false]]);
  assert.deepEqual(behind(apps, [change("f1", "files", "WaitingForApproval", "2026-12-14T08:00:00Z")]).map((b) => b.app), ["wiki"]);
  // A catalog version that went back once is not tried again by itself.
  assert.deepEqual(behind(apps, [change("w1", "wiki", "RolledBack", "2026-12-13T03:00:00Z", { version: "3" })]).map((b) => [b.app, b.tried]), [["wiki", true], ["files", false]]);
  // One whose backup did not work never started: the next window tries again (E-910).
  const never = change("w1", "wiki", "Failed", "2026-12-13T03:00:00Z", { version: "3" });
  assert.equal(behind(apps, [never])[0]!.tried, false);
  assert.deepEqual([neverRan(never), neverRan({ ...never, checkedFrom: "2026-12-13T03:01:00Z" }), neverRan({ ...never, phase: "RolledBack" })], [true, false, false]);
});

test("a rolled-back update stays stuck until a later one works; a memory change is no version update", () => {
  const now = Date.parse("2026-12-14T12:00:00Z");
  const cs = [change("a1", "wiki", "RolledBack", "2026-12-12T03:00:00Z"), change("b1", "files", "RolledBack", "2026-12-11T03:00:00Z"), change("b2", "files", "Succeeded", "2026-12-13T03:00:00Z"), change("c1", "mail", "Failed", "2026-12-13T03:00:00Z", { needs: {} })];
  assert.deepEqual(stuck(cs, now).map((c) => c.name), ["a1"]);
  assert.deepEqual(stuck([{ ...cs[0]!, gone: true }], now), []); // its app was deleted, such as the assistant of somebody who left
});

test("the timeline puts what runs today, what comes in the window and what waits", () => {
  const now = new Date(2026, 11, 14, 12).getTime();
  const at = (d: number, h: number) => new Date(2026, 11, d, h).toISOString();
  const cs = [change("y", "wiki", "Succeeded", at(13, 3)), change("r", "files", "Running", at(14, 11)), change("w", "mail", "WaitingForApproval", at(14, 9)), change("old", "wiki", "Succeeded", at(1, 3))];
  const held = [{ app: "a", title: "A", from: "1", to: "2", auto: true, tried: false }, { app: "b", title: "B", from: "1", to: "2", auto: false, tried: false }, { app: "c", title: "C", from: "1", to: "2", auto: true, tried: true }];
  const slots = timeline(cs, held, "Tonight", now);
  // Without a place for its backup an update waits for one instead of coming tonight.
  const stands = timeline(cs, held, "Tonight", now, [{ app: "a", title: "A", from: "1", to: "2", state: "noBackup" }]);
  assert.deepEqual(stands.slice(-2).map((s) => s.items.map((i) => i.id)), [[], ["w", "behind/a", "behind/b", "behind/c"]]);
  assert.deepEqual(slots.map((s) => [s.label, s.items.map((i) => `${i.id}:${i.kind}`)]), [
    [new Date(2026, 11, 10).toLocaleDateString("en", { weekday: "short" }), []],
    [new Date(2026, 11, 11).toLocaleDateString("en", { weekday: "short" }), []],
    [new Date(2026, 11, 12).toLocaleDateString("en", { weekday: "short" }), []],
    ["Yesterday", ["y:done"]],
    ["Today", ["r:run"]],
    ["Tonight", ["behind/a:plan"]],
    ["Waits for you", ["w:wait", "behind/b:wait", "behind/c:wait"]],
  ]);
});

test("a postponed update comes in its own night and every update says when it runs", () => {
  const now = new Date(2026, 11, 14, 12).getTime();
  const at = (d: number, h: number) => new Date(2026, 11, d, h).toISOString();
  const held = [{ app: "a", title: "A", from: "1", to: "2", auto: true, tried: false }, { app: "b", title: "B", from: "1", to: "2", auto: true, tried: false }];
  const plans = [{ app: "a", title: "A", from: "1", to: "2", state: "window", runsAt: at(15, 1) }, { app: "b", title: "B", from: "1", to: "2", state: "postponed", runsAt: at(16, 1) }] as S["PendingUpdate"][];
  const slots = timeline([], held, "Tonight", now, plans);
  assert.deepEqual(slots.slice(5).map((s) => [s.label, s.items.map((i) => i.id)]), [["Tonight", ["behind/a"]], ["Tue night", ["behind/b"]], ["Waits for you", []]]);
  assert.equal(runsIn(at(15, 1), now), "tonight at 01:00");
  assert.equal(runsIn(at(16, 1), now), "Tue night at 01:00");
  assert.equal(runsIn(at(22, 1), now), "Tue 22\u00a0Dec at 01:00");
  assert.equal(runsIn(at(14, 12), now), "now, the window is open");
});

test("an app says where its versions come from, what waits and what is a bigger step", () => {
  const now = Date.parse("2026-12-22T12:00:00Z");
  const entry: S["App"]["catalog"] = { version: "26.10.0", newer: false, follows: { rule: "minor", afterDays: 3, image: "ghcr.io/o/wiki", version: "26.10.0", waiting: "26.11.0", from: "2026-12-24T12:00:00Z", newest: "27.0.0", lookedAt: "2026-12-22T11:40:00Z" } };
  const r = releases(entry, true, "26.10.0", now)!;
  assert.equal(r.note, "Every release of version 26, once it is out for 3 days. I looked 20 min ago.");
  assert.match(r.waiting!.note, /24\sDec/);
  assert.match(releases(entry, false, "26.10.0", now)!.waiting!.note, /holds its version/);
  assert.equal(r.beyond!.title, "27.0.0 is out as well");
  // Taken early by hand: what runs is not told as out.
  assert.equal(releases(entry, true, "26.11.0", now)!.waiting, undefined);
  assert.equal(releases(entry, true, "27.0.0", now)!.beyond, undefined);
  // Where the versions come from did not answer: said, with the technical text apart.
  assert.equal(releases({ ...entry, follows: { ...entry.follows!, unread: "dial tcp: no such host" } }, true, "26.10.0", now)!.unread!.raw, "dial tcp: no such host");
  assert.doesNotMatch(releases({ ...entry, follows: { ...entry.follows!, unread: "dial tcp: no such host" } }, true, "26.10.0", now)!.unread!.note, /dial/);
  assert.equal(releases({ version: "1", newer: false }, true)!.title, "From the catalog");
  assert.equal(releases(undefined, true), null);
});

test("the version a person went back from is known until another one runs", () => {
  const to = (name: string, version: string, more: object = {}) => ({ name, app: "office", action: "update", patch: { version }, phase: "Succeeded", createdAt: "2026-12-26T10:00:00Z", ...more }) as unknown as S["ChangeRequest"];
  const up = to("b", "0.1.19"), undo = to("c", "0.1.18", { undoes: "b" });
  assert.equal(leftBehind([undo, up], "0.1.18"), "0.1.19");
  assert.equal(leftBehind([up, to("a", "0.1.18")], "0.1.19"), "");
  assert.equal(leftBehind([to("d", "0.1.20"), undo, up], "0.1.20"), "");
  assert.equal(leftBehind([to("d", "0.1.19", { undoes: "c" }), undo, up], "0.1.19"), "", "an undo taken back leaves nothing behind");
  assert.equal(leftBehind([undo, to("b", "0.1.18")], "0.1.18"), "", "never the one that runs");
});
