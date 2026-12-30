// How the camera looks at every solid picture of ours (E-1770): from above
// and a little from the side. Pure, so a page can lay it out before it draws.
export const TURN = (32 * Math.PI) / 180, RISE = (40 * Math.PI) / 180;

/** How wide and high something of this ground and height is on the screen. */
export const seen = (a: number, b: number, high: number) => ({
  w: a * Math.cos(TURN) + b * Math.sin(TURN),
  h: (a * Math.sin(TURN) + b * Math.cos(TURN)) * Math.sin(RISE) + high * Math.cos(RISE),
});

/** Where a point of something level is on the screen, as a CSS matrix: what is written on it lies on it. */
export function lying(turn: number, x: number, up: number, z: number, cx: number, cy: number): string {
  const c = Math.cos(turn), s = Math.sin(turn), e = Math.sin(RISE);
  const X = cx + x * c + z * s, Y = cy + (z * c - x * s) * e - up * Math.cos(RISE);
  return "matrix(" + [c, -s * e, s, c * e, X, Y].map((n) => n.toFixed(4)).join() + ")";
}

/** Where a point is on the picture, seen from its middle; mid is the height the picture is centered on. */
export const spotOf = (x: number, up: number, z: number, mid: number): [number, number] => {
  const c = Math.cos(TURN), s = Math.sin(TURN);
  return [x * c + z * s, (z * c - x * s) * Math.sin(RISE) - (up - mid) * Math.cos(RISE)];
};

/** A way along what stands there, its corners rounded, as an SVG path seen from the picture's corner. */
export function road(points: [x: number, up: number, z: number][], l: { width: number; high: number; mid: number; round: number }): string {
  const q: [number, number][] = [];
  for (const p of points) {
    const [x, y] = spotOf(...p, l.mid), at: [number, number] = [x + l.width / 2, y + l.high / 2], was = q.at(-1);
    // Two points in line of sight are one on the picture.
    if (!was || Math.hypot(at[0] - was[0], at[1] - was[1]) > 0.05) q.push(at);
  }
  const f = (n: number) => n.toFixed(1);
  return q.map((p, i) => {
    const a = q[i - 1], b = q[i + 1];
    if (!a) return `M${f(p[0])} ${f(p[1])}`;
    if (!b) return `L${f(p[0])} ${f(p[1])}`;
    const da = Math.hypot(p[0] - a[0], p[1] - a[1]), db = Math.hypot(b[0] - p[0], b[1] - p[1]), t = Math.min(l.round, da / 2, db / 2);
    return `L${f(p[0] + ((a[0] - p[0]) * t) / da)} ${f(p[1] + ((a[1] - p[1]) * t) / da)}Q${f(p[0])} ${f(p[1])} ${f(p[0] + ((b[0] - p[0]) * t) / db)} ${f(p[1] + ((b[1] - p[1]) * t) / db)}`;
  }).join("");
}
