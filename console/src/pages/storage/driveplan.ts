// A disk as it is drawn (E-1770): how large it is and what lies where in it,
// as numbers. The area is the amount: the whole tray is the disk, the lit
// part is what is used, and each app covers what it takes. Pure.
import { layApps, type Lies, type Tile } from "./disklay.ts";
import { seen } from "../../ds/viz/view.ts";

export { lying, RISE, seen, TURN } from "../../ds/viz/view.ts";
/** The case around the disk, and how high things stand, in pixels. */
/** The key of what is written on the system's part. */
export const SYSTEM = "/system";
export const RIM = 7, CASE = 28, DEEP = 14, BLOCK = 13, PAD = 2, GAP = 1;
const RATIO = 1.5;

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
