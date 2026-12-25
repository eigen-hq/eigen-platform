// Unit checks of plain helpers, run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import type { Change } from "../src/lib/change.ts";
import { agentFor, agentName, asksAgent, failureAsk, MAX_ASK, looseChanges, optionKey, task, taskState, transcriptHolds, waitsFor, withTranscript, type Task } from "../src/lib/task.ts";

test("the transcript is read only after the task", async () => {
  const order: string[] = [];
  let finishTask!: (v: string) => void;
  const read = withTranscript(
    () => new Promise<string>((r) => (finishTask = r)).then((v) => (order.push("task"), v)),
    async () => (order.push("items"), ["brief"]),
  );
  await Promise.resolve();
  assert.deepEqual(order, []);
  finishTask("Succeeded");
  assert.deepEqual(await read, { task: "Succeeded", items: ["brief"], err: "" });
  assert.deepEqual(order, ["task", "items"]);
});

test("a transcript that cannot be read leaves the task; a task that cannot be read fails", async () => {
  assert.deepEqual(
    await withTranscript(async () => "Running", () => Promise.reject(new Error("no database"))),
    { task: "Running", items: null, err: "no database" },
  );
  await assert.rejects(withTranscript(() => Promise.reject(new Error("gone")), async () => []), /gone/);
});

test("a transcript holds until the task moves: a reply from anyone, a step, an answer", () => {
  const done = {
    name: "ask-1",
    phase: "Succeeded",
    stepCount: 1,
    finishedAt: "2026-11-27T10:01:00Z",
    reply: null,
  } as unknown as Task;
  assert.equal(transcriptHolds(done, { ...done }), true);
  assert.equal(transcriptHolds(null, done), false);
  // Another admin replied: the task is pending, then answered again.
  const replied = { ...done, phase: "Pending", finishedAt: null, reply: { by: "bob", at: "2026-11-27T10:05:00Z", text: "And?" } } as Task;
  assert.equal(transcriptHolds(done, replied), false);
  const again = { ...replied, phase: "Succeeded", finishedAt: "2026-11-27T10:06:00Z" } as Task;
  assert.equal(transcriptHolds(replied, again), false);
  assert.equal(transcriptHolds(again, { ...again }), true);
  // A question answered by another admin and answered again in one poll.
  const asked = { ...done, phase: "WaitingForInput" } as Task;
  assert.equal(transcriptHolds(asked, { ...asked, phase: "Succeeded", reply: replied.reply }), false);
  // A working task is always read again.
  const working = { ...done, phase: "Running", finishedAt: null } as Task;
  assert.equal(transcriptHolds(working, { ...working }), false);
  assert.equal(transcriptHolds(done, { ...done, stepCount: 2 }), false);
  // A stopped task: its agent's last post may land after the stop (E-101).
  const stopped = { ...done, phase: "Failed", stopped: { by: "alice", at: "2026-11-27T10:07:00Z" } } as Task;
  assert.equal(transcriptHolds(stopped, { ...stopped }), false);
});

test("an option's change shows with the option; the other changes below, once each", () => {
  const t = {
    kind: "diagnose",
    changes: ["a", "b", "a", "c"],
    answer: { summary: "s", options: [{ title: "Go back", change: "b" }, { title: "Wait" }] },
  } as unknown as Task;
  assert.deepEqual(looseChanges(t), ["a", "c"]);
  assert.deepEqual(looseChanges({ ...t, answer: null }), ["a", "b", "c"]);
  // A letter keeps its own after somebody wrote back (E-1039).
  assert.deepEqual(looseChanges({ ...t, letter: { at: "", answer: { summary: "s", options: [{ title: "Move it", change: "a" }] } } } as Task), ["c"]);
});

test("a letter is done once it is written, also while the agent answers it or that stays between two (E-1039)", () => {
  const t = { kind: "round", phase: "Running", requester: { name: "jonas" } } as unknown as Task;
  const letter = { at: "", answer: { summary: "All is well." } } as Task["letter"];
  assert.equal(task(t, ""), "I am looking after everything");
  assert.equal(task({ ...t, withheld: true }, ""), "A private conversation with jonas");
  for (const later of [{}, { phase: "Failed" }, { withheld: true }] as Partial<Task>[]) assert.equal(task({ ...t, ...later, letter }, ""), "I looked after everything");
});

