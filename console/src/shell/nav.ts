// Where the console's places are and who sees them (E-552). The sidebar,
// the tabs of an area, the search and the routing all read these tables,
// so moving a page is one line here.
import type { IconName } from "@cell/ui/icons";
import type { Caller } from "../lib/api/client";
import { route } from "../lib/route.ts";

export type Role = Caller["role"];
export type Place = {
  href: string;
  label: string;
  icon: IconName;
  /** Who sees it; left out, everyone with a role. */
  for?: Role[];
  /** Other sections that belong to this place (its tab is marked there too). */
  also?: string[];
  /** A word people may search for. */
  words?: string;
};
/** An area of the sidebar: its tabs are its views, for whom the area is unless one says so itself. */
export type Area = Place & { tabs: Place[] };

const runs: Role[] = ["admin", "manager", "auditor", "viewer"];
const oversees: Role[] = ["admin", "auditor"];
const admin: Role[] = ["admin"];

// Pages everyone has, a person without a role too.
const personal = ["/all", "/guide", "/assistant", "/own", "/devices", "/me"];
// A section that belongs to a tab and is for fewer people than it.
const fewer: Record<string, Role[]> = { "/jobs": admin };

const areas: (Area | string)[] = [
  "Manage",
  {
    href: "/apps",
    label: "Apps",
    icon: "apps",
    words: "programs software",
    tabs: [
      { href: "/apps", label: "Your apps", icon: "apps", also: ["/jobs"], words: "programs running open" },
      { href: "/catalog", label: "Catalog", icon: "plus", for: admin, also: ["/deploys"], words: "install new software" },
    ],
  },
  {
    href: "/team",
    label: "Team and access",
    icon: "team",
    for: oversees,
    words: "people",
    tabs: [
      { href: "/team", label: "Team", icon: "team", words: "people invite users groups" },
      { href: "/access", label: "Access", icon: "key", words: "rights roles who may sign-in" },
      { href: "/devices", label: "Devices", icon: "desktop", words: "computers laptops encrypted up to date" },
    ],
  },
  "Automated",
  { href: "/backups", label: "Backups", icon: "backup", words: "restore bring back copies", tabs: [] },
  {
    href: "/security",
    label: "Security and updates",
    icon: "sec",
    for: oversees,
    words: "protection",
    tabs: [
      { href: "/security", label: "Security", icon: "sec", words: "attacks protection code phone second factor" },
      { href: "/updates", label: "Updates", icon: "up", words: "versions patches" },
      { href: "/in-and-out", label: "Network", icon: "globe", words: "in and out firewall boundary outside traffic" },
      { href: "/malware", label: "Malware", icon: "shield", for: admin, words: "virus quarantine scanner sensor" },
      { href: "/audit", label: "Audit log", icon: "log", words: "who did what record" },
      { href: "/evidence", label: "Evidence", icon: "shield", for: admin, words: "audit auditor proof compliance soc iso certification download" },
      { href: "/privacy", label: "Data protection", icon: "lock", words: "gdpr dsgvo privacy record of processing contracts officer authority personal data" },
    ],
  },
  {
    href: "/storage",
    label: "Machines and storage",
    icon: "server",
    words: "disk space",
    tabs: [
      { href: "/storage", label: "Storage", icon: "cloud", words: "disk space full" },
      { href: "/databases", label: "Databases", icon: "db", for: admin, words: "sql postgres" },
      { href: "/machines", label: "Machines", icon: "server", words: "servers nodes" },
    ],
  },
  {
    href: "/addresses",
    label: "Addresses and mail",
    icon: "mail",
    for: admin,
    words: "domain",
    tabs: [
      { href: "/addresses", label: "Addresses", icon: "globe", words: "domain dns certificates" },
      { href: "/mail", label: "Mail", icon: "mail", words: "mailboxes spam" },
    ],
  },
  {
    href: "/ai",
    label: "AI",
    icon: "ai",
    for: admin,
    words: "models",
    tabs: [
      { href: "/ai", label: "AI", icon: "ai", words: "models budget providers spend" },
      { href: "/agents", label: "Agents", icon: "robot", words: "tasks work memory" },
    ],
  },
];

/** The areas, in the sidebar's order, under their group labels. */
export const AREAS: (Area | string)[] = areas.map((a) => (typeof a === "string" ? a : { ...a, tabs: a.tabs.map((t) => ({ ...t, for: t.for ?? (personal.includes(t.href) ? undefined : a.for) })) }));

/** The tabs over Start. */
export const START_TABS: Place[] = [
  { href: "/", label: "Overview", icon: "home" },
  { href: "/changes", label: "Changes", icon: "log", words: "history approvals" },
  { href: "/map", label: "Map", icon: "map", for: admin, words: "how it fits together" },
  { href: "/knowledge", label: "Knowledge", icon: "know", words: "documents search" },
];

