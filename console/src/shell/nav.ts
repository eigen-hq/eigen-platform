// Where the console's places are and who sees them (E-548). The sidebar, the
// tabs, the search and the routing all read this one table, so moving a
// page is one line here.
import type { IconName } from "../ds/icons";
import type { Caller } from "../lib/api/client";
import { route } from "../lib/route";

export type Role = Caller["role"];
export type Place = {
  href: string;
  label: string;
  icon: IconName;
  /** Who sees it; left out, everyone with a role. */
  for?: Role[];
  /** Other sections that belong to this place (the sidebar marks it there too). */
  also?: string[];
  /** A word people may search for. */
  words?: string;
};

const runs: Role[] = ["admin", "manager", "auditor", "viewer"];
const oversees: Role[] = ["admin", "auditor"];

/** The sidebar: Start, what the company manages, what runs by itself. */
export const SIDEBAR: (Place | string)[] = [
  { href: "/", label: "Start", icon: "home", also: ["/changes", "/map", "/knowledge"], words: "overview home" },
  "You manage",
  { href: "/apps", label: "Apps", icon: "apps", also: ["/catalog", "/deploys", "/malware"], words: "programs software catalog install" },
  { href: "/organization", label: "Team and access", icon: "team", for: oversees, words: "people groups sign-in users" },
  "Runs by itself",
  { href: "/backups", label: "Backups", icon: "backup", words: "restore copies" },
  { href: "/in-and-out", label: "Security", icon: "sec", for: oversees, words: "attacks protection sign-ins firewall" },
  { href: "/machines", label: "Machines and storage", icon: "server", words: "servers disk storage" },
  { href: "/organization#h-mail", label: "Addresses and mail", icon: "mail", for: oversees, words: "domain dns mailboxes" },
  { href: "/organization#h-models", label: "AI", icon: "ai", for: oversees, words: "models budget providers" },
];

/** The tabs over Start. */
export const START_TABS: Place[] = [
  { href: "/", label: "Overview", icon: "home" },
  { href: "/changes", label: "Changes", icon: "log", words: "history approvals" },
  { href: "/map", label: "Map", icon: "map", for: ["admin"], words: "how it fits together" },
  { href: "/knowledge", label: "Knowledge", icon: "know", words: "documents search" },
];

/** Behind the avatar: the person's own things and the rest of the cell. */
export const ACCOUNT: Place[] = [
  { href: "/agents", label: "Agents", icon: "robot", for: ["admin"], words: "tasks work" },
  { href: "/guide", label: "Guide", icon: "book", words: "help how to" },
  { href: "/assistant", label: "Your assistant", icon: "spark" },
  { href: "/own", label: "Your own apps", icon: "apps" },
  { href: "/audit", label: "Audit log", icon: "log", for: oversees, words: "who did what" },
];

export const visible = (p: Place, role: Role) => (p.for ?? (p.href === "/guide" || p.href === "/assistant" || p.href === "/own" ? [...runs, "none"] : runs)).includes(role);

/** Whether the path belongs to the place. */
export function at(p: Place, path: string) {
  if (p.href.includes("#")) return false; // a section of another place: that place is marked
  const s = route(path).section;
  return p.href === "/" ? s === "/" || !!p.also?.includes(s) : s === p.href || !!p.also?.includes(s);
}
