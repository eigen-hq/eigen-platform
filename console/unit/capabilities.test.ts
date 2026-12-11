// What the console says about what apps are for (E-464): only numbers the
// platform has, and one app never hides behind another.
import { test } from "node:test";
import assert from "node:assert/strict";
import { alreadyHere, basis, dots, used } from "../src/lib/capabilities.ts";

const { answer } = await import("../mock/server.ts");
const { cell } = await import("../mock/data.ts");
const { say } = await import("../mock/capabilities.ts");

test("use says what is known and why the rest is not", () => {
  const u = { open: false, storage: 0, installedAt: "2026-12-01T00:00:00Z" };
  assert.equal(used({ ...u, mayOpen: 23, signedIn: 3 }), "3 of 23 people used it in 30 days");
  assert.equal(used({ ...u, mayOpen: 1, signedIn: 0 }), "0 of 1 person used it in 30 days");
  assert.equal(used({ ...u, mayOpen: 23, unknown: "it keeps its own accounts" }), "How many use it is not known: it keeps its own accounts.");
  assert.deepEqual(dots({ ...u, mayOpen: 23, signedIn: 3 }), { on: 3, all: 23, each: 1 });
  // One person among many still shows.
  assert.deepEqual(dots({ ...u, mayOpen: 240, signedIn: 1 }), { on: 1, all: 24, each: 10 });
});

test("an app for the same job is named, the most alike first, never the app itself", () => {
  const job = (capability: "wiki" | "notes", title: string) => ({ capability, title });
  const app = (name: string, ...capabilities: ReturnType<typeof job>[]) => ({ name, purpose: { basis: "catalog" as const, capabilities, gaps: [] } });
  const apps = [app("memos", job("notes", "Notes")), app("outline", job("wiki", "Wiki"), job("notes", "Notes")), { name: "orders" }];
  assert.deepEqual(alreadyHere(apps, ["wiki", "notes"]).map((x) => x.app.name), ["outline", "memos"]);
  assert.deepEqual(alreadyHere(apps, ["wiki", "notes"], "outline").map((x) => x.app.name), ["memos"]);
  assert.deepEqual(alreadyHere(apps, []), []);
});

test("an admin's word takes an app out of an overlap, and back", () => {
  const c = say(cell(Date.now(), "localhost"));
  const call = (method: string, path: string, body = {}) => answer(c, method, path, new URLSearchParams(), body) as any;
  const twice = () => call("GET", "/v0/capabilities").overlaps.map((o: any) => [o.keep, ...o.others.map((x: any) => x.app)]);
  assert.deepEqual(twice(), [["bookstack", "handbook", "outline"], ["meet", "huddle"]]);
  const said = call("PUT", "/v0/apps/outline/capabilities", { capabilities: ["notes"] });
  assert.match(basis(said), /^\w+ said so/);
  assert.deepEqual(said.read.map((j: any) => j.capability), ["wiki"]);
  assert.deepEqual(twice()[0], ["bookstack", "handbook"]);
  call("DELETE", "/v0/apps/outline/capabilities");
  assert.deepEqual(twice()[0], ["bookstack", "handbook", "outline"]);
});
