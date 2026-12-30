// The apps on their way (E-1827), as numbers: each a box of the same size on
// one plate, filled as far as it has come. Pure.
import { seen, TURN } from "../../ds/viz/view.ts";

export type Crate = { key: string; x: number; z: number; r: number; d: number; h: number; /** 0 to 1. */ full: number };
export type Yard = { a: number; b: number; crates: Crate[] };
export const PLATE = 13, EDGE = 20;
const AIR = 26, ROW = 4;

/** Up to four side by side, more in rows behind each other, as large as there is room. */
export function yard(apps: { key: string; full: number }[], wide: number, most = 48): Yard {
  const n = apps.length, rows = Math.max(1, Math.ceil(n / ROW)), cols = Math.max(1, Math.ceil(n / rows));
  const put = (r: number): Yard => {
    const s = 2 * r, stepX = s + AIR + r * Math.sin(TURN) * 0.6, stepZ = s * 1.75;
    const a = s + (cols - 1) * stepX + 2 * EDGE, b = s + (rows - 1) * stepZ + 2 * EDGE;
    return {
      a: Math.max(a, b * 1.25),
      b,
      crates: apps.map((o, i) => {
        const row = Math.floor(i / cols), last = Math.min(cols, n - row * cols);
        return { key: o.key, x: ((i % cols) - (last - 1) / 2) * stepX, z: (row - (rows - 1) / 2) * stepZ, r, d: s, h: r * 1.7, full: Math.min(1, Math.max(0.06, o.full)) };
      }),
    };
  };
  let r = most, y = put(r);
  while (r > 12 && seen(y.a, y.b, 0).w > wide) y = put((r -= 1));
  return y;
}
