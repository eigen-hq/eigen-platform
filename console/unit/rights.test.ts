import assert from "node:assert/strict";
import { test } from "node:test";
import { rightDoes } from "../src/lib/rights.ts";

test("a right reads as what it lets the agent do (E-462)", () => {
  const title = (a: string) => ({ wiki: "Wiki", code: "Forgejo" })[a] ?? a;
  const does = (tool: string, app: string, taskApp?: string) => rightDoes({ tool, app, taskApp }, title);
  assert.equal(does("restartApp", "wiki", "wiki"), "Restart Wiki");
  assert.equal(does("appLogs", "wiki", "wiki"), "Read the logs of Wiki");
  // About another app, it opens that app for reading: the admin sees all of it.
  assert.equal(does("appLogs", "code", "wiki"), "Read Forgejo: its state, logs and backups");
  assert.equal(does("restartApp", "code", ""), "Restart Forgejo, and read it");
  assert.equal(does("setMail", ""), "Propose the mail server");
  assert.equal(does("askAgent", "wiki"), "Ask agent for Wiki");
});
