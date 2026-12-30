// An app on its server (E-1822), as numbers: the app itself and, beside it,
// the stores it keeps its data in, each as large as its room. Pure.
import { seen } from "../../../ds/viz/view.ts";

export type Room = { key: string; room: number; used?: number; /** A database: a drum. */ round?: boolean };
export type Stood = { key: string; x: number; r: number; /** Its depth, where it is a box. */ d?: number; h: number; full?: number };
export type Built = { a: number; b: number; app?: { x: number; s: number }; stores: Stood[] };
export const PLATE = 13, EDGE = 20, BETWEEN = 34, TILE = 17;

/** Everything in one row, the app at the left; as large as there is room for it. */
export function built(rooms: Room[], wide: number, most: number, withApp = true): Built {
  const top = Math.max(1, ...rooms.map((r) => r.room));
  const put = (max: number): Built => {
    const s = withApp ? max * 1.75 : 0;
    const sized = rooms.map((r) => {
      const k = Math.max(0.36, Math.cbrt(r.room / top)), half = max * k;
      // A box holds as much as a drum of its height: it is a little less wide.
      return { key: r.key, r: r.round ? half : half * 0.94, d: r.round ? undefined : half * 1.67, h: half * 1.85, full: r.used === undefined || !r.room ? undefined : Math.min(1, r.used / r.room) };
    });
    const widths = [...(s ? [s] : []), ...sized.map((x) => 2 * x.r)], all = widths.reduce((n, w) => n + w, 0) + BETWEEN * Math.max(0, widths.length - 1);
    let x = -all / 2 + (s ? s + BETWEEN : 0);
    const stores = sized.map((o) => ((x += 2 * o.r + BETWEEN), { ...o, x: x - BETWEEN - o.r }));
    return { a: all + 2 * EDGE, b: Math.max(s, ...sized.map((o) => o.d ?? 2 * o.r), 40) + 2 * EDGE, app: s ? { x: -all / 2 + s / 2, s } : undefined, stores };
  };
  let max = most, p = put(max);
  while (max > 14 && seen(p.a, p.b, 0).w > wide) p = put((max -= 1));
  return p;
}
/** The tallest stands in the middle of the plate, not at its back edge: that much less is seen of it. */
export const seenHigh = (p: Built) => PLATE + highest(p) * 0.62;
export const middle = (p: Built) => seenHigh(p) / 2;
const highest = (p: Built) => Math.max(p.app ? TILE : 0, ...p.stores.map((s) => s.h));
/** How far apart the nights of a pile lie: never a tower. */
export const pileStep = (n: number) => Math.max(3, Math.min(9, 78 / Math.max(1, n)));
