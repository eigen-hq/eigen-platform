// Unit checks of the picture of who gets in and what leaves (E-511), run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { audience, lookupWords, summary, wayIn, type BApp, type BHost, type Boundary } from "../src/lib/boundary.ts";
import { doorsOf, waysOf } from "../src/lib/walls.ts";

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

test("an app stands behind the most open door that leads to it", () => {
  const { doors, inside } = doorsOf(cell([payroll, books, wiki, forms, db]));
  assert.deepEqual(doors.map((d) => [d.id, d.open, d.shut, d.here.map((a) => a.name).join()]), [
    ["anyone", true, false, "forms"],
    ["devices", false, true, ""],
    ["guests", false, false, "books"],
    ["team", false, false, "payroll,wiki"],
  ]);
  // Its own door leads there too, so pointing at it lights both.
  assert.deepEqual(doors[3]!.apps.map((a) => a.name), ["payroll", "books", "wiki"]);
  assert.equal(doors[2]!.sub, "Carla Neumann");
  assert.deepEqual(inside.map((a) => a.name), ["db"]);
  assert.equal(doorsOf(cell([wiki])).doors[0]!.sub, "Closed");
});

test("the ways out go by how much goes through, and a place counts once", () => {
  const mailer = app({ name: "mailer", hosts: [host({ host: "smtp.example.org", lookups: 40 }), host({ host: "a.example.net", lookups: 9 })] });
  const ways = waysOf(cell([wiki, mailer], { exits: [{ kind: "mail", name: "Mail", host: "smtp.example.org", data: "" }, { kind: "support", name: "Lee", data: "" }] }));
  assert.deepEqual(ways.map((w) => [w.id, w.count, w.spots.length]), [["kept", 40, 1], ["internet", 10, 2]]);
  assert.deepEqual(ways[0]!.spots[0]!.by, ["mailer"]);
  assert.equal(ways[1]!.spots.find((s) => s.fresh)?.by[0], "wiki");
});

test("an app's way in and audience read in plain words", () => {
  assert.equal(wayIn(payroll, "network"), "Behind the cell's sign-in, only from your company's network and its devices");
  assert.equal(wayIn(forms, "internet"), "Open to anyone with the link, no sign-in, from anywhere on the internet");
  assert.equal(audience(cell([]), payroll), "finance (1 person)");
  assert.equal(audience(cell([]), wiki), "Everyone who works here (2)");
  assert.equal(audience(cell([]), books), "finance (1 person), and 1 from outside");
  assert.equal(audience(cell([]), app({ name: "mine", owner: "ada" })), "Ada only");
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
