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

test("any other answer comes back at once, and so does a read", async () => {
  const no = async () => assert.fail("it waits"), down = () => new Response('{"code":"unavailable"}', { status: 503 });
  assert.equal((await untilStarted(post(), async () => down(), no, () => assert.fail("it says it waits"), no)).status, 503);
  assert.equal((await untilStarted(new Request("https://console.cell.test/v0/mail"), async () => starts(), no, () => assert.fail("it says it waits"), no)).status, 503);
});
