// Who gets in and what leaves the cell (E-511): the picture's items and
// lines, and the words for each, from the one read getBoundary.
import type { components } from "./api/schema";
import { CURRENCY } from "./spend.ts";
import { plural, decimal } from "./text.ts";
import type { IconName } from "./ui/icons";
import { groupName, groupNames } from "./groupname.ts";

export type Boundary = components["schemas"]["Boundary"];
export type BApp = Boundary["apps"][number];
export type BHost = components["schemas"]["BoundaryHost"];
export type BProvider = components["schemas"]["BoundaryProvider"];
export type BUse = components["schemas"]["BoundaryUse"];
export type BExit = components["schemas"]["BoundaryExit"];

/** The country a code names, in the language of the page. */
export function countryName(code?: string): string {
  if (!code) return "";
  try {
    return new Intl.DisplayNames("en", { type: "region" }).of(code) ?? code;
  } catch {
    return code;
  }
}

/** A provider's title. */
export const providerTitle = (p: BProvider) =>
  p.inside ? "The cell's own models" : p.name || "Models no provider names";

/** Names a provider's logo may be filed under. */
export function providerLogo(p: BProvider): string[] {
  if (p.inside) return [];
  const label = p.host?.split(".").slice(-2, -1)[0] ?? "";
  return [
    p.name,
    label,
    p.kind === "anthropic" ? "anthropic" : p.kind === "openai" ? "openai" : "",
  ].filter(Boolean);
}

/** Names the logo of an outside place may be filed under: its domain's name. */
export function hostLogo(host: string): string[] {
  const name = host.split(".").at(-2) ?? host;
  const known: Record<string, string> = {
    googleapis: "google",
    gstatic: "google",
    ghcr: "github",
    githubusercontent: "github",
    lencr: "letsencrypt",
  };
  return [known[name] ?? name];
}

/** The person's name, or their username. */
export const nameOf = (b: Boundary, username: string) =>
  b.people.find((p) => p.username === username)?.name || username;

/** How far the cell's address reaches, in words. */
function reachWords(reach: Boundary["reach"]): string {
  return reach === "internet"
    ? "from anywhere on the internet"
    : reach === "network"
      ? "only from your company's network and its devices"
      : "from nowhere outside the cell";
}

/** How people get into an app, in words. */
export function wayIn(a: BApp, reach: Boundary["reach"]): string {
  if (a.kind === "block") return "A database: the apps that share it and the connections created for it reach it";
  if (a.kind === "noWeb")
    return a.ports.length
      ? "No web page: only through its ports"
      : "No web page";
  if (a.adminsOnly) return "Only admins, until its setup is done";
  const how = a.owner
    ? `Only ${a.owner}, behind the cell's sign-in`
    : a.wayIn === "none"
      ? "Open to anyone with the link, no sign-in"
      : a.wayIn === "oidc"
        ? "Its own sign-in, with cell accounts"
        : "Behind the cell's sign-in";
  // An app open only in the company's network is so on any cell (E-528).
  return `${how}, ${reachWords(a.reach === "network" && reach === "internet" ? "network" : reach)}`;
}

/** Who may open an app, in words. */
export function audience(b: Boundary, a: BApp): string {
  if (a.kind === "block") return "No people: apps and database connections";
  if (a.kind === "noWeb") return "Nobody through a web page";
  if (a.wayIn === "none") return "Anyone with the link";
  if (a.owner) return `${nameOf(b, a.owner)} only`;
  if (a.adminsOnly) return "Admins only, for now";
  const from = a.guests?.length ? `, and ${a.guests.length} from outside` : "";
  if (!a.groups.length) return `Everyone who works here (${a.mayOpen.length})${from}`;
  return `${groupNames(a.groups).join(", ")} (${plural(a.mayOpen.length, "person", "people")})${from}`;
}

/** The places of all apps, for the internet's item. */
export function places(b: Boundary) {
  const apps = b.apps.filter((a) => a.hosts.length);
  const names = new Set(apps.flatMap((a) => a.hosts.map((h) => h.host)));
  return {
    apps,
    count: names.size,
    fresh: apps.flatMap((a) =>
      a.hosts.filter((h) => h.new).map((h) => ({ app: a, host: h })),
    ),
    refused: apps.flatMap((a) =>
      a.hosts.filter((h) => h.refused > 0).map((h) => ({ app: a, host: h })),
    ),
  };
}

