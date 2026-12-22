import assert from "node:assert/strict";
import { test } from "node:test";

// The API's address comes from the page's.
(globalThis as { location?: unknown }).location = new URL("https://console.cell.test/me");
const { atMailbox, digits, mailService } = await import("../src/lib/mailaddress.ts");

test("where mail goes, whose service it is, and a code as people paste it", () => {
  const v = { address: "Anna@cell.test", mailbox: "anna@cell.test", sendsMail: true, makesMailboxes: true };
  assert.equal(atMailbox(v), true);
  assert.equal(atMailbox({ ...v, address: "anna@gmail.com" }), false);
  assert.equal(atMailbox({ ...v, address: "", mailbox: undefined }), false);
  assert.equal(mailService("anna.weber@GoogleMail.com"), "gmail");
  assert.equal(mailService("anna@gmail.com.evil.test"), "");
  assert.equal(digits(" 123 456 7"), "123456");
});
