// Unit checks of the knowledge space's layout (E-468, E-552), run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { BODY, graphOf, hubId, layout, project } from "../src/lib/kg3.ts";

const at = "2026-12-14T10:00:00Z";
const graph = {
  more: false,
  entries: [
    { id: "1", title: "Travel expenses", app: "outline", kind: "document" as const, mine: false, updatedAt: at },
    { id: "2", title: "Contract Miller", app: "nextcloud", kind: "document" as const, mine: false, updatedAt: at },
    { id: "3", title: "Guide: Back up", kind: "guide" as const, mine: false, updatedAt: at },
    { id: "4", title: "How to reach the scanner", mine: true, updatedAt: at },
    { id: "5", title: "API reference: backups", kind: "reference" as const, mine: false, updatedAt: at },
  ],
  links: [{ from: "1", to: "2", by: "rule" as const }],
};

test("a hub per group, the guide and what people shared included, the API's reference left out", () => {
  const { nodes, edges } = graphOf(graph, (g) => g);
  assert.deepEqual(nodes.filter((n) => n.kind === "hub").map((n) => n.id).sort(), [hubId("/guide"), hubId("/people"), hubId("nextcloud"), hubId("outline")].sort());
  assert.equal(nodes.find((n) => n.id === "3")?.label, "Back up");
  assert.equal(nodes.find((n) => n.id === "4")?.kind, "note");
  assert.ok(!nodes.some((n) => n.id === "5"));
  assert.deepEqual(edges.find((e) => e.kind !== "app"), { a: "1", b: "2", kind: "cross" });
});

test("the same entries land in the same places, inside the body", () => {
  const { nodes, edges } = graphOf(graph, (g) => g);
  const a = layout(nodes, edges), b = layout(nodes, edges);
  assert.deepEqual([...a], [...b]);
  assert.equal(a.size, nodes.length);
  for (const p of a.values()) assert.ok(Math.hypot(p.x / BODY.x, p.y / BODY.y, p.z / BODY.z) <= 1.001);
});

test("a point behind the camera is not drawn", () => {
  const cam = { yaw: 0, pitch: 0, dist: 100, tx: 0, ty: 0, tz: 0 };
  assert.equal(project({ x: 0, y: 0, z: -90 }, cam, 800, 600), null);
  assert.deepEqual(project({ x: 0, y: 0, z: 0 }, cam, 800, 600)?.x, 400);
});
