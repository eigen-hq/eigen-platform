// The catalog in numbers and order (E-577): what an app asks for, and which
// apps bring something the company does not have yet. Pure, for the tests.
import type { components } from "./api/schema";
import { roomOf } from "./room.ts";

type S = components["schemas"];
type Entry = S["CatalogEntry"];

/** The memory a manifest asks for, in bytes: every container's request, wherever it stands. */
export function asksFor(manifest: unknown): number {
  if (!manifest || typeof manifest !== "object") return 0;
  if (Array.isArray(manifest)) return manifest.reduce((n: number, x) => n + asksFor(x), 0);
  const m = manifest as Record<string, unknown>;
  const own = (m.requests as { memory?: unknown } | undefined)?.memory;
  return (typeof own === "string" ? roomOf(own) : 0) + Object.entries(m).reduce((n, [k, v]) => (k === "requests" ? n : n + asksFor(v)), 0);
}

/** The jobs an entry does that none of the company's apps does yet. */
export const brings = (e: Entry, apps: S["App"][]) => {
  const has = new Set(apps.flatMap((a) => (a.purpose?.capabilities ?? []).map((j) => j.capability)));
  return e.capabilities.filter((j) => !has.has(j.capability));
};

/** The shelf's order: what brings something new first, then the rest, what is here last. */
export function shelf(entries: Entry[], apps: S["App"][], here: (e: Entry) => boolean): Entry[] {
  const rank = (e: Entry) => (here(e) ? 2 : brings(e, apps).length ? 0 : 1);
  return [...entries].sort((x, y) => rank(x) - rank(y) || x.title.localeCompare(y.title));
}
