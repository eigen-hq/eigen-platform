// In and out (E-511) as its area page tells it (E-552): the head's one
// sentence, the apps with what wants a look first, and the old picture's
// icons in the new set.
import type { IconName } from "@cell/ui/icons";
import { places, type BApp, type BHost, type Boundary } from "./boundary.ts";
import { plural } from "./text.ts";

const ICON: Record<string, IconName> = {
  users: "team",
  user: "user",
  globe: "globe",
  desktop: "desktop",
  spark: "spark",
  help: "chat",
  database: "db",
  server: "server",
  key: "key",
  lock: "lock",
  agents: "robot",
  cell: "home",
  cpu: "server",
  backups: "backup",
  mail: "mail",
  alert: "bell",
  wrench: "wrench",
  search: "search",
  external: "login",
};
/** An icon of lib/boundary in the new set. */
export const iconOf = (old: string): IconName => ICON[old] ?? "net";

/** An app nobody needs to sign in to. */
export const open = (a: BApp) => !a.kind && a.wayIn === "none";
/** An app that lets devices past the sign-in. */
export const skipped = (a: BApp) => a.ports.length + a.names.length > 0;

/** The head: what wants a look first, else how people get in. */
export function headOf(b: Boundary): { title: string; dot: "" | "warn" } {
  const wide = b.apps.filter(open);
  const support = b.exits.filter((e) => e.kind === "support");
  const fresh = places(b).fresh;
  if (wide.length) return { title: wide.length === 1 ? `${wide[0]!.title} is open to anyone with the link.` : `${plural(wide.length, "app")} are open to anyone with the link.`, dot: "warn" };
  if (support.length) return { title: "Support staff can reach your console right now.", dot: "warn" };
  if (fresh.length) return { title: fresh.length === 1 ? `${fresh[0]!.app.title} reached a new place on the internet.` : `Your apps reached ${fresh.length} new places on the internet.`, dot: "warn" };
  if (b.reach === "none") return { title: "Nothing outside reaches your cell.", dot: "" };
  const ports = b.apps.filter(skipped).length;
  return { title: ports ? `People sign in; devices use ${plural(ports, "app's port", "apps' ports")}.` : "Everyone signs in before getting in.", dot: "" };
}

/** The apps, what wants a look first: open to anyone, then past the sign-in, then by title. */
export const doors = (b: Boundary) => [...b.apps].sort((x, y) => Number(open(y)) - Number(open(x)) || Number(skipped(y)) - Number(skipped(x)) || x.title.localeCompare(y.title));

/** One outside place (E-512) with every app and part of the platform that looked it up. */
export type Place = { host: string; by: { app: BApp; h: BHost }[]; parts: { part: string; h: BHost }[]; days: number[]; lookups: number; refused: number; fresh: boolean; expected: boolean; first: string; last: string };

/** The outside places, new ones first, then the most looked up. */
export function outside(b: Boundary): Place[] {
  const all = new Map<string, Place>();
  const put = (h: BHost, by?: BApp, part?: string) => {
    const p = all.get(h.host) ?? { host: h.host, by: [], parts: [], days: [], lookups: 0, refused: 0, fresh: false, expected: true, first: h.first, last: h.last };
    if (by) p.by.push({ app: by, h });
    if (part) p.parts.push({ part, h });
    h.days.forEach((d, i) => (p.days[i] = (p.days[i] ?? 0) + d));
    p.lookups += h.lookups;
    p.refused += h.refused;
    p.fresh ||= h.new;
    // The platform's own places need nobody's word.
    if (by) p.expected &&= h.expected;
    if (h.first < p.first) p.first = h.first;
    if (h.last > p.last) p.last = h.last;
    all.set(h.host, p);
  };
  for (const a of b.apps) for (const h of a.hosts) put(h, a);
  for (const x of b.platform) for (const h of x.hosts) put(h, undefined, x.part);
  return [...all.values()].sort((x, y) => Number(y.fresh) - Number(x.fresh) || y.lookups + y.refused - (x.lookups + x.refused));
}

/** A place's name without what comes before its domain: "api.weather.example" is "weather.example", "a.b.co.uk" is "b.co.uk". */
export function shortHost(host: string): string {
  const l = host.split(".");
  return l.slice(l.length > 2 && l.at(-1)!.length === 2 && l.at(-2)!.length <= 3 ? -3 : -2).join(".");
}

/** The apps that may reach the internet and looked up nothing in the whole week the cell has counted. */
export function idleOut(b: Boundary, now = Date.now()): BApp[] {
  if (!b.lookups.since || now - Date.parse(b.lookups.since) < 7 * 86_400_000) return [];
  return b.apps.filter((a) => a.internet && !a.kind && !a.owner && !a.copyOf && !a.hosts.length && !a.outbound.length && !(a.devices ?? []).length);
}
