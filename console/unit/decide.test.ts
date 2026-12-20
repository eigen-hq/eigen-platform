// Deciding a change the person confirmed (E-559), run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";

const asked: string[] = [];
Object.assign(globalThis, {
  location: { origin: "http://cell.test", pathname: "/team", search: "" },
  sessionStorage: { getItem: () => JSON.stringify({ access: "t", expires: Date.now() + 3_600_000 }), setItem: () => {}, removeItem: () => {} },
  fetch: async (r: Request) => {
    asked.push(`${r.method} ${new URL(r.url).pathname}`);
    return new Response(JSON.stringify({ ...fresh, phase: "Running", approval: { required: true, decision: "Approved" } }), { headers: { "Content-Type": "application/json" } });
  },
});
const { decided, waits } = await import("../src/lib/decide.ts");
type Change = Parameters<typeof decided>[0];
const fresh = { name: "c1", phase: "", mayDecide: false, approval: { required: true } } as unknown as Change;

test("a change the API answers before the operator marks it waiting is approved, not left waiting", async () => {
  assert.equal(waits(fresh), true);
  const c = await decided(fresh);
  assert.deepEqual(asked, ["POST /v0/changes/c1/approve"]);
  assert.equal(waits(c), false);
});
