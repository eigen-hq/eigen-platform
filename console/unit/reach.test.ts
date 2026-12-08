// Unit checks of plain helpers, run by node (npm run check).
import { test } from "node:test";
import assert from "node:assert/strict";
import { holds, isName, range, reachChange, reachRows } from "../src/lib/reach.ts";

const nas = { address: "192.168.1.20", port: 445, purpose: "Office file server" };

test("a range says how many addresses it holds and which", () => {
  assert.deepEqual(range("192.168.1.0/24"), { first: "192.168.1.0", last: "192.168.1.255", count: 256 });
  assert.equal(range("192.168.1.20"), null);
  assert.ok(holds("192.168.1.0/24", "192.168.1.10"));
  assert.ok(!holds("192.168.1.0/24", "192.168.2.10"));
  assert.ok(holds("192.168.1.20", "192.168.1.20"));
});

test("rows name devices first, group a device's ports, and keep the internet apart", () => {
  const rows = reachRows([{ port: 993, purpose: "IMAP" }, nas, { ...nas, port: 139 }, { address: "10.0.0.0/24", port: 0, purpose: "Office network" }], ["10.0.0.11"]);
  assert.deepEqual(rows.map((r) => [r.office, r.name, r.line]), [
    [true, "Office file server", "192.168.1.20, ports 445 and 139"],
    [true, "Office network", "10.0.0.0/24, every port, ping included"],
    [false, "Servers on the internet", "port 993 (IMAP)"],
  ]);
  assert.match(rows[1]!.detail.map(([, v]) => v).join(" "), /256 addresses.*machine 10\.0\.0\.11/);
});

test("the internet's ports keep their purposes", () => {
  assert.equal(reachRows([{ port: 993, purpose: "IMAP" }, { port: 3478, protocol: "UDP", purpose: "STUN" }])[0]!.line, "ports 993 (IMAP) and UDP 3478 (STUN)");
});

test("a new list says what it adds and drops", () => {
  assert.equal(reachChange([], [nas]), "lets it reach Office file server");
  assert.equal(reachChange([nas], []), "stops it reaching Office file server");
  assert.equal(reachChange([nas], [{ ...nas }]), "");
});

test("a device's name shows where it is now, and why not", () => {
  assert.ok(isName("nas.office.lan") && !isName("192.168.1.20") && !isName("192.168.1.0/24"));
  const [ok] = reachRows([{ address: "nas.office.lan", port: 445, purpose: "NAS" }], [], [{ name: "nas.office.lan", addresses: ["192.168.1.20"] }]);
  assert.equal(ok!.line, "nas.office.lan (192.168.1.20), port 445");
  assert.equal(ok!.problem, undefined);
  const [gone] = reachRows([{ address: "nas.office.lan", port: 445, purpose: "NAS" }], [], [{ name: "nas.office.lan", message: "nas.office.lan does not resolve in the cell's DNS" }]);
  assert.equal(gone!.line, "nas.office.lan, port 445");
  assert.match(gone!.problem!, /does not resolve/);
});

test("an IPv6 address is no name, and an IPv6 range a network of the site (E-432)", () => {
  assert.ok(!isName("fd00::20"));
  assert.ok(!isName("2001:db8:1::/64"));
  assert.equal(range("2001:db8:1::/64"), null);
  const rows = reachRows([{ address: "fd00::20", port: 445, purpose: "NAS" }, { address: "2001:db8:1::/64", port: 0, purpose: "Office network" }], ["2001:db8:1::10"]);
  assert.deepEqual(rows[0]!.detail[0], ["Address", "fd00::20, one device"]);
  assert.deepEqual(rows[1]!.detail[0], ["Range", "2001:db8:1::/64: every device in that IPv6 network"]);
  assert.ok(rows[1]!.detail.some(([k]) => k === "Stays closed"));
});
