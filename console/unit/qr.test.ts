// The QR code of an app's address (E-578). The fingerprint is of a code a
// phone's camera reader read back; a change of the encoder must be read again.
import { test } from "node:test";
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { qr } from "../src/lib/qr.ts";

test("a code keeps its shape, its finder corners and its modules", () => {
  const m = qr("https://nextcloud.example.com")!;
  assert.equal(m.length, 29);
  for (const [r, c] of [[0, 0], [0, 22], [22, 0]] as const) assert.ok(m[r]![c] && m[r + 3]![c + 3] && !m[r + 1]![c + 1]);
  assert.equal(createHash("sha256").update(m.map((r) => r.map((x) => (x ? 1 : 0)).join("")).join("\n")).digest("hex").slice(0, 16), "a2f7fb403a8f9482");
  assert.equal(qr("x".repeat(107)), null);
});
