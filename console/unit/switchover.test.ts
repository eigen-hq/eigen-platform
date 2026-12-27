// A company's move in words (E-960): what waits for a person, how far one
// is, and the entries at the company's domain as its provider asks for them.
import assert from "node:assert/strict";
import { test } from "node:test";
import { brings, byState, entryName, entryNote, kindsOf, movable, moveOffer, progress, reached, type Move, type Person } from "../src/lib/switchover.ts";
import { waits } from "../src/pages/start.ts";

const totals = { people: 11, shared: 3, teams: 2, mails: 1200, mailBytes: 5 * 2 ** 30, fileBytes: 8 * 2 ** 30, mailsHere: 300, filesHere: 40, bytesHere: 0, events: 0, contacts: 0 };
const move = (over: Partial<Move> = {}) => ({ provider: "microsoft", title: "Microsoft 365", folder: "OneDrive", stage: "copy", says: "25 % is here", what: "Everyone goes on working.", by: "anna", started: "2026-12-22T08:00:00Z", percent: 25, totals, app: { name: "nextcloud", title: "Nextcloud" }, people: [], teams: [], stays: [], records: [], proven: false, left: false, ...over }) as Move;
const person = (over: Partial<Person> = {}) => ({ address: "jana@example.com", name: "Jana", kind: "person", take: true, mails: 0, mailBytes: 0, fileBytes: 0, state: "waiting", ...over }) as Person;

test("a page proposes the move only where one can begin", () => {
  assert.equal(moveOffer(undefined), undefined);
  assert.equal(moveOffer({ mail: true, page: "", move: null }), undefined);
  assert.equal(moveOffer({ mail: true, page: "", move: move(), found: "google" }), undefined);
  assert.equal(moveOffer({ mail: true, page: "", move: null, found: "google" })?.say, "I can bring your company here from Google Workspace.");
  assert.deepEqual([movable("Microsoft 365"), movable("Google"), movable("IONOS"), movable()], [true, true, false, false]);
});

test("Start names the move only while it waits for a person", () => {
  const on = (m: Move, admin = true) => waits({ apps: [], changes: [], switchover: { mail: true, page: "", move: m } }, admin).map((w) => w.question);
  assert.deepEqual(on(move()), []);
  const ready = move({ here: "2026-12-23T08:00:00Z", says: "Everything is here", next: { text: "Switch.", operation: "switchOver" } });
  assert.deepEqual(on(ready), ["Everything is here"]);
  assert.deepEqual(on(ready, false), []);
  assert.deepEqual(on({ ...ready, stage: "done" }), []);
  assert.deepEqual([reached(move()), reached(ready), reached(move({ stage: "done" }))], [2, 3, 4]);
});

test("what comes along says what stays, and why it waits", () => {
  const notes = (m: Move, mail = true) => kindsOf(m, mail).map((k) => `${k.title}: ${k.note}`);
  assert.deepEqual(notes(move({ stage: "choose" })), ["11 people: and 3 shared addresses", "1,200 mails: 5 GB", "Calendars, contacts: everyone's", "8 GB of files: from OneDrive and SharePoint"]);
  assert.deepEqual(notes(move({ stage: "choose", app: undefined }), false).slice(1), ["Mail: stays where it is", "Calendars, contacts: everyone's", "8 GB of files: wait for an app"]);
  assert.equal(notes(move())[1], "1,200 mails: 300 here");
  // Not one file came: the picture names what they wait for, and the way does not stand at the switch.
  assert.equal(notes(move({ waitsFor: "Nextcloud", totals: { ...totals, filesHere: 0 } }))[3], "8 GB of files: wait for Nextcloud");
  assert.equal(reached(move({ here: "2026-12-23T08:00:00Z", missing: true })), 2);
  // No app took them (E-1457): to the end the picture says where they are.
  const there = { app: undefined, filesThere: true, totals: { ...totals, filesHere: 0 } };
  assert.equal(notes(move({ stage: "trail", ...there }))[3], "8 GB of files: wait for an app");
  assert.equal(notes(move({ stage: "done", ...there }))[3], "8 GB of files: still at Microsoft 365");
  assert.equal(kindsOf(move({ stage: "done", ...there }), true)[3]?.state, "waits");
});

test("each one's line says how far they are", () => {
  const mail = { state: "running", read: 900, here: 700, round: 1 } as Person["mail"];
  assert.equal(progress(person()), "Waits its turn");
  assert.equal(progress(person({ state: "copying", mails: 1000, mail })), "700 of 1,000 mails");
  // More came meanwhile than were counted: never "700 of 650".
  assert.equal(progress(person({ state: "copying", mails: 650, mail })), "700 of 700 mails");
  assert.equal(progress(person({ state: "here", mails: 1, mail: { ...mail!, here: 1 } })), "1 mail");
  assert.equal(progress(person({ state: "trouble", says: "Something does not come over yet." })), "Something does not come over yet.");
  assert.equal(brings(person({ kind: "group", members: ["a", "b"] })), "mailing list, 2 members");
  assert.deepEqual(byState([person({ state: "here" }), person({ state: "trouble" }), person()]).map((p) => p.state), ["trouble", "waiting", "here"]);
});

test("an entry reads as the domain's provider asks for it", () => {
  assert.deepEqual(["example.com", "_dmarc.example.com.", "x._domainkey.example.com"].map((n) => entryName(n, "example.com")), ["@", "_dmarc", "x._domainkey"]);
  const e = (type: string, name: string, value: string) => entryNote({ type, name, value, set: false, when: "day" }, "Microsoft 365");
  assert.match(e("MX", "example.com", "mail.example.org"), /Microsoft 365 away in the same step/);
  assert.match(e("TXT", "example.com", "v=spf1 mx -all"), /Change that one/);
  assert.match(e("TXT", "_dmarc.example.com", "v=DMARC1; p=none"), /Leave it as it is/);
  assert.equal(e("TXT", "x._domainkey.example.com", "v=DKIM1"), "");
});
