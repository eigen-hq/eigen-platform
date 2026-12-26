// Unit checks of the week of changes (E-552), run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import type { components } from "../src/lib/api/schema";
import { areas, clusters, culprit, oops, sentence, undoable, week } from "../src/lib/weeklog.ts";
import type { Change } from "../src/lib/change.ts";

const at = (h: number) => new Date(Date.UTC(2026, 11, 14, h)).toISOString();
const change = (name: string, more: Partial<Change> = {}): Change =>
  ({ name, app: "memos", action: "restart", requester: { kind: "Agent", name: "ops" }, reason: "", risk: "low", approval: { required: true }, phase: "Succeeded", createdAt: at(3), checks: [], ...more }) as Change;
type Task = components["schemas"]["Task"];

test("says an agent's rolled back change in its voice, with what the platform did", () => {
  const o = oops(change("a", { phase: "RolledBack", action: "update", patch: { version: "2.0" } }), [], [], "Memos");
  assert.equal(o?.says, "My mistake: I tried to update Memos to 2.0, and it did not work");
  assert.equal(o?.note, "The app was not healthy after it, so the platform put it back as it was.");
});
test("leaves people's changes and changes that worked alone", () => {
  assert.equal(oops(change("a", { phase: "Failed", requester: { kind: "Human", name: "anna" } }), [], [], "Memos"), null);
  assert.equal(oops(change("a"), [], [], "Memos"), null);
});
test("reads a receipt that says it did not help, and names the change that followed", () => {
  const c = change("a", { task: "t" });
  const next = change("b", { task: "t", action: "update", patch: { version: "3" }, phase: "WaitingForApproval", createdAt: at(4) });
  const t = { name: "t", answer: { summary: "It stopped again. I proposed more memory.", receipt: { change: "a", outcome: "didNotWork" } } } as Task;
  const o = oops(c, [c, next], [t], "Memos");
  assert.equal(o?.says, "My mistake: I tried to restart Memos, and it did not help");
  assert.equal(o?.follow?.name, "b");
  assert.equal(o?.note, "It stopped again. Now I propose to update Memos to 3 instead; it waits for your OK.");
});
test("keeps the technical tail of a message out", () => {
  assert.equal(sentence("It stopped after 5 minutes: no health. The app is back. Details: rollout 0 available."), "It stopped after 5 minutes: no health.");
  assert.equal(sentence("**Plane is full.** It needs `2 GB` more."), "Plane is full.");
});

test("reads the parts of the manifest an update writes", () => {
  assert.deepEqual(areas(change("a", { action: "update", patch: { access: { groups: ["x"] } } })), ["access"]);
  assert.deepEqual(areas(change("a", { action: "update", patch: { needs: { volumes: [] } } })), ["store"]);
  assert.deepEqual(areas(change("a", { action: "restore" })), ["backup"]);
});

test("takes back finished updates and restores, never the mailboxes", () => {
  assert.equal(undoable(change("a", { action: "update" })), true);
  assert.equal(undoable(change("a", { action: "restore", app: "cell-mail" })), false);
  assert.equal(undoable(change("a", { action: "update", phase: "RolledBack" })), false);
  assert.equal(undoable(change("a", { action: "update", rollback: { kind: "stays" } })), false, "more room stays");
});

test("names the last change as what took an app down, only when it can be taken back and came right before", () => {
  const upd = change("upd", { action: "update", finishedAt: at(4) });
  assert.equal(culprit([upd, change("r", { finishedAt: at(5) })], "memos", at(6))?.name, "upd");
  assert.equal(culprit([upd], "memos", new Date(Date.parse(at(4)) + 30 * 36e5).toISOString()), undefined, "a day later it is something else");
  assert.equal(culprit([upd], "memos"), undefined, "an app that runs");
  assert.equal(culprit([upd, change("b", { action: "update", finishedAt: at(5), reason: "Undo of upd", undoes: "upd" })], "memos", at(6)), undefined, "taken back already");
  assert.equal(culprit([upd], "wiki", at(6)), undefined);
  assert.equal(culprit([upd, change("room", { action: "update", finishedAt: at(5), rollback: { kind: "stays" } })], "memos", at(6))?.name, "upd", "more room after it is in nobody's way");
});

test("lays seven days out oldest first and groups close marks", () => {
  const now = Date.parse(at(12));
  const d = week([change("a", { createdAt: new Date(now - 60_000).toISOString() })], () => true, (c) => c.name, now);
  assert.equal(d.length, 7);
  assert.equal(d[6]!.today && d[6]!.marks.length, 1);
  assert.equal(clusters([{ hour: 3, agent: true, hit: true, text: "" }, { hour: 3.5, agent: true, hit: true, text: "" }, { hour: 9, agent: false, hit: true, text: "" }]).length, 2);
});

test("a change on the same weekday a week ago, within the 7 x 24 hours, gets its column", () => {
  const now = Date.parse(at(12));
  const d = week([change("a", { createdAt: new Date(now - 7 * 864e5 + 3600e3).toISOString() })], () => true, (c) => c.name, now);
  assert.equal(d.length, 8);
  assert.equal(d[0]!.marks.length, 1);
});
