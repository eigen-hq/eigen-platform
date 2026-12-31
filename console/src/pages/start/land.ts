// The cell as it stands, solid (E-1830): the wall everyone signs in at, the
// servers with their apps, the services they share.
import type { Look, Part, Set } from "../../ds/viz/diorama";
import { color, slab, store } from "../../ds/viz/parts";
import { clear, dashes, glass, lacquer, metal, plate, shade, solid, T } from "../../ds/viz/stage";
import { APP, SERVICE, UP, WALL, type Land } from "./landplan";

export type Scene = { land: Land; /** Each app's own color, in their order. */ tints: string[]; /** What rises with another when that is looked at. */ also: Record<string, string[]>; /** How full a shared store is, where one knows it. */ full: Record<string, number> };

export function build({ land: l, tints, also, full }: Scene, c: Look): Set {
  const all = new T.Group(), top = UP - 2.4, parts: Part[] = [], fills: ((k: number) => void)[] = [], body = metal(c.dark), { k } = l;
  // The servers come down one after the other, then the wall before them, then what stands on them.
  let at = 0.05;
  const lands = (key: string, body: T.Object3D) => (parts.push({ key, body, base: true, at }), (at += 0.09));
  l.servers.forEach((v, i) => {
    const g = v.dead ? dashes(plate(-v.a / 2, -v.b / 2, v.a, v.b, Math.min(22, v.b * 0.2)), 0.9, c.css("var(--mute)")) : slab(v.a, v.b, UP, c);
    g.position.set(v.x, 0, v.z);
    all.add(g);
    lands(`server/${i}`, g);
  });
  if (l.base) {
    const g = slab(l.base.a, l.base.b, UP, c);
    g.position.set(l.base.x, 0, l.base.z);
    all.add(g);
    lands("shared", g);
  }
  const walled = at;
  at += 0.15;
  // All apps are the same tile, each in its color.
  const s = l.tile, tile = solid(plate(-s / 2, -s / 2, s, s, s * 0.225), APP, 1.5, body), soft = shade(s, s, s * 0.22, 5, c.dark ? 0.6 : 0.36);
  soft.position.set(3, 0.3, 2);
  l.apps.forEach((a, i) => {
    const g = new T.Group(), one = tile.clone();
    one.material = lacquer(color(c, tints[i]!));
    g.position.set(a.x, l.servers[a.on]!.dead ? 0 : top, a.z);
    g.add(one, soft.clone());
    all.add(g);
    parts.push({ key: a.key, body: g, up: APP, also: also[a.key], at: at + i * Math.min(0.02, 0.6 / l.apps.length) });
  });
  at += Math.min(0.02 * l.apps.length, 0.6);
  for (const a of l.shared) {
    const r = l.block / 2, o = store({ r, ...(a.key === "db" ? {} : { d: 2 * r }), h: SERVICE * k, full: full[a.key], lid: color(c, "var(--app-mono)"), short: (full[a.key] ?? 0) >= 0.9 }, c, a.x, -l.a / 2, l.a);
    o.body.position.set(a.x, top, a.z);
    all.add(o.body);
    fills.push(o.fill);
    parts.push({ key: a.key, body: o.body, up: o.up, also: also[a.key], at });
    at += 0.06;
  }
  {
    // Glass from end to end, light along its top: nobody gets past it.
    const { w, x, z } = l.wall, d = 10 * k, h = WALL * k, g = new T.Group(), shape = (less: number) => plate(-w / 2 + less, -d / 2 + less, w - 2 * less, d - 2 * less, d / 2 - less);
    const foot = solid(shape(0), 4, 1, body), pane = new T.ExtrudeGeometry(shape(1), { depth: h - 7, bevelEnabled: false, curveSegments: 14 }).rotateX(-Math.PI / 2);
    const front = new T.Mesh(pane, clear(c, 0.2, 0.42));
    const rail = new T.ExtrudeGeometry(shape(0), { depth: 3.4, bevelEnabled: false, curveSegments: 14 }).rotateX(-Math.PI / 2), light = new T.Mesh(rail, glass(rail, -w / 2, w, c)), under = shade(w, d, d / 2, 6, c.dark ? 0.55 : 0.3);
    light.material.emissiveIntensity *= 2.4;
    front.position.y = 4;
    front.renderOrder = 2;
    light.position.y = h - 3.4;
    under.position.set(5, 0.2, 3);
    g.position.set(x, 0, z);
    g.add(foot, front, light, under);
    all.add(g);
    parts.push({ key: "wall", body: g, base: true, at: walled });
  }
  return { all, parts, reach: Math.max(l.a, l.b, 160) * 0.72, mid: UP, fill: (n) => fills.forEach((f) => f(n)) };
}
