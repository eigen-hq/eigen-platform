// The nights and where they are kept (E-1831), as numbers: the nights lie on
// each other, the picked one on top with its apps on it; before them stand the
// places, each with the nights that arrived there. Pure.
import { RISE, road, spotOf, TURN } from "../../ds/viz/view.ts";

export type Nights = {
  /** Everything is this much larger than its own measure. */
  k: number;
  /** A night's ground, its middle, and how thick it is. */
  a: number;
  b: number;
  x: number;
  z: number;
  thick: number;
  /** From one night to the one on it. */
  step: number;
  apps: { x: number; z: number }[];
  tile: number;
  places: { x: number; z: number }[];
  /** A place's plate, and the nights on it. */
  plate: number;
  small: { a: number; thick: number; step: number };
  mid: number;
  high: number;
  width: number;
};
export const APP = 11, FOOT = 11;
/** What the picture is higher than what stands in it, for the names in front. */
export const NAME = 22;
const T = 32, GAP = 12, EDGE = 14, STEP = 21, THICK = 10, STREET = 58, PLATE = 88, AIR = 26, DAY = 92, SPOT = 118, FREE = 158, APART = 44, /** What a day takes on a phone, in pixels. */ SAID = 62;
const c = Math.cos(TURN), s = Math.sin(TURN), HID = Math.cos(RISE) / Math.sin(RISE);

export function nightsAt({ apps, tiers, places: held, free = false, narrow = false, wide, tallest = 520 }: { apps: number; /** How many nights lie on each other. */ tiers: number; places: number; /** One more place could be added. */ free?: boolean; /** A phone: only the nights, their days beside them. */ narrow?: boolean; wide: number; tallest?: number }): Nights {
  const places = held + (free ? 1 : 0);
  const cols = Math.max(3, Math.ceil(Math.sqrt(apps * (narrow ? 1.4 : 2.1)))), rows = Math.max(1, Math.ceil(apps / cols)), pitch = T + GAP;
  const a = cols * pitch - GAP + 2 * EDGE, b = Math.max(78, rows * pitch - GAP + 2 * EDGE), step = narrow ? 30 : STEP, pile = (tiers - 1) * step + THICK;
  const z = 0, pz = b / 2 + STREET + PLATE / 2, px = (i: number) => (i - (places - 1) / 2) * (PLATE + AIR) + (free && held && i === held ? APART : 0);
  // All corners, to center what one sees and to make it as large as there is room.
  const all: [number, number][] = [];
  const box = (x: number, z: number, a: number, b: number, h: number) => { for (const sx of [-1, 1]) for (const sz of [-1, 1]) for (const y of [0, h]) all.push(spotOf(x + (sx * a) / 2, y, z + (sz * b) / 2, 0)); };
  box(0, z, a, b, pile + APP);
  for (let i = 0; i < places; i++) box(px(i), pz, PLATE, PLATE, FOOT + tiers * 5);
  const xs = all.map((p) => p[0]), ys = all.map((p) => p[1]), left = Math.min(...xs), right = Math.max(Math.max(...xs), spotOf(a / 2, 0, b / 2, 0)[0] + (narrow ? 0 : DAY), places ? spotOf(px(places - 1) + PLATE / 2, 0, pz + PLATE / 2, 0)[0] + (free ? FREE : SPOT) : 0), top = Math.min(...ys), bottom = Math.max(...ys);
  const room = narrow ? SAID + 8 : 24;
  const k = Math.min((wide - room) / (right - left), (tallest - NAME - 24) / (bottom - top), 2), shift = -(left + right) / 2 - (narrow ? SAID / 2 / k : 0);
  const at = (x: number, z: number) => ({ x: (x + shift * c) * k, z: (z + shift * s) * k });
  return {
    k, a: a * k, b: b * k, ...at(0, z), thick: THICK * k, step: step * k, tile: T * k,
    apps: Array.from({ length: apps }, (_, i) => at((i % cols) * pitch - ((cols - 1) * pitch) / 2, Math.floor(i / cols) * pitch - ((rows - 1) * pitch) / 2)),
    places: Array.from({ length: places }, (_, i) => at(px(i), pz)),
    plate: PLATE * k, small: { a: (PLATE - 26) * k, thick: 3.4 * k, step: 5 * k },
    mid: (-(top + bottom) / 2 / Math.cos(RISE)) * k, high: Math.ceil((bottom - top) * k) + 24 + NAME, width: wide,
  };
}
/** Where a point is on the picture, from its corner. */
export const on = (l: Nights, x: number, up: number, z: number): [number, number] => {
  const [X, Y] = spotOf(x, up, z, l.mid);
  return [X + l.width / 2, Y + (l.high - NAME) / 2];
};
/** The way of a copy from the nights to a place, on the ground one sees. */
export function sent(l: Nights, i: number): string {
  const p = l.places[i]!, back = p.z - l.plate / 2, front = l.z + l.b / 2, x = Math.min(l.x + l.a / 2 - 16 * l.k, Math.max(l.x - l.a / 2 + 16 * l.k, p.x)), up = FOOT * HID, end = back - up * c, mid = (front + end) / 2;
  return road([[x, l.thick / 2, front], [x, 0, front], [x, 0, mid], [p.x + up * s, 0, mid], [p.x + up * s, 0, end], [p.x, FOOT, back]], { width: l.width, high: l.high - NAME, mid: l.mid, round: 9 * l.k });
}
