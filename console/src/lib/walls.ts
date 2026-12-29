// The walls of the cell (E-1790): few doors people and devices come in by,
// each with the apps behind it, and the ways out by how much goes through.
import { exitKinds, hostLogo, providerLogo, providerTitle, type BApp, type BExit, type Boundary } from "./boundary.ts";
import { appOfUse, counted } from "./boundary.ts";
import { iconOf, open, outside, shortHost, skipped } from "./inout.ts";
import { plural } from "./text.ts";
import type { IconName } from "@cell/ui/icons";

/** A door: who comes in by it, all apps it leads to, and those that stand behind it. */
export type Door = { id: "anyone" | "devices" | "guests" | "team"; label: string; sub: string; icon: IconName; /** Nobody has to sign in. */ open: boolean; /** Nobody uses it. */ shut: boolean; apps: BApp[]; here: BApp[] };

const signedIn = (a: BApp) => !a.kind && a.wayIn !== "none";

/** The doors from the most open to the most guarded. An app stands behind the most open one that leads to it. */
export function doorsOf(b: Boundary): { doors: Door[]; inside: BApp[] } {
  const support = b.exits.filter((e) => e.kind === "support"), helpers = b.exits.filter((e) => e.kind === "assistant").length;
  const wide = b.apps.filter(open), ported = b.apps.filter(skipped), shared = b.apps.filter((a) => a.guests?.length), team = b.apps.filter(signedIn);
  const guests = [...new Set([...shared.flatMap((a) => a.guests!.map((g) => g.name || g.username)), ...support.map((e) => e.name)])];
  const all: Omit<Door, "here">[] = [
    { id: "anyone", label: "Anyone with the link", sub: wide.length ? "No sign-in" : "Closed", icon: "lock", open: wide.length > 0, shut: !wide.length, apps: wide },
    { id: "devices", label: "Devices and programs", sub: ported.length ? "Through ports" : "Closed", icon: "desktop", open: false, shut: !ported.length, apps: ported },
    { id: "guests", label: "People from outside", sub: guests.length ? guests.join(", ") : "Nobody invited", icon: "key", open: false, shut: !guests.length, apps: shared },
    { id: "team", label: "Your team", sub: [plural(b.people.length, "person", "people"), helpers && plural(helpers, "assistant")].filter(Boolean).join(", "), icon: "lock", open: false, shut: !team.length, apps: team },
  ];
  const placed = new Set<string>();
  const byTitle = (x: BApp, y: BApp) => x.title.localeCompare(y.title);
  const doors = all.map((d) => {
    const here = d.apps.filter((a) => !placed.has(a.name)).sort(byTitle);
    here.forEach((a) => placed.add(a.name));
    return { ...d, here };
  });
  return { doors, inside: b.apps.filter((a) => !placed.has(a.name)).sort(byTitle) };
}

/** Something outside, by its logo; opens is the detail behind it. */
export type Spot = { id: string; label: string; logo?: string[]; icon: IconName; fresh?: boolean; /** The apps that go there. */ by: string[] };
/** A way out: what lies there, and how often it was looked up in the week. */
export type Way = { id: "internet" | "models" | "kept" | "linked"; label: string; count: number; spots: Spot[] };

const KEPT: BExit["kind"][] = ["backup", "mail"];

/** The ways out, the most used first. */
export function waysOf(b: Boundary): Way[] {
  const all = outside(b), out = b.exits.filter((e) => e.kind !== "assistant" && e.kind !== "support");
  const providers = b.models.providers.filter((p) => !p.inside && counted(p).length);
  const seen = (host?: string) => (host ? all.find((p) => p.host === host) : undefined);
  const titled = (e: BExit) => b.apps.filter((a) => e.who?.some((w) => w === a.title || w === a.name)).map((a) => a.name);
  const byHost = (host?: string) => seen(host)?.by.map((x) => x.app.name) ?? [];
  const spot = (e: BExit): Spot => ({ id: `out:${e.kind}`, label: e.name, logo: [e.service ?? "", ...(e.host ? hostLogo(e.host) : []), e.name].filter(Boolean), icon: iconOf(exitKinds.find((k) => k.kind === e.kind)?.icon ?? ""), by: [...titled(e), ...byHost(e.host)] });
  const kept = out.filter((e) => KEPT.includes(e.kind)), linked = out.filter((e) => !KEPT.includes(e.kind));
  const known = new Set([...providers, ...out].flatMap((x) => x.host ?? []));
  const free = all.filter((p) => !known.has(p.host));
  const sum = (hosts: (string | undefined)[]) => [...new Set(hosts)].reduce((n, h) => n + (seen(h)?.lookups ?? 0) + (seen(h)?.refused ?? 0), 0);
  const ways: Way[] = [
    { id: "internet", label: "The internet", count: sum(free.map((p) => p.host)), spots: free.map((p) => ({ id: `out:host:${p.host}`, label: shortHost(p.host), logo: hostLogo(p.host), icon: "globe", fresh: p.fresh, by: p.by.map((x) => x.app.name) })) },
    { id: "models", label: "AI models", count: sum(providers.map((p) => p.host)), spots: providers.map((p) => ({ id: `out:provider:${p.name}`, label: providerTitle(p), logo: providerLogo(p), icon: "spark", by: [...p.users.flatMap((u) => appOfUse(u) || []), ...byHost(p.host)] })) },
    { id: "kept", label: "Backups and mail", count: sum(kept.map((e) => e.host)), spots: kept.map(spot) },
    { id: "linked", label: "Connected services", count: sum(linked.map((e) => e.host)), spots: linked.map(spot) },
  ];
  return ways.filter((w) => w.spots.length).sort((x, y) => y.count - x.count);
}

/** How often, in words; large numbers round. */
export const timesOf = (n: number) => (n === 1 ? "1 time in 7 days" : `${(n >= 1000 ? Math.round(n / 100) * 100 : n).toLocaleString("en")} times in 7 days`);

