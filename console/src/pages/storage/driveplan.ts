// A disk as it is drawn (E-1770): how large it is and what lies where in it,
// as numbers. The area is the amount: the whole tray is the disk, the lit
// part is what is used, and each app covers what it takes. Pure.
import { layApps, type Lies, type Tile } from "./disklay.ts";

/** How the camera looks at every picture of ours: from above and a little from the side. */
export const TURN = (32 * Math.PI) / 180, RISE = (40 * Math.PI) / 180;
/** The case around the disk, and how high things stand, in pixels. */
export const RIM = 7, CASE = 24, DEEP = 9, FILL = 14, BLOCK = 30, PAD = 5, GAP = 3;
const RATIO = 1.5;

/** How wide and high something of this ground and height is on the screen. */
export const seen = (a: number, b: number, high: number) => ({
  w: a * Math.cos(TURN) + b * Math.sin(TURN),
  h: (a * Math.sin(TURN) + b * Math.cos(TURN)) * Math.sin(RISE) + high * Math.cos(RISE),
});
/** Every disk's ground, all to one scale; the largest is as wide as there is room. None gets so small that one no longer sees into it. */
export function grounds(sizes: number[], room: number, most = 460): { a: number; b: number }[] {
  const top = Math.max(...sizes, 1), wide = seen(1, 1 / RATIO, 0).w;
  const full = Math.min(most, (room - 2 * RIM * wide - 24) / wide);
  return sizes.map((s) => {
    const a = Math.max(84, full * Math.sqrt(s / top));
    return { a, b: a / RATIO };
  });
}

export type Plan = { /** What is used: from the left edge to here, inside the pad. */ level: number; /** The apps' own corner at the front. */ aw: number; ah: number; tiles: Tile[] };
/** What lies in a disk of this ground: the apps in the front corner, the system around them, and the rest is free. */
export function plan(a: number, b: number, size: number, used: number, lies: Lies[]): Plan {
  const w = a - 2 * PAD, h = b - 2 * PAD, level = Math.max(used > 0 ? 10 : 0, w * Math.min(1, used / size));
  const sum = lies.reduce((n, l) => n + l.value, 0);
  if (!sum || level < 30) return { level, aw: 0, ah: 0, tiles: [] };
  const area = Math.min((Math.min(sum, used) / size) * w * h, level * h);
  let ah = Math.min(h, Math.max(28, Math.sqrt(area / 1.5))), aw = Math.max(28, area / ah);
  // Where the lit part is narrow they fill its whole front.
  if (aw > level - 22) {
    aw = level;
    ah = Math.min(h, Math.max(28, area / aw));
  }
  if (ah > h - 22) {
    ah = h;
    aw = Math.min(level, area / h);
  }
  return { level, aw, ah, tiles: layApps(lies, aw, ah, 17) };
}

/** Where a point of the tray's top is on the screen, as a CSS matrix: what is written on it lies on it. */
export function lying(turn: number, x: number, up: number, z: number, cx: number, cy: number): string {
  const c = Math.cos(turn), s = Math.sin(turn), e = Math.sin(RISE);
  const X = cx + x * c + z * s, Y = cy + (z * c - x * s) * e - up * Math.cos(RISE);
  return "matrix(" + [c, -s * e, s, c * e, X, Y].map((n) => n.toFixed(4)).join() + ")";
}
