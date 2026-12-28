// How the cell's disks are (E-1333): one reading for every page that speaks
// of them, so Start, Storage and Machines never tell two stories. Pure.
import type { components } from "../../lib/api/schema";
import { daysLeft } from "../../lib/room.ts";

type S = components["schemas"];
type Node = S["Node"];

/** `images` of `used` go by themselves: old program versions, so the days leave them out. `growth` is NaN where nobody measured a pace. */
export type Fill = { pct: number; used: number; images: number; size: number; growth: number; days: number };

const fill = (size: number, used: number, images: number, growth: number): Fill => ({ pct: Math.round((100 * used) / size), used, images, size, growth, days: daysLeft(size, used - images, growth) });

/** How full the cell's disks are together: the platform's own sum where it has one, else what the machines say. The pace is what the
 * machines tell, as on their own page: the sum says 0 also where nothing was measured. */
export function fillOf(cap: S["Capacity"] | undefined, history: { used: number; size: number }[], nodes?: Node[]): Fill | null {
  const told = (nodes ?? []).filter((n) => n.disk > 0 && n.diskUsed !== undefined);
  const sum = (of: (n: Node) => number) => told.reduce((q, n) => q + of(n), 0);
  const d = cap?.disk ?? (history.length ? { ...history.at(-1)!, images: 0, growth: NaN } : told.length ? { size: sum((n) => n.disk), used: sum((n) => n.diskUsed!), images: sum((n) => n.diskImages ?? 0), growth: NaN } : undefined);
  if (!d || !d.size) return null;
  const paces = (nodes ?? []).flatMap((n) => (n.diskGrowth === undefined ? [] : [Math.max(0, n.diskGrowth)]));
  return fill(d.size, d.used, d.images, !nodes?.length ? d.growth : paces.length ? paces.reduce((a, b) => a + b, 0) : NaN);
}

/** Short of room: full within two weeks at this pace, or 85 % used, as the platform says it of each machine (`diskShort`, E-1472). */
export const tight = (f: Fill | null | undefined) => !!f && (f.days < 14 || f.pct >= 85);

/** Past this share of its disk a machine takes no new app and gives none more room (the cell's line, health.roomFull). */
const STORAGE_LINE = 0.75;

/** For how many whole days a machine's disk still takes a new app: below 0 where it does no more, Infinity where it does not grow or nobody knows. */
export function fitsFor(n: Node): number {
  const left = STORAGE_LINE * n.disk - (n.diskUsed ?? 0) + (n.diskImages ?? 0);
  return left <= 0 ? -1 : (n.diskGrowth ?? 0) > 0 ? Math.floor(left / n.diskGrowth!) : Infinity;
}

/** Whether a new app fits again once `bytes` are gone. */
export const takesAgain = (f: Fill, bytes: number) => f.used - f.images - bytes < STORAGE_LINE * f.size;

/** What the disks ask for. `short`: somebody has to act, and `days` and `pct` say how soon; `machine` is the one it is about, where the others
 * have room. `shut`: what runs goes on, but no machine takes a new app. Neither: nothing to do. */
export type Room = { fill: Fill; short: boolean; shut: boolean; days: number; pct: number; machine?: Node };

export function roomOn(cap: S["Capacity"] | undefined, history: { used: number; size: number }[], nodes: Node[]): Room | null {
  const all = fillOf(cap, history, nodes);
  if (!all) return null;
  const known = nodes.filter((n) => n.ready && !n.leaving && n.disk > 0 && n.diskUsed !== undefined);
  const shut = known.length > 0 && known.every((n) => fitsFor(n) < 1);
  if (tight(all)) return { fill: all, short: true, shut, days: all.days, pct: all.pct };
  // One machine alone may be short while the cell as a whole is not: the soonest one counts.
  const worst = known
    .map((n) => ({ n, f: fill(n.disk, n.diskUsed!, n.diskImages ?? 0, n.diskGrowth ?? NaN) }))
    .filter((x) => x.n.diskShort || tight(x.f))
    .sort((a, b) => a.f.days - b.f.days || b.f.pct - a.f.pct)[0];
  return worst ? { fill: all, short: true, shut, days: worst.f.days, pct: worst.f.pct, machine: known.length > 1 ? worst.n : undefined } : { fill: all, short: false, shut, days: all.days, pct: all.pct };
}
