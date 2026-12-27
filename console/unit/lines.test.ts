import assert from "node:assert/strict";
import { test } from "node:test";
import { english } from "../stories/lines.ts";

test("an app's English sentence is its own, also where it begins with words of ours", () => {
  // The console says "Name and address" too, and HR this:
  const hers = "Name and address stand in every contract, and the state decides on the public holidays.";
  assert.equal(english(hers, [hers]), false);
  assert.equal(english(hers, []), true); // nobody sent it, so it is the page's
  // Ours in English is found although the API sent it, alone or beside others.
  assert.equal(english("Name and address", ["Name and address"]), true);
  assert.equal(english("Anna: Name and address.", ["Anna: Name and address."]), true);
});
