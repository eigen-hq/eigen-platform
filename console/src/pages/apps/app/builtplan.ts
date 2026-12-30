// An app on its server (E-1822), as numbers: the app itself and, beside it,
// the stores it keeps its data in, each as large as its room. Pure.
import { seen, TURN } from "../../../ds/viz/view.ts";

export type Room = { key: string; room: number; used?: number; /** A database: a drum. */ round?: boolean; /** It is as large as what it holds, and grows with it: full is no trouble. */ grows?: boolean };
export type Stood = { key: string; x: number; r: number; /** Its depth, where it is a box. */ d?: number; h: number; full?: number; grows?: boolean };
export type Built = { a: number; b: number; app?: { x: number; s: number }; stores: Stood[] };
export const PLATE = 13, EDGE = 20, BETWEEN = 34, AIR = 10, TILE = 17;

/** Everything in one row, the app at the left; as large as there is room for it. */
export function built(rooms: Room[], wide: number, most: number, withApp = true): Built {
  const top = Math.max(1, ...rooms.map((r) => r.room));
  const put = (max: number): Built => {
    const s = withApp ? max * 1.75 : 0;
    const sized = rooms.map((r) => {
      const k = Math.max(0.36, Math.cbrt(r.room / top)), half = max * k;
      // A box holds as much as a drum of its height: it is a little less wide.
      return { key: r.key, grows: r.grows, r: r.round ? half : half * 0.94, d: r.round ? undefined : half * 1.67, h: half * 1.85, full: r.used === undefined || !r.room ? undefined : Math.min(1, r.used / r.room) };
    });
    // As one looks at it a corner reaches further than its side: tall ones stand apart by what is seen of them.
    const reach = (o: { r: number; d?: number }) => (o.d ? o.r * Math.cos(TURN) + (o.d / 2) * Math.sin(TURN) : o.r);
    const gaps = sized.map((o, i) => (i ? Math.max(BETWEEN, (reach(sized[i - 1]!) + reach(o) + AIR) / Math.cos(TURN) - sized[i - 1]!.r - o.r) : s ? BETWEEN : 0));
    const all = s + sized.reduce((n, o, i) => n + 2 * o.r + gaps[i]!, 0);
    let x = -all / 2 + s;
    const stores = sized.map((o, i) => ((x += gaps[i]! + 2 * o.r), { ...o, x: x - o.r }));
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
