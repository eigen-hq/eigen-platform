import assert from "node:assert/strict";
import test from "node:test";
import { named, roomless, takes, waiting, waitsForRoom, why, type Fit, type RoomCheck } from "../src/lib/fits.ts";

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

test("an install that waits for room is known by its change", () => {
  assert.equal(waitsForRoom({ action: "install", waitsFor: "no-room" }), true);
  assert.equal(waitsForRoom({ action: "install" }), false);
});
