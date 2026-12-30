// The cell as it stands (E-1830), as numbers: at the back the sign-in, before
// it the servers with their apps, in front the services they share. One scale
// for all; the ways between them run in the ground. Pure.
import { RISE, road, seen, spotOf, TURN } from "../../ds/viz/view.ts";

export type Server = { key: string; /** How much memory it has: its plate is as wide as that. */ size: number; apps: string[]; /** It does not answer. */ dead?: boolean };
export type Slab = { key: string; x: number; z: number; a: number; b: number; dead?: boolean };
export type Tile = { key: string; x: number; z: number; row: number; on: number };
type P = [x: number, up: number, z: number];
export type Land = {
  /** Everything is this much larger than its own measure. */
  k: number;
  /** From one lane beside an app to the next. */
  lane: number;
  /** How far from the end of the sign-in one goes past it. */
  round: number;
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
  wall: { x: number; z: number; w: number };
  /** How wide the picture is, and how far what is outside reaches above and below its middle. */
  high: number;
  width: number;
};

export const UP = 13, APP = 13, WALL = 26, SERVICE = 22;
const T = 42, EDGE = 12, STREET = 58, DOOR = 46, BLOCK = 46, DEEP = 88, LANE = 26, LEAST = 118, SIDE = 110, ROW = 80;
const c = Math.cos(TURN), s = Math.sin(TURN), e = Math.sin(RISE), u = Math.cos(RISE);
/** How far behind something of height 1 the ground is hidden. */
const HID = u / e;

/** Where a point is on the picture, seen from its middle. */
export const spot = (x: number, up: number, z: number) => spotOf(x, up, z, UP);

type Ask = { servers: Server[]; shared: string[]; wide: number; /** A narrow screen: the services stand in rows of three. */ narrow?: boolean; tallest?: number };
export function land({ servers, shared, wide, narrow, tallest = 540 }: Ask): Land {
  const biggest = servers.reduce((x, y) => (y.size > x.size ? y : x)), most = Math.max(1, ...servers.map((v) => v.apps.length));
  const width = (n: number) => Math.max(LEAST, n * (T + GAP) - GAP + 2 * EDGE + 10);
  const n = shared.length, across = narrow ? Math.min(3, n) : n, lines = Math.ceil(n / (across || 1)), side = narrow ? 60 : SIDE, GAP = narrow ? 13 : 20, BETWEEN = narrow ? 14 : 26, FRONT = narrow ? 80 : 66, front = n ? DEEP + (lines - 1) * ROW : 0;
  const put = (per: number, deep: number) => {
    const cols = (v: Server) => Math.max(1, Math.ceil(v.apps.length / deep)), unit = width(cols(biggest)) / (biggest.size || 1);
    // As wide as its memory, and never too narrow for what stands on it.
    const w = servers.map((v) => Math.max(width(cols(v)), v.size * unit)), b = deep * (T + GAP) - GAP + 2 * EDGE;
    const rows = Array.from({ length: Math.ceil(servers.length / per) }, (_, r) => servers.map((v, i) => i).slice(r * per, (r + 1) * per));
    const long = Math.max(...rows.map((r) => r.reduce((n, i) => n + w[i]!, 0) + (r.length - 1) * BETWEEN));
    const lane = rows.length > 1 ? LANE : 0, a = Math.max(long + lane, across * 104, 220);
    // How much too wide a crowded small one gets.
    const off = Math.max(1, ...servers.map((v, i) => w[i]! / Math.max(LEAST, v.size * unit)));
    return { off, w, b, rows, a, lane, deep: DOOR + 10 + rows.length * b + (rows.length - 1) * (STREET + 14) + (n ? FRONT : 24) + front };
  };
  let best = put(servers.length, 1), k = 0;
  for (let per = servers.length; per >= 1; per--)
    for (let d = 1; d <= Math.min(8, most); d++) {
      const p = put(per, d), q = seen(p.a, p.deep, 0), fit = Math.min(wide / (q.w + side), tallest / q.h, 2) * (per === servers.length ? 1.05 : 1) * Math.min(1, (q.w + side) / q.h / (wide / tallest)) ** 0.3 / p.off ** 0.5;
      if (fit > k + 0.001) (best = p), (k = fit);
    }
  const { w, b, rows, a, lane } = best, q = seen(a, best.deep, 0);
  k = Math.min(wide / (q.w + side), tallest / q.h, 2);
  const at = (v: number) => v * k, slabs: Slab[] = [], apps: Tile[] = [];
  let z = -best.deep / 2 + 10 + DOOR;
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
    z += b + (r < rows.length - 1 ? STREET + 14 : 0);
  });
  z += FRONT;
  const pitch = Math.min(150, a / Math.max(1, across)), sw = across * pitch;
  const base = n ? { key: "shared", x: 0, z: at(z + front / 2), a: at(sw), b: at(front) } : undefined;
  const all = shared.map((key, i): Tile => ({ key, on: -1, row: -1, x: at(((i % across) - (across - 1) / 2) * pitch + 4), z: at(z + 10 + BLOCK / 2 + Math.floor(i / across) * ROW) }));
  return { k, lane: narrow ? 0.7 : 1.7, round: at(narrow ? 5 : 16), a: at(a), b: at(best.deep), servers: slabs, apps, tile: at(T), base, shared: all, block: at(BLOCK), wall: { x: 0, z: at(-best.deep / 2 + 5), w: at(a) }, width: wide, high: Math.ceil(q.h * k) + (narrow ? 84 : 76) };
}

