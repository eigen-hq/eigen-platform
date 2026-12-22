// The first setup of a new cell (E-652): which question comes next, when one
// that was put off comes back, and the one card it is on Start.
import { test } from "node:test";
import assert from "node:assert/strict";
import { againOn, doneOf, isStep, nextStep, WORDS, type Step } from "../src/lib/setup.ts";
import { waits, type Data } from "../src/pages/start.ts";
import { cell } from "../mock/data.ts";
import { changeSetup, newCell, setupView } from "../mock/setup.ts";

const steps = (states: string) => Object.keys(WORDS).map((id, i) => ({ id, state: { o: "open", d: "done", l: "later", s: "skipped" }[states[i]!] })) as Step[];

test("the next question is the next open one, then an earlier one that is still open", () => {
  assert.equal(nextStep(steps("oooooo")), "company");
  assert.equal(nextStep(steps("dodooo"), "backups"), "mail");
  assert.equal(nextStep(steps("odlsdd"), "people"), "company");
  assert.equal(nextStep(steps("ddoddd"), "backups"), "backups");
  assert.equal(nextStep(steps("ddlsdd")), undefined);
  assert.equal(doneOf(steps("ddlsdd")), 4);
  assert.deepEqual([isStep("mail"), isStep("toString"), isStep("")], [true, false, false]);
});

test("a question that was put off says when it comes back", () => {
  const now = new Date(2026, 11, 22, 10).getTime();
  const at = (h: number) => new Date(now + h * 36e5).toISOString();
  assert.deepEqual([againOn(at(5), now), againOn(at(24), now), againOn(at(7 * 24), now)], ["later today", "tomorrow", "on Tuesday, December 29"]);
});

test("Start shows the next open question as one card, to admins", () => {
  const d = { apps: [], changes: [], setup: { fresh: false, steps: steps("ddoodo") } } as unknown as Data;
  assert.deepEqual(waits(d, true).map((w) => [w.key, w.href]), [["setup/backups", "/setup#backups"]]);
  assert.deepEqual(waits(d, false), []);
  assert.deepEqual(waits({ ...d, setup: { fresh: false, steps: steps("ddlsdd") } }, true), []);
});

test("the mock's new cell opens with the setup until it is through", () => {
  const c = cell(Date.now(), "localhost");
  assert.equal(setupView(c).fresh, false);
  c.setup = undefined;
  newCell(c, "1", "anna");
  assert.deepEqual([setupView(c).fresh, doneOf(setupView(c).steps)], [true, 0]);
  assert.equal(changeSetup(c, { started: true, step: "mail", state: "later" }).steps.find((s) => s.id === "mail")?.state, "later");
  assert.equal(changeSetup(c, { finished: true }).fresh, false);
});
