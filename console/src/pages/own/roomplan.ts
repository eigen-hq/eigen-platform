// A person's own app in its closed room (E-1828), as numbers: the app behind
// glass, and in front of the glass what it may reach. Pure.
import { seen } from "../../ds/viz/view.ts";

export type Reach = { key: string; x: number; z: number };
export type Room = { a: number; b: number; /** The glass: its middle, its width and its height. */ glass: { x: number; w: number; h: number }; app: number; pads: Reach[]; pad: number };
export const PLATE = 11, TILE = 14;

/** All rooms are the same size, so that they stand level beside each other. */
export function room(reaches: string[], wide: number): Room {
  const put = (k: number): Room => {
    const w = 104 * k, a = 190 * k, b = 122 * k, pad = 26 * k, n = reaches.length, x = -a / 2 + 13 * k + w / 2, step = n > 1 ? Math.min(34 * k, (b - 22 * k - pad) / (n - 1)) : 0;
    return { a, b, glass: { x, w, h: 34 * k }, app: 48 * k, pad, pads: reaches.map((key, i) => ({ key, x: a / 2 - 14 * k - pad / 2, z: (i - (n - 1) / 2) * step })) };
  };
  return put(Math.min(1.25, wide / seen(190, 122, 0).w));
}
