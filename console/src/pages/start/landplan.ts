// The cell as it stands (E-1830), as numbers: at the back the sign-in, before
// it the servers with their apps, in front the services they share. One scale
// for all; the ways between them run in the ground. Pure.
import { RISE, seen, TURN } from "../../ds/viz/view.ts";

export type Server = { key: string; /** How much memory it has: its plate is as wide as that. */ size: number; apps: string[]; /** It does not answer. */ dead?: boolean };
export type Slab = { key: string; x: number; z: number; a: number; b: number; dead?: boolean };
export type Tile = { key: string; x: number; z: number; row: number; on: number };
type P = [x: number, up: number, z: number];
export type Land = {
  /** Everything is this much larger than its own measure. */
  k: number;
  a: number;
  b: number;
  servers: Slab[];
  apps: Tile[];
  /** One app's edge. */
  tile: number;
  base?: Slab;
  shared: Tile[];
  /** One shared service's edge. */
  block: number;
  wall?: { x: number; z: number; w: number };
  /** How wide the picture is, and how far what is outside reaches above and below its middle. */
  high: number;
  width: number;
};

export const UP = 13, APP = 13, WALL = 26, SERVICE = 22;
const T = 42, GAP = 20, EDGE = 12, STREET = 40, FRONT = 66, DOOR = 46, BLOCK = 46, DEEP = 88, BETWEEN = 26, LANE = 26, LEAST = 118, SIDE = 110;
const c = Math.cos(TURN), s = Math.sin(TURN), e = Math.sin(RISE), u = Math.cos(RISE);
/** How far behind something of height 1 the ground is hidden. */
const HID = u / e;

/** Where a point is on the picture, seen from its middle. */
export const spot = (x: number, up: number, z: number): [number, number] => [x * c + z * s, (z * c - x * s) * e - (up - UP) * u];

