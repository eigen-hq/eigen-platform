import assert from "node:assert/strict";
import { test } from "node:test";
import { fewerDigits, lighter } from "../paths.ts";

test("a path keeps its shape in fewer digits", () => {
  assert.equal(fewerDigits("M1.2345 2 3 4L5,6"), "m1.23 2 1.77 2 2 2");
  // Two steps of a third each end where the original ends, not a rounding beside it.
  assert.equal(fewerDigits("m0 0h.3333h.3333v1.006H1z"), "m0 0h.33 .34v1.01h.33z");
  // After z the pen is back where it began.
  assert.equal(fewerDigits("M1 1L2 2zm1 0l1 1"), "m1 1 1 1zm1 0 1 1");
  // An arc's flags without a space.
  assert.equal(fewerDigits("M0 0a.253.253 0 0 1-.324-.15"), "m0 0a.253 .253 0 0 1-.324-.15");
  assert.equal(fewerDigits("M0 0a.253.253 0 01.324-.15"), "m0 0a.253 .253 0 0 1 .324-.15");
  // A circle drawn in one arc stays where it is.
  assert.equal(fewerDigits("M0 0a4 4 0 1 1 .0123.0004"), "m0 0a4 4 0 1 1 .0123 .0004");
  assert.equal(fewerDigits("M1 1C2 2 3 3 4 4S6 6 7 7"), "m1 1c1 1 2 2 3 3s2 2 3 3");
});

test("of a drawing its path is kept, and what is no path is said", () => {
  assert.equal(lighter('<svg id="a"><title>A</title><path d="M0 0.123 1 1"/></svg>'), ' d="m0 .12 1 .88"');
  assert.throws(() => fewerDigits("M0 0 R1"), /no command R/);
});
