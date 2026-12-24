// Who gets in and what leaves the cell (E-511): the picture's items and
// lines, and the words for each, from the one read getBoundary.
import type { components } from "./api/schema";
import { plural } from "./text.ts";
import type { IconName } from "./ui/icons";
import { groupName, groupNames } from "./groupname.ts";

export type Boundary = components["schemas"]["Boundary"];
export type BApp = Boundary["apps"][number];
export type BHost = components["schemas"]["BoundaryHost"];
export type BProvider = components["schemas"]["BoundaryProvider"];
export type BUse = components["schemas"]["BoundaryUse"];
export type BExit = components["schemas"]["BoundaryExit"];

/** An item of the picture: who gets in (in), the cell (cell) or what leaves (out). */
export type Item = {
  id: string;
  side: "in" | "cell" | "out";
  label: string;
  sub: string;
  logo?: string[];
  icon: IconName;
  // warn: wants a look (open to anyone, a new place); none: nothing leaves.
  tone?: "warn" | "quiet";
};

/** The lines between items: from who gets in to an app, from the cell to what leaves. */
export type Line = { from: string; to: string; warn?: boolean };

const appId = (name: string) => `app:${name}`;
const providerId = (p: Pick<BProvider, "name">) =>
  `out:provider:${p.name}`;

/** The country a code names, in English. */
function countryName(code?: string): string {
  if (!code) return "";
  try {
    return new Intl.DisplayNames(["en"], { type: "region" }).of(code) ?? code;
  } catch {
    return code;
  }
}

/** Where a provider is, in a few words. */
export function providerPlace(p: BProvider): string {
  if (p.inside) return "Runs in your cell: nothing leaves";
  if (!p.name) return "Not known which provider answers";
  return p.country
    ? `Based in ${countryName(p.country)}`
    : "Country not known: ask the provider";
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
  if (a.kind === "block") return "A database: the apps that share it and the connections made for it reach it";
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

/** The mark of an app's way in. */
export function wayInIcon(a: BApp): IconName {
  if (a.kind === "block") return "database";
  if (a.kind === "noWeb") return "server";
  if (a.wayIn === "none") return "globe";
  if (a.wayIn === "oidc") return "key";
  return "lock";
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

/** Who signed in, in words. */
export function signedInWords(a: BApp): string {
  if (a.wayIn === "none" || a.kind === "noWeb")
    return "The cell cannot count who opens it: it has no sign-in with cell accounts";
  if (!a.signedIn)
    return a.unknown
      ? `Not known who signed in: ${a.unknown}`
      : "Not known who signed in";
  return `${a.signedIn.length} of ${a.mayOpen.length} signed in within 30 days`;
}

/** What skips the sign-in, in words; empty when nothing does. */
export function skips(a: BApp): string[] {
  return [
    ...a.ports.map(
      (p) =>
        `Port ${p.port} (${p.protocol}${p.name ? `, ${p.name}` : ""}): open to every device that reaches the cell`,
    ),
    ...a.names.map(
      (n) =>
        `${n}: an extra name for devices and programs, without the cell's sign-in`,
    ),
  ];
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
    currency: currency || "USD",
    maximumFractionDigits: v < 1 ? 2 : 0,
  }).format(v);
}

