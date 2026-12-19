// What the accessibility tests call new and what fixed (E-590).
import { deepEqual, equal } from "node:assert/strict";
import { test } from "node:test";
import { gather, judge, list, type Finding } from "../a11y/judge.ts";

const one = (page: string, rule: string, element: string): Finding => ({ page, rule, element, problem: "p", serious: "serious", example: "", fix: "" });

test("a place on the list is known, another one of the same problem is new", () => {
  const found = gather([one("Team", "button-name", "b"), one("Team", "button-name", "a"), one("Team", "button-name", "a")]);
  deepEqual(found.map((p) => p.elements), [["a", "b"]]);
  const known = [{ page: "Team", rule: "button-name", problem: "p", elements: ["a"] }];
  deepEqual(judge(found, known).fresh.map((p) => p.elements), [["b"]]);
  deepEqual(judge(found, known).gone, []);
  // The same on another page, or another problem in the same place, is not on the list.
  equal(judge(gather([one("Start", "button-name", "a"), one("Team", "label", "a")]), known).fresh.length, 2);
});

test("what is no longer found comes off the list", () => {
  const known = [{ page: "Team", rule: "button-name", problem: "p", elements: ["a", "b"] }];
  const found = gather([one("Team", "button-name", "a")]);
  deepEqual(judge(found, known).gone.map((k) => k.elements), [["b"]]);
  deepEqual(judge(found, list(found)), { fresh: [], gone: [] });
});
