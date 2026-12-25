// Unit checks of plain helpers, run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { backoff, follow, hear, parseSSE, quiet, settled, type CellEvent, type RunEvent } from "../src/lib/live.ts";

test("events are cut at blank lines; comments and half events wait", () => {
  const p = parseSSE(': keepalive\n\nevent: app\ndata: {"kind":"App"}\n\nevent: backup\ndata: {"ki');
  assert.deepEqual(p.data, ['{"kind":"App"}']);
  assert.equal(p.rest, 'event: backup\ndata: {"ki');
  assert.deepEqual(parseSSE("data: a\r\ndata: b\r\n\r\n").data, ["a\nb"]);
});

test("the pause grows to thirty seconds", () => {
  assert.deepEqual([0, 1, 2, 5, 9].map(backoff), [1000, 2000, 4000, 30000, 30000]);
});

const chunks = ['event: app\ndata: {"type":"MODIFIED","kind":"App","na', 'me":"wiki"}\n\n: keepalive\n\ndata: {"type":"MODIFIED","kind":"Task","name":"t"}\n\n'];
async function read(tasks: boolean) {
  const got: CellEvent[] = [];
  const states: boolean[] = [];
  let stop!: () => void;
  await new Promise<void>((done) => {
    stop = follow(
      async () => ({
        data: new ReadableStream({ start(c) { for (const s of chunks) c.enqueue(new TextEncoder().encode(s)); c.close(); } }),
        response: new Response(null, { status: 200 }),
      }),
      (e) => got.push(e),
      (up) => (states.push(up), !up && done()),
      tasks,
    );
  });
  stop();
  return { got, states };
}

test("follow reads events split across chunks and reports the stream's state", async () => {
  const { got, states } = await read(false);
  assert.deepEqual(got, [{ type: "MODIFIED", kind: "App", name: "wiki" }]);
  assert.deepEqual(states, [true, false]);
});

test("task events reach only a page that asks for them", async () => {
  const { got } = await read(true);
  assert.deepEqual(got.map((e) => e.kind), ["App", "Task"]);
});

test("a stream that comes back has the page read again, the first one does not", async () => {
  const got: CellEvent[] = [];
  let opened = 0;
  let stop!: () => void;
  await new Promise<void>((done) => {
    stop = follow(
      async () => (opened++, { data: new ReadableStream({ start(c) { c.close(); } }), response: new Response(null, { status: 200 }) }),
      (e) => (got.push(e), done()),
      () => {},
    );
  });
  stop();
  assert.equal(opened, 2);
  assert.deepEqual(got.map((e) => e.kind), ["ChangeRequest"]);
});

test("a stream that opens only at the second try has the page read again", async () => {
  let tries = 0;
  let stop!: () => void;
  const e = await new Promise<CellEvent>((done) => {
    stop = follow(
      async () => ({ data: new ReadableStream<Uint8Array>(), response: new Response(null, { status: tries++ ? 200 : 503 }) }),
      done,
      () => {},
    );
  });
  stop();
  assert.equal(e.kind, "ChangeRequest");
});

test("a stream that went silent is opened again, also when it does not listen", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const settle = () => new Promise((r) => setImmediate(r));
  const opened: AbortSignal[] = [], states: string[] = [];
  let push!: (s: string) => void;
  const stop = follow(
    async (signal) => (opened.push(signal), { data: new ReadableStream<Uint8Array>({ start: (c) => void (push = (s) => c.enqueue(new TextEncoder().encode(s))) }), response: new Response() }),
    () => {},
    (up, why) => states.push(up ? "up" : why!),
  );
  await settle();
  // A heartbeat keeps it; a minute without one ends it.
  t.mock.timers.tick(59_000);
  push(": keepalive\n\n");
  await settle();
  t.mock.timers.tick(59_000);
  await settle();
  assert.equal(opened.length, 1);
  t.mock.timers.tick(1_000);
  await settle();
  assert.deepEqual([opened[0]!.aborted, states], [true, ["up", "The stream ended; reconnecting."]]);
  t.mock.timers.tick(1_000);
  await settle();
  assert.deepEqual([opened.length, opened[1]!.aborted, states.at(-1)], [2, false, "up"]);
  stop();
  assert.equal(opened[1]!.aborted, true);
});

test("a refused stream is reported, not read", async () => {
  let why = "";
  const stop = follow(async () => ({ data: null, response: new Response(null, { status: 503 }) }), () => assert.fail("no events"), (_, w) => (why = w ?? ""));
  await new Promise((r) => setTimeout(r, 20));
  stop();
  assert.match(why, /HTTP 503/);
});

test("what the model says shows as it comes and goes once the transcript holds it", () => {
  const fold = (events: RunEvent[], s = quiet) => events.reduce(hear, s);
  const turn = fold([
    { type: "RUN_STARTED", threadId: "t", runId: "t-1" },
    { type: "REASONING_MESSAGE_START", messageId: "m1-reasoning", role: "reasoning" },
    { type: "REASONING_MESSAGE_CONTENT", messageId: "m1-reasoning", delta: "Check " },
    { type: "REASONING_MESSAGE_CONTENT", messageId: "m1-reasoning", delta: "the logs." },
    { type: "TEXT_MESSAGE_START", messageId: "m1", role: "assistant" },
    { type: "TEXT_MESSAGE_CONTENT", messageId: "m1", delta: "Lo" },
    { type: "TEXT_MESSAGE_CONTENT", messageId: "m1", delta: "oking" },
  ]);
  assert.deepEqual(turn, { text: "Looking", reasoning: "Check the logs.", done: false });
  // Read again mid-turn, the transcript does not hold it yet.
  assert.equal(settled(turn), turn);
  const ended = fold([{ type: "REASONING_MESSAGE_END" }, { type: "TEXT_MESSAGE_END" }], turn);
  assert.deepEqual(ended, { ...turn, done: true });
  assert.deepEqual(settled(ended), quiet);
  // The next turn starts clean, also when the transcript was not read again.
  assert.deepEqual(fold([{ type: "TEXT_MESSAGE_START", messageId: "m2", role: "assistant" }], ended), quiet);
  // A stream that is back starts with the run and replays the turn so far.
  const back = fold([{ type: "RUN_STARTED" }, { type: "TEXT_MESSAGE_START" }, { type: "TEXT_MESSAGE_CONTENT", delta: "Looking" }], turn);
  assert.deepEqual(back, { text: "Looking", reasoning: "", done: false });
  assert.deepEqual(fold([{ type: "RUN_FINISHED" }], turn), quiet);
});