type Ask = { servers: Server[]; shared: string[]; wide: number; /** Without the sign-in, the services and what is outside: a narrow screen. */ bare?: boolean; tallest?: number };
export function land({ servers, shared, wide, bare, tallest = 540 }: Ask): Land {
  const biggest = servers.reduce((x, y) => (y.size > x.size ? y : x)), most = Math.max(1, ...servers.map((v) => v.apps.length));
  const width = (n: number) => Math.max(LEAST, n * (T + GAP) - GAP + 2 * EDGE + 10);
  const put = (per: number, deep: number) => {
    const cols = (v: Server) => Math.max(1, Math.ceil(v.apps.length / deep)), unit = width(cols(biggest)) / (biggest.size || 1);
    // As wide as its memory, and never too narrow for what stands on it.
    const w = servers.map((v) => Math.max(width(cols(v)), v.size * unit)), b = deep * (T + GAP) - GAP + 2 * EDGE;
    const rows = Array.from({ length: Math.ceil(servers.length / per) }, (_, r) => servers.map((v, i) => i).slice(r * per, (r + 1) * per));
    const long = Math.max(...rows.map((r) => r.reduce((n, i) => n + w[i]!, 0) + (r.length - 1) * BETWEEN)), n = bare ? 0 : shared.length;
    const lane = !bare && rows.length > 1 ? LANE : 0, a = Math.max(long + lane, n * 104, 220), front = bare ? 24 : n ? FRONT : 24;
    // How much too wide a crowded small one gets.
    const off = Math.max(1, ...servers.map((v, i) => w[i]! / Math.max(LEAST, v.size * unit)));
    return { off, w, b, rows, a, lane, long, n, cols, deep: (bare ? 0 : DOOR + 10) + rows.length * b + (rows.length - 1) * (bare ? 34 : STREET + 14) + front + (n ? DEEP : 0) };
  };
  let best = put(servers.length, 1), k = 0;
  for (let per = servers.length; per >= 1; per--)
    for (let d = 1; d <= Math.min(8, most); d++) {
      const p = put(per, d), q = seen(p.a, p.deep, 0), out = bare ? 0 : SIDE, fit = Math.min(wide / (q.w + out), tallest / q.h, 1.5) * (per === servers.length ? 1.05 : 1) * Math.min(1, (q.w + out) / q.h / (wide / tallest)) ** 0.3 / p.off ** 0.5;
      if (fit > k + 0.001) (best = p), (k = fit);
    }
  const { w, b, rows, a, lane, n } = best, q = seen(a, best.deep, 0);
  k = Math.min(wide / (q.w + (bare ? 0 : SIDE)), tallest / q.h, 1.5);
  const at = (v: number) => v * k, slabs: Slab[] = [], apps: Tile[] = [];
  let z = -best.deep / 2 + (bare ? 0 : 10 + DOOR);
  rows.forEach((row, r) => {
    const need = row.reduce((t, i) => t + w[i]!, 0) + (row.length - 1) * BETWEEN, air = row.length > 1 && rows.length === 1 ? Math.min(BETWEEN, (a - need) / (row.length - 1)) : 0;
    let x = -a / 2 + lane + (a - lane - need - air * (row.length - 1)) / 2;
    for (const i of row) {
      const v = servers[i]!, cols = Math.max(1, Math.floor((w[i]! - 2 * EDGE - 10 + GAP) / (T + GAP))), deep = Math.ceil(v.apps.length / cols), step = T + GAP;
      slabs[i] = { key: v.key, x: at(x + w[i]! / 2), z: at(z + b / 2), a: at(w[i]!), b: at(b), dead: v.dead };
      v.apps.forEach((key, j) => {
        const l = Math.floor(j / cols), many = Math.min(cols, v.apps.length);
        // Its way runs left of it, so the row stands a little to the right.
        apps.push({ key, on: i, row: r, x: at(x + w[i]! / 2 + 4 + ((j % cols) - (many - 1) / 2) * step), z: at(z + b / 2 + 3 + (l - (deep - 1) / 2) * step) });
      });
      x += w[i]! + BETWEEN + air;
    }
    z += b + (r < rows.length - 1 ? (bare ? 34 : STREET + 14) : 0);
  });
  z += FRONT;
  const pitch = Math.min(150, a / Math.max(1, n)), sw = n * pitch;
  const base = n ? { key: "shared", x: 0, z: at(z + DEEP / 2), a: at(sw), b: at(DEEP) } : undefined;
  const all = bare ? [] : shared.map((key, i): Tile => ({ key, on: -1, row: -1, x: at((i - (n - 1) / 2) * pitch + 4), z: at(z + 10 + BLOCK / 2) }));
  return { k, a: at(a), b: at(best.deep), servers: slabs, apps, tile: at(T), base, shared: all, block: at(BLOCK), wall: bare ? undefined : { x: 0, z: at(-best.deep / 2 + 5), w: at(a) }, width: wide, high: Math.ceil(q.h * k) + (bare ? 44 : 76) };
}

/** A way along the ground, its corners rounded, as an SVG path seen from the picture's corner. */
export function way(points: P[], l: Land, r = 9): string {
  const q: [number, number][] = [];
  for (const p of points) {
    const [x, y] = spot(...p), at: [number, number] = [x + l.width / 2, y + l.high / 2], was = q.at(-1);
    // Two points in line of sight are one on the picture.
    if (!was || Math.hypot(at[0] - was[0], at[1] - was[1]) > 0.05) q.push(at);
  }
  const f = (n: number) => n.toFixed(1);
  return q.map((p, i) => {
    const a = q[i - 1], b = q[i + 1];
    if (!a) return `M${f(p[0])} ${f(p[1])}`;
    if (!b) return `L${f(p[0])} ${f(p[1])}`;
    const da = Math.hypot(p[0] - a[0], p[1] - a[1]), db = Math.hypot(b[0] - p[0], b[1] - p[1]), t = Math.min(r * l.k, da / 2, db / 2);
    return `L${f(p[0] + ((a[0] - p[0]) * t) / da)} ${f(p[1] + ((a[1] - p[1]) * t) / da)}Q${f(p[0])} ${f(p[1])} ${f(p[0] + ((b[0] - p[0]) * t) / db)} ${f(p[1] + ((b[1] - p[1]) * t) / db)}`;
  }).join("");
}

