// What a server is made of, seen into it from above (E-1821), as numbers: a
// block for each core, a stick for each piece of memory, its disk. What is
// used is lit. All servers of a picture share one scale. Pure.
import { across } from "../../lib/scale.ts";

export type Made = { cores: number; coresUsed?: number; memory: number; memoryUsed?: number; disk: number; diskUsed?: number };
export type Block = { x: number; z: number; w: number; d: number; /** How much of it is lit, 0 to 1. */ lit: number };
export type Inside = { a: number; b: number; cores: Block[]; chip: Block; sticks: Block[]; disk: Block; /** Close to its limit. */ tight: { cpu: boolean; memory: boolean; disk: boolean } };
/** The edge of the case and the room between two parts, in pixels. */
export const EDGE = 15, BETWEEN = 14, CASE = 22;
const GB = 2 ** 30, TIGHT = 0.85;

const share = (used: number | undefined, all: number) => (used === undefined || !all ? 0 : Math.max(0, Math.min(1, used / all)));

/** Each server's parts in a case of this width; the case is the same for all, what stands in it is to scale. */
export function insides(servers: Made[], a: number): Inside[] {
  const w = a - 2 * EDGE, back = w * 0.42, front = w * 0.2, b = back + front + BETWEEN + 2 * EDGE;
  const cores = Math.max(1, ...servers.map((s) => Math.ceil(s.cores || 1))), cols = across(cores), rows = Math.ceil(cores / cols), gap = cores > 24 ? 1.5 : 3;
  // The largest chip fills its half of the case.
  const cell = Math.min((w * 0.5 + gap) / cols, (back - 10 + gap) / rows, w * 0.13);
  let piece = GB;
  const most = Math.max(...servers.map((s) => s.memory), GB);
  while (most / piece > 8.5) piece *= 2;
  const sticksIn = (m: number) => Math.max(1, Math.round(m / piece)), step = Math.min(w * 0.062, (w * 0.42) / sticksIn(most));
  const disks = Math.max(1, ...servers.map((s) => s.disk));
  return servers.map((s) => {
    const n = Math.max(1, Math.ceil(s.cores || 1)), c = across(n), r = Math.ceil(n / c), used = Math.min(n, s.coresUsed ?? 0);
    const cw = c * cell - gap, ch = r * cell - gap, x0 = -w / 2 + 5, z0 = -b / 2 + EDGE + 5;
    const m = sticksIn(s.memory), full = share(s.memoryUsed, s.memory) * m, dw = Math.max(22, w * (s.disk / disks));
    return {
      a,
      b,
      chip: { x: x0 + cw / 2, z: z0 + ch / 2, w: cw + 10, d: ch + 10, lit: 0 },
      cores: Array.from({ length: n }, (_, i) => ({ x: x0 + (i % c) * cell + (cell - gap) / 2, z: z0 + Math.floor(i / c) * cell + (cell - gap) / 2, w: cell - gap, d: cell - gap, lit: Math.max(0, Math.min(1, used - i)) })),
      sticks: Array.from({ length: m }, (_, i) => ({ x: w / 2 - (m - i - 0.5) * step, z: -b / 2 + EDGE + back / 2, w: Math.max(3, step * 0.52), d: back, lit: Math.max(0, Math.min(1, full - i)) })),
      disk: { x: -w / 2 + dw / 2, z: b / 2 - EDGE - front / 2, w: dw, d: front, lit: share(s.diskUsed, s.disk) },
      tight: { cpu: share(s.coresUsed, s.cores) >= TIGHT, memory: share(s.memoryUsed, s.memory) >= TIGHT, disk: share(s.diskUsed, s.disk) >= TIGHT },
    };
  });
}
