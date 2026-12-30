// Where everything stands while a cell moves (E-1864): the old server with
// its apps, the new one with a free place for each. Pure, so the page can
// write on the ground before it is drawn.
import { seen } from "../../ds/viz/view";

export type Spot = { key: string; /** Where it stands on its server, from the middle. */ x: number; z: number };
export type Shift = { k: number; /** One server's edge. */ a: number; b: number; tile: number; from: number; to: number; spots: Spot[]; width: number; high: number };
export const UP = 14, APP = 14;
const T = 44, GAP = 13, EDGE = 17;

export function shiftAt(wide: number, keys: string[]): Shift {
  const n = Math.max(1, keys.length), cols = Math.ceil(Math.sqrt(n)), rows = Math.ceil(n / cols), size = (m: number) => m * (T + GAP) - GAP + 2 * EDGE;
  const a = Math.max(120, size(cols)), b = Math.max(120, size(rows)), way = 74;
  const all = seen(2 * a + way, b, UP + APP), k = Math.min(1.15, (wide - 24) / all.w, 330 / all.h);
  const at = (v: number) => v * k;
  const spots = keys.map((key, i): Spot => ({ key, x: at(((i % cols) - (cols - 1) / 2) * (T + GAP)), z: at((Math.floor(i / cols) - (rows - 1) / 2) * (T + GAP)) }));
  return { k, a: at(a), b: at(b), tile: at(T), from: -at((a + way) / 2), to: at((a + way) / 2), spots, width: wide, high: Math.ceil(all.h * k + 34 + 22 * k) };
}
