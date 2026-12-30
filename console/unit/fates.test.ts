// Unit checks of what a machine's failure means (E-352, E-1830), run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { fates, ifFails, runs } from "../src/pages/storage/machines.ts";

type Node = Parameters<typeof runs>[0];
const node = (name: string, more: object) => ({ name, role: "agent", ready: true, apps: [], parts: [], ...more }) as unknown as Node;

test("the first machine takes its apps along, those with a part on it, and the way in", () => {
  const first = node("first", { role: "server", apps: ["umami", "wiki"], parts: ["umami"] }), second = node("second", { apps: ["board", "umami"] });
  assert.deepEqual(runs(first), ["wiki"]);
  assert.deepEqual(fates(first, [first, second], []).map((g) => [g.key, g.apps]), [["wait", ["wiki"]], ["part", ["umami"]], ["stay", ["board"]]]);
  assert.match(ifFails(first, [first, second], []), /sign-in and the console/);
});
