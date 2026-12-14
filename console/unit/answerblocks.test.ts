// An answer's blocks as cards (E-560), run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { cards, type Block } from "../src/lib/answerblocks.ts";

const b = (id: string, component: Block["component"], more: Partial<Block> = {}): Block => ({ id, component, ...more });

test("blocks of one area that follow each other share a card, in the agent's order", () => {
  const got = cards([b("lea", "Access", { subject: "wiki", person: "lea" }), b("tom", "Person", { subject: "tom" }), b("log", "LogExcerpt", { step: 2 }), b("how", "Guide", { step: 3 }), b("ann", "Person", { subject: "ann" })]);
  assert.deepEqual(
    got.map((c) => [c.page, c.blocks.map((x) => x.id)]),
    [
      ["/team", ["lea", "tom"]],
      ["/apps", ["log"]],
      ["", ["how"]],
      ["/team", ["ann"]],
    ],
  );
});

test("a machine's chart belongs to Machines, an app's to Apps", () => {
  const read = (operation: string) => ({ operation, params: {}, at: "2026-12-14T10:00:00Z" });
  assert.deepEqual(
    cards([b("a", "UsageChart", { step: 1, read: read("appUsage") }), b("n", "UsageChart", { step: 2, read: read("nodeUsage") })]).map((c) => c.page),
    ["/apps", "/machines"],
  );
});

test("on an area's own page the blocks it shows anyway are left out, the rest stay", () => {
  const list = [b("disk", "Storage"), b("dbs", "Databases"), b("db", "Database", { subject: "wiki" })];
  assert.deepEqual(cards(list, "/storage").map((c) => c.blocks.map((x) => x.id)), [["dbs", "db"]]);
  assert.deepEqual(cards(list, "/databases").map((c) => c.blocks.map((x) => x.id)), [["disk"], ["db"]]);
  assert.equal(cards(list).length, 2);
});
