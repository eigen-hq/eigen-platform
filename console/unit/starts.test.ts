import assert from "node:assert/strict";
import { test } from "node:test";
import { untilStarted } from "../src/lib/api/starts.ts";

const starts = () => new Response(JSON.stringify({ error: "The mail server is starting", code: "mail-starts" }), { status: 503, headers: { "Retry-After": "7" } });
const post = () => new Request("https://console.cell.test/v0/shared-mailboxes", { method: "POST", body: '{"name":"contact"}' });

test("a call that starts the mail server goes on by itself (E-797)", async () => {
  const answers = [starts(), starts(), new Response("{}", { status: 201 })], bodies: string[] = [], said: boolean[] = [], paused: number[] = [];
  let signed = 0;
  const a = await untilStarted(post(), async (r) => (bodies.push(await r.text()), answers.shift()!), async () => signed++, (on) => said.push(on), async (ms) => void paused.push(ms));
  assert.equal(a.status, 201);
  assert.deepEqual(bodies, Array(3).fill('{"name":"contact"}'), "each try sends the whole call");
  assert.deepEqual([said, paused, signed], [[true, false], [7000, 7000], 2]);
});

const gone = () => new Response(JSON.stringify({ error: "The sign-in does not answer right now", code: "sign-in-away" }), { status: 503, headers: { "Retry-After": "5" } });

const read = (path = "/v0/apps") => new Request(`https://console.cell.test${path}`);

test("while the sign-in is away one asks whether it is back, reads and writes wait, and all go on (E-1056)", async () => {
  let back = false, asked = 0, probed = 0;
  const said: string[] = [], pauses: Array<() => void> = [];
  globalThis.fetch = (async (url: string) => (assert.equal(url, "/v0/login"), probed++, back ? new Response("{}") : gone())) as typeof fetch;
  const send = async () => (asked++, back ? new Response("{}") : gone());
  const wait = (r = read()) => untilStarted(r, send, async () => {}, (on, what) => said.push(`${what} ${on}`), () => new Promise<void>((go) => pauses.push(go)));
  const settle = () => new Promise((r) => setTimeout(r, 5));
  // A change too: the cell did nothing of it.
  const all = [wait(), wait(), wait(post())];
  await settle();
  assert.deepEqual([asked, probed, pauses.length], [3, 0, 1], "each asked once, and one waits to ask for the sign-in");
  pauses[0]!();
  await settle();
  assert.deepEqual([asked, probed, pauses.length], [3, 1, 2]);
  back = true;
  pauses[1]!();
  assert.deepEqual((await Promise.all(all)).map((a) => a.status), [200, 200, 200]);
  assert.deepEqual([asked, probed], [6, 2]);
  assert.deepEqual(said.sort(), [...Array(3).fill("signin false"), ...Array(3).fill("signin true")]);
});

test("a change made while the platform updates itself goes through by itself (E-1580)", async () => {
  const updating = () => new Response(JSON.stringify({ error: "The platform updates itself right now", code: "updating" }), { status: 503, headers: { "Retry-After": "3" } });
  const answers = [updating(), updating(), new Response("{}", { status: 201 })], bodies: string[] = [], said: string[] = [], paused: number[] = [];
  const a = await untilStarted(post(), async (r) => (bodies.push(await r.text()), answers.shift()!), async () => {}, (on, what) => said.push(`${what} ${on}`), async (ms) => void paused.push(ms));
  assert.equal(a.status, 201);
  assert.deepEqual([bodies, said, paused], [Array(3).fill('{"name":"contact"}'), ["update true", "update false"], [3000, 3000]]);
});

test("a read that fails though the sign-in is back shows that, and holds up no other", async () => {
  globalThis.fetch = (async () => new Response("{}")) as typeof fetch;
  const asked: Record<string, number> = {};
  const send = async (r: Request) => {
    const path = new URL(r.url).pathname, n = (asked[path] = (asked[path] ?? 0) + 1);
    return path === "/v0/groups" || n === 1 ? gone() : new Response("{}");
  };
  const wait = (path: string) => untilStarted(read(path), send, async () => {}, () => {}, async () => {});
  assert.deepEqual((await Promise.all(["/v0/groups", "/v0/apps", "/v0/users"].map(wait))).map((a) => a.status), [503, 200, 200]);
  assert.deepEqual(asked, { "/v0/groups": 3, "/v0/apps": 2, "/v0/users": 2 });
});

test("any other answer comes back at once, and so does a read", async () => {
  const no = async () => assert.fail("it waits"), down = () => new Response('{"code":"unavailable"}', { status: 503 });
  assert.equal((await untilStarted(post(), async () => down(), no, () => assert.fail("it says it waits"), no)).status, 503);
  assert.equal((await untilStarted(new Request("https://console.cell.test/v0/mail"), async () => starts(), no, () => assert.fail("it says it waits"), no)).status, 503);
});

test("whoever comes too fast comes back when it is their turn (E-437), and reads only of a limit that is long", async () => {
  const fast = (after: number) => new Response('{"error":"Too many calls","code":"rate-limited"}', { status: 429, headers: { "Retry-After": String(after) } });
  const no = async () => assert.fail("it waits"), quiet = () => assert.fail("it says it waits");
  for (const [call, body] of [[new Request("https://console.cell.test/v0/apps"), ""], [post(), '{"name":"contact"}']] as const) {
    const answers = [fast(2), fast(1), new Response("[]")], bodies: string[] = [], paused: number[] = [];
    const a = await untilStarted(call, async (r) => (bodies.push(await r.text()), answers.shift()!), async () => {}, quiet, async (ms) => void paused.push(ms));
    assert.equal(a.status, 200);
    assert.deepEqual(bodies, [body, body, body]);
    assert.ok(paused.length === 2 && paused[0]! >= 2000 && paused[0]! <= 3000 && paused[1]! >= 1000 && paused[1]! <= 2000, `no longer than told, and not all at once: ${paused}`);
  }
  assert.equal((await untilStarted(post(), async () => fast(3600), no, quiet, no)).status, 429, "300 invitations a day are for the person to read");
});
