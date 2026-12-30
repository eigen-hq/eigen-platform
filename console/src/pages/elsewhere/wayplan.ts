// Where everything stands on the way of a mail (E-1880): the server it
// leaves, the check in front of who gets it, and them. Pure, so the page can
// write beside it before it is drawn.
import { seen, spotOf } from "../../ds/viz/view";

export type Way = { k: number; /** The ground of the server; that of who gets it is as wide and deeper: the mail lands there. */ a: number; b: number; deep: number; tile: number; from: number; stop: number; to: number; mid: number; high: number };
/** What is on its way: a mail, the page somebody opens, or a backup. */
export const MAIL = 0, PAGE = 1, BOX = 2;
export const UP = 14, APP = 16, PANE = 62;

export function wayAt(wide: number): Way {
  // It fills the width it has, up to the size it looks best at.
  const k = Math.min(1.12, Math.max(0.58, wide / 560)), a = 118 * k, b = 118 * k, deep = 172 * k, l = 176 * k;
  return { k, a, b, deep, tile: 66 * k, from: -l, stop: 34 * k, to: l, mid: 20 * k, high: Math.ceil(seen(2 * l + a, b, PANE * k).h + 46 * k) };
}
/** Where a point of it is on the picture, in pixels from its left upper corner. */
export function at(l: Way, wide: number, x: number, up: number, z: number): [number, number] {
  const [sx, sy] = spotOf(x, up, z, l.mid);
  return [wide / 2 + sx, l.high / 2 + sy];
}
/** Where the tile of who gets it stands on its ground, and where the mail comes to lie before it. */
export const placed = (l: Way) => ({ tile: -l.deep / 2 + (l.a - l.tile) / 2 + l.tile / 2, mail: l.deep / 2 - 36 * l.k });
