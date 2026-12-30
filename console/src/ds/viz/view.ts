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