/** How often a place was looked up, in words. */
export function lookupWords(h: BHost): string {
  const days = h.days.filter((d) => d > 0).length;
  const parts: string[] = [];
  if (h.lookups)
    parts.push(
      `looked up ${h.lookups.toLocaleString("en")} ${h.lookups === 1 ? "time" : "times"}`,
    );
  if (h.refused)
    parts.push(
      `refused ${h.refused.toLocaleString("en")} ${h.refused === 1 ? "time" : "times"}`,
    );
  return `${parts.join(", ")} on ${plural(days, "day")} of 7`;
}

/** The users of a provider that count in its total: person rows are part of the agents'. */
export const counted = (p: BProvider) =>
  p.users.filter((u) => u.kind !== "person");

/** The kind of a provider's user, in words. */
export const useKind: Record<BUse["kind"], string> = {
  app: "Apps",
  agent: "Agents",
  person: "For people, through agents",
  own: "People's own apps",
  assistant: "People's assistants",
  key: "Programs with a key",
  knowledge: "The knowledge search",
};

/** An amount of money at the cell's prices. */
export function money(
  v: number,
  currency: string | undefined,
): string {
  return new Intl.NumberFormat("en", {
    style: "currency",
    currency: currency || CURRENCY,
    maximumFractionDigits: v < 1 ? 2 : 0,
  }).format(v);
}

/** Tokens, short. */
export function tokens(n: number): string {
  return n.toLocaleString("en", { notation: "compact", maximumFractionDigits: n >= 1e6 ? 1 : 0 });
}

/** The apps an app user of a provider stands for: an own app is <person>/<app>. */
export const appOfUse = (u: BUse) =>
  u.kind === "app" ? u.name : u.kind === "own" ? u.name.split("/")[1] : "";

/** The exits of a kind, and how the picture names them. */
export const exitKinds: {
  kind: BExit["kind"];
  label: string;
  icon: IconName;
}[] = [
  { kind: "backup", label: "Backups", icon: "backups" },
  { kind: "mail", label: "Mail", icon: "mail" },
  { kind: "channel", label: "Warning channels", icon: "alert" },
  { kind: "agent", label: "Outside agents", icon: "agents" },
  { kind: "tool", label: "Outside tools", icon: "wrench" },
  { kind: "web", label: "Web search", icon: "search" },
  {
    kind: "service",
    label: "Services that sign in with your accounts",
    icon: "external",
  },
];

/** One sentence per question, for the page's head. */
export function summary(b: Boundary): string[] {
  const web = b.apps.filter((a) => !a.kind);
  const open = web.filter((a) => a.wayIn === "none").length;
  const out = [
    !web.length
      ? "No app runs yet, so there is nothing to open."
      : `${plural(b.people.length, "person reaches", "people reach")} ${plural(web.length, "app")}${open > 1 ? `; ${open} are open to anyone with the link` : ""}.`, // a single one is the headline
  ];
  const hosted = b.models.providers.filter(
    (p) => !p.inside && counted(p).length,
  );
  if (hosted.length) {
    const apps = new Set(
      hosted.flatMap((p) =>
        p.users
          .filter((u) => u.kind === "app" || u.kind === "own")
          .map((u) => u.name),
      ),
    );
    out.push(
      `This month ${plural(apps.size, "app")} and the agents sent data to ${plural(hosted.length, "AI provider")}.`,
    );
  } else {
    out.push("Nothing went to an outside AI provider this month.");
  }
  const p = places(b);
  out.push(
    p.count
      ? `${plural(p.apps.length, "app")} looked up ${plural(p.count, "place")} on the internet in 7 days${p.fresh.length ? `, ${p.fresh.length} of them new` : ""}.`
      : b.lookups.since
        ? "No app looked up a place on the internet in 7 days."
        : "Where apps go is recorded from now on.",
  );
  return out;
}

