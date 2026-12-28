import assert from "node:assert/strict";
import test from "node:test";
import { atWork } from "../src/lib/clients.ts";

test("the page says who works in the person's name, their own assistant only while it runs", () => {
  assert.equal(atWork([]), "Let your assistant work in your name.");
  assert.equal(atWork([], "running"), "Your assistant works in your name.");
  assert.equal(atWork([], "noAddress"), "Your assistant cannot reach you.");
  assert.equal(atWork([], "paused"), "Your assistant is paused.");
  assert.equal(atWork(["Claude"], "running"), "Claude and your own work in your name.");
  assert.equal(atWork(["Claude", "Claude"], "noAddress"), "Claude works in your name.");
  assert.equal(atWork(["Claude", "ChatGPT", "Langdock"], "running"), "Claude, ChatGPT and 2 more work in your name.");
  assert.equal(atWork(["Claude Code on this computer", "ChatGPT on the other one"]), "2 assistants work in your name.");
});
