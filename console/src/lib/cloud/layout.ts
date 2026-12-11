// Where each entry of the knowledge cloud sits in space (E-468): entries of
// one app form a group, groups with links between them are neighbors, and
// within all that linked entries pull each other closer. The same entries
// always land in the same places, so a person finds them where they were.

/** scale: how large the point and its room are next to the others, 1 if not said. */
export type Point = { id: string; group: string; scale?: number };
export type Link = { from: string; to: string };
export type Group = { key: string; n: number; x: number; y: number; z: number; r: number };
export type Layout = {
  /** x, y, z of each point, in the order given. */
  at: Float32Array;
  /** Its size: the more links, the larger. */
  size: Float32Array;
  /** How open it lies, from 0 in the middle of its group to 1 at its edge. */
  open: Float32Array;
  groups: Group[];
  /** How far the cloud reaches from its middle, but for a few points. */
  radius: number;
};

/** A number from 0 to 1 that is always the same for s (FNV-1a, mulberry32). */
function chance(s: string): () => number {
  let h = 2166136261;
  for (let i = 0; i < s.length; i++) h = Math.imul(h ^ s.charCodeAt(i), 16777619);
  return () => {
    h = (h + 0x6d2b79f5) | 0;
    let t = Math.imul(h ^ (h >>> 15), 1 | h);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

/** The air around a point, next to its own size: half of what two keep apart. */
const AIR = 0.31;
/** How much room a point takes for its size. */
const WAKE = 1.7;
/** The size of a point with n links. */
const sized = (n: number) => Math.min(0.4, 0.13 + 0.055 * Math.sqrt(n));

// Wider than high, as screens are, and with depth to fly through.
const SQUASH = [1.35, 0.72, 1] as const;

export function layout(points: Point[], links: Link[]): Layout {
  const index = new Map(points.map((p, i) => [p.id, i]));
  const ties = links.map((l) => [index.get(l.from), index.get(l.to)] as const).filter((t): t is readonly [number, number] => t[0] !== undefined && t[1] !== undefined);
  const keys = [...new Set(points.map((p) => p.group))].sort();
  const of = new Map(keys.map((k, i) => [k, i]));
  const inGroup = points.map((p) => of.get(p.group)!);
  const size = keys.map(() => 0);
  for (const g of inGroup) size[g]!++;
  const degree = new Float32Array(points.length);
  for (const [a, b] of ties) {
    degree[a]!++;
    degree[b]!++;
  }
  const own = degree.map((n, i) => sized(n) * (points[i]!.scale ?? 1));
  const room = own.map((r, i) => AIR * (points[i]!.scale ?? 1) + r * WAKE);
  // A ball that holds its points, each with the room it takes.
  const space = keys.map(() => 0);
  room.forEach((r, i) => (space[inGroup[i]!]! += (2 * r) ** 3));
  const radius = space.map((v) => 0.68 * Math.cbrt(v) + 0.3);

  // The groups first: the largest in the middle of what it is linked with.
  const G = keys.length;
  const weight = Array.from({ length: G }, () => new Float32Array(G));
  for (const [a, b] of ties) {
    const [x, y] = [inGroup[a]!, inGroup[b]!];
    if (x !== y) {
      weight[x]![y]!++;
      weight[y]![x]!++;
    }
  }
  const c = new Float32Array(G * 3);
  const far = Math.cbrt(radius.reduce((s, r) => s + r ** 3, 0)) * 1.5;
  keys.forEach((k, i) => {
    // Spread over a sphere by the golden angle, the order by name.
    const y = G > 1 ? 1 - (2 * (i + 0.5)) / G : 0;
    const a = i * 2.399963 + chance(k)() * 0.5;
    const s = Math.sqrt(1 - y * y);
    c.set(G > 1 ? [Math.cos(a) * s * far * SQUASH[0], y * far * SQUASH[1], Math.sin(a) * s * far] : [0, 0, 0], i * 3);
  });
  for (let step = 0; step < 300; step++) {
    const heat = 1 - step / 300;
    for (let i = 0; i < G; i++) {
      for (let d = 0; d < 3; d++) c[i * 3 + d]! *= 1 - (0.012 * heat) / SQUASH[d]!;
      for (let j = i + 1; j < G; j++) {
        const [dx, dy, dz] = [c[j * 3]! - c[i * 3]!, c[j * 3 + 1]! - c[i * 3 + 1]!, c[j * 3 + 2]! - c[i * 3 + 2]!];
        const d = Math.hypot(dx, dy, dz) || 0.001;
        const apart = radius[i]! + radius[j]! + 1.6;
        const tie = Math.min(1, weight[i]![j]! / Math.sqrt(size[i]! * size[j]!));
        const push = d < apart ? (d - apart) * 0.5 : (d - apart) * 0.05 * tie * heat;
        const share = size[i]! / (size[i]! + size[j]!);
        for (const [k, v] of [dx, dy, dz].entries()) {
          c[i * 3 + k]! += (v / d) * push * (1 - share);
          c[j * 3 + k]! -= (v / d) * push * share;
        }
      }
    }
  }

  // Then the points: each starts in its group's ball, springs pull linked
  // ones together, and no two come closer than their room.
  const n = points.length;
  const at = new Float32Array(n * 3);
  points.forEach((p, i) => {
    const rnd = chance(p.id);
    const [u, a, r] = [rnd() * 2 - 1, rnd() * Math.PI * 2, Math.cbrt(rnd()) * radius[inGroup[i]!]!];
    const s = Math.sqrt(1 - u * u);
    const g = inGroup[i]! * 3;
    at.set([c[g]! + Math.cos(a) * s * r, c[g + 1]! + u * r, c[g + 2]! + Math.sin(a) * s * r], i * 3);
  });
  const steps = n > 1200 ? 90 : 180;
  const cell = 2 * room.reduce((a, b) => Math.max(a, b), AIR);
  for (let step = 0; step < steps; step++) {
    const heat = 1 - step / steps;
    for (const [a, b] of ties) {
      const same = inGroup[a] === inGroup[b];
      const [dx, dy, dz] = [at[b * 3]! - at[a * 3]!, at[b * 3 + 1]! - at[a * 3 + 1]!, at[b * 3 + 2]! - at[a * 3 + 2]!];
      const d = Math.hypot(dx, dy, dz) || 0.001;
      const pull = ((d - 1.3) / d) * (same ? 0.16 : 0.035) * heat;
      const [pa, pb] = [pull / Math.sqrt(degree[a]!), pull / Math.sqrt(degree[b]!)];
      at[a * 3]! += dx * pa;
      at[a * 3 + 1]! += dy * pa;
      at[a * 3 + 2]! += dz * pa;
      at[b * 3]! -= dx * pb;
      at[b * 3 + 1]! -= dy * pb;
      at[b * 3 + 2]! -= dz * pb;
    }
    // Back into the group's ball, gently: a group stays a group.
    for (let i = 0; i < n; i++) {
      const g = inGroup[i]!;
      const [dx, dy, dz] = [c[g * 3]! - at[i * 3]!, c[g * 3 + 1]! - at[i * 3 + 1]!, c[g * 3 + 2]! - at[i * 3 + 2]!];
      const d = Math.hypot(dx, dy, dz);
      const back = d > radius[g]! ? ((d - radius[g]!) / d) * 0.3 : 0.012;
      at[i * 3]! += dx * back;
      at[i * 3 + 1]! += dy * back;
      at[i * 3 + 2]! += dz * back;
    }
    // Neighbors by a grid, so thousands of points stay quick.
    const grid = new Map<number, number[]>();
    const slot = (x: number, y: number, z: number) => ((x + 512) * 1024 + (y + 512)) * 1024 + (z + 512);
    for (let i = 0; i < n; i++) {
      const k = slot(Math.floor(at[i * 3]! / cell), Math.floor(at[i * 3 + 1]! / cell), Math.floor(at[i * 3 + 2]! / cell));
      const there = grid.get(k);
      if (there) there.push(i);
      else grid.set(k, [i]);
    }
    for (let i = 0; i < n; i++) {
      const [gx, gy, gz] = [Math.floor(at[i * 3]! / cell), Math.floor(at[i * 3 + 1]! / cell), Math.floor(at[i * 3 + 2]! / cell)];
      for (let x = -1; x <= 1; x++)
        for (let y = -1; y <= 1; y++)
          for (let z = -1; z <= 1; z++)
            for (const j of grid.get(slot(gx + x, gy + y, gz + z)) ?? []) {
              if (j <= i) continue;
              let [dx, dy, dz] = [at[j * 3]! - at[i * 3]!, at[j * 3 + 1]! - at[i * 3 + 1]!, at[j * 3 + 2]! - at[i * 3 + 2]!];
              let d = Math.hypot(dx, dy, dz);
              const apart = room[i]! + room[j]!;
              if (d >= apart) continue;
              if (d < 0.001) [dx, dy, dz, d] = [0.01 * ((i % 3) - 1), 0.01, 0.01 * ((j % 3) - 1), 0.015];
              const push = ((apart - d) / d) * 0.4;
              at[i * 3]! -= dx * push;
              at[i * 3 + 1]! -= dy * push;
              at[i * 3 + 2]! -= dz * push;
              at[j * 3]! += dx * push;
              at[j * 3 + 1]! += dy * push;
              at[j * 3 + 2]! += dz * push;
            }
    }
  }

  // The middle of the whole is where the eye turns around.
  const mid = [0, 0, 0];
  for (let i = 0; i < n * 3; i++) mid[i % 3]! += at[i]! / n;
  for (let i = 0; i < n * 3; i++) at[i]! -= mid[i % 3]!;
  const open = new Float32Array(n);
  const groups = keys.map((key, g): Group => {
    const mine = points.flatMap((_, i) => (inGroup[i] === g ? [i] : []));
    const [x, y, z] = [0, 1, 2].map((d) => mine.reduce((s, i) => s + at[i * 3 + d]!, 0) / mine.length) as [number, number, number];
    const off = mine.map((i) => Math.hypot(at[i * 3]! - x, at[i * 3 + 1]! - y, at[i * 3 + 2]! - z));
    const r = Math.max(0.6, reach(off, 0.85));
    mine.forEach((i, k) => (open[i] = Math.min(1, off[k]! / r)));
    return { key, n: mine.length, x, y, z, r };
  });
  return { at, size: own, open, groups, radius: Math.max(1, reach(Array.from({ length: n }, (_, i) => Math.hypot(at[i * 3]! / SQUASH[0], at[i * 3 + 1]!, at[i * 3 + 2]!)), 0.96)) };
}

/** How far the given share of the distances reaches. */
const reach = (off: number[], share: number) => [...off].sort((a, b) => a - b)[Math.max(0, Math.ceil(off.length * share) - 1)] ?? 0;
