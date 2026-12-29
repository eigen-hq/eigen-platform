import assert from "node:assert/strict";
import { test } from "node:test";
import { hueOf, letters } from "../src/lib/appcolor.ts";

test("an app without a logo keeps its color, and apps differ", () => {
  assert.equal(hueOf("Wiki"), hueOf("wiki "));
  const names = ["Wiki", "Forgejo", "Lager", "Zeiterfassung", "Rechnungen", "Signatures", "Kasse", "Portal", "Our tool", "Fuhrpark", "Umfragen", "Kantine"];
  assert.ok(new Set(names.map(hueOf)).size >= 5);
});

test("two letters, whether the name is one word or more", () => {
  assert.equal(letters("Lager"), "L a");
  assert.equal(letters("Signatures (Documenso)"), "Signatures Documenso");
  assert.equal(letters("X"), "X");
});
