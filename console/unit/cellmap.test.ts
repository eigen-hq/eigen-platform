// Unit checks of the map of the cell (E-530, E-552), run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { amount, cellMap, gutter, related, tall } from "../src/lib/cellmap.ts";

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

test("on a phone the map stands upright: every app and sign fits the width, and a line runs between the columns", () => {
  const m = tall(cellMap(Array.from({ length: 9 }, (_, i) => app(`a${i}`, { needs: { volumes: [{ name: "data" }] } })), wiring, undefined, new Map()), 358);
  assert.equal(m.width, 358);
  assert.equal(m.rows.length, 3);
  for (const x of [...m.apps.map((a) => a.x), ...m.services.map((s) => s.cx), ...m.world.map((w) => w.x)]) assert.ok(x > 20 && x < 338, `${x} is off the map`);
  assert.ok(m.sy > m.rows[2]! && m.height > m.sy);
  const gap = Number(/V/.exec(gutter(m, m.apps[0]!, m.services[0]!.cx, 0)) && / ([\d.]+) [\d.]+ V/.exec(gutter(m, m.apps[0]!, m.services[0]!.cx, 0))![1]);
  assert.ok(m.apps.every((a) => Math.abs(a.x - gap) > 26), "the line runs over an app");
});
