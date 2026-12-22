import assert from "node:assert/strict";
import { test } from "node:test";
import { agentLabel, agentOf, byWhom, Whom } from "../src/lib/who.ts";

// As the audit log of a real cell names them.
const OPS = "cell-agent-ops.ba4bebae-0f0e-4c39-9d0e-5a1f0c1f2d3e";

test("nobody reads an account's technical name", () => {
  assert.equal(agentOf(OPS), "ops");
  assert.equal(agentOf("anna"), undefined);
  assert.equal(byWhom(OPS, "agent"), "the Ops agent");
  assert.equal(byWhom(OPS), "the Ops agent");
  assert.equal(byWhom("ops", "Agent"), "the Ops agent");
  assert.equal(Whom(OPS), "The Ops agent");
  assert.equal(agentLabel("packer"), "Packer agent");
  assert.equal(byWhom("cell-operator", "operator"), "the platform");
  assert.equal(Whom("cell-operator"), "The platform");
  assert.equal(Whom("the-flood-rule", "Operator"), "The platform");
  assert.equal(Whom("anna", "person"), "anna");
  // A person may be called like an agent.
  assert.equal(byWhom("ops", "person"), "ops");
});
