// People's computers in words (E-623): what the page says first, and that
// what a computer could not tell is neither well nor a warning.
import assert from "node:assert/strict";
import { test } from "node:test";
import { head, here, inviteMail, joinOf, lenses, mailTo, noteOf, onHow, partsOf, signs, systemOf, type Device } from "../src/pages/team/devices.ts";

const at = "2026-12-22T00:00:00Z";
const pc = (x: Partial<Device> = {}): Device => ({ id: "1", person: "mira", state: "good", issues: [], joined: at, seen: at, name: "mira-pc", encrypted: true, updated: at, restart: false, size: 100e9, free: 60e9, apps: [], failed: [], ...x });
const bad = pc({ state: "attention", encrypted: false, issues: [{ key: "encryption", say: "The disk is not encrypted", do: "Install it again." }] });

test("the page says first what is to do", () => {
  assert.deepEqual(head([], false), { title: "Is every computer safe?", dot: "" });
  assert.deepEqual(head([pc(), pc()], false), { title: "Every computer is fine.", dot: "" });
  assert.deepEqual(head([pc(), bad], false), { title: "One computer needs a hand.", dot: "warn" });
  assert.deepEqual(head([bad, bad, pc({ state: "quiet" })], false), { title: "Two computers need a hand.", dot: "warn" });
  assert.deepEqual(head([bad, pc({ state: "closed" })], false), { title: "Two computers need a hand.", dot: "warn" });
  assert.deepEqual(head([pc(), pc({ state: "lost" })], false), { title: "One computer is reported lost.", dot: "" });
  assert.deepEqual(head([bad, pc({ state: "lost" })], false), { title: "One computer is reported lost.", dot: "warn" });
  assert.deepEqual(head([bad], true), { title: "Your computer needs a hand.", dot: "warn" });
});

test("a sign is green or orange only when the computer said so", () => {
  assert.deepEqual(signs(pc()).map((s) => s.tone), ["ok", "ok", "ok"]);
  assert.deepEqual(signs(bad).map((s) => s.tone), ["warn", "ok", "ok"]);
  assert.deepEqual(signs(pc({ encrypted: undefined, updated: undefined, free: undefined, size: undefined })).map((s) => s.tone), ["open", "open", "open"]);
});

test("a question counts who can say yes, and leaves out computers without a word yet", () => {
  assert.deepEqual(lenses([pc(), bad, pc({ encrypted: undefined }), pc({ state: "waiting" })])[0], { key: "encryption", label: "Encrypted", ok: 1, warn: 1, of: 3 });
});

test("the picture of a computer shows what it told, and only that", () => {
  assert.deepEqual(partsOf(pc(), () => "today").map((p) => p.say), ["It did not say its model", "Heard from today", "Encrypted: nobody reads it without the password", "Up to date, last today", "56 GB of 93 GB free"]);
  assert.equal(partsOf(pc({ size: undefined }), () => "today")[4]!.full, undefined);
});

test("an invite to several people hides their addresses from each other", () => {
  const link = "https://console.example.com/devices";
  assert.match(inviteMail(["a@example.com"], link), /^mailto:a@example\.com\?subject=/);
  assert.match(inviteMail(["a@example.com", "b@example.com"], link), /^mailto:\?bcc=a@example\.com%2Cb@example\.com&subject=/);
});

test("the mail to its person says what to do", () => {
  const m = decodeURIComponent(mailTo(bad, "mira@example.com", "Mira"));
  assert.match(m, /^mailto:mira@example\.com\?subject=/);
  assert.match(m, /Install it again\./);
});

test("a system is named without its code name", () => assert.equal(systemOf(pc({ os: "Ubuntu", version: "24.04.3 LTS (Noble Numbat)" })), "Ubuntu 24.04.3 LTS"));

test("a computer that joins again counts as one more join", () => {
  assert.equal(joinOf(pc()), joinOf(pc({ state: "quiet" })));
  assert.notEqual(joinOf(pc()), joinOf(pc({ joined: "2026-12-22T01:00:00Z" })));
});

test("a lost or closed computer says how far it is", () => {
  const say = (x: Partial<Device>) => noteOf(pc(x), () => "today");
  assert.equal(say({ state: "lost" }), "Lost, locks once it is on");
  assert.equal(say({ state: "lost", locked: true }), "Lost, and locked");
  assert.equal(say({ state: "lost", locked: true, erasing: true }), "Lost, erases itself once it is on");
  assert.equal(say({ state: "closed" }), "Company apps are closed");
  assert.equal(say({ ...bad, closes: "2027-01-05T12:00:00Z" }), "Company apps close on 5 January");
});

test("a computer whose person left has to come back, and is nobody's to look after", () => {
  const say = (x: Partial<Device>) => noteOf(pc({ state: "left", left: at, ...x }), () => "today");
  assert.equal(say({}), "Has to come back, locks once it is on");
  assert.equal(say({ locked: true }), "Locked, has to come back");
  assert.equal(say({ back: true, locked: true }), "Back, unlocks once it is on");
  assert.deepEqual(head([pc(), pc({ state: "left" })], false), { title: "One computer has to come back.", dot: "" });
  assert.deepEqual(head([pc(), pc({ state: "left", back: true })], false), { title: "Every computer is fine.", dot: "" });
  assert.equal(lenses([pc(), pc({ state: "left" })])[0]!.of, 1);
});

test("an app counts only the computers that should have it", () => {
  const has = (state: "there" | "coming" | "failed") => pc({ apps: [{ id: "a", name: "A", state }] });
  assert.deepEqual(onHow("a", [has("there"), has("coming"), has("failed"), pc()]), { there: 1, of: 3, failed: 1 });
});

test("the file fits the computer, and one that cannot join is told apart", () => {
  assert.deepEqual(here("Mozilla/5.0 (X11; Ubuntu; Linux x86_64; rv:146.0) Gecko/20100101 Firefox/146.0"), { kind: "deb", arch: "amd64" });
  assert.deepEqual(here("Mozilla/5.0 (X11; Fedora; Linux aarch64; rv:146.0) Gecko/20100101 Firefox/146.0"), { kind: "rpm", arch: "arm64" });
  assert.equal(here("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36").other, "a Windows computer");
  assert.equal(here("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)").other, "a Mac");
  assert.equal(here("Mozilla/5.0 (Linux; Android 16; Pixel 9)").other, "a phone");
});
