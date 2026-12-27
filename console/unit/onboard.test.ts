// The first hour with a cell (E-680): what is read out of a person's words,
// the people they paste, and the scene that comes next.
import { test } from "node:test";
import assert from "node:assert/strict";
import { atDoor, because, goesOn, guests, listed, missing, sceneOf, spoken, unasked, understood, type PlanApp } from "../src/lib/onboard.ts";
import { WORDS, type Step } from "../src/lib/setup.ts";
import { cell } from "../mock/data.ts";
import { needs, planOf } from "../mock/plan.ts";
import { newCell } from "../mock/setup.ts";

const steps = (states: string) => Object.keys(WORDS).map((id, i) => ({ id, state: { o: "open", d: "done", l: "later", s: "skipped" }[states[i]!] })) as Step[];

test("the scene follows from what the cell still misses", () => {
  // company, models, backups, mail, apps, people
  assert.equal(goesOn(steps("oooooo"), false), "hello");
  assert.equal(goesOn(steps("doooo" + "o"), true), "hello");
  assert.equal(goesOn(steps("ddoddo"), true), "keys");
  assert.equal(goesOn(steps("ddlddo"), true), "people");
  assert.equal(goesOn(steps("dddddd"), true), "ready");
  // Someone they named has no invite yet: the page was closed halfway.
  assert.equal(goesOn(steps("dddddd"), true, true), "people");
  assert.deepEqual(missing(steps("dodo" + "dd")), ["models", "mail"]);
  assert.deepEqual(["company", "apps", "backups", "people", "move", "", "toString"].map(sceneOf), ["hello", "hello", "keys", "people", "move", undefined, undefined]);
});

test("what was understood is marked where it stands, whole words only", () => {
  const parts = understood("Wir planen Projekte, keine Projektehe", ["Projekte"]);
  assert.deepEqual(parts, [{ text: "Wir planen ", hit: false }, { text: "Projekte", hit: true }, { text: ", keine Projektehe", hit: false }]);
  assert.deepEqual(understood("", ["x"]), []);
  assert.equal(listed(["Files", "Tasks", "Wiki"]), "Files, Tasks and Wiki");
});

test("a company is called as people call it", () => {
  assert.deepEqual(["Mueller Bau GmbH & Co. KG", "Eigen", "Hansen Ltd.", "GmbH", "Agentur Kugel"].map(spoken), ["Mueller Bau", "Eigen", "Hansen", "GmbH", "Agentur Kugel"]);
});

test("an app says why it is there in the person's own words", () => {
  const app = (because: string, words: string[] = []) => ({ for: [{ capability: "tasks", title: "Tasks", because, words }] }) as unknown as PlanApp;
  assert.equal(because(app("said", ["Projekte", "Aufgaben"])), "You said “Projekte” and “Aufgaben”.");
  assert.equal(because(app("picked")), "You picked it.");
  assert.match(because(app("trade", ["Holzbau"])), /“Holzbau”/);
  assert.equal(because(app("basic")), "Nearly every company needs it.");
});

test("people come as they are pasted, each once and with a name of their own", () => {
  const users = [{ username: "anna", email: "anna@mueller-bau.de", name: "Anna Weber" }];
  const got = guests('"Jonas Keller" <jonas@mueller-bau.de>, Anna Weber <anna@mueller-bau.de>\nJonas Braun\njonas@mueller-bau.de\n\nlea@mueller-bau.de tom@mueller-bau.de', users);
  assert.deepEqual(got.map((g) => [g.username, g.here]), [["jonas", false], ["anna", true], ["jonas.braun", false], ["lea", false], ["tom", false]]);
  assert.equal(got[0]!.name, "Jonas Keller");
  // Named twice, with the address and without, somebody who is here is still one person.
  assert.deepEqual(guests("Anna Weber <anna@mueller-bau.de>\nAnna Weber", users).map((g) => [g.username, g.here]), [["anna", true]]);
});

test("the mock reads a sentence by the API's rule and plans the fewest apps", () => {
  assert.deepEqual(needs("Wir sind ein Holzbaubetrieb").some((n) => n.trade), true);
  const c = cell(Date.now(), "localhost");
  newCell(c, "1", "anna");
  const plan = planOf(c, { about: "We share files and plan projects" });
  assert.equal(plan.guess, false);
  assert.ok(plan.apps.length > 0 && plan.apps.every((a) => a.for.length > 0));
  // No job is done by two apps, and nothing said is lost.
  const jobs = plan.apps.flatMap((a) => a.for.map((n) => n.capability));
  assert.equal(new Set(jobs).size, jobs.length);
  assert.equal(planOf(c, { about: "hmm" }).guess, true);
  // Only jobs nobody on the shelf does: they are said, and there is still something to begin with.
  const none = planOf(c, { about: "We lose track of vacations" });
  assert.ok(none.gaps.length > 0 && none.apps.length > 0 && !none.guess && none.apps.every((a) => a.for.every((n) => n.because === "basic")));
});

test("asking some people in keeps whom else somebody named", () => {
  const users = [{ username: "tom", name: "Tom Berg", email: "tom@example.com" }];
  const text = "Jana Mueller <jana@example.com>, Lea Brandt";
  assert.equal(unasked(text, users, [{ name: "Tom Berg", email: "tom@example.com", username: "tom", here: true }]), "Jana Mueller <jana@example.com>\nLea Brandt");
  assert.equal(unasked(text, users, guests(text, users)), "");
});

test("someone whose invite failed stands at the door once", () => {
  const [jonas, lea] = guests("Jonas Keller <jonas@example.com>\nLea Brandt", []);
  // No account came of it, so the text still names Jonas.
  assert.deepEqual(atDoor([{ ...jonas!, name: "Jonas Keller" }], [jonas!, lea!]).map((g) => g.username), ["jonas", "lea"]);
});
