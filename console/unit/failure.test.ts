import assert from "node:assert/strict";
import { test } from "node:test";
import { parse, said } from "../src/lib/failure.ts";
import { failureAsk, failureSays } from "../src/lib/task.ts";

test("a failure with its three answers is said as it came", () => {
  const s = said({
    error: "There is no place for backups yet", detail: "An export is written there, beside them.", code: "conflict",
    next: [{ text: "Choose where backups go.", operation: "setBackupTarget" }], raw: "",
  });
  assert.deepEqual(s, {
    title: "There is no place for backups yet", why: "An export is written there, beside them.", broke: false, again: false,
    ways: [{ text: "Choose where backups go.", href: "/backups", label: "Choose where backups go" }], raw: undefined,
  });
});

test("what is done at another company is explained right here", () => {
  const s = said({ error: "Your account at OpenAI has no credit", code: "ai-credit", next: [{ text: "Add credit at OpenAI.", operation: "getStepElsewhere" }] });
  assert.deepEqual(s.ways[0], { text: "Add credit at OpenAI.", step: "ai-key", label: "Show me how" });
});

test("a step on another page is a button to it", () => {
  const p = {
    error: "Your account there is closed", code: "closed", detail: "The key is right.",
    next: [{ text: "Open the account.", link: "https://account.example.com/" }, { text: "It can take a few minutes until the credit counts. Then try again." }],
  };
  const s = said(p, "", { retry: true });
  assert.deepEqual(s.ways[0], { text: "Open the account.", href: "https://account.example.com/", label: "Open the account", out: true });
  assert.equal(s.again, true);
  // No other kind of address becomes a link.
  assert.equal(said({ ...p, next: [{ text: "Look.", link: "javascript:alert(1)" }] }).ways[0]!.href, undefined);
});

test("a program's text is evidence, never the headline", () => {
  const s = said({ error: "Get https://x: dial tcp: i/o timeout", code: "internal" }, "saving the address");
  assert.equal(s.title, "Saving the address did not work");
  assert.match(s.raw!, /dial tcp/);
  assert.equal(s.broke, true);
  // A field's name stays out of sight too, its rule does not.
  const f = said({ error: "limit: 1 to 20", code: "invalid" });
  assert.deepEqual([f.title, f.why, f.raw], ["Something here does not fit yet", "1 to 20.", "limit: 1 to 20"]);
});

test("steps the buttons do already are not said twice", () => {
  const p = { error: "The AI does not answer right now", code: "upstream", next: [{ text: "Try again in a minute." }, { text: "If it stays like this, let the Ops agent look into it." }] };
  assert.deepEqual(said(p, "", { retry: true, ask: true }).ways, []);
  assert.equal(said(p).ways.length, 2);
  assert.equal(said({ error: "This is done already", code: "conflict", next: [{ text: "Nothing to do here." }] }).again, false);
});

test("a person reads what they asked for, not what goes along for the agent", () => {
  const input = failureAsk(["Something failed in the console: saving.", "Code: upstream."], "The place did not answer\nGET x: 503", "Find the cause and fix it, or tell me what to do.");
  assert.equal(failureSays(input), "Fix this with me: The place did not answer");
  assert.equal(failureSays("Why is Notes slow?"), "Why is Notes slow?");
});

test("the operator's sentences become headline, cause and evidence", () => {
  assert.deepEqual(parse("Nothing changed. Notes was removed while this ran. Details: uid differs"), {
    error: "Nothing changed.", detail: "Notes was removed while this ran.", code: "", raw: "uid differs",
  });
});
