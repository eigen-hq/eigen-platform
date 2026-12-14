// Unit checks of the agents' manner (E-553 to E-556): quiet hours as a
// day, an offer as a question, and what happened since the last visit.
import { test } from "node:test";
import assert from "node:assert/strict";
import { hh, offerWords, quiet } from "../src/lib/soul.ts";
import { since } from "../src/pages/start.ts";

test("quiet hours wrap past midnight, and the same hour twice is none", () => {
  assert.deepEqual(quiet(18, 8), [[0, 8], [18, 24]]);
  assert.deepEqual(quiet(1, 6), [[1, 6]]);
  assert.deepEqual(quiet(22, 0), [[22, 24]]);
  assert.deepEqual(quiet(9, 9), []);
  assert.equal(hh(8), "08:00");
  assert.equal(hh(23), "23:00");
});

test("an offer asks in words and says what each answer sets", () => {
  const base = { agent: "ops", count: 5, changes: [], from: "", to: "", text: "" };
  const alone = offerWords({ ...base, kind: "restart", offer: "alone" });
  assert.equal(alone.question, "Shall Ops restart apps alone from now on, where the platform can undo it?");
  assert.deepEqual([alone.take, alone.keep], [false, true]);
  const first = offerWords({ ...base, kind: "update", offer: "askFirst" });
  assert.equal(first.question, "Shall Ops ask you first before it updates an app?");
  assert.deepEqual([first.take, first.keep], [true, false]);
});

test("since the last visit: who did what, whether it needed a person, and the agents' mistakes first", () => {
  const now = Date.parse("2026-12-14T12:00:00Z");
  const at = (h: number) => new Date(now - h * 3600e3).toISOString();
  const change = (name: string, kind: string, phase: string, h: number, more = {}) =>
    ({ name, app: "wiki", action: "restart", requester: { kind, name: kind === "Human" ? "jonas" : "ops" }, reason: "", phase, createdAt: at(h + 1), finishedAt: at(h), approval: { required: false, at: null }, ...more }) as never;
  const changes = [
    change("a", "Agent", "Succeeded", 2),
    change("b", "Agent", "RolledBack", 3),
    change("c", "Agent", "Succeeded", 4, { approval: { required: true, decision: "Approved", by: "anna", at: at(4) } }),
    change("d", "Agent", "Succeeded", 5),
    change("undo-d", "Human", "Succeeded", 1, { reason: "Undo of d" }),
    change("old", "Agent", "Succeeded", 30),
  ];
  const s = since(changes, at(10), (a) => a, now)!;
  assert.match(s.line, /I did four things, and people made one change\. One needed a person's yes\. Two were my mistakes\.$/);
  assert.deepEqual(
    s.rows.map((r) => [r.section, r.name.length > 0, "agent" in r.lead && r.lead.sorry]),
    [
      ["My mistakes", true, true],
      ["My mistakes", true, true],
      ["What people changed", true, false],
      ["What I did", true, false],
      ["What I did", true, false],
    ],
  );
  assert.equal(since(changes, at(0.5), (a) => a, now), null);
  assert.equal(since(changes, "", (a) => a, now), null);
});
