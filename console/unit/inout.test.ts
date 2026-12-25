// Unit checks of the heads of In and out and the audit log (E-552), run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import type { BApp, BHost, Boundary } from "../src/lib/boundary.ts";
import { doors, headOf } from "../src/lib/inout.ts";
import { headOf as auditHead, targetHref, top } from "../src/lib/auditview.ts";
import type { components } from "../src/lib/api/schema";

const app = (a: Partial<BApp> & Pick<BApp, "name">): BApp => ({
  title: a.name, wayIn: "proxy", groups: [], mayOpen: [], ports: [], names: [], internet: false, outbound: [],
  hosts: [], models: [], jobs: [], expected: [], waiting: 0, appTools: [], usedBy: [], ...a,
});
const host = (h: Partial<BHost> & Pick<BHost, "host">): BHost => ({
  lookups: 1, refused: 0, days: [0, 0, 0, 0, 0, 0, 1], first: "", last: "", new: false, expected: false, ...h,
});
const cell = (apps: BApp[], over: Partial<Boundary> = {}): Boundary => ({
  at: "", reach: "internet", people: [], apps, models: { providers: [], targets: [] }, platform: [], exits: [], lookups: { from: "" }, problems: [], ...over,
});

test("the head names what wants a look first, else how people get in", () => {
  const wiki = app({ name: "wiki", title: "Wiki" });
  const forms = app({ name: "forms", title: "Forms", wayIn: "none" });
  const scans = app({ name: "scans", title: "Scans", ports: [{ name: "smb", port: 445, protocol: "TCP" }] });
  const tracked = app({ name: "crm", title: "CRM", hosts: [host({ host: "t.example.net", new: true })] });
  assert.deepEqual(headOf(cell([wiki, forms])), { title: "Forms is open to anyone with the link.", dot: "warn" });
  assert.equal(headOf(cell([wiki], { exits: [{ kind: "support", name: "Lee", data: "" }] })).title, "Support staff can reach your console right now.");
  assert.equal(headOf(cell([wiki, tracked])).title, "CRM reached a new place on the internet.");
  assert.deepEqual(headOf(cell([wiki, scans])), { title: "People sign in; devices use 1 app's port.", dot: "" });
  assert.equal(headOf(cell([wiki])).title, "Everyone signs in before getting in.");
  assert.equal(headOf(cell([wiki], { reach: "none" })).title, "Nothing outside reaches your cell.");
  assert.deepEqual(doors(cell([wiki, scans, forms])).map((a) => a.name), ["forms", "scans", "wiki"]);
});

type Action = components["schemas"]["Action"];
const act = (a: Partial<Action> & Pick<Action, "id" | "actorKind">): Action => ({ actor: "ada", action: "restartApp", targets: [], startedAt: new Date().toISOString(), ...a });

test("the audit head counts the actions, what did not go through and what touched security", () => {
  const rows = [act({ id: "1", actorKind: "person" }), act({ id: "2", actorKind: "agent", outcome: "failed" }), act({ id: "3", actorKind: "operator", security: "admin role" })];
  assert.deepEqual(auditHead(rows, 7, false), {
    title: "One of 3 actions did not go through.",
    sub: "In the last 7 days. One touched security.",
  });
  assert.equal(auditHead(rows, 7, true).title, "One of more than 3 actions did not go through.");
  assert.equal(auditHead([rows[0]!, rows[2]!], 7, false).title, "Both actions went through.");
  assert.equal(auditHead([], 30, false).sub, "Not in the last 30 days.");
  // What broke is told beside it and is no action of anybody (E-1038).
  const down = act({ id: "4", actorKind: "operator", action: "noticeOutage" }), over = act({ ...down, id: "5", action: "noticeProblem", outcome: "succeeded", endedAt: down.startedAt });
  assert.deepEqual(auditHead([rows[0]!, down, over], 7, false), { title: "One action, and it went through.", sub: "In the last 7 days. Two incidents, one of them not over yet." });
  assert.deepEqual(auditHead([over], 7, false), { title: "Nothing changed yet.", sub: "Not in the last 7 days. One incident, and it is over." });
  assert.deepEqual(top(["a", "b", "a", "c", "b", "a"], 2), [["a", 3], ["b", 2]]);
  assert.equal(targetHref("app/wiki"), "/apps/wiki");
  assert.equal(targetHref("cell"), undefined);
});
