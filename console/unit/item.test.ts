import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { boundTo, pathOf, READS } from "../src/lib/item.ts";

test("an ask is about the item its address names, and the task leads back to it", () => {
  assert.deepEqual(boundTo("/machines/worker-1", "worker-1"), { about: { operation: "listNodes", title: "worker-1", item: "worker-1", by: "name" } });
  assert.deepEqual(boundTo("/backups/wiki", "Wiki"), { about: { operation: "listBackups", title: "Wiki", params: { name: "wiki" } }, app: "wiki" });
  assert.deepEqual(boundTo("/apps/wiki/reach", ""), { about: { operation: "getApp", title: "wiki", params: { name: "wiki" } }, app: "wiki" });
  for (const [section, read] of Object.entries(READS)) {
    if (read.one) assert.equal(pathOf(boundTo(`${section}/HR%20Team`, "x")!.about), `${section}/HR%20Team`);
    assert.equal(pathOf(boundTo(section, "x", true)!.about), section);
  }
});

test("a page without an item binds nothing on its own", () => {
  assert.equal(boundTo("/machines", "Machines"), undefined);
  assert.equal(boundTo("/", "Start", true), undefined);
  assert.equal(boundTo("/team/agents/ops", "ops", true), undefined);
  assert.equal(boundTo("/deploys/x", "x", true), undefined);
  assert.equal(pathOf({ operation: "cellHealth", title: "x" }), undefined);
});

test("every read is a tool of the agents", () => {
  const spec = readFileSync(new URL("../../api/openapi.yaml", import.meta.url), "utf8");
  for (const op of new Set(Object.values(READS).flatMap((r) => [r.all, r.one ?? r.all]))) {
    const at = spec.indexOf(`operationId: ${op}\n`);
    assert.ok(at > 0, op);
    assert.match(spec.slice(at, spec.indexOf("responses:", at)), /x-agent: true/, op);
  }
});
