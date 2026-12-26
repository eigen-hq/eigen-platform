// What a person said, without what the agent's model reads around it (E-790).
import { test } from "node:test";
import assert from "node:assert/strict";
import { heard, newsOf, said } from "../src/lib/said.ts";
import { failureAsk } from "../src/lib/task.ts";
import { look, looked, trail } from "../src/lib/looking.ts";
import type { Step } from "../src/lib/thread.ts";

test("a message shows the person's words alone", () => {
  assert.deepEqual(said("Is everything running?"), { text: "Is everything running?" });
  assert.deepEqual(said("Why?\n\n(Asked about the console page Mail)"), { text: "Why?", about: "the console page Mail" });
  const failed = said(failureAsk(["Something failed in the console: the install of Wiki.", "Code: conflict.", "Evidence: /v0/changes/x."], "exit status 1", "Find the cause and fix it, or tell me what to do."));
  assert.equal(failed.text, "Fix this with me: exit status 1");
  assert.equal(failed.tech, "Code: conflict.\nEvidence: /v0/changes/x.\nexit status 1");
});

test("a tap reads as what it said, not as what the platform told the agent", () => {
  const cases: [string, string][] = [
    ["anna says to-do 3 is done: Set the MX record. Check with your tools whether it is, report it with checkTodo, then go on with the task.", "Done: Set the MX record"],
    ["anna will not do to-do 3: Set the MX record. It is off the list. Go on without it, and say in your answer what that means. They say: We move next week", "Left out: Set the MX record. We move next week"],
    ["anna gave you the right to read the logs of wiki, in this task only. Make the call again and go on with the task.", "Allowed for this task"],
    ["anna said no to your request to restart wiki. Do not ask for it again: go on without it, and say in your answer what that means.", "Not allowed"],
    ["Approved your proposal of step 4: setMail is applied.", "Agreed"],
    ["Rejected.", "Turned down"],
    ["Rejected your change wiki-fix (update of wiki): not today", "Turned down this change: not today"],
    ["Go with option 2: Move it to m2", "Chosen: Move it to m2"],
    ["anna finished createEvidence with your link; it succeeded.", "Finished with the link"],
  ];
  for (const [raw, want] of cases) assert.deepEqual(said(raw), { text: want, tap: true });
  assert.deepEqual(said("The platform told the agent something new.", true), { text: "News from the platform", tap: true });
  assert.deepEqual(said("The agent of task board-ask-1 answers, not a person:\n\nThe second one."), { text: "The second one." });
  assert.deepEqual(newsOf("Your change wiki-fix (update of wiki) ended: Succeeded (done).\nRead the change"), { change: "wiki-fix", app: "wiki", ended: "Succeeded" });
  assert.equal(newsOf("Something else"), undefined);
});

test("the agent's steps read as a colleague's work", () => {
  const title = (a: string) => ({ wiki: "Wiki" })[a] ?? a;
  assert.equal(look("appLogs", '{"name":"wiki"}', title).now, "Looking at the log of Wiki");
  assert.equal(look("list_backups", '{"name":"wiki"}', title).did, "Looked at the backups of Wiki");
  assert.equal(look("callOperation", '{"operation":"restartApp","path":{"name":"wiki"}}', title).now, "Preparing a restart of Wiki");
  assert.equal(look("openTopic", '{"topics":["mail","people"]}').now, "Reading up on mail and people");
  assert.equal(look("getCoffeeLevel", "{").now, "Looking at coffee level");
  const call = (name: string, output: string | null): Step => ({ kind: "call", at: "", name, label: "", detail: "", args: "{}", output, step: 0, failed: false });
  assert.deepEqual(trail([]), { done: [], now: "Reading what you wrote" });
  assert.deepEqual(trail([call("listApps", "[]"), call("listApps", "[]"), call("cellHealth", null)]), { done: ["Looked at your apps"], now: "Looking at how everything is doing" });
  assert.equal(trail([call("listApps", "[]")]).now, "Thinking it over");
  assert.deepEqual(looked([call("listApps", "[]"), call("createNote", "ok")]), ["Your apps", "Made a note of it"]);
});

test("the platform's other news is one line", () => {
  assert.equal(heard("The problem with Notes: this is what the agent who looked into it says.\n\n<<<\nIt loads again.\n>>>\n\nTell the person what this means for them."), "News about Notes");
  assert.equal(heard("What you passed on to the company's IT: the agent who looked into it answered."), "News about what you told me");
  assert.equal(heard("It is time: I look whether the backup went through (promise 3, made 2026-12-22 09:00 UTC for 2026-12-23 09:00 UTC).\nDo it now."), "It is time: I look whether the backup went through");
});
