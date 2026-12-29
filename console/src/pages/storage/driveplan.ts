// A disk as it is drawn (E-1770): how large it is and what lies where in it,
// as numbers. The area is the amount: the whole tray is the disk, the lit
// part is what is used, and each app covers what it takes. Pure.
import { layApps, type Lies, type Tile } from "./disklay.ts";

/** How the camera looks at every picture of ours: from above and a little from the side. */
export const TURN = (32 * Math.PI) / 180, RISE = (40 * Math.PI) / 180;
/** The case around the disk, and how high things stand, in pixels. */
export const RIM = 7, CASE = 28, DEEP = 14, BLOCK = 13, PAD = 2, GAP = 3;
const RATIO = 1.5;

/** How wide and high something of this ground and height is on the screen. */
export const seen = (a: number, b: number, high: number) => ({
  w: a * Math.cos(TURN) + b * Math.sin(TURN),
  h: (a * Math.sin(TURN) + b * Math.cos(TURN)) * Math.sin(RISE) + high * Math.cos(RISE),
});
/** Every disk's ground, all to one scale; the largest is as wide as there is room. None gets so small that one no longer sees it. */
export function grounds(sizes: number[], room: number, most = 460): { a: number; b: number }[] {
  const top = Math.max(...sizes, 1), wide = seen(1, 1 / RATIO, 0).w;
  const full = Math.min(most, (room - 2 * RIM * wide - 24) / wide);
  return sizes.map((s) => {
    const a = Math.max(48, full * Math.sqrt(s / top));
    return { a, b: a / RATIO };
  });
}

export type Plan = { /** What is used: from the left edge to here. */ level: number; /** How much of it, from the left, is the system. */ own: number; tiles: Tile[] };
/** What lies in a disk of this ground, from the left: the system, then the apps, each covering what it takes, up to one straight edge. The rest is free. */
export function plan(a: number, b: number, size: number, used: number, lies: Lies[], most = 4): Plan {
  const w = a - 2 * PAD, h = b - 2 * PAD, level = used > 0 ? Math.min(w, Math.max(6, (a * used) / size - PAD)) : 0;
  const sum = Math.min(used, lies.reduce((n, l) => n + l.value, 0));
  if (sum <= 0 || level < 26) return { level, own: level, tiles: [] };
  // A narrow strip of apps gets a little of the system's room, so that one can tell them apart.
  let strip = Math.max(24, (a * sum) / size);
  if (used - sum < size / 100 || level - strip < 14) strip = level;
  const tiles = layApps(lies, strip, h, 17, most).map((t) => ({ ...t, x: t.x + level - strip }));
  return { level, own: level - strip, tiles };
}

/** Where a point of the tray's top is on the screen, as a CSS matrix: what is written on it lies on it. */
export function lying(turn: number, x: number, up: number, z: number, cx: number, cy: number): string {
  const c = Math.cos(turn), s = Math.sin(turn), e = Math.sin(RISE);
  const X = cx + x * c + z * s, Y = cy + (z * c - x * s) * e - up * Math.cos(RISE);
  return "matrix(" + [c, -s * e, s, c * e, X, Y].map((n) => n.toFixed(4)).join() + ")";
}
