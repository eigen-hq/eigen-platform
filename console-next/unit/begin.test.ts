import assert from "node:assert/strict";
import { test } from "node:test";
import { appsOf } from "../src/lib/begin.ts";

const at = (hostname: string, pathname = "/", search = "") => ({ hostname, pathname, search });

test("who has no role begins at their apps, and only at the front page", () => {
  assert.equal(appsOf(at("console.firma.de"), "none"), "https://start.firma.de/");
  assert.equal(appsOf(at("console.firma.de"), "admin"), undefined);
  assert.equal(appsOf(at("console.firma.de")), undefined, "nobody knows yet");
  assert.equal(appsOf(at("console.firma.de", "/", "?settings=you"), "none"), undefined, "back from a new password");
  assert.equal(appsOf(at("console.firma.de", "/apps"), "none"), undefined);
  assert.equal(appsOf(at("localhost"), "none"), undefined);
});
