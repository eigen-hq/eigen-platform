// Unit checks of Team and access (E-552), run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { appsOf, asking, chart, freeLogin, guestsOf, justInvited, letsIn, loudest, marks, newPeople, nextReader, otherCompany, reach, sameAs, staffOf, swayed, swayWords, uninvited, untilWords, withKind } from "../src/lib/team.ts";

const now = Date.parse("2026-12-14T12:00:00Z");
const user = (username: string, groups: string[], more = {}) => ({ username, name: username, groups, active: true, lastLogin: "2026-12-14T08:00:00Z", ...more }) as never;
const group = (name: string, kind: "department" | "team" | "group", parent?: string) => ({ name, kind, members: [], parent }) as never;
const app = (name: string, groups: string[], more = {}) => ({ name, groups, open: false, firstSignIn: { way: "cell", pending: false }, ...more }) as never;
const sec = { noSecondFactor: ["lea", "paul"], dormant: ["tom"], dormantAfterDays: 30 };

test("what stands out: removed and locked alone, else never in, no second factor, away", () => {
  assert.deepEqual(marks(user("x", [], { deleteAt: "2026-12-30T00:00:00Z", active: false }), sec, now).map((m) => m.kind), ["removed"]);
  assert.deepEqual(marks(user("lea", [], { active: false }), sec, now).map((m) => m.kind), ["locked"]);
  assert.deepEqual(marks(user("paul", []), sec, now).map((m) => m.kind), ["factor"]);
  assert.deepEqual(marks(user("paul", [], { lastLogin: undefined }), sec, now).map((m) => m.kind), ["new"], "who was never in cannot have one");
  assert.equal(marks(user("tom", [], { lastLogin: "2026-11-04T12:00:00Z" }), sec, now)[0]?.text, "has not signed in for 40 days");
  assert.deepEqual(marks(user("mira", []), sec, now), []);
  // Shut out while the mail server was away: the open mailbox is what one reads first.
  const open = marks(user("x", [], { active: false }), sec, now, ["x"]);
  assert.deepEqual(open.map((m) => m.kind), ["locked", "mail"]);
  assert.equal(loudest(open)?.short, "mail still open");
  // A script's account never signs in at the console: that is no news.
  assert.deepEqual(marks(user("ci", [], { lastLogin: undefined, machine: true }), sec, now), []);
});

test("a person not in yet: the invitation says why", () => {
  const inv = (state: string, more = {}) => ({ lastLogin: undefined, invite: { state, sentAt: "2026-12-10T09:00:00Z", ...more } });
  assert.equal(marks(user("a", [], inv("pending", { expires: "2026-12-17T09:00:00Z" })), sec, now)[0]?.short, "invited");
  assert.equal(marks(user("a", [], inv("expired", { expires: "2026-12-17T09:00:00Z" })), sec, now)[0]?.tone, "warn");
  // An account nobody told them of: one click invites them (E-1136).
  assert.equal(marks(user("a", [], { lastLogin: undefined }), sec, now)[0]?.short, "not invited yet");
  assert.deepEqual([{}, { lastLogin: "2026-12-14T08:00:00Z" }, { machine: true }, { active: false }, inv("pending")].map((more) => uninvited(user("a", [], { lastLogin: undefined, ...more }))), [true, false, false, false, false]);
});

test("someone invited a moment ago needs no reminder yet", () => {
  const inv = (sentAt: string, more = {}) => user("a", [], { lastLogin: undefined, invite: { state: "pending", sentAt }, ...more });
  assert.equal(justInvited(inv("2026-12-14T11:00:00Z"), now), true);
  assert.equal(justInvited(inv("2026-12-10T11:00:00Z"), now), false);
  assert.equal(justInvited(user("b", []), now), false);
});

test("what a group changes for a person: only what no other group gives them", () => {
  const groups = [group("sales", "department"), group("north", "team", "sales"), group("office", "group")] as never;
  const apps = [app("crm", ["sales"]), app("books", ["office", "sales"], { title: "Books" }), app("wiki", [])] as never;
  assert.deepEqual(swayed(user("a", ["office"]), "north", apps, groups).map((a) => a.name), ["crm"]);
  assert.deepEqual(swayed(user("a", ["office", "north"]), "office", apps, groups), []);
  assert.equal(swayWords(swayed(user("a", ["north"]), "north", apps, groups), false), " and no longer opens crm and Books");
  assert.equal(swayWords([], true), "");
});

