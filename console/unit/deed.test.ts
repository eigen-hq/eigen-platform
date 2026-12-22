import assert from "node:assert/strict";
import { test } from "node:test";
import { deed, deedLine } from "../src/lib/deed.ts";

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
  assert.equal(deed(a("approveChange", ["change/x"], "failed"), word), "tried to say yes to a change");
  assert.equal(deedLine(a("update", ["app/wiki"], "rolledBack"), word), "Updated Wiki and took it back");
});

test("the same thing done several times is one", () => {
  const back = (...apps: string[]) => apps.map((x) => a("backup", [`app/${x}`]));
  assert.equal(deed(back("wiki", "wiki"), word), "backed up Wiki twice");
  assert.equal(deed(back("wiki", "crm", "nextcloud"), word), "backed up Wiki, CRM and Nextcloud");
  assert.equal(deed(back("wiki", "crm", "nextcloud", "chat"), word), "backed up Wiki, CRM and 2 more");
});

test("an operation without a sentence is told from its name", () => {
  assert.equal(deed(a("setDNSZone", ["cell"]), word), "set the DNS zone");
  assert.equal(deed(a("setAppBandwidth", ["app/wiki"]), word), "set the app bandwidth of Wiki");
  assert.equal(deed(a("postponeUpdate", ["app/wiki"]), word), "postponed the update of Wiki");
  assert.equal(deed(a("POST /v0/x", []), word), "called POST /v0/x");
});
