// In and out (E-511) as its area page tells it (E-552): the head's one
// sentence, the apps with what wants a look first, and the old picture's
// icons in the new set.
import type { IconName } from "../ds/icons";
import { places, type BApp, type Boundary } from "./boundary.ts";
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
