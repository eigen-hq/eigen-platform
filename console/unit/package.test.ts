// The form's names are the API's: Task.spec.app (api/v1alpha1/task_types.go).
import { test } from "node:test";
import assert from "node:assert/strict";
import { NAME } from "../src/lib/package.ts";

test("a name of an app as the API accepts it", () => {
  for (const ok of ["wiki", "a", "wiki-2", "a".repeat(40)]) assert.match(ok, NAME);
  for (const bad of ["1wiki", "Wiki", "wiki-", "-wiki", "wi_ki", "a".repeat(41)]) assert.doesNotMatch(bad, NAME);
});
