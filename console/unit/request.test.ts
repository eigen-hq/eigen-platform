// The admin's words for what staff ask for (E-496).
import assert from "node:assert/strict";
import { test } from "node:test";
import { facts, from, logoOf, names, open, pick, project, question, sourceOf, standing, wants, yes, type Request } from "../src/lib/request.ts";

const person = (username: string, more = {}) => ({ request: `request-${username}`, username, for: "me", state: "sent", at: "2026-12-11T09:00:00Z", messages: [], ...more });
const request = (more = {}) =>
  ({ id: "request-ana", kind: "app", title: "Trello", state: "sent", waits: true, preparing: false, people: [person("ana")], same: [], choices: [], createdAt: "", changedAt: "", ...more }) as unknown as Request;
const plan = (way: string, more = {}) => ({ way, title: "Vikunja", gets: [], concerns: [], access: [], ...more }) as unknown as Request["plan"];

test("who asks and the one question", () => {
  const two = request({ people: [person("ana"), person("ben")] });
  assert.equal(names(two), "ana and ben");
  assert.equal(names(request({ people: [person("ana"), person("ben"), person("cai"), person("ana")] })), "ana and 2 others");
  assert.equal(wants(two), "ask for an app");
  assert.equal(wants(request({ kind: "access" })), "asks to get in");
  assert.equal(question(request({ plan: plan("access") })), "Open Vikunja to ana?");
  assert.equal(question(request({ plan: plan("catalog") })), "Install Vikunja?");
  assert.equal(question(request()), "What could do this: Trello?");
  assert.equal(yes(plan("share")), "Share it");
});

test("where it stands", () => {
  assert.equal(standing(request({ preparing: true })).label, "Ops looks into it");
  assert.equal(standing(request({ state: "question", people: [person("ana"), person("ben", { state: "question" })] })).label, "Waits for ben");
  assert.equal(standing(request({ state: "setup" })).label, "Being set up");
  assert.ok(open(request({ state: "question" })) && !open(request({ state: "ready" })));
});

test("the logo of what they ask for", () => {
  // The title says what people call it, which finds no logo.
  const asked = { title: "Projects (Kaneo)", catalog: "kaneo" };
  assert.equal(logoOf(request({ ...asked, plan: plan("access", { app: "kaneo-2" }) })), "kaneo-2");
  assert.equal(logoOf(request({ ...asked, state: "declined" })), "kaneo");
  assert.equal(logoOf(request({ product: "https://github.com/n8n-io/n8n" })), "n8n");
  assert.equal(logoOf(request()), "Trello");
});

test("everyone goes alone", () => {
  assert.deepEqual(pick(["people"], "group:sales"), ["people", "group:sales"]);
  assert.deepEqual(pick(["people", "group:sales"], "everyone"), ["everyone"]);
  assert.deepEqual(pick(["everyone"], "people"), ["people"]);
  assert.deepEqual(pick(["people"], "people"), []);
});

test("a pasted source", () => {
  assert.deepEqual(sourceOf(" https://github.com/acme/widgets "), { kind: "git", url: "https://github.com/acme/widgets" });
  assert.deepEqual(sourceOf("ghcr.io/acme/widgets:1.2"), { kind: "image", url: "ghcr.io/acme/widgets:1.2" });
  assert.equal(sourceOf("something like Trello"), undefined);
  assert.equal(project("https://github.com/n8n-io/n8n/"), "n8n");
});

test("what comes from outside says so beside its yes", () => {
  const gets = [{ id: "mail", says: "Sends mail", wide: true }, { id: "source/https://git.example/x/widgets@v2", says: "Is built from git.example/x/widgets, version v2", wide: true }];
  assert.equal(from(plan("source", { gets })), "Is built from git.example/x/widgets, version v2");
  assert.equal(from(plan("source", { gets: [{ id: "image/ghcr.io/x/widgets", says: "Runs ghcr.io/x/widgets", wide: true }] })), "Runs ghcr.io/x/widgets");
  assert.equal(from(plan("catalog", { gets })), undefined);
});

test("what an admin weighs first", () => {
  const r = request({ same: [{ app: "board", title: "Board", open: false }] });
  const said = facts(r, plan("catalog", { gets: [{ id: "mail", says: "Sends mail", wide: true }, { id: "login", says: "Signs in", wide: false }], room: { fits: false, says: "" } }));
  assert.deepEqual(said.map((f) => f.text), ["Board does this already", "Sends mail", "There is no room"]);
  assert.deepEqual(said.map((f) => !!f.warn), [true, false, true]);
  assert.deepEqual(facts(request(), plan("source")).map((f) => f.text), ["The platform has not read it yet"]);
});
