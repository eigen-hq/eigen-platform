// What an app looks like, to leaf through before one gets it: the files under
// pictures/<its name in the catalog>, in the order of their names. An app without
// any shows none.
import { sketches } from "./sketches";

const files = import.meta.glob<string>("./pictures/*/*.{avif,webp}", { eager: true, query: "?url", import: "default" });

export function pictures(name: string): string[] {
  const own = Object.keys(files).filter((f) => f.startsWith(`./pictures/${name}/`)).sort().map((f) => files[f]!);
  // Only the made-up cell draws some, so the place they take can be looked at.
  return own.length || import.meta.env.MODE !== "mock" ? own : sketches;
}
