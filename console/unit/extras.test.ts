import assert from "node:assert/strict";
import { test } from "node:test";
import { extraSaid, extrasHead, squeezes, turning, voiceAway, waits, type Extra } from "../src/lib/extras.ts";

const GiB = 1024 ** 3;
const voice = (x: Partial<Extra>): Extra => ({ name: "voice-input", mode: "auto", phase: "on", apps: [], need: GiB, ...x });

test("an extra says whether it waits, and whether it could start anyway (E-700)", () => {
  const tight = voice({ phase: "noRoom", free: 1.1 * GiB }), full = voice({ phase: "noRoom", free: 0.3 * GiB });
  assert.ok(waits(tight) && squeezes(tight) && waits(full) && !squeezes(full));
  assert.match(extraSaid(full), /needs 1 GB, and the most free on one machine is 307 MB/);
  assert.match(extraSaid(voice({ phase: "noRoom", need: 1.2 * GiB, free: 1.18 * GiB })), /needs 1\.2 GB, and the most free on one machine is 1\.1 GB/, "what is free is never rounded up");
  assert.match(extraSaid(voice({ mode: "off", phase: "off" })), /^Writes down/, "nobody chose it yet: what it would do");
  assert.match(extraSaid(voice({ mode: "off", phase: "off", chosen: true })), /^Switched off/);
  assert.equal(extrasHead([tight, { ...full, name: "read-aloud" }]), "Voice input and read aloud wait for more memory");
  // Turned on anyway where no machine has the bytes: it still waits.
  const forced = voice({ mode: "on", phase: "starting", machine: "m1", free: 0.3 * GiB });
  assert.ok(!waits(voice({ mode: "on", phase: "starting" })), "it has its machine and loads");
  assert.ok(waits(forced) && !turning(forced));
  assert.ok(turning(voice({ mode: "off" })) && !turning(voice({ mode: "off", phase: "off" })));
});

test("the microphone says why before anyone speaks (E-700)", () => {
  assert.equal(voiceAway([voice({})]), "");
  assert.equal(voiceAway([]), "");
  assert.match(voiceAway([voice({ phase: "noRoom" })]), /waits for memory/);
  assert.match(voiceAway([voice({ mode: "off" })]), /switched off\. An admin can switch it on under Machines/);
  assert.doesNotMatch(voiceAway([voice({ mode: "off" })], true), /admin/, "an admin switches it on right there");
  assert.match(voiceAway([voice({ mode: "auto", phase: "off" })]), /starting/, "just switched on");
  assert.match(voiceAway([voice({ phase: "starting" })]), /starting/);
});
