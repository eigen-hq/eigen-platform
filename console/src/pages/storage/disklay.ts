// The machines' disks as they stand (E-1760): how large each is drawn, which
// app lies on which, and where in it. Pure.
import type { components } from "../../lib/api/schema";
import { treemap } from "../../lib/treemap.ts";

type S = components["schemas"];

/** Each disk as drawn, area is amount. Side by side they are equally high and as wide as they are large; where one would get too narrow
 * they stand in columns, equally wide and as high as they are large. */
export function drawnDisks(sizes: number[], w: number, high: number, gap: number): { w: number; h: number }[] {
  const all = sizes.reduce((a, b) => a + b, 0), top = Math.max(...sizes, 1), room = w - gap * (sizes.length - 1);
  if (sizes.every((s) => (s / all) * room >= 140)) return sizes.map((s) => ({ w: Math.floor((s / all) * room), h: high }));
  const cols = Math.min(sizes.length, Math.max(1, Math.floor((w + gap) / (240 + gap))));
  const col = Math.floor((w - gap * (cols - 1)) / cols);
  return sizes.map((s) => ({ w: col, h: Math.max(48, Math.round((s / top) * high)) }));
}

export type Lies = { key: string; value: number };

/** What lies on which disk: an app's files and database on every machine that holds a copy, its objects where the cell's file storage is.
 * What nobody can place stays out, and so counts to the rest. */
export function onDisks(nodes: Pick<S["Node"], "name" | "apps">[], apps: Pick<S["App"], "name" | "data">[], use: S["Storage"] | undefined, taking: S["Storage"]["apps"]): Map<string, Lies[]> {
  const out = new Map<string, Map<string, number>>(nodes.map((n) => [n.name, new Map()]));
  const only = nodes.length === 1 ? nodes[0]!.name : "";
  const put = (node: string, key: string, bytes: number) => {
    const at = out.get(node);
    if (at && bytes > 0) at.set(key, (at.get(key) ?? 0) + bytes);
  };
  for (const u of taking) {
    const kept = use?.files?.apps.find((x) => x.app === u.app)?.bytes ?? 0;
    const held = apps.find((a) => a.name === u.app)?.data?.machines?.filter((m) => out.has(m)) ?? [];
    const on = only ? [only] : held.length ? held : nodes.filter((n) => n.apps.includes(u.app)).map((n) => n.name).slice(0, 1);
    for (const m of on) put(m, `app:${u.app}`, Math.max(0, u.files + u.database - kept) / on.length);
    if (kept) put(only || use!.files!.machine, `app:${u.app}`, kept);
  }
  if (only) for (const l of use?.leftovers ?? []) put(only, `left:${l.app}`, l.size);
  return new Map([...out].map(([n, m]) => [n, [...m].map(([key, value]) => ({ key, value })).sort((a, b) => b.value - a.value)]));
}

export type Tile = { key: string; value: number; x: number; y: number; w: number; h: number; /** Those that lie in it together. */ of?: string[] };
/** The smallest side a square of its own has, so a finger meets it. */
const LEAST = 26;

/** The apps of each disk up close: as wide as the disk, and as high as what they take, one scale for all of them. */
export function closeUp(sums: number[], widths: number[], high: number): number[] {
  const top = Math.max(...sums.map((s, i) => s / (widths[i] || 1)), 0);
  return sums.map((s, i) => (s > 0 && top > 0 ? Math.max(44, Math.round((s / widths[i]! / top) * high)) : 0));
}

/** The apps' part in the disk itself, at the disk's scale: a block that lies on its ground. */
export function block(bytes: number, disk: number, w: number, h: number, level: number): { w: number; h: number } {
  const area = (Math.max(0, bytes) / disk) * w * h, high = Math.min(level, Math.sqrt(area / 1.8));
  return { w: Math.min(w, Math.max(6, high ? area / high : 0)), h: Math.max(4, high) };
}

/** What the apps take, laid out: each as large as what it takes, the small ones together. */
export function layApps(lies: Lies[], w: number, h: number): Tile[] {
  const sum = lies.reduce((n, l) => n + l.value, 0);
  if (w <= 0 || h <= 0 || sum <= 0) return [];
  const own = lies.filter((l) => (l.value / sum) * w * h >= LEAST ** 2);
  const few = lies.length - own.length === 1 ? [] : lies.filter((l) => !own.includes(l)), rest = few.reduce((n, l) => n + l.value, 0);
  const least = (LEAST ** 2 / (w * h)) * sum;
  // Together they are at least large enough to be met; one alone too small is drawn at the least as well.
  const items = [...own, ...(few.length ? [{ key: "small", value: rest }] : lies.filter((l) => !own.includes(l)))];
  const value = new Map(items.map((i) => [i.key, i.value]));
  return treemap(items.map((i) => ({ key: i.key, value: Math.max(i.value, least) })), w, h).map((b) => ({ ...b, value: value.get(b.key)!, ...(b.key === "small" ? { of: few.map((l) => l.key.slice(l.key.indexOf(":") + 1)) } : {}) }));
}