/** A way along the ground, as an SVG path. */
export const way = (points: P[], l: Land) => road(points, { width: l.width, high: l.high, mid: UP, round: 9 * l.k });

/** What is on a plate starts where the ground before its back edge is still seen. */
const climb = (x: number, z: number, up = UP): P => [x + up * HID * s, 0, z - up * HID * c];
/** Beside a tile, on its left: a lane of its own for each kind of way. */
const beside = (t: Tile, half: number, l: Land, lane: number) => t.x - half - (5 + lane * l.lane) * l.k;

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
  const v = l.servers[t.on]!, x = beside(t, l.tile / 2, l, lane), back = v.z - v.b / 2, [cx, , cz] = climb(x, back), door = l.wall.z + 5 * l.k, end: P[] = [[x, UP, back], [x, UP, t.z], [t.x - l.tile / 2, UP, t.z]];
  if (!t.row) return [[cx, 0, door], [cx, 0, cz], ...end];
  const side = around(l, lane), z = back - 17 * l.k;
  return [[side, 0, door], [side, 0, z], [cx, 0, z], [cx, 0, cz], ...end];
}
/** From an app back to the street behind its row. */
function behind(t: Tile, l: Land, lane: number): { path: P[]; z: number } {
  const v = l.servers[t.on]!, x = beside(t, l.tile / 2, l, lane), back = v.z - v.b / 2, [cx, , cz] = climb(x, back), z = cz - 9 * l.k;
  return { path: [[t.x - l.tile / 2, UP, t.z], [x, UP, t.z], [x, UP, back], [cx, 0, cz], [cx, 0, z]], z };
}
/** From one app to another: on one server between its apps, else behind the servers, away from what they share. */
export function between(a: Tile, b: Tile, l: Land, lane = 0): P[] {
  if (a.on === b.on) {
    const ax = beside(a, l.tile / 2, l, lane), bx = beside(b, l.tile / 2, l, lane), z = a.z + l.tile / 2 + 6 * l.k;
    return [[a.x - l.tile / 2, UP, a.z], [ax, UP, a.z], [ax, UP, z], [bx, UP, z], [bx, UP, b.z], [b.x - l.tile / 2, UP, b.z]];
  }
  const o = behind(a, l, lane), i = behind(b, l, lane);
  return [...o.path, ...(a.row === b.row ? [] : ([[around(l, lane), 0, o.z], [around(l, lane), 0, i.z]] as P[])), ...i.path.toReversed()];
}
/** Past the sign-in to an app that is open to everyone, from where the world stands. */
export function past(t: Tile, l: Land, from?: P): P[] {
  const v = l.servers[t.on]!, x = beside(t, l.tile / 2, l, 2), back = v.z - v.b / 2, [cx, , cz] = climb(x, back), side = -l.a / 2 - l.round, z = cz - 5 * l.k;
  // Close behind the wall, where it is still seen: further back it would leave the picture on the left.
  const behind = l.wall.z - (WALL * HID * c + 15) * l.k;
  return [...(from ? ([from, [from[0], 0, behind]] as P[]) : []), [side, 0, behind], [side, 0, z], [cx, 0, z], [cx, 0, cz], [x, UP, back], [x, UP, t.z], [t.x - l.tile / 2, UP, t.z]];
}
/** From the sign-in out into the world, and where it ends. */
export function outward(x: number, l: Land, far: number): P[] {
  const w = l.wall, z = w.z - 5 * l.k;
  return [[x, WALL * l.k, z], [x + WALL * l.k * HID * s, 0, z - WALL * l.k * HID * c], [x + WALL * l.k * HID * s, 0, z - WALL * l.k * HID * c - far]];
}
/** From a shared service out of the cell. */
export function away(t: Tile, l: Land, far: number): P[] {
  const b = l.base!, edge = b.z + b.b / 2, x = t.x + l.block * 0.3;
  return [[x, UP, t.z + l.block / 2], [x, UP, edge], [x, 0, edge], [x, 0, edge + far]];
}