/** Settings: the person's own page, for everyone. */
export const SETTINGS: Place = { href: "/me", label: "Settings", icon: "set", words: "you profile assistant own apps sign out appearance" };

/** The way here from Microsoft 365 or Google Workspace (E-960): done once, so it takes no place in the side bar. */
export const MOVE: Place = { href: "/move", label: "Bring your company here", icon: "login", for: admin, words: "move microsoft 365 google workspace outlook exchange gmail onedrive sharepoint drive teams migrate migration import switch from" };

/** Everything there is, on one screen of a phone (E-1613): its bar has room for the few places people open most. */
export const ALL: Place = { href: "/all", label: "All", icon: "dots", words: "menu overview everything" };
const GUIDE: Place = { href: "/guide", label: "Guide", icon: "book" };
const ASSISTANT: Place = { href: "/assistant", label: "Your assistant", icon: "ai" };
const OWN: Place = { href: "/own", label: "Your own apps", icon: "wrench" };
/** The places of the role as signs under four headings, by what people look for and not by the areas of the side bar. */
export function everything(role: Role): { name: string; places: Place[] }[] {
  const of = (...hrefs: string[]) => hrefs.map((h) => pages.find((p) => p.href === h)).filter((p): p is Place => !!p && visible(p, role));
  return [
    { name: "Company", places: of("/apps", "/catalog", "/team", "/access", "/devices", "/mail", "/addresses", "/knowledge") },
    { name: "Security", places: of("/backups", "/security", "/updates", "/changes", "/in-and-out", "/malware", "/audit", "/privacy", "/evidence") },
    { name: "Machines and AI", places: of("/storage", "/machines", "/databases", "/map", "/ai", "/agents") },
    { name: "You", places: [...of("/own", "/assistant", "/guide"), SETTINGS] },
  ].filter((g) => g.places.length);
}
/** The bar of a phone, beside the agent in its middle: at most two on each side. */
export function bar(role: Role): Place[] {
  const start: Place = { href: "/", label: "Start", icon: "home" };
  const [apps, team] = role === "none" ? [OWN, GUIDE] : [{ href: "/apps", label: "Apps", icon: "apps" } as Place, pages.find((p) => p.href === "/team" && visible(p, role)) ?? ({ href: "/changes", label: "Changes", icon: "log" } as Place)];
  return [start, apps, team, ALL];
}

export const visible = (p: Place, role: Role) => (p.for ?? (personal.includes(p.href) ? [...runs, "none"] : runs)).includes(role);

/** Who has a conversation of their own with the agents (E-892): everyone but the support an admin let in. */
export const asks = (role: Role) => role === "none" || runs.includes(role);

/** Whether the console has the page at href for someone of role: the router asks it, and a way that ends at a closed door is none. */
export const opens = (href: string, role: Role) => {
  const p = placeOf(href);
  return !!p && (whose(href)?.includes(role) ?? visible(p, role));
};
/** Whose page it is, where it is not everybody's who runs something here. */
export const whose = (href: string) => fewer[route(href).section] ?? placeOf(href)?.for;

/** The area a path lies in, with the tabs the role sees. */
export function areaOf(path: string, role: Role): Area | undefined {
  const s = route(path).section;
  for (const a of AREAS) {
    if (typeof a === "string" || !visible(a, role)) continue;
    const tabs = a.tabs.filter((t) => visible(t, role));
    if (s === a.href || tabs.some((t) => t.href === s || t.also?.includes(s))) return { ...a, tabs };
  }
}

/** The place a path opens. */
export function placeOf(path: string): Place | undefined {
  const areas = AREAS.filter((a): a is Area => typeof a !== "string");
  const own: Place[] = [{ href: "/setup", label: "Set up your cell", icon: "todo" }, GUIDE, ASSISTANT, OWN, ALL, MOVE, SETTINGS];
  return [...START_TABS, ...areas.flatMap((a) => a.tabs), ...areas, ...own].find((t) => at(t, path));
}
/** The sign of the page a path opens, for the light it opens with. */
export const signOf = (path: string): IconName => placeOf(path)?.icon ?? "home";

/** Whether the path belongs to the place (a tab, a Start tab). */
export function at(p: Place, path: string) {
  const s = route(path).section;
  return p.href === "/" ? s === "/" : s === p.href || !!p.also?.includes(s);
}

/** Every page with a sign of its own. */
const pages: Place[] = [...START_TABS, ...AREAS.flatMap((a): Place[] => (typeof a === "string" ? [] : a.tabs.length ? a.tabs : [a])), OWN, ASSISTANT, GUIDE];
