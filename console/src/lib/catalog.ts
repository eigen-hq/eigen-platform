// The catalog in order (E-577): which apps bring something the company does
// not have yet. Pure, for the tests.
import type { components } from "./api/schema";

type S = components["schemas"];
type Entry = S["CatalogEntry"];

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
