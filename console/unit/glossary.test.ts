// Unit checks of the glossary marks (E-552), run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { parse, pieces } from "../src/lib/glossary.ts";

const md = `- App: software your company uses.\n- Second factor: a code from your phone (Guide: Sign in).\n- Domain: your name on the internet, \`firma.de\`.`;

test("only technical words, without the guide reference", () => {
  const t = parse(md);
  assert.deepEqual(t.map((x) => x.word), ["Second factor", "Domain"]);
  assert.equal(t[0]!.says, "a code from your phone.");
  assert.equal(t[1]!.says, "your name on the internet, firma.de.");
});

test("a word is marked once per page, and keeps its mark when drawn again", () => {
  const t = parse(md);
  const seen = new Map<string, object>();
  const a = {}, b = {};
  const first = pieces("Lea has no second factor yet; her domain works.", t, seen, a);
  assert.deepEqual(first.filter((p) => p.term).map((p) => p.text), ["second factor", "domain"]);
  assert.equal(pieces("Paul has no second factor either.", t, seen, b).some((p) => p.term), false);
  assert.equal(pieces("Lea has no second factor yet; her domain works.", t, seen, a).filter((p) => p.term).length, 2);
});
