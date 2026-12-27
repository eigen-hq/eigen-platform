// What the console keeps of the API's answers (E-584).
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { ahead, changed, forget, frames, needs, opens, pages, read, remember, teach } from "../src/lib/api/memory.ts";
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

test("asked again, an answer comes only when it is another one", async () => {
  const mock = globalThis.fetch, bodies: Record<string, string> = { "/v0/tasks": "[1]" }, sent: string[] = [];
  globalThis.fetch = async (input) => {
    const r = input as Request, body = bodies[new URL(r.url).pathname]!, tag = `W/"${body}"`;
    await new Promise((done) => setTimeout(done, 5));
    if (r.headers.get("If-None-Match") === tag) return (sent.push("the same"), new Response(null, { status: 304 }));
    sent.push(body);
    return new Response(body, { headers: { "Content-Type": "application/json", ETag: tag } });
  };
  const ask = async () => (changed(), (await read(get("/v0/tasks"))).json());
  try {
    assert.deepEqual([await ask(), await ask()], [[1], [1]]);
    // After the person's own change it does not show, but still need not come again.
    forget();
    let old = false;
    assert.deepEqual(await (await remember(get("/v0/tasks"), () => (old = true))).json(), [1]);
    assert.equal(old, false, "it was asked, not remembered");
    bodies["/v0/tasks"] = "[1,2]";
    assert.deepEqual([await ask(), await ask()], [[1, 2], [1, 2]]);
    assert.deepEqual(sent, ["[1]", "the same", "the same", "[1,2]", "the same"]);
  } finally {
    globalThis.fetch = mock;
  }
});

test("the live stream, logs and downloads are never kept, an app's events are", async () => {
  asked = 0;
  for (const p of ["/v0/events", "/v0/apps/wiki/logs?pod=x", "/v0/exports/a/download"]) (await read(get(p)), await read(get(p)));
  assert.equal(asked, 6);
  (await read(get("/v0/apps/wiki/events")), await read(get("/v0/apps/wiki/events")));
  assert.equal(asked, 7);
});

test("only the pages somebody opened are read ahead, any other once they point at it", async () => {
  (globalThis as { location?: unknown }).location = { origin: "http://cell.test" };
  teach({ "/security": ["/v0/protection", "/v0/bans"], "/apps/*": ["/v0/apps/*"] });
  const opened = () => pages().filter(Boolean); // the tests above asked without a page
  assert.deepEqual(opened(), []);
  assert.deepEqual(needs("/security"), ["http://cell.test/v0/protection", "http://cell.test/v0/bans"]);
  assert.deepEqual(needs("/apps/wiki"), ["http://cell.test/v0/apps/wiki"]);
  // Once open, a page says itself what it reads, and what is kept is not asked again.
  opens("/security");
  await remember(get("/v0/security"), () => {});
  assert.deepEqual([opened(), needs("/security")], [["/security"], []]);
});

test("a page loaded again asks for the frame and for itself before their code is here (E-1465)", async () => {
  const store = new Map<string, string>();
  const asked: string[] = [], before = globalThis.fetch;
  Object.assign(globalThis, {
    location: { origin: "http://cell.test" },
    localStorage: { getItem: (k: string) => store.get(k) ?? null, setItem: (k: string, v: string) => void store.set(k, v) },
    fetch: async (r: Request) => {
      asked.push(`${r.url.slice(16)} ${r.headers.get("Authorization")}`);
      return new Response("{}", { headers: { "Content-Type": "application/json" } });
    },
  });
  ahead("/mail", { Authorization: "Bearer t" });
  assert.deepEqual(asked, [], "nobody was here before");
  frames(["/v0/me", "/v0/groups"]);
  opens("/mail");
  // The frame's own read is asked once; one since a moment is never asked the same way again, one since a day is.
  for (const p of ["/v0/groups", "/v0/log?since=2026-12-20T10:11:12.000Z", "/v0/log?since=2026-12-20T00%3A00%3A00.000Z"]) await remember(get(p), () => {});
  forget();
  asked.length = 0;
  ahead("/mail", { Authorization: "Bearer t" });
  assert.deepEqual(asked, ["/v0/me Bearer t", "/v0/groups Bearer t", "/v0/log?since=2026-12-20T00%3A00%3A00.000Z Bearer t"]);
  globalThis.fetch = before;
});

test("every read a page makes early exists in the API", () => {
  const known = new Set([...readFileSync(new URL("../../api/openapi.yaml", import.meta.url), "utf8").matchAll(/^ {2}(\/v0\/\S+):$/gm)].map((m) => m[1]!.replace(/\{[^}]+\}/g, "*")));
  const gone = Object.values(READS).flat().map((p) => p.split("?")[0]!).filter((p) => !known.has(p));
  assert.deepEqual([...new Set(gone)], []);
});
