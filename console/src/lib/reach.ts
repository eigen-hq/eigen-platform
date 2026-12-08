// What an app reaches outside the cell, in words (E-381, E-386, E-419, E-424,
// E-432):
// one row per thing a person named, a device in the company's network or
// servers on the internet, with the address, range and ports one click
// deeper.

export type Outbound = { port: number; protocol?: string; address?: string; purpose?: string };

export type Reach = {
  office: boolean;
  /** What a person called it, else the address or "Servers on the internet". */
  name: string;
  /** "192.168.1.20, port 445" or "port 993 (IMAP)". */
  line: string;
  /** The details: address or range, ports, what stays closed. */
  detail: [string, string][];
  entries: Outbound[];
  /** Why a device's name reaches nothing, or only where it was last. */
  problem?: string;
};

/** What a device's name resolved to, as the app's status says (E-424). */
export type Resolved = { name: string; addresses?: string[]; message?: string };

/** Whether address is a device's name rather than an address or range. */
export const isName = (address: string) => !address.includes(":") && /[a-z]/.test(address.split(".").at(-1) ?? "");

const num = (a: string) => a.split(".").reduce((n, o) => n * 256 + Number(o), 0);
const dotted = (n: number) => [24, 16, 8, 0].map((s) => Math.floor(n / 2 ** s) % 256).join(".");

/** The first and last address and the count of an IPv4 range, or null for one address or IPv6. */
export function range(address: string): { first: string; last: string; count: number } | null {
  const [ip = "", bits] = address.split("/");
  if (bits === undefined || bits === "32" || ip.includes(":")) return null;
  const count = 2 ** (32 - Number(bits));
  return { first: ip, last: dotted(num(ip) + count - 1), count };
}

/** Whether ip lies in address (one address or a range). */
export function holds(address: string, ip: string): boolean {
  const [base = "", bits = "32"] = address.split("/");
  const size = 2 ** (32 - Number(bits));
  const n = num(ip);
  return /^\d+\.\d+\.\d+\.\d+$/.test(ip) && n >= num(base) && n < num(base) + size;
}

const portOf = (o: Outbound, named: boolean) => `${o.protocol === "UDP" ? `UDP ${o.port}` : o.port}${named && o.purpose ? ` (${o.purpose})` : ""}`;
/** "port 445", "ports 445 and 139"; named adds each port's purpose. */
function ports(list: Outbound[], named = false): string {
  if (list.some((o) => o.port === 0)) return "every port, ping included";
  const ps = list.map((o) => portOf(o, named));
  return ps.length === 1 ? `port ${ps[0]}` : `ports ${ps.slice(0, -1).join(", ")} and ${ps.at(-1)}`;
}

/**
 * Rows of what the app reaches, the devices in the company's network
 * first; machines are the cell's machines' addresses, which a range opens
 * without.
 */
export function reachRows(outbound: Outbound[], machines: string[] = [], names: Resolved[] = []): Reach[] {
  const groups = new Map<string, Outbound[]>();
  for (const o of outbound) {
    const key = `${o.address ?? ""}|${o.address ? (o.purpose ?? "") : ""}`;
    groups.set(key, [...(groups.get(key) ?? []), o]);
  }
  const rows = [...groups.values()].map((list): Reach => {
    const one = list[0] ?? { port: 0 };
    const a = one.address;
    const portList = list.some((o) => o.port === 0) ? "Every port and protocol, ping included" : list.map((o) => `${o.port}/${o.protocol || "TCP"}${!a && o.purpose ? ` (${o.purpose})` : ""}`).join(", ");
    if (!a) {
      return {
        office: false,
        name: "Servers on the internet",
        line: ports(list, true),
        detail: [
          ["Where", "Any public address on the internet, never your company's network"],
          ["Ports", portList],
        ],
        entries: list,
      };
    }
    if (isName(a)) {
      const n = names.find((x) => x.name === a);
      const now = n?.addresses?.length ? n.addresses.join(", ") : "";
      return {
        office: true,
        name: one.purpose || a,
        line: `${a}${now ? ` (${now})` : ""}, ${ports(list)}`,
        detail: [
          ["Name", `${a}, looked up in your network's DNS every half minute`],
          ...(now ? [["Now at", now] as [string, string]] : []),
          ["Ports", portList],
        ],
        entries: list,
        problem: n?.message,
      };
    }
    const r = range(a);
    // An IPv6 range is a network of the site, too many addresses to count.
    const net6 = a.includes(":") && a.includes("/") && !a.endsWith("/128");
    const inside = machines.filter((m) => holds(a, m));
    return {
      office: true,
      name: one.purpose || a,
      line: `${a}, ${ports(list)}`,
      detail: [
        r ? ["Range", `${a}: ${r.count.toLocaleString("en")} addresses, ${r.first} to ${r.last}`] : net6 ? ["Range", `${a}: every device in that IPv6 network`] : ["Address", `${a}, one device`],
        ["Ports", portList],
        ...(r || net6 ? [["Stays closed", inside.length ? `The cell's own ${inside.length === 1 ? "machine" : "machines"} ${inside.join(", ")} and its internal network` : "The cell's own machines and its internal network"] as [string, string]] : []),
      ],
      entries: list,
    };
  });
  return [...rows.filter((r) => r.office), ...rows.filter((r) => !r.office)];
}

const key = (o: Outbound) => `${o.address ?? ""}|${o.port}|${o.protocol || "TCP"}|${o.purpose ?? ""}`;

/** What a new list changes of the old, in words: "lets it reach X, stops it reaching Y". */
export function reachChange(was: Outbound[], now: Outbound[]): string {
  const had = new Set(was.map(key)), has = new Set(now.map(key));
  const named = (list: Outbound[]) => [...new Set(list.map((o) => o.purpose || o.address || `port ${o.port}`))].join(", ");
  const added = now.filter((o) => !had.has(key(o))), dropped = was.filter((o) => !has.has(key(o)));
  return [added.length ? `lets it reach ${named(added)}` : "", dropped.length ? `stops it reaching ${named(dropped)}` : ""].filter(Boolean).join(", ");
}

/** Whether row is new against the list the app has. */
export const isNew = (row: Reach, was: Outbound[]) => row.entries.some((o) => !was.some((w) => key(w) === key(o)));