/** Tokens, short. */
export function tokens(n: number): string {
  return n >= 1e6
    ? `${(n / 1e6).toFixed(1)}M`
    : n >= 1e3
      ? `${Math.round(n / 1e3)}k`
      : String(n);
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

/** What one exit item says under its name. */
function exitSub(es: BExit[]): string {
  const [e] = es;
  if (!e) return "";
  switch (e.kind) {
    case "backup":
      return [e.encrypted ? "Encrypted" : "Not encrypted", e.host, e.region && `region ${e.region}`].filter(Boolean).join(", ");
    case "mail":
      return e.host ? `Through ${e.host}` : "Your cell's own mail server";
    case "web":
      return "Agents search and read pages";
    default:
      return es.map((x) => x.name).join(", ");
  }
}

/** The items and lines of the picture. */
export function picture(b: Boundary): { items: Item[]; lines: Line[] } {
  const items: Item[] = [];
  const lines: Line[] = [];
  const web = b.apps.filter((a) => !a.kind);
  const everyone = web.filter(
    (a) => a.wayIn !== "none" && !a.owner && !a.adminsOnly && !a.groups.length,
  );
  if (everyone.length) {
    items.push({
      id: "in:everyone",
      side: "in",
      label: "Everyone who works here",
      sub: plural(b.people.length, "person", "people"),
      icon: "users",
    });
    everyone.forEach((a) =>
      lines.push({ from: "in:everyone", to: appId(a.name) }),
    );
  }
  const groups = [
    ...new Set(
      web.flatMap((a) => (a.wayIn !== "none" && !a.owner ? a.groups : [])),
    ),
  ].sort();
  for (const g of groups) {
    const reached = web.filter(
      (a) => a.wayIn !== "none" && a.groups.includes(g),
    );
    items.push({
      id: `in:group:${g}`,
      side: "in",
      label: groupName(g),
      sub: plural(reached.length, "app"),
      icon: "users",
    });
    reached.forEach((a) =>
      lines.push({ from: `in:group:${g}`, to: appId(a.name) }),
    );
  }
  const outside = web.filter((a) => a.guests?.length);
  if (outside.length) {
    items.push({
      id: "in:guests",
      side: "in",
      label: "People from outside",
      sub: [...new Set(outside.flatMap((a) => a.guests!.map((g) => g.name || g.username)))].join(", "),
      icon: "user",
    });
    outside.forEach((a) => lines.push({ from: "in:guests", to: appId(a.name) }));
  }
  const owned = web.filter((a) => a.owner);
  if (owned.length) {
    items.push({
      id: "in:owners",
      side: "in",
      label: "Each owner, their own apps",
      sub: plural(owned.length, "own app"),
      icon: "user",
    });
    owned.forEach((a) => lines.push({ from: "in:owners", to: appId(a.name) }));
  }
  const open = web.filter((a) => a.wayIn === "none");
  if (open.length) {
    items.push({
      id: "in:anyone",
      side: "in",
      label: "Anyone with the link",
      sub: plural(open.length, "app") + ", no sign-in",
      icon: "globe",
      tone: "warn",
    });
    open.forEach((a) =>
      lines.push({ from: "in:anyone", to: appId(a.name), warn: true }),
    );
  }
  const ported = b.apps.filter((a) => a.ports.length || a.names.length);
  if (ported.length) {
    items.push({
      id: "in:devices",
      side: "in",
      label: "Devices and programs",
      sub: "ports and names without sign-in",
      icon: "desktop",
    });
    ported.forEach((a) =>
      lines.push({ from: "in:devices", to: appId(a.name) }),
    );
  }
  const assistants = b.exits.filter((e) => e.kind === "assistant");
  if (assistants.length) {
    items.push({
      id: "in:assistants",
      side: "in",
      label: "People's assistants",
      sub: `${plural(assistants.length, "assistant")} of ${plural(new Set(assistants.flatMap((e) => e.who ?? [])).size, "person", "people")}`,
      icon: "spark",
    });
    lines.push({ from: "in:assistants", to: "cell" });
  }
  const support = b.exits.filter((e) => e.kind === "support");
  if (support.length) {
    items.push({
      id: "in:support",
      side: "in",
      label: "Support",
      sub: `${plural(support.length, "person", "people")} let in now`,
      icon: "help",
      tone: "warn",
    });
    lines.push({ from: "in:support", to: "cell" });
  }

  // The cell: its apps, its agents and the platform, and the models it runs.
  for (const a of b.apps)
    items.push({
      id: appId(a.name),
      side: "cell",
      label: a.title,
      sub: "",
      icon: wayInIcon(a),
    });
  items.push({
    id: "cell:agents",
    side: "cell",
    label: "Agents",
    sub: "",
    icon: "agents",
  });
  items.push({
    id: "cell:platform",
    side: "cell",
    label: "The platform",
    sub: "",
    icon: "cell",
  });

  for (const p of b.models.providers) {
    const id = providerId(p);
    if (p.inside) {
      items.push({
        id,
        side: "cell",
        label: "Own models",
        sub: "",
        icon: "cpu",
        tone: "quiet",
      });
    } else {
      items.push({
        id,
        side: "out",
        label: providerTitle(p),
        sub: providerPlace(p),
        logo: providerLogo(p),
        icon: "spark",
        tone: p.name && p.country ? undefined : "warn",
      });
    }
    for (const u of p.users) {
      const app = appOfUse(u);
      const from = app
        ? appId(app)
        : u.kind === "agent"
          ? "cell:agents"
          : u.kind === "key" || u.kind === "knowledge"
            ? "cell:platform"
            : "";
      if (from && !lines.some((l) => l.from === from && l.to === id))
        lines.push({ from, to: id });
    }
  }

  const p = places(b);
  const partHosts = b.platform.reduce((n, x) => n + x.hosts.length, 0);
  if (p.count || partHosts || b.apps.some((a) => a.internet)) {
    const sub = p.count
      ? `${plural(p.count, "place")} in 7 days${p.fresh.length ? `, ${p.fresh.length} new` : ""}`
      : "Nothing looked up yet";
    items.push({
      id: "out:internet",
      side: "out",
      label: "The internet",
      sub,
      icon: "globe",
      tone: p.fresh.length ? "warn" : undefined,
    });
    for (const a of p.apps)
      lines.push({
        from: appId(a.name),
        to: "out:internet",
        warn: a.hosts.some((h) => h.new),
      });
    if (partHosts) lines.push({ from: "cell:platform", to: "out:internet" });
  }
  for (const k of exitKinds) {
    const es = b.exits.filter((e) => e.kind === k.kind);
    if (!es.length) continue;
    const id = `out:${k.kind}`;
    const logo =
      k.kind === "backup" || k.kind === "channel"
        ? es.map((e) => e.service ?? "").filter(Boolean)
        : k.kind === "web"
          ? ["searxng"]
          : undefined;
    items.push({
      id,
      side: "out",
      label: k.label,
      sub: exitSub(es),
      logo,
      icon: k.icon,
    });
    lines.push({
      from:
        k.kind === "agent" || k.kind === "tool" || k.kind === "web"
          ? "cell:agents"
          : "cell",
      to: id,
    });
  }
  return { items, lines };
}

/** One sentence per question, for the page's head. */
export function summary(b: Boundary): string[] {
  const web = b.apps.filter((a) => !a.kind);
  const open = web.filter((a) => a.wayIn === "none").length;
  const out = [
    !web.length
      ? "No app runs yet, so there is nothing to open."
      : `${plural(b.people.length, "person reaches", "people reach")} ${plural(web.length, "app")}${open ? `; ${open} ${open === 1 ? "is" : "are"} open to anyone with the link` : ""}.`,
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

