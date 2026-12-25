// What a person finishes for an AI (E-710): its words, its facts, and what
// starts hidden.
import assert from "node:assert/strict";
import { test } from "node:test";
import { FILES, factsOf, hidden, jobOf, labelOf, long } from "../src/lib/finish.ts";

test("a handoff reads as a person says it", () => {
  assert.equal(jobOf({ operation: "setMail", says: "Sets the SMTP server", enter: ["password"] }).button, "Connect it");
  assert.deepEqual(jobOf({ operation: "newOne", says: "Does something new", enter: [] }), { title: "Does something new", button: "Go ahead" });
  assert.equal(jobOf({ operation: "moveOutName", says: "x", enter: [] }).button, `Download ${FILES.moveOutName}`);
  assert.equal(labelOf("values.SMTP_PASSWORD"), "SMTP password");
  assert.equal(labelOf("secretKey"), "Secret key");
  assert.equal(labelOf("timeZone"), "Time zone");
  assert.ok(long("privateKey") && !long("password"));
  assert.deepEqual(factsOf({ host: "smtp.example", port: 465, none: null, empty: "", groups: ["a", "b"], settings: { quiet: true } }), [
    { name: "host", label: "Goes to", value: "smtp.example" },
    { name: "port", label: "Port", value: "465" },
    { name: "groups", label: "Groups", value: "a, b" },
    { name: "quiet", label: "Quiet", value: "yes" },
  ]);
  assert.ok(hidden("password") && hidden("SMTP_TOKEN") && hidden("secretKey") && !hidden("accessKey") && !hidden("expiresAt"));
});
