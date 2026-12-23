import assert from "node:assert/strict";
import { test } from "node:test";
import { AI_SERVICES, ANTHROPIC, bucketName } from "../src/lib/keyhelp.ts";

test("a suggested bucket is the company's, and one that storages take", () => {
  assert.equal(bucketName("Müller & Söhne Bau", () => 0), "mueller-soehne-bau-backups-0000");
  assert.equal(bucketName("", () => 0.5), "cell-backups-i000");
  for (const c of ["Ä", "日本", "A very long company name that goes on and on forever"]) assert.match(bucketName(c), /^[a-z0-9][a-z0-9-]{1,61}[a-z0-9]$/);
});

test("every provider's steps lead to a page over https", () => {
  for (const s of [ANTHROPIC, ...AI_SERVICES]) for (const u of [s.keys, s.credit]) assert.ok(!u || new URL(u).protocol === "https:", s.title);
});
