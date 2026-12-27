// The own mail server in plain states (E-342).
import { test } from "node:test";
import assert from "node:assert/strict";
import { mailStates } from "../src/lib/mailhealth.ts";

const now = Date.parse("2026-12-05T12:00:00Z");
const server = (set: Record<string, boolean>, health?: object) => ({
  from: "cell@example.com", domain: "example.com", cellDomain: "cell.example.org", host: "mail.cell.example.org", proven: true,
  records: [
    { type: "TXT" as const, name: "example.com", value: "v=spf1 ip4:192.0.2.1 -all", set: set.spf ?? true },
    { type: "TXT" as const, name: "mail._domainkey.example.com", value: "v=DKIM1", set: set.dkim ?? true },
    { type: "TXT" as const, name: "_dmarc.example.com", value: "v=DMARC1", set: set.dmarc ?? true },
    { type: "A" as const, name: "mail.cell.example.org", value: "192.0.2.1", set: true },
    { type: "PTR" as const, name: "192.0.2.1", value: "mail.cell.example.org", set: set.ptr ?? true },
    { type: "MX" as const, name: "example.com", value: "10 mail.cell.example.org", set: set.mx ?? true },
  ],
  health: health as never,
});

test("missing records say what receivers do without them", () => {
  const s = mailStates(server({ dkim: false, dmarc: false, ptr: false, mx: false }), now);
  assert.match(s.find((x) => x.key === "trust")!.text, /DKIM and DMARC do not answer/);
  assert.equal(s.find((x) => x.key === "mx")!.tone, "neutral");
  assert.match(s.find((x) => x.key === "name")!.text, /PTR at the hosting provider/);
  assert.equal(s.at(-1)!.key, "check");
});

test("a listing links to the list, a policy left elsewhere warns once MX names the cell", () => {
  const health = {
    checked: "2026-12-05T03:00:00Z",
    blocklists: [
      { list: "Spamhaus ZEN", zone: "zen.spamhaus.org", of: "192.0.2.1", state: "listed", code: "127.0.0.2", lookup: "https://check.spamhaus.org/results/?query=192.0.2.1" },
      { list: "SpamCop", zone: "bl.spamcop.net", of: "192.0.2.1", state: "clear" },
    ],
    policy: { state: "elsewhere", mode: "enforce", mx: ["aspmx.l.google.com"] },
    certificate: "2026-12-12T00:00:00Z",
  };
  const s = mailStates(server({}, health), now);
  const listed = s.find((x) => x.key === "list-zen.spamhaus.org")!;
  assert.equal(listed.links![0].href, "https://check.spamhaus.org/results/?query=192.0.2.1");
  assert.ok(!s.some((x) => x.key === "lists"));
  assert.equal(s.find((x) => x.key === "sts")!.tone, "warn");
  assert.equal(s.find((x) => x.key === "cert")!.tone, "warn");
  const quiet = mailStates(server({ mx: false }, { ...health, blocklists: [{ ...health.blocklists[1] }, { list: "Spamhaus ZEN", zone: "zen.spamhaus.org", of: "192.0.2.1", state: "unknown" }] }), now);
  assert.equal(quiet.find((x) => x.key === "sts")!.tone, "neutral");
  assert.match(quiet.find((x) => x.key === "lists")!.text, /Not on SpamCop\. Spamhaus ZEN did not answer/);
});

test("a record whose lookup failed is not called missing", () => {
  const base = server({});
  const s = mailStates({ ...base, records: base.records.map((r) => (r.name === "_dmarc.example.com" || r.type === "MX" ? { ...r, set: false, unknown: true } : r)) }, now);
  assert.match(s.find((x) => x.key === "unknown")!.text, /Could not check TXT _dmarc.example.com and MX example.com/);
  assert.ok(!s.some((x) => x.key === "trust"), "nor trusted");
  assert.ok(!s.some((x) => x.key === "mx"));
});

test("an expired certificate says so", () => {
  const health = { checked: "2026-12-05T03:00:00Z", blocklists: [], policy: { state: "none" }, certificate: "2026-12-02T00:00:00Z" };
  const c = mailStates(server({}, health), now).find((x) => x.key === "cert")!;
  assert.equal(c.tone, "warn");
  assert.match(c.text, /expired 3 days ago, on .*refuse to connect/);
});

test("with no list switched on the check says so and links the lookup pages", () => {
  const health = {
    checked: "2026-12-05T03:00:00Z", blocklists: [], policy: { state: "none" },
    unchecked: { says: "The cell checks no blocklists: none is switched on.", lookups: [{ name: "Spamhaus ZEN for 192.0.2.1", url: "https://check.spamhaus.org/results/?query=192.0.2.1" }, { name: "SpamCop for 192.0.2.1", url: "https://www.spamcop.net/bl.shtml?192.0.2.1" }] },
  };
  const l = mailStates(server({}, health), now).find((x) => x.key === "lists")!;
  assert.match(l.text, /checks no blocklists/);
  assert.deepEqual(l.links!.map((x) => x.href), ["https://check.spamhaus.org/results/?query=192.0.2.1", "https://www.spamcop.net/bl.shtml?192.0.2.1"]);
});
