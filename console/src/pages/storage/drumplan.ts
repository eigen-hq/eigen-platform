// The databases as drums on their server (E-1820), as numbers: where each
// stands and how large it is. The volume is the room it has, the light in it
// is what is used, and all servers of a picture share one scale. Pure.
import { seen } from "../../ds/viz/view.ts";

export type Barrel = { key: string; /** How much room it has, and how much of it is used; undefined where nobody measures it. */ room: number; used?: number; /** It stands for several small ones: behind, where it hides nothing. */ back?: boolean };
export type Drum = { key: string; x: number; z: number; r: number; h: number; /** 0 to 1. */ full?: number };
export type Board = { a: number; b: number; drums: Drum[] };
/** The edge of the plate, the room between two drums, and how high a drum is for its width. */
export const EDGE = 13, BETWEEN = 14, TALL = 2.15, PLATE = 13;
const LEAST = 12;

/** The drums of each server on their plates; every plate is as large as the fullest one needs, and it is as wide as there is room. */
export function boards(servers: Barrel[][], room: number, most = 46): Board[] {
  const top = Math.max(1, ...servers.flatMap((s) => s.map((d) => d.room)));
  const put = (max: number) => {
    const rows = servers.map((s) => {
      const large = s.filter((d) => !d.back).toSorted((x, y) => y.room - x.room);
      const all = large.toSpliced(Math.ceil(s.length / 2) - 1, 0, ...s.filter((d) => d.back)).map((d) => ({ ...d, r: Math.max(LEAST, max * Math.cbrt(d.room / top)) }));
      // The large ones stand behind, so that nothing hides another.
      return all.length <= 3 ? [all] : [all.slice(0, Math.ceil(all.length / 2)), all.slice(Math.ceil(all.length / 2))];
    });
    const wide = (r: { r: number }[]) => r.reduce((n, d) => n + 2 * d.r, 0) + Math.max(0, r.length - 1) * BETWEEN, deep = (r: { r: number }[]) => 2 * Math.max(0, ...r.map((d) => d.r));
    const a = Math.max(120, ...rows.flatMap((s) => s.map(wide))) + 2 * EDGE;
    const b = Math.max(70, ...rows.map((s) => s.reduce((n, r) => n + deep(r), 0) + (s.length - 1) * BETWEEN * 2.2)) + 2 * EDGE;
    return { rows, wide, deep, a, b };
  };
  let max = most, p = put(max);
  while (max > LEAST && seen(p.a, p.b, 0).w > room) p = put((max -= 1));
  return p.rows.map((rows) => {
    const need = rows.reduce((n, r) => n + p.deep(r), 0) + (rows.length - 1) * BETWEEN * 2.2, drums: Drum[] = [];
    let z = -need / 2;
    for (const r of rows) {
      // What is over goes between them, so that a row fills its plate.
      const free = Math.max(0, p.a - 2 * EDGE - p.wide(r)), gap = BETWEEN + Math.min(16, r.length > 1 ? free / (r.length - 1) : 0);
      let x = -(p.wide(r) + (gap - BETWEEN) * (r.length - 1)) / 2;
      for (const d of r) {
        drums.push({ key: d.key, x: x + d.r, z: z + p.deep(r) / 2, r: d.r, h: d.r * TALL, full: d.used === undefined || !d.room ? undefined : Math.min(1, d.used / d.room) });
        x += 2 * d.r + gap;
      }
      z += p.deep(r) + BETWEEN * 2.2;
    }
    return { a: p.a, b: p.b, drums };
  });
}
