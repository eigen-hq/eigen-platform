import assert from "node:assert/strict";
import { test } from "node:test";
import { count, level, middle, read, type Step } from "../problems/problem.ts";

const step = (did: string, what = ""): Step => ({ n: 0, did, what, why: "", url: "", picture: "", took: 0 });

test("every problem says whose it is, its target and what counts as solved", () => {
  const all = read();
  assert.ok(all.size >= 52);
  assert.deepEqual(all.get("P5"), { id: "P5", says: "„Jonas kommt nicht mehr rein.“", who: "anna", device: "desk", start: "feels", target: 3, solved: "Jonas, whose phone with the codes is gone, has a new link in his mail, and it leads him in." });
});

test("the level of a run", () => {
  const first = /Jonas/, way = 3;
  for (const [did, solved, itself, want] of [
    [[step("press", "Jonas"), step("press"), step("done")], true, false, 3],
    [[step("done")], true, true, 4],
    [[step("press", "Jonas"), step("giveup")], true, false, 0],
    [[step("press", "Jonas"), step("press"), step("done")], false, false, 0],
    // Two sentences of their own: easy, not prepared.
    [[step("press", "Jonas"), step("type"), step("type"), step("press"), step("done")], true, false, 2],
    [[step("press", "Jonas"), step("back"), step("press"), step("done")], true, false, 1],
    [[step("press", "Jonas"), step("unclear", "Authenticator"), step("done")], true, false, 1],
    [[step("press", "Jonas"), ...Array.from({ length: 5 }, () => step("press")), step("done")], true, false, 1],
    // Another first press than thought of, and it led there: right as well.
    [[step("press", "Frag mich"), step("done")], true, false, 3],
  ] as const) {
    const got = level(count([...did], first, solved), solved, itself, way);
    assert.equal(got.level, want, got.because);
  }
  // Reading is enough: one look further is fine, two are a detour.
  for (const [presses, want] of [[0, 3], [1, 3], [2, 1]] as const) assert.equal(level(count([...Array.from({ length: presses }, () => step("press", "Jonas")), step("done")], first, true), true, false, 0).level, want);
});

test("of several runs the middle one counts, of two the lower", () => {
  assert.equal(middle([3, 1, 2]), 2);
  assert.equal(middle([3, 1]), 1);
});