test("a stopped task is no failure of the agent", () => {
  const t = { phase: "Failed", stepCount: 0 } as unknown as Parameters<typeof taskState>[0];
  assert.deepEqual(taskState(t), { label: "Could not finish", tone: "bad" });
  assert.deepEqual(taskState({ ...t, stopped: { by: "alice", at: "" } }), { label: "Stopped by alice", tone: "wait" });
});

test("an option whose change a follow-up replaced is a new row", () => {
  assert.notEqual(optionKey({ change: "a" }, 0), optionKey({ change: "b" }, 0));
  assert.notEqual(optionKey({}, 0), optionKey({ change: "a" }, 0));
  assert.equal(optionKey({ change: "a" }, 1), optionKey({ change: "a" }, 1));
  assert.notEqual(optionKey({}, 0), optionKey({}, 1));
});

test("a child that asks back waits for its parent until the parent ends (E-170)", () => {
  const t = (name: string, phase: string, parent?: string) => ({ name, phase, parent }) as unknown as Task;
  const root = t("root", "WaitingForInput"), mid = t("mid", "WaitingForInput", "root"), leaf = t("leaf", "WaitingForInput", "mid");
  assert.equal(asksAgent(leaf, [root, mid, leaf]), true);
  assert.equal(asksAgent(mid, [root, mid, leaf]), true);
  assert.equal(asksAgent(root, [root, mid, leaf]), false);
  assert.equal(asksAgent(leaf, [root, { ...mid, phase: "Succeeded" }, leaf]), false);
});

test("a task counts for the agent it names, else the one that took it, else its kind's", () => {
  const t = (agent: string | undefined, assignee: string) => ({ kind: "diagnose", agent, assignee }) as unknown as Task;
  assert.equal(agentName(t("backups", "cell-agent-backups.b-1")), "backups");
  assert.equal(agentName(t(undefined, "cell-agent-night.n-1")), "night");
  assert.equal(agentName(t(undefined, "")), undefined);
  assert.equal(agentFor(t(undefined, "")).name, "Ops");
  assert.equal(agentFor(t(undefined, "cell-agent-ops.o-1")).name, "Ops");
});

test("a diagnose task without an app is about the cell", () => {
  const t = { kind: "diagnose", app: "", input: "" } as Task;
  assert.equal(task(t, ""), "Find out what is wrong with the cell");
  assert.equal(task({ ...t, app: "wiki" }, "Wiki"), "Find out what is wrong with Wiki");
});

test("a failure's technical text stays inside its fence", () => {
  const count = (s: string, d: string) => s.split(d).length - 1;
  for (const raw of [">><<<>x", "<<<<<<<y", "a>>>b<<<c", ">>\n>>>"]) {
    const ask = failureAsk(["It failed."], raw, "Fix it.");
    assert.equal(count(ask, "<<<"), 1, raw);
    assert.equal(count(ask, ">>>"), 1, raw);
    assert.ok(ask.endsWith("\n>>>\n\nFix it."), raw);
  }
  const long = failureAsk(["It failed."], "a".repeat(10000), "Fix it.");
  assert.ok(long.length <= MAX_ASK);
  assert.ok(long.startsWith("It failed."));
  assert.ok(long.endsWith("\n>>>\n\nFix it."));
  assert.equal(failureAsk(["It failed.", undefined, false], undefined, "Fix it."), "It failed.\n\nFix it.");
});

test("a task that waits for the AI provider says so, and when it goes on (E-1055)", () => {
  const until = new Date(Date.now() + 20 * 60_000).toISOString();
  const t = { phase: "Pending", stepCount: 3, reply: null, waits: { for: "the AI provider, which does not answer", reason: "away", since: until, until } } as unknown as Task;
  assert.equal(taskState(t).label, `Waits for the AI provider, tries again at ${new Date(until).toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" })}`);
  assert.equal(waitsFor({ ...t, waits: { ...t.waits!, until: new Date(Date.now() - 1000).toISOString() } }), "Waits for the AI provider, tries again in a moment");
  assert.equal(waitsFor({ ...t, waits: undefined }), "");
  // The AI budget is used up (E-1037): a day tells more than a time.
  const broke = { ...t.waits!, reason: "budget" as const, for: "the next month, because the budget for AI is used up for this one", until: new Date(new Date().getFullYear() + 1, 0, 1).toISOString() };
  assert.equal(waitsFor({ ...t, waits: broke }), "Waits for more AI budget, or until 1 January");
  assert.equal(waitsFor({ ...t, waits: { ...broke, until: t.waits!.since.replace(/^\d+/, "2020") } }), "Goes on in a moment");
});
