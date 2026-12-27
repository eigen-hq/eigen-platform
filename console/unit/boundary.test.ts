// Unit checks of the picture of who gets in and what leaves (E-511), run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { audience, lookupWords, picture, signedInWords, summary, wayIn, type BApp, type BHost, type Boundary } from "../src/lib/boundary.ts";

const app = (a: Partial<BApp> & Pick<BApp, "name">): BApp => ({
  title: a.name, wayIn: "proxy", groups: [], mayOpen: [], ports: [], names: [], internet: false, outbound: [],
  hosts: [], models: [], jobs: [], expected: [], waiting: 0, appTools: [], usedBy: [], ...a,
});
const host = (h: Partial<BHost> & Pick<BHost, "host">): BHost => ({
  lookups: 1, refused: 0, days: [0, 0, 0, 0, 0, 0, 1], first: "", last: "", new: false, expected: false, ...h,
});
const cell = (apps: BApp[], over: Partial<Boundary> = {}): Boundary => ({
  at: "", reach: "internet", people: [{ username: "ada", name: "Ada" }, { username: "ben" }], apps,
  models: { providers: [], targets: [] }, platform: [], exits: [], lookups: { from: "" }, problems: [], ...over,
});

const payroll = app({ name: "payroll", title: "Payroll", groups: ["finance"], mayOpen: ["ada"], signedIn: ["ada"] });
const books = app({ name: "books", groups: ["finance"], mayOpen: ["ada"], guests: [{ username: "carla", name: "Carla Neumann" }] });
const wiki = app({ name: "wiki", mayOpen: ["ada", "ben"], internet: true, hosts: [host({ host: "tracker.example.net", new: true })] });
const forms = app({ name: "forms", wayIn: "none" });
const db = app({ name: "db", kind: "block" });

test("each way in draws its own line into the cell, an open app's in warning", () => {
  const { items, lines } = picture(cell([payroll, wiki, forms, db]));
  const into = (id: string) => lines.filter((l) => l.to === id).map((l) => l.from + (l.warn ? "!" : ""));
  assert.deepEqual(into("app:payroll"), ["in:group:finance"]);
  assert.deepEqual(into("app:wiki"), ["in:everyone"]);
  assert.deepEqual(into("app:forms"), ["in:anyone!"]);
  assert.deepEqual(into("app:db"), []);
  assert.equal(items.find((i) => i.id === "in:anyone")?.tone, "warn");
  // A new place on the internet wants a look.
  assert.deepEqual(into("out:internet"), ["app:wiki!"]);
  assert.match(items.find((i) => i.id === "out:internet")?.sub ?? "", /1 place in 7 days, 1 new/);
});

test("who comes in from outside is a way in of their own, to their apps alone", () => {
  const { items, lines } = picture(cell([books, wiki]));
  assert.equal(items.find((i) => i.id === "in:guests")?.sub, "Carla Neumann");
  assert.deepEqual(lines.filter((l) => l.from === "in:guests").map((l) => l.to), ["app:books"]);
  assert.equal(picture(cell([wiki])).items.some((i) => i.id === "in:guests"), false);
});

test("an app's way in and audience read in plain words", () => {
  assert.equal(wayIn(payroll, "network"), "Behind the cell's sign-in, only from your company's network and its devices");
  assert.equal(wayIn(forms, "internet"), "Open to anyone with the link, no sign-in, from anywhere on the internet");
  assert.equal(audience(cell([]), payroll), "finance (1 person)");
  assert.equal(audience(cell([]), wiki), "Everyone who works here (2)");
  assert.equal(audience(cell([]), books), "finance (1 person), and 1 from outside");
  assert.equal(audience(cell([]), app({ name: "mine", owner: "ada" })), "Ada only");
  assert.equal(signedInWords(payroll), "1 of 1 signed in within 30 days");
  assert.match(signedInWords(forms), /cannot count/);
  assert.equal(lookupWords(host({ host: "x", lookups: 1200, refused: 1, days: [1, 0, 0, 0, 0, 2, 3] })), "looked up 1,200 times, refused 1 time on 3 days of 7");
});

test("the head answers the three questions", () => {
  const anthropic = { name: "anthropic", kind: "anthropic" as const, country: "US", inside: false, models: ["claude-x"], input: 1, output: 1, cost: 0, unpriced: [],
    users: [{ kind: "app" as const, name: "wiki", data: "", models: [], input: 1, output: 1, cost: 0 }] };
  assert.deepEqual(summary(cell([payroll, wiki, forms, db], { models: { providers: [anthropic], targets: [] } })), [
    "2 people reach 3 apps; 1 is open to anyone with the link.",
    "This month 1 app and the agents sent data to 1 AI provider.",
    "1 app looked up 1 place on the internet in 7 days, 1 of them new.",
  ]);
  assert.deepEqual(summary(cell([])).slice(1), ["Nothing went to an outside AI provider this month.", "Where apps go is recorded from now on."]);
});
