// Whether a change the person asked for still waits (E-692), run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { waits } from "../src/lib/decide.ts";

const change = (phase: string, decision?: string) => ({ phase, approval: { required: true, decision } }) as unknown as Parameters<typeof waits>[0];

test("a change waits until it is decided, also before the operator marks it waiting", () => {
  assert.equal(waits(change("")), true);
  assert.equal(waits(change("WaitingForApproval")), true);
  assert.equal(waits(change("", "Approved")), false);
  assert.equal(waits(change("Running", "Approved")), false);
});
