import assert from "node:assert/strict";
import test from "node:test";
import { machineFor, making, named, nowhere, onFirst, roomless, takes, waiting, waitsForRoom, why, type Fit, type RoomCheck } from "../src/lib/fits.ts";

const GB = 2 ** 30;
const app = (title: string, memory: number, more: Partial<Fit> = {}): Fit => ({ name: title.toLowerCase(), title, kind: "app", memory: memory * GB, fits: "yes", ...more });
const room = (wishes: Fit[], free = 2, disk?: number): RoomCheck => ({ size: { memory: 8 * GB }, free: { memory: free * GB, ...(disk === undefined ? {} : { disk: disk * GB }) }, wishes, ways: [] });

test("what has no room is said once, with the numbers that decide", () => {
  const scan: Fit = { ...app("Malware scan", 1.5, { fits: "no", code: "memory" }), kind: "service" };
  const files = app("Files", 0.5, { fits: "no", code: "memory", why: "It needs 512 MB of memory, and only 200 MB are free." });
  const r = room([app("Office", 1.5), files, scan]);
  assert.deepEqual(waiting(r).map((w) => w.title), ["Files", "Malware scan"]);
  assert.equal(takes(r), 1.5 * GB);
  assert.equal(named([files, scan]), "Files and malware scan");
  assert.equal(roomless(waiting(r)), "Files and malware scan have no room yet.");
  assert.equal(why(r), "Together they need 2 GB of memory, and beside the rest only 512 MB are left.");
  // One alone has the rule's own sentence.
  assert.equal(why(room([files])), files.why);
  assert.equal(why(room([app("A", 3, { fits: "no", code: "memory" }), app("B", 3, { fits: "no", code: "one-machine" })])), "Together they need 6 GB of memory, and only 2 GB are free.");
});

test("disk and a machine that may run it are their own reasons", () => {
  const no = (title: string) => app(title, 1, { fits: "no", code: "disk", disk: 40 * GB });
  assert.equal(why(room([no("A"), no("B")], 8, 30)), "Together they need 80 GB of disk, and only 30 GB are free.");
  assert.equal(why(room([no("A"), no("B")], 8)), "Together they need 80 GB of disk, and that is more than is left.");
  assert.equal(roomless([app("Files", 1, { code: "placement" })]), "Files has no machine to run on yet.");
});

test("enough in all, and still no room, says which of the two it is", () => {
  const scan: Fit = { ...app("Malware scan", 0.5, { fits: "no", code: "spare" }), kind: "service" }, voice: Fit = { ...scan, title: "Voice input" };
  assert.match(why(room([scan, voice])), /^With them less than a fifth/);
  const big = app("A", 0.5, { fits: "no", code: "one-machine" });
  assert.match(why(room([big, big])), /none of them has enough in one piece/);
});

test("where only the first machine counts, freeing memory is the way", () => {
  const mail: Fit = { name: "mail", title: "Mail server", kind: "service", memory: 0.25 * GB, fits: "no", code: "first-machine" };
  const shop = app("Shop", 0.5, { fits: "no", code: "first-machine" });
  assert.equal(roomless([mail]), "The mail server has no room yet.");
  assert.equal(named([shop, mail]), "Shop and the mail server");
  assert.equal(roomless([{ name: "survey", kind: "step", code: "first-machine" }]), "The first machine is full right now.");
  assert.equal(onFirst(mail), true);
  assert.match(why(room([shop, { ...shop, title: "Notes" }])), /^They send mail .* has no room for it\.$/);
  assert.deepEqual(making({ kind: "pause", text: "Pause Wiki while nobody needs it. Its data stays, and it frees 512 MB", operation: "updateApp", target: "wiki", memory: GB / 2 }), { does: "Pause Wiki", then: "Its data stays, and it frees 512 MB." });
  assert.deepEqual(making({ kind: "switchOff", text: "Switch off voice input", operation: "setExtra", target: "voice-input", memory: GB }), { does: "Switch off voice input", then: "It frees 1 GB." });
});

test("the machine that helps is said in what one has to know", () => {
  assert.equal(machineFor({ kind: "book", text: "", operation: "bookMachine", price: 59, currency: "EUR" }), "From about €59.00 a month. You see what you get and what it costs before you pay.");
  assert.match(machineFor({ kind: "connect", text: "", operation: "createJoin", memory: 3 * GB, disk: 40 * GB }), /at least 3 GB of memory and 40 GB of disk will do/);
  assert.equal(nowhere(app("A", 1, { code: "placement" })), true);
  assert.equal(nowhere(undefined), false);
});

test("an install that waits for room is known by its change", () => {
  assert.equal(waitsForRoom({ action: "install", waitsFor: "no-room" }), true);
  assert.equal(waitsForRoom({ action: "install" }), false);
});
