// What an ask is about (E-628): the one place that knows which read of the
// API answers for a page of the console and for the item its address names.
// The page an ask starts on becomes the item the agent reads first, and a
// task finds the way back to it. A new area is one line here.
import type { components } from "./api/schema";
import { itemPath, route } from "./route.ts";

export type About = components["schemas"]["TaskAbout"];
/** An item with the app it belongs to, as a new task takes them. */
export type Bound = { about: About; app?: string };

/** How an area reads: as a whole, and one of its items by a parameter (param) or as an entry of the answer (by). */
type Read = { all: string; one?: string; param?: string; by?: string; app?: boolean };

export const READS: Record<string, Read> = {
  "/apps": { all: "listApps", one: "getApp", param: "name", app: true },
  "/catalog": { all: "listCatalog" },
  "/team": { all: "listUsers", one: "listUsers", by: "username" },
  "/access": { all: "listGroups", one: "listGroups", by: "name" },
  "/backups": { all: "listAllBackups", one: "listBackups", param: "name", app: true },
  "/storage": { all: "getStorage", one: "getStorage", by: "app", app: true },
  "/databases": { all: "listDatabases", one: "listDatabases", by: "app", app: true },
  "/machines": { all: "listNodes", one: "listNodes", by: "name" },
  "/devices": { all: "listDevices" },
  "/malware": { all: "getQuarantine", one: "getQuarantine", by: "id" },
  "/changes": { all: "listChanges", one: "getChange", param: "name" },
  "/security": { all: "getProtection" },
  "/addresses": { all: "getDNS" },
  "/mail": { all: "getMail" },
  "/ai": { all: "getModels" },
  "/evidence": { all: "getEvidence" },
  "/privacy": { all: "getProcessing" },
};

/** The item a path names: an app's part belongs to the app, a deeper address elsewhere is none. */
function named(path: string) {
  const { section, rest } = route(path);
  const read = READS[section];
  const name = section === "/apps" ? rest?.split("/")[0] : rest;
  return { section, read, name: name && !name.includes("/") ? name : undefined, deeper: !!rest };
}

/** What a question from this path is about: its item, or the whole area where that is meant too. */
export function boundTo(path: string, title: string, area = false): Bound | undefined {
  const { read, name, deeper } = named(path);
  const words = [...(title.trim() || name || "")].slice(0, 200).join("");
  if (!read || !words) return undefined;
  if (read.one && name) {
    const about: About = { operation: read.one, title: words, ...(read.param ? { params: { [read.param]: name } } : { item: name, by: read.by }) };
    return { about, ...(read.app && { app: name }) };
  }
  return area && !deeper ? { about: { operation: read.all, title: words } } : undefined;
}

/** Where the console shows what a task is about; undefined for a read no page shows. */
export function pathOf(about: About): string | undefined {
  for (const [section, read] of Object.entries(READS)) {
    const name = read.param ? about.params?.[read.param] : about.item;
    if (read.one === about.operation && name && (read.param || read.by === (about.by ?? "name"))) return itemPath(section, name);
    if (read.all === about.operation && !about.item) return section;
  }
  return undefined;
}
