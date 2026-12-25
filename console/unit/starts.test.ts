import assert from "node:assert/strict";
import { test } from "node:test";
import { patiently } from "../src/lib/api/starts.ts";

const starts = () => new Response(JSON.stringify({ error: "The mail server is starting", code: "mail-starts" }), { status: 503, headers: { "Retry-After": "7" } });
const post = () => new Request("https://console.cell.test/v0/shared-mailboxes", { method: "POST", body: '{"name":"contact"}' });

test("a call that starts the mail server goes on by itself (E-797)", async () => {
  const answers = [starts(), starts(), new Response("{}", { status: 201 })], bodies: string[] = [], said: boolean[] = [], paused: number[] = [];
  let signed = 0;
  const a = await patiently(post(), async (r) => (bodies.push(await r.text()), answers.shift()!), async () => signed++, (on) => said.push(on), async (ms) => void paused.push(ms));
  assert.equal(a.status, 201);
  assert.deepEqual(bodies, Array(3).fill('{"name":"contact"}'), "each try sends the whole call");
  assert.deepEqual([said, paused, signed], [[true, false], [7000, 7000], 2]);
});

test("any other answer comes back at once, and so does a read", async () => {
  const no = async () => assert.fail("it waits"), down = () => new Response('{"code":"unavailable"}', { status: 503 });
  assert.equal((await patiently(post(), async () => down(), no, () => assert.fail("it says it waits"), no)).status, 503);
  assert.equal((await patiently(new Request("https://console.cell.test/v0/mail"), async () => starts(), no, () => assert.fail("it says it waits"), no)).status, 503);
});

test("whoever comes too fast comes back when it is their turn (E-437), and reads only of a limit that is long", async () => {
  const fast = (after: number) => new Response('{"error":"Too many calls","code":"rate-limited"}', { status: 429, headers: { "Retry-After": String(after) } });
  const no = async () => assert.fail("it waits"), quiet = () => assert.fail("it says it waits");
  for (const [call, body] of [[new Request("https://console.cell.test/v0/apps"), ""], [post(), '{"name":"contact"}']] as const) {
    const answers = [fast(2), fast(1), new Response("[]")], bodies: string[] = [], paused: number[] = [];
    const a = await patiently(call, async (r) => (bodies.push(await r.text()), answers.shift()!), async () => {}, quiet, async (ms) => void paused.push(ms));
    assert.equal(a.status, 200);
    assert.deepEqual(bodies, [body, body, body]);
    assert.ok(paused.length === 2 && paused[0]! >= 2000 && paused[0]! <= 3000 && paused[1]! >= 1000 && paused[1]! <= 2000, `no longer than told, and not all at once: ${paused}`);
  }
  assert.equal((await patiently(post(), async () => fast(3600), no, quiet, no)).status, 429, "300 invitations a day are for the person to read");
});
