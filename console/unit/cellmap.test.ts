// Unit checks of the map of the cell (E-530, E-552), run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { amount, cellMap, related } from "../src/lib/cellmap.ts";

const app = (name: string, spec: object = {}, more: object = {}) => ({ name, title: name, phase: "Ready", groups: [], open: false, cutOff: false, lastBackup: null, conditions: [], spec, ...more }) as never;
const apps = [app("wiki", { needs: { database: { engine: "postgres" }, models: [{ name: "default" }] }, mcp: { path: "/mcp" } }), app("notes", {}, { open: true, url: "https://notes.test" }), app("files", { needs: { volumes: [{ name: "data" }] } })];
const wiring = {
  at: "", since: "", range: "24h" as const, problems: [],
  nodes: [{ id: "agent/ops", kind: "agent" as const, title: "Ops" }],
  links: [
    { from: "app/notes", to: "app/files", via: "calls" as const, declared: false, used: { count: 120, unit: "calls" as const } },
    { from: "app/wiki", to: "model/default", via: "model" as const, declared: true, used: { count: 9000, unit: "tokens" as const } },
  ],
};

test("each app uses what its manifest declares, and an open app has no sign-in", () => {
  const m = cellMap(apps, wiring, undefined, new Map([["wiki", 3]]));
  const wiki = m.apps.find((a) => a.name === "wiki")!;
  assert.deepEqual(wiki.uses, ["db", "ai", "know", "tools"]);
  assert.deepEqual(m.apps.find((a) => a.name === "files")!.uses, ["files"]);
  assert.equal(m.gate.open, 1);
  // A database block is "open" too, but has no address: until the boundary says what it is, the map claims nothing.
  assert.equal(cellMap([...apps, app("shared-db", {}, { open: true })], undefined, undefined, new Map()).gate.open, 1);
  assert.equal(m.gate.agents, 1);
});

test("measured numbers stay in their unit and land on their line", () => {
  const m = cellMap(apps, wiring, undefined, new Map());
  assert.equal(amount(m.measured.get("wiki|ai")!), "9,000 tokens");
  assert.equal(m.services.find((s) => s.key === "ai")!.metric, "9K tokens, 24 h");
  assert.deepEqual(m.links.map((l) => [l.from, l.to]), [["notes", "files"]]);
});

test("picking an app lights its services and the apps it talks to", () => {
  const m = cellMap(apps, wiring, undefined, new Map());
  const s = related(m, "notes");
  assert.ok(s.has("files") && !s.has("login"));
});

test("more apps than a row holds wrap into the next row", () => {
  const many = Array.from({ length: 15 }, (_, i) => app(`a${i}`));
  const m = cellMap(many, undefined, undefined, new Map());
  assert.equal(m.rows.length, 2);
  assert.ok(m.apps[14]!.y > m.apps[0]!.y);
});
