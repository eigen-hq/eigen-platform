// Unit checks of what waits for a person, said in one line (E-680).
import { test } from "node:test";
import assert from "node:assert/strict";
import { waitLine, type Item } from "../src/lib/waits.ts";

const item = (kind: Item["kind"], title: string, by = "lea"): Item => ({ id: `${kind}:1`, kind, title, by: { kind: "person", name: by }, at: "2026-12-25T08:00:00Z", actions: [] });
const first = (u: string) => ({ lea: "Lea" })[u] ?? u;

test("what waits is one calm line, with who asks by their name", () => {
  assert.equal(waitLine([], first), undefined);
  assert.deepEqual(waitLine([item("request", "Kaneo")], first), { says: "Lea asks for Kaneo.", yes: "Look at it" });
  assert.equal(waitLine([item("request", "Access to Paperless-ngx")], first)?.says, "Lea asks for access to Paperless-ngx.");
  assert.equal(waitLine([item("question", "Which calendar do you mean?")], first)?.says, "An agent asks you: Which calendar do you mean?");
  assert.deepEqual(waitLine([item("alert", "A program in Notes behaves oddly"), item("request", "Kaneo")], first), { says: "2 things wait for you. A warning: A program in Notes behaves oddly.", yes: "Look at them" });
});
