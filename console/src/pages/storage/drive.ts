// A disk, solid and lit (E-1770), on the stage all our solid pictures share.
import type { Look, Part, Set } from "../../ds/viz/diorama";
import { T, dashes, floor, glass, lacquer, metal, plate, seam, shade, shine, solid } from "../../ds/viz/stage";
import { BLOCK, CASE, DEEP, GAP, PAD, RIM, RISE, SYSTEM, type Plan } from "./driveplan";

export type Drive = { a: number; b: number; plan: Plan; /** Each tile's own color, in their order. */ colors: string[]; /** Little room is left. */ short: boolean; /** Nobody knows what is on it. */ dead: boolean };
const UP = CASE - DEEP;

export function build(d: Drive, c: Look): Set {
  const { a, b, plan: p } = d, W = a + 2 * RIM, H = b + 2 * RIM, R = Math.min(18, H * 0.2), inner = Math.max(2, R - RIM), all = new T.Group();
  const set = { all, parts: [] as Part[], reach: Math.max(W, 160) * 0.95, mid: CASE / 2 + 6 / Math.cos(RISE) };
  if (d.dead) return all.add(dashes(plate(-W / 2, -H / 2, W, H, R), 0.9, c.css("var(--mute)"))), set;
  const body = metal(c.dark), wall = plate(-W / 2, -H / 2, W, H, R);
  all.add(solid(plate(-W / 2, -H / 2, W, H, R), UP, 1, body));
  wall.holes.push(new T.Path(plate(-a / 2, -b / 2, a, b, inner).getPoints(14).reverse()));
  const ring = solid(wall, CASE, 1.4, body), ground = solid(plate(-a / 2 - 1, -b / 2 - 1, a + 2, b + 2, inner), 1, 0, floor(c.dark));
  ground.position.y = UP - 0.5;
  const line = seam(plate(-W / 2, -H / 2, W, H, R), 1.1, c, d.short ? c.css("var(--warn)") : undefined);
  line.position.y = CASE * 0.42;
  all.add(ring, ground, line);
  const under = shade(W, H, R, 11, c.dark ? 0.55 : 0.3), inside = shade(p.level + 2, b, 6, 4, c.dark ? 0.6 : 0.34);
  under.position.set(CASE * 0.3, 0.2, CASE * 0.16);
  inside.position.set(-a / 2 + PAD + p.level / 2 + 2, UP + 0.6, 1);
  all.add(under);
  if (p.level) all.add(inside);
  if (!d.short) all.add(shine(W, H, R, c));
  // Each part is square to its neighbor and round where the case is.
  const x = -a / 2 + PAD, h = b - 2 * PAD, corner = Math.max(inner - PAD, 2), full = p.level > a - 2 * PAD - corner;
  const fill = new T.Group();
  fill.position.set(x, UP + 0.5, 0);
  all.add(fill);
  const own = p.own - (p.tiles.length ? GAP / 2 : 0);
  if (own > 3) {
    const g = solid(plate(0, -h / 2, own, h, [corner, p.tiles.length || !full ? 2.5 : corner, p.tiles.length || !full ? 2.5 : corner, corner]), BLOCK, 0.9, body);
    g.material = glass(g.geometry, 0, a, c);
    fill.add(g);
  }
  const blocks = p.tiles.map((t, i): Part => {
    const inX = t.x > 1 ? GAP / 2 : 0, inY = t.y > 1 ? GAP / 2 : 0, w = t.w - inX - (t.x + t.w < p.level - 1 ? GAP / 2 : 0), dp = t.h - inY - (t.y + t.h < h - 1 ? GAP / 2 : 0);
    const [r, g, bl] = c.css(d.colors[i]!), k = Math.min(r, g, bl) > 220 ? 262 : 300, m = solid(plate(-w / 2, -dp / 2, w, dp, [[t.x < 1, t.y < 1], [full && t.x + t.w > p.level - 1, t.y < 1], [full && t.x + t.w > p.level - 1, t.y + t.h > h - 1], [t.x < 1, t.y + t.h > h - 1]].map((q) => (q.every(Boolean) ? corner : 2.5))), BLOCK, 0.9, lacquer(new T.Color().setRGB(r / k, g / k, bl / k, T.SRGBColorSpace)));
    // The largest stands at the front: the tiles' top is the front.
    m.position.set(x + t.x + inX + w / 2, UP + 0.5, h / 2 - (t.y + inY + dp / 2));
    all.add(m);
    return { key: t.key, body: m, up: BLOCK, also: t.of };
  });
  // What is written on the system's part comes up with the light.
  const system = new T.Object3D();
  system.position.set(-a / 2 + PAD + p.own / 2, UP + 0.5, 0);
  all.add(system);
  return { ...set, parts: [...blocks, { key: SYSTEM, body: system, up: BLOCK, fills: true }], drop: [0.45, 0.06], pace: 1.3, fill: (k) => (fill.scale.x = Math.max(0.001, k)) };
}
