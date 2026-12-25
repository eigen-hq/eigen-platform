import assert from "node:assert/strict";
import { test } from "node:test";
import { accessCall, cameWords, opensTo, takeBack, toPick, whoOpens } from "../src/lib/access.ts";
import type { Group, User } from "../src/lib/team.ts";

const group = (name: string, members: string[], more: Partial<Group> = {}): Group => ({ name, title: name, members, kind: "group", ...more });
const user = (username: string, name: string, more: Partial<User> = {}): User => ({ username, name, groups: [], active: true, ...more });
const groups = [group("cell-admins", ["anna"], { platform: true }), group("cell-mesh", [], { platform: true }), group("sales", ["lea"], { kind: "department" }), group("emea", ["max"], { kind: "team", parent: "sales" }), group("crm-users", ["piet"], { app: "crm" }), group("wiki-users", ["ute"], { app: "wiki" })];
const users = [user("anna", "Anna Weber"), user("lea", "Lea Hoffmann"), user("max", "Max Braun"), user("piet", "Piet Krause"), user("ute", "Ute Sommer"), user("bot", "Export", { machine: true }), user("tom", "Tom Tax", { guest: true })];
const crm = { name: "crm", groups: ["sales", "crm-users"] };

test("an app opens to groups and people, and to no group nobody made", () => {
  assert.deepEqual(opensTo(crm, groups), { everyone: false, groups: ["sales"], people: ["piet"] });
  assert.deepEqual(opensTo({ name: "crm", groups: [] }, groups), { everyone: true, groups: [], people: [] });
  assert.deepEqual(toPick(groups, []).map((g) => g.name), ["sales", "emea"]);
  // Admins only is shown where it is so, to take away.
  assert.deepEqual(toPick(groups, ["cell-admins"]).map((g) => g.name), ["sales", "emea", "cell-admins"]);
  const who = (everyone: boolean, g: string[], p: string[]) => whoOpens({ everyone, groups: g, people: p }, groups, users).map((u) => u.username);
  assert.deepEqual(who(false, ["sales"], ["piet"]), ["lea", "max", "piet"]);
  assert.deepEqual(who(true, [], []), ["anna", "lea", "max", "piet", "ute"]);
});

test("one call says what was picked", () => {
  const to = (g: string[], p: string[], everyone = false) => ({ everyone, groups: g, people: p });
  assert.equal(accessCall(crm, groups, to(["sales"], ["piet"])), null);
  assert.deepEqual(accessCall(crm, groups, to(["sales"], ["piet", "ute"])), { people: { add: ["ute"], remove: [] } });
  // Another group beside them: the people stay.
  assert.deepEqual(accessCall(crm, groups, to(["sales", "emea"], ["piet"])), { groups: ["sales", "emea", "crm-users"] });
  assert.deepEqual(accessCall(crm, groups, to([], ["ute"])), { groups: [], people: { add: ["ute"], remove: ["piet"] } });
  assert.deepEqual(accessCall(crm, groups, to([], [], true)), { groups: [] });
  // Taking the last one away never opens it to everyone.
  assert.equal(accessCall(crm, groups, to([], [])), null);
  const board = { name: "board", groups: [] };
  assert.equal(accessCall(board, groups, to([], [], true)), null);
  const alone = accessCall(board, groups, to([], ["piet"]))!;
  assert.deepEqual(alone, { groups: [], people: { add: ["piet"], remove: [] } });
  assert.deepEqual(takeBack(alone, []), { groups: [], people: { add: [], remove: ["piet"] } });
  assert.deepEqual(takeBack({ people: { add: ["ute"], remove: [] } }, crm.groups), { people: { add: [], remove: ["ute"] } });
  assert.deepEqual(takeBack({ groups: [] }, crm.groups), { groups: crm.groups });
});

test("who came and went is said by name", () => {
  assert.equal(cameWords("CRM", { add: ["piet"], remove: [] }, users), "Piet opens CRM now.");
  assert.equal(cameWords("CRM", { add: ["piet", "ute"], remove: ["lea"] }, users), "Piet and Ute open CRM now, and Lea no longer opens it.");
  assert.equal(cameWords("CRM", { add: [], remove: ["lea"] }, users), "Lea no longer opens CRM.");
});
