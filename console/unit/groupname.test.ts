// What people call a group and the name it gets underneath (E-911).
import { test } from "node:test";
import assert from "node:assert/strict";
import { groupName, groupNames, nameFor, slugOf, tellGroups } from "../src/lib/groupname.ts";

test("a title becomes a name the API takes, whatever people type", () => {
  assert.equal(slugOf("Büro"), "buero");
  assert.equal(slugOf(" Baustelle Süd & Nord "), "baustelle-sued-nord");
  assert.equal(slugOf("Équipe Café"), "equipe-cafe");
  assert.equal(nameFor("Büro", ["buero", "buero-2"]), "buero-3");
  assert.equal(nameFor("営業", []), "group");
  assert.equal(nameFor("X", ["group-x"]), "group-x-2");
  assert.equal(nameFor("Cell admins", []), "group-cell-admins");
  for (const t of ["Büro", "営業", "X", "--", "Straße 7", "a".repeat(60)]) assert.match(nameFor(t, []), /^[a-z0-9][a-z0-9._-]{1,62}$/);
});

test("a group by its title, a role by its role, an unknown one by its name", () => {
  tellGroups((n) => ({ buero: "Büro, Lager", "wiki-users": "Mira Schulz, Paul Richter" })[n] ?? n);
  assert.deepEqual(groupNames(["buero", "cell-admins", "gone", "buero"]), ["Büro, Lager", "Admins", "gone"]);
  assert.deepEqual(groupNames(["buero", "wiki-users"]), ["Büro, Lager", "Mira Schulz", "Paul Richter"], "single people, not the group that holds them (E-1137)");
  assert.equal(groupName("cell-guests"), "Everyone from outside");
  tellGroups((n) => n);
  assert.equal(groupName("buero"), "buero");
});
