import assert from "node:assert/strict";
import { test } from "node:test";
import type { Pod } from "../src/lib/container.ts";
import { speaks } from "../src/lib/speaks.ts";

const c = (name: string, state = "running", reason?: string) => ({ name, image: "x", ready: state === "running", restarts: 0, state, reason, lastExit: {} });
const pod = (name: string, ...containers: unknown[]) => ({ name, phase: "Running", createdAt: "", containers }) as unknown as Pod;

test("the log of an app is its own, not that of a helper or of a step before it", () => {
  const of = (...pods: Pod[]) => speaks(pods, "office")?.c.name;
  // The platform's own helpers stand first, and a migration is over.
  assert.equal(of(pod("office-1", c("network-gate", "terminated", "Completed"), c("migrate", "terminated", "Completed"), c("app"))), "app");
  assert.equal(of(pod("cache-1", c("redis")), pod("office-1", c("network-gate"), c("office"))), "office");
  assert.equal(of(pod("office-1", c("network-gate", "terminated", "Completed"), c("web"))), "web");
  // What broke has the most to say; what is over speaks when nothing else does.
  assert.equal(of(pod("office-1", c("migrate", "terminated", "Error"))), "migrate");
  assert.equal(of(pod("office-1", c("job", "terminated", "Completed"))), "job");
  assert.equal(of(), undefined);
});