/** What is on a plate starts where the ground before its back edge is still seen. */
const climb = (x: number, z: number, up = UP): P => [x + up * HID * s, 0, z - up * HID * c];
/** Beside a tile, on its left: a lane of its own for each kind of way. */
const beside = (t: Tile, half: number, l: Land, lane: number) => t.x - half - (5 + lane * 1.7) * l.k;

/** From an app down to the street before its row; behind the last row that is the one before the services. */
function out(t: Tile, l: Land, lane: number): { path: P[]; z: number } {
  const v = l.servers[t.on]!, x = beside(t, l.tile / 2, l, lane), edge = v.z + v.b / 2, z = edge + (26 + lane * 4) * l.k;
  return { path: [[t.x - l.tile / 2, UP, t.z], [x, UP, t.z], [x, UP, edge], [x, 0, edge], [x, 0, z]], z };
}
const last = (t: Tile, l: Land) => t.row === Math.max(...l.apps.map((a) => a.row));
/** Around the plates in front, at the left edge. */
const around = (l: Land, lane: number) => -l.a / 2 + (4 + lane * 3) * l.k;

/** From an app to a service all share. */
export function toShared(t: Tile, to: Tile, l: Land, lane: number): P[] {
  const o = out(t, l, lane), x = beside(to, l.block / 2, l, lane), b = l.base!, [cx, , cz] = climb(x, b.z - b.b / 2), front = Math.max(...l.servers.map((v) => v.z + v.b / 2)) + (26 + lane * 4) * l.k;
  const side: P[] = last(t, l) ? [] : [[around(l, lane), 0, o.z], [around(l, lane), 0, front]];
  return [...o.path, ...side, [cx, 0, front], [cx, 0, cz], [x, UP, b.z - b.b / 2], [x, UP, to.z], [to.x - l.block / 2, UP, to.z]];
}
/** From the sign-in to an app. */
export function fromDoor(t: Tile, l: Land, lane = 0): P[] {
  const v = l.servers[t.on]!, x = beside(t, l.tile / 2, l, lane), back = v.z - v.b / 2, [cx, , cz] = climb(x, back), door = l.wall!.z + 5 * l.k, end: P[] = [[x, UP, back], [x, UP, t.z], [t.x - l.tile / 2, UP, t.z]];
  if (!t.row) return [[cx, 0, door], [cx, 0, cz], ...end];
  const side = around(l, lane), z = back - 17 * l.k;
  return [[side, 0, door], [side, 0, z], [cx, 0, z], [cx, 0, cz], ...end];
}
/** From one app to another. */
export function between(a: Tile, b: Tile, l: Land, lane = 0): P[] {
  const o = out(a, l, lane), i = out(b, l, lane);
  return [...o.path, ...(o.z === i.z ? [] : ([[around(l, lane), 0, o.z], [around(l, lane), 0, i.z]] as P[])), ...i.path.toReversed()];
}
/** From the sign-in out into the world, and where it ends. */
export function outward(x: number, l: Land, far: number): P[] {
  const w = l.wall!, z = w.z - 5 * l.k;
  return [[x, WALL * l.k, z], [x + WALL * l.k * HID * s, 0, z - WALL * l.k * HID * c], [x + WALL * l.k * HID * s, 0, z - WALL * l.k * HID * c - far]];
}
/** From a shared service out of the cell. */
export function away(t: Tile, l: Land, far: number): P[] {
  const b = l.base!, edge = b.z + b.b / 2, x = t.x + l.block * 0.3;
  return [[x, UP, t.z + l.block / 2], [x, UP, edge], [x, 0, edge], [x, 0, edge + far]];
}
