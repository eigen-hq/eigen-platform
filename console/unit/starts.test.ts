import assert from "node:assert/strict";
import { test } from "node:test";
import { untilBack, untilStarted } from "../src/lib/api/starts.ts";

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

test("while the sign-in is away one call asks for it, reads and writes wait, and all go on (E-1056)", async () => {
  let back = false, asked = 0;
  const said: string[] = [], pauses: Array<() => void> = [];
  const ask = async () => (asked++, back ? new Response("{}") : gone());
  const wait = () => untilBack(ask, true, (on, what) => said.push(`${what} ${on}`), () => new Promise<void>((go) => pauses.push(go)));
  const settle = () => new Promise((r) => setTimeout(r, 5));
  const first = wait(), others = [wait(), wait()];
  await settle();
  assert.deepEqual([asked, pauses.length], [3, 1], "each asked once, and one asks again");
  pauses[0]!();
  await settle();
  assert.deepEqual([asked, pauses.length], [4, 2]);
  back = true;
  pauses[1]!();
  assert.deepEqual((await Promise.all([first, ...others])).map((a) => a.status), [200, 200, 200]);
  assert.deepEqual(said.sort(), [...Array(3).fill("signin false"), ...Array(3).fill("signin true")]);
  // A change too: the cell did nothing of it.
  const answers = [gone(), new Response("{}", { status: 201 })];
  assert.equal((await untilStarted(post(), async () => answers.shift()!, async () => {}, () => {}, async () => {})).status, 201);
});

test("any other answer comes back at once, and so does a read", async () => {
  const no = async () => assert.fail("it waits"), down = () => new Response('{"code":"unavailable"}', { status: 503 });
  assert.equal((await untilStarted(post(), async () => down(), no, () => assert.fail("it says it waits"), no)).status, 503);
  assert.equal((await untilStarted(new Request("https://console.cell.test/v0/mail"), async () => starts(), no, () => assert.fail("it says it waits"), no)).status, 503);
});
