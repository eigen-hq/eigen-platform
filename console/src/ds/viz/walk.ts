// Points at equal steps along a path (E-1910). The browser can say where they
// are too, but walks the path from its start for each one: on the map that
// held the page up for a quarter of a second. Pure.

/** How many straight pieces stand for one bend. */
const FINE = 14;
/** The corners of a path of moves, lines and bends in absolute numbers; nothing where it holds something else. */
function corners(d: string): [number, number][] | undefined {
  const out: [number, number][] = [];
  for (const [, kind, rest] of d.matchAll(/([A-DF-Za-df-z])([^A-DF-Za-df-z]*)/g)) {
    const n = rest!.match(/-?\d*\.?\d+(?:e[-+]?\d+)?/g)?.map(Number) ?? [], per = { M: 2, L: 2, Q: 4, C: 6 }[kind!];
    if (!per || !n.length || n.length % per || (kind === "M" && out.length) || (kind !== "M" && !out.length)) return undefined;
    for (let i = 0; i < n.length; i += per) {
      const [x0, y0] = out.at(-1) ?? [0, 0], [a, b, c, e, x, y] = n.slice(i, i + per) as [number, number, number, number, number, number];
      if (per === 2) out.push([a, b]);
      else
        for (let j = 1; j <= FINE; j++) {
          const t = j / FINE, u = 1 - t;
          out.push(per === 4 ? [u * u * x0 + 2 * u * t * a + t * t * c, u * u * y0 + 2 * u * t * b + t * t * e] : [u ** 3 * x0 + 3 * u * u * t * a + 3 * u * t * t * c + t ** 3 * x, u ** 3 * y0 + 3 * u * u * t * b + 3 * u * t * t * e + t ** 3 * y]);
        }
    }
  }
  return out.length ? out : undefined;
}

/** How long the path is, and its points at so many equal steps. */
export function walk(d: string): { long: number; steps(n: number): [number, number][] } | undefined {
  const p = corners(d);
  if (!p) return;
  const far = [0];
  for (let i = 1; i < p.length; i++) far.push(far[i - 1]! + Math.hypot(p[i]![0] - p[i - 1]![0], p[i]![1] - p[i - 1]![1]));
  const long = far.at(-1)!;
  return {
    long,
    steps(n) {
      let i = 1;
      return Array.from({ length: n }, (_, k) => {
        const at = (long * k) / Math.max(1, n - 1);
        while (i < p.length - 1 && far[i]! < at) i++;
        const a = p[i - 1] ?? p[0]!, b = p[i] ?? a, part = far[i]! - far[i - 1]!, q = part ? Math.min(1, (at - far[i - 1]!) / part) : 0;
        return [a[0] + (b[0] - a[0]) * q, a[1] + (b[1] - a[1]) * q];
      });
    },
  };
}
