// The guide names its pages' icons in the console's older set; the pages
// draw them with the design's icons, the nearest one each.
import type { IconName } from "@cell/ui/icons";

const NEAR: Record<string, IconName> = {
  agents: "robot",
  alert: "warn",
  apps: "apps",
  backups: "backup",
  bolt: "spark",
  book: "book",
  branch: "net",
  building: "home",
  cell: "server",
  changes: "log",
  check: "check",
  clock: "log",
  code: "tools",
  database: "db",
  disk: "db",
  download: "cloud",
  draft: "todo",
  external: "go",
  eye: "eye",
  file: "files",
  globe: "globe",
  key: "key",
  layers: "files",
  lock: "lock",
  logs: "log",
  mail: "mail",
  mobile: "phone",
  overview: "home",
  pulse: "info",
  restart: "reset",
  restore: "undo",
  search: "search",
  server: "server",
  shield: "shield",
  spark: "spark",
  sun: "sun",
  trash: "x",
  user: "user",
  users: "team",
};

/** The design's icon for one of the guide's. */
export const icon = (name: string): IconName => NEAR[name] ?? "book";

/** Each area of the guide by its icon. */
export const AREA: Record<string, IconName> = {
  "Get started": "home",
  "How it works": "book",
  "People and sign-in": "team",
  Apps: "apps",
  "Data and backups": "backup",
  "Agents and changes": "robot",
  "AI models": "ai",
  Mail: "mail",
  "Machines and health": "server",
  Reference: "info",
};