test("a team reaches its department's apps; an app without groups or a sign-in reaches everyone", () => {
  const sales = group("sales", "department"), north = group("north", "team", "sales");
  assert.equal(reach(app("crm", ["sales"]), north), "parent");
  assert.equal(reach(app("crm", ["sales"]), sales), "direct");
  assert.equal(reach(app("wiki", []), north), "everyone");
  assert.equal(reach(app("pad", ["finance"], { open: true }), north), "everyone");
  assert.equal(reach(app("books", ["finance"]), north), false);
});

test("a person opens the company's apps of their groups; a personal app or one in setup is not theirs", () => {
  const groups = [group("sales", "department"), group("north", "team", "sales")];
  const apps = [app("crm", ["sales"]), app("wiki", []), app("books", ["finance"]), app("mine", [], { owner: "ana" }), app("new", [], { firstSignIn: { way: "cell", pending: true } })];
  assert.deepEqual(appsOf(user("ben", ["north"]), apps, groups).map((a) => a.name), ["crm", "wiki"]);
  assert.deepEqual(appsOf(user("ana", ["cell-admins"]), apps, groups).map((a) => a.name), ["wiki", "new"]);
});

test("the chart puts each person once, in their team, department or group; the rest apart", () => {
  const groups = [group("cell-admins", "group"), group("sales", "department"), group("north", "team", "sales"), group("choir", "group"), group("idle", "group")];
  const { columns, nowhere } = chart([user("ben", ["sales", "north"]), user("ana", ["sales"]), user("cy", ["choir"]), user("dan", ["cell-admins"])], groups);
  assert.deepEqual(columns.map((c) => c.group.name), ["sales", "choir"]);
  assert.deepEqual(columns[0]!.people.map((u) => u.username), ["ana"]);
  assert.deepEqual(columns[0]!.teams[0]!.people.map((u) => u.username), ["ben"]);
  assert.deepEqual(nowhere.map((u) => u.username), ["dan"]);
});

test("agents ask first for a kind when any of them does; a switch keeps their other kinds", () => {
  const agents = [{ name: "ops", askFirst: ["restart"] }, { name: "packer" }] as never[];
  assert.deepEqual(asking(agents, "restart"), { alone: false, ask: ["ops"] });
  assert.deepEqual(asking(agents, "update"), { alone: true, ask: [] });
  assert.deepEqual(withKind(["restart"], "update", true), ["restart", "update"]);
  assert.deepEqual(withKind(["restart", "update"], "restart", false), ["update"]);
});

test("a set date stands first, and one that did not go through asks for a hand", () => {
  const leave = (more = {}) => ({ leave: { at: "2026-12-31T17:00:00Z", mailbox: "stays", by: "anna", ...more } });
  const ahead = marks(user("lea", [], leave()), sec, now);
  assert.deepEqual(ahead.map((m) => [m.kind, m.tone]), [["leave", "idle"], ["factor", "warn"]]);
  assert.match(ahead[0]!.short, /^leaves Thu 31\sDec /);
  const failed = marks(user("lea", [], { ...leave({ failed: "The mailbox of Lea is not handed over: no answer." }), active: false, deleteAt: "2027-01-20T17:00:00Z" }), sec, now);
  assert.deepEqual(failed.map((m) => [m.kind, m.tone]), [["leave", "warn"], ["removed", "sleep"]]);
});

test("someone from outside is nobody of the company, and opens only what they were let in to", () => {
  const groups = [group("sales", "department")];
  const apps = [app("crm", ["sales"]), app("wiki", []), app("books", ["finance"]), app("form", [], { open: true }), app("new", [], { firstSignIn: { way: "cell", pending: true } })];
  const carla = (more = {}) => user("carla", ["cell-guests"], { guest: true, apps: ["books", "new"], ...more });
  assert.deepEqual(staffOf([carla(), user("ana", [])]).map((u) => u.username), ["ana"]);
  assert.deepEqual(guestsOf([carla(), user("ana", []), carla({ username: "gone", deleteAt: "2027-01-01T00:00:00Z" })]).map((u) => u.username), ["carla"]);
  assert.deepEqual(appsOf(carla(), apps, groups).map((a) => a.name), ["books"]);
  assert.deepEqual(appsOf(carla({ groups: ["cell-guests", "sales"] }), apps, groups).map((a) => a.name), ["crm", "books"]);
  assert.deepEqual(letsIn([...apps, app("mine", [], { owner: "ana", url: "https://mine" })].map((a) => ({ url: "https://x", ...(a as object) }) as never)).map((a) => a.name), ["crm", "wiki", "books"]);
});

