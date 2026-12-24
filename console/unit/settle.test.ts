// Unit checks of following one change to its end (E-910), run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { settle } from "../src/lib/settle.ts";
import type { Change } from "../src/lib/change.ts";

const says = (...phases: string[]) => async () => {
  const phase = phases.shift();
  if (phase === undefined) throw new Error("away");
  return { phase } as Change;
};

test("a change is followed until it ends, over a read that fails, and not past who looks", async () => {
  assert.equal((await settle(says("Pending", "Running", "Succeeded"), () => false, 0))?.phase, "Succeeded");
  assert.equal((await settle(says("WaitingForApproval"), () => false, 0))?.phase, "WaitingForApproval");
  let n = 0;
  assert.equal(await settle(says(), () => ++n > 3, 0), undefined);
});
