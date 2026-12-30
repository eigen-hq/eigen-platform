import assert from "node:assert/strict";
import { test } from "node:test";
import { letters, own, shareOut } from "../src/lib/appcolor.ts";

test("an app without a logo keeps its color, and apps differ", () => {
  assert.equal(own("Wiki"), own("wiki "));
  const names = ["Wiki", "Forgejo", "Lager", "Zeiterfassung", "Rechnungen", "Signatures", "Kasse", "Portal", "Our tool", "Fuhrpark", "Umfragen", "Kantine"];
  assert.ok(new Set(names.map(own)).size >= 5);
  assert.equal(new Set(Object.values(shareOut(names))).size, names.length);
});

test("two letters, whether the name is one word or more", () => {
  assert.equal(letters("Lager"), "L a");
  assert.equal(letters("Signatures (Documenso)"), "Signatures Documenso");
  assert.equal(letters("X"), "X");
});
