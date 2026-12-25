import assert from "node:assert/strict";
import { test } from "node:test";
import { deed, deedLine, goes, things, toDo } from "../src/lib/deed.ts";

const a = (action: string, targets: string[], outcome?: "succeeded" | "failed" | "rolledBack" | "accepted") => ({ action, targets, outcome });
const NAMES: Record<string, string> = { "app/nextcloud": "Nextcloud", "app/wiki": "Wiki", "app/crm": "CRM", "app/chat": "Chat", "user/tom": "Tom Brandt", "group/cell-admins": "Admins" };
const word = (t: string) => NAMES[t] ?? t;

test("an action reads as a person would tell it", () => {
  assert.equal(deed(a("restartApp", ["app/nextcloud"], "succeeded"), word), "restarted Nextcloud");
  assert.equal(deed(a("lockUser", ["user/tom"]), word), "locked Tom Brandt");
  assert.equal(deed(a("setModelsBudget", ["cell"]), word), "set the budget for the AI");
  assert.equal(deed(a("changeGroupMembers", ["group/cell-admins", "user/tom"]), word), "changed who is in Admins (Tom Brandt)");
  assert.equal(deed(a("warnAdmins", ["user/tom", "group/cell-admins"]), word), "warned the admins about Tom Brandt");
  assert.equal(deed(a("approveChange", ["change/x", "app/wiki"]), word), "said yes to a change in Wiki");
  assert.equal(deed([a("noticeOutage", ["app/wiki"]), a("noticeOutage", ["app/crm"])], word), "noticed an outage of Wiki and CRM");
  assert.equal(deed(a("noticeOutage", ["cell"]), word), "noticed an outage of a part of the cell");
  assert.equal(deed(a("approveChange", ["change/x"], "failed"), word), "tried to say yes to a change");
  assert.equal(deedLine(a("update", ["app/wiki"], "rolledBack"), word), "Updated Wiki and took it back");
});

test("the same thing done several times is one", () => {
  const back = (...apps: string[]) => apps.map((x) => a("backup", [`app/${x}`]));
  assert.equal(deed(back("wiki", "wiki"), word), "backed up Wiki twice");
  assert.equal(deed(back("wiki", "crm", "nextcloud"), word), "backed up Wiki, CRM and Nextcloud");
  assert.equal(deed(back("wiki", "crm", "nextcloud", "chat"), word), "backed up Wiki, CRM and 2 more");
});

test("what an agent did for one answer is one go, what is taken back apart", () => {
  const done = (id: string, more: object) => ({ ...a("callOperation", []), id, actorKind: "agent" as const, actor: "ops", startedAt: "", ...more });
  const all = [done("1", {}), done("2", { task: "t", run: 1 }), done("3", { task: "t", run: 1, undoneBy: "9" }), done("4", { task: "t", run: 2 }), done("5", { task: "t", run: 1 }), done("6", { task: "u", run: 1 })];
  assert.deepEqual(goes(all).map((g) => g.map((x) => x.id)), [["1"], ["2", "5"], ["3"], ["4"], ["6"]]);
  // A call of any operation is told as that operation, and several with what they did as one plan.
  assert.equal(deed(a("callOperation", ["operation/restartApp", "app/nextcloud"]), word), "restarted Nextcloud");
  const step = (action: string, ...targets: string[]) => ({ ...a("callOperation", [`operation/${action}`, ...targets]), parts: [{ action, targets }] });
  assert.equal(deed([step("createGroup", "group/cell-admins"), step("createUser", "user/tom")], word), "added Tom Brandt, and one more thing");
});

test("what was done in one go is told by what it did", () => {
  const names: Record<string, string> = { "group/office": "Office", "user/ben": "Ben Krause", "user/clara": "Clara Vogt", "group/sales": "Sales" };
  const called = (t: string) => names[t] ?? t;
  const parts = [
    { action: "createGroup", targets: ["group/office"] },
    { action: "createUser", targets: ["user/ben"] },
    { action: "createUser", targets: ["user/clara"] },
    { action: "joinGroup", targets: ["group/office", "user/ben", "user/clara"] },
    { action: "leaveGroup", targets: ["group/sales", "user/clara"] },
  ];
  assert.deepEqual(things(parts).map((x) => deedLine(x, called)), ["Made Office", "Added Ben Krause and Clara Vogt", "Added Ben Krause and Clara Vogt to Office", "Took Clara Vogt out of Sales"]);
  assert.equal(deed({ ...a("runPlan", []), parts }, called), "added Ben Krause and Clara Vogt, and 3 more things");
  assert.equal(deed({ ...a("callOperation", []), parts: parts.slice(3, 4) }, called), "added Ben Krause and Clara Vogt to Office");
  assert.equal(deed({ ...a("runPlan", [], "failed"), parts }, called), "tried to work through a plan");
});

test("what only has a number is not named, and what is missing falls away", () => {
  assert.equal(deed(a("updateNote", ["note/12"]), word), "corrected a note");
  assert.equal(deed(a("setMyAppKey", ["app-key/wiki"]), word), "left their own key for Wiki");
  assert.equal(deed(a("removeSharedMailboxPerson", ["shared-mailboxe/contact", "people/tom"]), word), "took the shared mailbox contact away from Tom Brandt");
  assert.equal(deed(a("createTask", ["cell"]), word), "gave the agents a task");
  assert.equal(deed(a("createBackups", ["cell"]), word), "backed up every app");
  assert.equal(deed(a("setUnderAttack", ["cell"]), word), "switched the protection of the cell against attacks");
  assert.equal(toDo("setReachRules", ["app/wiki"], word), "Change who reaches Wiki");
});

test("an operation without words is told from its name", () => {
  assert.equal(deed(a("paintWall", ["app/wiki"]), word), "painted the wall of Wiki");
  assert.equal(deed(a("tidyApp", ["app/wiki"]), word), "tidied Wiki");
  assert.equal(deed(a("POST /v0/x", []), word), "called POST /v0/x");
});
