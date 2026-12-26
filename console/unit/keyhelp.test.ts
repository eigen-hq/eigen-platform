import assert from "node:assert/strict";
import { test } from "node:test";
import { AI_SERVICES, ANTHROPIC } from "../src/lib/keyhelp.ts";

test("every provider's steps lead to a page over https", () => {
  for (const s of [ANTHROPIC, ...AI_SERVICES]) for (const u of [s.keys, s.credit]) assert.ok(!u || new URL(u).protocol === "https:", s.title);
});
