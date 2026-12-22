import assert from "node:assert/strict";
import { test } from "node:test";
import { atMailbox, digits, mailLogo } from "../src/lib/mailaddress.ts";

test("where mail goes, whose service it is, and a code as people paste it", () => {
  const v = { address: "Anna@cell.test", mailbox: "anna@cell.test", sendsMail: true, makesMailboxes: true };
  assert.equal(atMailbox(v), true);
  assert.equal(atMailbox({ ...v, address: "anna@gmail.com" }), false);
  assert.equal(atMailbox({ ...v, address: "", mailbox: undefined }), false);
  assert.ok(mailLogo("anna.weber@GoogleMail.com"));
  assert.equal(mailLogo("anna@gmail.com.evil.test"), undefined);
  assert.equal(digits(" 123 456 7"), "123456");
});
