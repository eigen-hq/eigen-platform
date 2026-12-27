// What the pages of apps, catalog, installs, team and access play beyond
// the cell's data (E-577): which software does a job somebody names, and a
// catalog entry's whole manifest with what its containers ask for.
import type { components } from "../src/lib/api/schema";
import { asked } from "./capabilities.ts";
import type { Cell } from "./data.ts";

type S = components["schemas"];
const MEMORY: Record<string, string> = { bookstack: "128Mi", etherpad: "128Mi", forgejo: "288Mi", hedgedoc: "192Mi", hermes: "512Mi", memos: "64Mi", nextcloud: "384Mi", "uptime-kuma": "128Mi", vikunja: "96Mi" };

/** What does the job the text names: the apps that run, then the catalog's. */
function software(c: Cell, text: string): S["Software"][] {
  const ids = asked(text);
  const said = text.trim().toLowerCase();
  const hit = (name: string, title: string, jobs: S["AppJob"][]) => jobs.some((j) => ids.includes(j.capability)) || [name, title.toLowerCase()].some((x) => said.includes(x));
  const runs = c.apps.filter((a) => !a.owner && !a.copyOf && hit(a.name, a.title || a.name, c.purposes?.[a.name]?.capabilities ?? []));
  return [
    ...runs.map((a) => ({ state: "open" as const, name: a.name, title: a.title || a.name, url: a.url, capabilities: c.purposes?.[a.name]?.capabilities ?? [] })),
    ...c.catalog.filter((e) => !e.perPerson && !c.apps.some((a) => a.name === e.name) && hit(e.name, e.title, e.capabilities)).map((e) => ({ state: "available" as const, name: e.name, title: e.title, description: e.description, capabilities: e.capabilities, ask: { kind: "app" as const, for: "me" as const, catalog: e.name } })),
  ];
}

/** Answers these paths; undefined for any other. */
export function shelf(c: Cell, method: string, a: string, b: string | undefined, query: URLSearchParams): { answer: unknown } | undefined {
  if (method !== "GET") return undefined;
  if (a === "me" && b === "software") return { answer: { items: software(c, query.get("for") ?? ""), audiences: [{ for: "everyone", title: "Everyone" }], ask: { kind: "app", what: query.get("for") ?? "" } } };
  const e = a === "catalog" && b ? c.catalog.find((x) => x.name === b) : undefined;
  if (e) return { answer: { ...e, manifest: { ...(e.manifest ?? {}), containers: [{ name: "app", resources: { requests: { memory: MEMORY[e.name] ?? "128Mi" } } }] } } };
  return undefined;
}
