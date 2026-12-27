// The Addresses page's zones and the Mail page's statements (E-552).
import { test } from "node:test";
import assert from "node:assert/strict";
import { addresses, waiting, zoneOf } from "../src/lib/addressview.ts";
import { delivery, senderDays, sharedUse, withoutMailbox } from "../src/lib/mailview.ts";
import type { components } from "../src/lib/api/schema";

type App = components["schemas"]["App"];
const app = (name: string, more: Partial<App>) => ({ name, title: name, url: `https://${name}.example.com`, reach: "anyone", open: false, aliases: [], ...more }) as App;

test("an app's zone follows from where it opens and whether anyone signs in", () => {
  assert.equal(zoneOf({ reach: "anyone", open: true }), 0);
  assert.equal(zoneOf({ reach: "anyone", open: false }), 1);
  assert.equal(zoneOf({ reach: "signedIn", open: false }), 1);
  assert.equal(zoneOf({ reach: "network", open: false }), 2);
  assert.equal(zoneOf({ reach: "", open: false }), null);
});

test("addresses keep company apps people open in a browser, open first, and the mail server", () => {
  const list = addresses(
    [
      app("wiki", { reach: "network" }),
      app("site", { open: true }),
      app("mine", { owner: "lea" }),
      app("relay", { url: "wss://relay.example.com" }),
      app("api", { reach: "" }),
      app("files", { domain: { name: "files.example.org", state: "Waiting" } }),
    ],
    { host: "mail.example.com" } as components["schemas"]["MailServer"],
  );
  assert.deepEqual(list.map((a) => [a.key, a.zone]), [["site", 0], ["files", 1], ["mail", 1], ["wiki", 2]]);
  assert.deepEqual(waiting(list[1]!).map((d) => d.name), ["files.example.org"]);
});

test("mail statements and today's sums come from the API's fields", () => {
  const days = senderDays([{ address: "a@x", sent: 3, bounced: 1, usual: 2 }, { sent: 9 }, { address: "b@x", sent: "7" }]);
  assert.deepEqual(days, [{ address: "a@x", sent: 3, bounced: 1, usual: 2 }, { address: "b@x", sent: 0, bounced: 0, usual: 0 }]);
  const server = (spf: boolean) => ({
    from: "cell@x.com", domain: "x.com", cellDomain: "x.com", host: "mail.x.com", proven: true,
    records: [{ type: "TXT" as const, name: "x.com", value: "v=spf1", set: spf }, { type: "MX" as const, name: "x.com", value: "10 mail.x.com", set: true }],
  });
  assert.equal(delivery(server(true)).statement, "Receivers trust your mail");
  assert.equal(delivery(server(false)).statement, "Receivers may file your mail as spam");
  assert.equal(delivery(server(false)).tone, "warn");
  // DNS did not answer: neither good nor bad.
  const lost = server(false);
  const d = delivery({ ...lost, records: lost.records.map((r) => (r.type === "TXT" ? { ...r, unknown: true } : r)) });
  assert.deepEqual([d.statement, d.tone], ["I could not check whether receivers trust your mail", "neutral"]);
});

test("a host's certificate is its own name's, else its domain's wildcard; the bar is the life that is over", async () => {
  const { certOf, lifeOver } = await import("../src/lib/addressview.ts");
  const c = (name: string, names: string[]) => ({ name, names, ready: true, late: false, notBefore: "2026-12-01T00:00:00Z", notAfter: "2027-03-01T00:00:00Z" });
  const certs = [c("cell-wildcard", ["*.cell.example"]), c("mail-tls", ["mail.cell.example"]), c("files-own", ["files.example.org"])];
  assert.equal(certOf("mail.cell.example", certs)?.name, "mail-tls");
  assert.equal(certOf("wiki.cell.example", certs)?.name, "cell-wildcard");
  assert.equal(certOf("files.example.org", certs)?.name, "files-own");
  assert.equal(certOf("a.b.cell.example", certs), undefined);
  assert.equal(Math.round(lifeOver(certs[0]!, Date.parse("2027-01-15T00:00:00Z"))), 50);
  assert.equal(lifeOver({ ...certs[0]!, notBefore: undefined }), 0);
});

test("the cell's wildcard reads as the certificate of all its addresses (E-604)", async () => {
  const { certFor, shared } = await import("../src/lib/addressview.ts");
  const c = (name: string, names: string[]) => ({ name, names, ready: true, late: false });
  assert.equal(certFor(c("cell-wildcard", ["*.acme-x1y2z3.cells.example"])), "all your cell's addresses");
  assert.equal(certFor(c("files-own", ["files.example.org"])), "files.example.org");
  assert.equal(shared(c("files-own", ["files.example.org"])), false);
});

test("the account whose mailbox became shared is offered no mailbox of that name (E-573)", () => {
  const u = (username: string, more = {}) => ({ username, active: true, groups: [] as string[], ...more });
  const got = withoutMailbox([u("ann"), u("contact"), u("bob"), u("tom", { active: false }), u("ci", { machine: true })], [{ name: "ann" }], [{ name: "contact" }]);
  assert.deepEqual(got.map((x) => x.username), ["bob"]);
});

test("a shared mailbox counts only the people and apps the server lets in (E-573, E-985)", () => {
  assert.deepEqual(
    sharedUse({
      people: [
        { sends: true, state: "reads" },
        { sends: true, state: "locked" },
        { sends: false, state: "noMailbox" },
        { sends: false, state: "reads" },
      ],
      apps: [{ sends: true, state: "reads" }],
    }),
    { reads: 3, sends: 2 },
  );
});
