// The machines' disks as they stand (E-1760): which app lies on which, and where
// in it. Pure.
import type { components } from "../../lib/api/schema";
import { treemap } from "../../lib/treemap.ts";

type S = components["schemas"];

export type Lies = { key: string; value: number };

/** What lies on which disk, as the cell says it (E-1825). Where it cannot: an app's files and database on every machine that holds a copy, its objects where the cell's file storage is.
 * What nobody can place stays out, and so counts to the rest. */
export function onDisks(nodes: Pick<S["Node"], "name" | "apps">[], apps: Pick<S["App"], "name" | "data">[], use: S["Storage"] | undefined, taking: S["Storage"]["apps"]): Map<string, Lies[]> {
  const out = new Map<string, Map<string, number>>(nodes.map((n) => [n.name, new Map()]));
  const only = nodes.length === 1 ? nodes[0]!.name : "";
  const put = (node: string, key: string, bytes: number) => {
    const at = out.get(node);
    if (at && bytes > 0) at.set(key, (at.get(key) ?? 0) + bytes);
  };
  for (const u of taking) {
    if (u.on?.length) {
      for (const o of u.on) put(only || o.machine, `app:${u.app}`, o.bytes);
      continue;
    }
    const kept = use?.files?.apps.find((x) => x.app === u.app)?.bytes ?? 0;
    const held = apps.find((a) => a.name === u.app)?.data?.machines?.filter((m) => out.has(m)) ?? [];
    const on = only ? [only] : held.length ? held : nodes.filter((n) => n.apps.includes(u.app)).map((n) => n.name).slice(0, 1);
    for (const m of on) put(m, `app:${u.app}`, Math.max(0, u.files + u.database - kept) / on.length);
    if (kept) put(only || use!.files!.machine, `app:${u.app}`, kept);
  }
  for (const o of use?.assistants?.on ?? []) put(only || o.machine, "assistants", o.bytes);
  if (only) for (const l of use?.leftovers ?? []) put(only, `left:${l.app}`, l.size);
  return new Map([...out].map(([n, m]) => [n, [...m].map(([key, value]) => ({ key, value })).sort((a, b) => b.value - a.value)]));
}

export type Tile = { key: string; value: number; x: number; y: number; w: number; h: number; /** Those that lie in it together. */ of?: string[] };

/** What the apps take, laid out: each as large as what it takes, at most so many by themselves and the small ones together, until each has a side of at least LEAST. */
export function layApps(lies: Lies[], w: number, h: number, LEAST = 26, most = Infinity): Tile[] {
  const sum = lies.reduce((n, l) => n + l.value, 0);
  if (w <= 0 || h <= 0 || sum <= 0) return [];
  const all = lies.toSorted((a, b) => b.value - a.value);
  let tiles: Tile[] = [];
  for (let own = all.length <= most + 1 ? all.length : most; own >= 0; own--) {
    // One alone goes by its own name.
    if (own === all.length - 1) continue;
    const few = all.slice(own), items = [...all.slice(0, own), ...(few.length ? [{ key: "small", value: few.reduce((n, l) => n + l.value, 0) }] : [])];
    // A narrow one gets more than its due, as long as that takes no more than a third of the picture.
    for (const more of [1, 2, 2.5, 4, 8]) {
      const least = ((more * LEAST ** 2) / (w * h)) * sum, drawn = items.map((i) => ({ key: i.key, value: Math.max(i.value, least) }));
      if (more > 1 && drawn.reduce((n, i) => n + i.value, 0) > sum * 1.33) break;
      tiles = treemap(drawn, w, h).map((b) => ({
        ...b,
        value: items.find((i) => i.key === b.key)!.value,
        ...(b.key === "small" ? { of: few.map((l) => l.key.slice(l.key.indexOf(":") + 1)) } : {}),
      }));
      if (tiles.every((t) => t.w >= LEAST && t.h >= LEAST)) return tiles;
    }
  }
  return tiles;
}
