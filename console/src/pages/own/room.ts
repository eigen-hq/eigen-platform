// An own app in its closed room, solid (E-1828): glass all around, and light
// through it only to what the person allowed.
import type { Look, Set } from "../../ds/viz/diorama";
import { color, slab, trace } from "../../ds/viz/parts";
import { dashes, lacquer, metal, plate, shade, solid, T } from "../../ds/viz/stage";
import { PLATE, TILE, type Room } from "./roomplan";

export type Scene = { room: Room; tint: string; /** Nothing runs in it. */ rest?: boolean; /** Still free: only its outline. */ free?: boolean };

export function build({ room: p, tint, rest, free }: Scene, c: Look): Set {
  const all = new T.Group(), top = PLATE - 2.4, reach = Math.max(p.a, 160) * 0.95, mid = (PLATE + p.glass.h * 0.7) / 2;
  if (free) return all.add(dashes(plate(-p.a / 2, -p.b / 2, p.a, p.b, Math.min(22, p.b * 0.2)), 0.9, c.css("var(--mute)"))), { all, parts: [], reach, mid };
  all.add(slab(p.a, p.b, PLATE, c, rest ? c.css("var(--hl3)") : undefined));
  const { x, w, h } = p.glass, s = p.app, r = w * 0.13;
  // The light runs in the ground, through the foot of the glass.
  if (!rest) for (const o of p.pads) all.add(trace(o.z ? [[x, 0], [(x + w / 2 + o.x - p.pad / 2) / 2, 0], [(x + w / 2 + o.x - p.pad / 2) / 2, o.z], [o.x, o.z]] : [[x, 0], [o.x, 0]], top + 0.4, c, -p.a / 2, p.a));
  const app = new T.Group(), under = shade(s, s, s * 0.22, 6, c.dark ? 0.6 : 0.36);
  under.position.set(3, 0.3, 2);
  app.position.set(x, top, 0);
  app.add(solid(plate(-s / 2, -s / 2, s, s, s * 0.225), TILE, 1.5, lacquer(color(c, tint))), under);
  all.add(app);
  // The walls: a thin frame at the foot and at the top, glass between them.
  const ring = (less: number) => {
    const o = plate(-w / 2, -w / 2, w, w, r);
    o.holes.push(new T.Path(plate(-w / 2 + less, -w / 2 + less, w - 2 * less, w - 2 * less, r - less).getPoints(14).reverse()));
    return o;
  };
  const body = metal(c.dark), foot = solid(ring(2.6), 3, 0.7, body), rim = solid(ring(2.6), 2.6, 0.7, body);
  foot.position.set(x, top, 0);
  rim.position.set(x, top + h, 0);
  const wall = new T.ExtrudeGeometry(ring(1), { depth: h - 3, bevelEnabled: false, curveSegments: 14 }).rotateX(-Math.PI / 2);
  const glass = new T.Mesh(wall, new T.MeshPhysicalMaterial({ color: c.dark ? 0x9fb0c4 : 0xffffff, transparent: true, opacity: c.dark ? 0.13 : 0.34, roughness: 0.06, metalness: 0, clearcoat: 1, clearcoatRoughness: 0.04, depthWrite: false, side: T.DoubleSide }));
  glass.position.set(x, top + 3, 0);
  glass.renderOrder = 2;
  all.add(foot, rim, glass);
  const parts = [{ key: "app", body: app, up: TILE }];
  for (const o of p.pads) {
    const g = new T.Group(), soft = shade(p.pad, p.pad, p.pad * 0.3, 4, c.dark ? 0.5 : 0.3);
    soft.position.set(2, 0.3, 1.5);
    g.position.set(o.x, top, o.z);
    g.add(solid(plate(-p.pad / 2, -p.pad / 2, p.pad, p.pad, p.pad * 0.3), 6, 1, lacquer(color(c, "var(--app-mono)"))), soft);
    all.add(g);
    parts.push({ key: o.key, body: g, up: 6 });
  }
  return { all, parts, reach, mid };
}
