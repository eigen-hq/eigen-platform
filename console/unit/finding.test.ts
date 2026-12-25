import assert from "node:assert/strict";
import { test } from "node:test";
import { what } from "../src/lib/finding.ts";

test("a finding outside an app names the part of the platform, not its namespace", () => {
  const f = (id: string, layer: string, component: string) => what({ id, layer, component } as Parameters<typeof what>[0]);
  assert.equal(f("workloads/longhorn-system/longhorn-manager", "platform", "longhorn-system"), "Services of storage");
  assert.equal(f("oom/cell-system", "platform", "cell-system"), "The platform ran out of memory");
  assert.equal(f("restarts/kube-system", "kubernetes", "kube-system"), "The cell's base restarts again and again");
  assert.equal(f("scheduling", "platform", ""), "Waiting for room on a machine");
  assert.equal(f("system-disk/m1", "machine", "m1"), "System's disk of m1 fills up");
  assert.equal(f("admin-mail", "platform", "mail"), "An admin gets no mail from the cell");
  assert.equal(f("channel/ops-chat", "platform", "ops-chat"), "The channel ops-chat takes no messages from the cell");
  assert.equal(f("reboot/m1", "machine", "m1"), "m1 waits for a restart");
  assert.equal(f("system-updates/m1", "machine", "m1"), "m1 does not update its system by itself");
  assert.equal(f("models/anthropic", "platform", "anthropic"), "The AI provider anthropic refuses the cell");
});
