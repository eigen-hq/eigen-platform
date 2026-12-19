// What the console keeps of the API's answers (E-584).
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { changed, forget, read, remember } from "../src/lib/api/memory.ts";
import { READS } from "../src/lib/api/reads.ts";

let asked = 0;
globalThis.fetch = async (r) => {
  const n = ++asked;
  await new Promise((done) => setTimeout(done, 5));
  return new Response(JSON.stringify({ n, url: (r as Request).url }), { headers: { "Content-Type": "application/json" } });
};
const get = (path: string) => new Request(`http://cell.test${path}`);
const n = async (r: Promise<Response>) => ((await (await r).json()) as { n: number }).n;

test("readers of the same thing share one request", async () => {
  asked = 0;
  assert.deepEqual(await Promise.all([n(read(get("/v0/apps"))), n(read(get("/v0/apps")))]), [1, 1]);
  assert.equal(await n(read(get("/v0/apps"))), 1);
});

test("after a change on the cell a page shows what it knew and asks again", async () => {
  asked = 0;
  await read(get("/v0/nodes"));
  changed();
  let old = false;
  assert.equal(await n(remember(get("/v0/nodes"), () => (old = true))), 1);
  assert.equal(old, true);
  assert.equal(await n(read(get("/v0/nodes"))), 2);
});

test("after the person's own change nothing from before it shows", async () => {
  asked = 0;
  await read(get("/v0/users"));
  const late = read(get("/v0/groups")); // asked before the change, answered after it
  await new Promise((sent) => setImmediate(sent));
  forget();
  await late;
  assert.equal(await n(remember(get("/v0/users"), () => {})), 3);
  assert.equal(await n(remember(get("/v0/groups"), () => {})), 4);
});

test("the live stream, logs and downloads are never kept, an app's events are", async () => {
  asked = 0;
  for (const p of ["/v0/events", "/v0/apps/wiki/logs?pod=x", "/v0/exports/a/download"]) (await read(get(p)), await read(get(p)));
  assert.equal(asked, 6);
  (await read(get("/v0/apps/wiki/events")), await read(get("/v0/apps/wiki/events")));
  assert.equal(asked, 7);
});

test("every read a page makes early exists in the API", () => {
  const known = new Set([...readFileSync(new URL("../../api/openapi.yaml", import.meta.url), "utf8").matchAll(/^ {2}(\/v0\/\S+):$/gm)].map((m) => m[1]!.replace(/\{[^}]+\}/g, "*")));
  const gone = Object.values(READS).flat().map((p) => p.split("?")[0]!).filter((p) => !known.has(p));
  assert.deepEqual([...new Set(gone)], []);
});