test("the end of someone from outside stands beside them, and is news only in its last week", () => {
  const at = (iso: string) => user("carla", ["cell-guests"], { guest: true, leave: { at: iso, mailbox: "stays", by: "ana" } });
  assert.equal(untilWords(at("2027-01-31T12:00:00Z"), now), "until January 31");
  assert.equal(untilWords(at("2028-01-31T12:00:00Z"), now), "until January 31, 2028");
  assert.equal(untilWords(user("carla", [])), "no end set");
  assert.deepEqual(marks(at("2027-01-31T12:00:00Z"), undefined, now), []);
  assert.deepEqual(marks(at("2026-12-18T12:00:00Z"), undefined, now).map((m) => [m.text, m.short]), [["gets in until December 18", "ends December 18"]]);
});

test("a pasted list is one person per mail address, a single one is no list (E-1331)", () => {
  const read = (s: string) => newPeople(s).map((p) => [p.name, p.email]);
  assert.deepEqual(read("Ben Krause <ben@x.de>, mira@x.de; Tom Becker tom@x.de"), [["Ben Krause", "ben@x.de"], ["Mira", "mira@x.de"], ["Tom Becker", "tom@x.de"]]);
  assert.deepEqual(read("ben@x.de mira.schulz@x.de"), [["Ben", "ben@x.de"], ["Mira Schulz", "mira.schulz@x.de"]], "pasted lines arrive with spaces");
  assert.deepEqual(read("ben@x.de, Ben@x.de, mira@x.de").length, 2, "nobody twice");
  assert.deepEqual(read("Krause, Ben ben@x.de"), []);
  const taken = (x: string) => ["ben", "ben.krause"].includes(x);
  assert.deepEqual([freeLogin("tom", "Tom", taken), freeLogin("ben", "Ben Weber", taken), freeLogin("ben", "Ben Krause", taken), freeLogin("ben", "Ben", taken)], ["tom", "ben.weber", "ben2", "ben2"]);
});

test("an address of another company comes from outside, a private one tells nothing (E-1337)", () => {
  const staff = [user("anna", [], { email: "anna@mueller-bau.de" }), user("tom", [], { email: "tom@gmx.de" }), user("carla", [], { email: "carla@old-adviser.de", guest: true })];
  const of = (email: string, users = staff) => otherCompany(email, users as never, "cell.example");
  assert.equal(of("carla@neumann-steuer.de"), "neumann-steuer.de");
  for (const ours of ["lea@mueller-bau.de", "Lea@Mueller-Bau.de", "lea@berlin.mueller-bau.de", "lea@cell.example"]) assert.equal(of(ours), "", ours);
  for (const anyone of ["lea@gmail.com", "lea@web.de", "lea@mailbox.org", "lea@yahoo.co.uk"]) assert.equal(of(anyone), "", `${anyone}: a new colleague may have it too`);
  for (const half of ["", "carla", "carla@", "carla@neumann", "carla@neumann-steuer.", "lea@mueller-bau", "lea@cell.ex"]) assert.equal(of(half), "", `${half}: still typing`);
  assert.equal(of("ben@mueller-bau.de", [user("boss", [], { email: "boss@gmail.com" })]), "", "nobody knows the company's own domain yet");
  assert.equal(of("ben@old-adviser.de"), "old-adviser.de", "a guest's domain is not ours");
});

test("after an invite it says who opens the same (E-1331)", () => {
  const groups = [group("sales", "department")], apps = [app("crm", ["sales"]), app("wiki", [])];
  const lea = user("lea", ["sales"]), tom = user("tom", []), ben = user("ben", []);
  const as = (groups2: string[], users: never[]) => sameAs("ben", appsOf(user("ben", groups2), apps, groups), users, apps, groups);
  assert.deepEqual(as([], [lea, tom, ben]), { all: false, names: ["tom"] });
  assert.deepEqual(as(["sales"], [lea, tom, ben]), { all: false, names: ["lea"] });
  assert.deepEqual(as([], [tom, user("mira", []), ben]), { all: true, names: ["tom", "mira"] });
});

test("who reads somebody's mail on is said by a rule only where it is clear", () => {
  const groups = [group("sales", "team"), group("build", "team"), group("cell-admins", "group")];
  const tom = user("tom", ["sales", "cell-admins"]), lea = user("lea", ["sales"]), ben = user("ben", ["build", "cell-admins"]), eva = user("eva", ["sales"]);
  const who = (could: never[]) => nextReader(tom, could, groups)?.username;
  assert.equal(who([ben]), "ben", "the only one who can");
  assert.equal(who([ben, lea]), "lea", "a role is no group they work in");
  assert.equal(who([ben, lea, eva]), undefined, "two fit as well");
  assert.equal(who([]), undefined);
});
