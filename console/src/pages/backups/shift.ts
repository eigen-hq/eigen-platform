// The apps of a cell on their way to a new server, solid (E-1864). Each that
// is saved goes over to its place there.
import type { Look, Part, Set } from "../../ds/viz/diorama";
import { color, slab } from "../../ds/viz/parts";
import { dashes, glass, lacquer, metal, plate, shade, solid, T } from "../../ds/viz/stage";
import { APP, UP, type Shift } from "./shiftplan";

export type Scene = { l: Shift; tints: string[]; /** How many went over, and how many had before. */ gone: number; were: number; /** It is under way. */ runs: boolean };
const ease = (n: number) => (n < 0.5 ? 4 * n ** 3 : 1 - (-2 * n + 2) ** 3 / 2);

export function build({ l, tints, gone, were, runs }: Scene, c: Look): Set {
  const all = new T.Group(), parts: Part[] = [], { k, tile: s } = l, top = UP * k - 2.4;
  for (const x of [l.from, l.to]) {
    const g = slab(l.a, l.b, UP * k, c);
    g.position.x = x;
    all.add(g);
  }
  // The way between them, lit once it is used.
  const start = l.from + l.a / 2 + 6 * k, wide = l.to - l.a / 2 - 6 * k - start, r = 3.4 * k, lane = () => plate(0, -r, wide, 2 * r, r);
  if (runs || gone) {
    const bed = solid(lane(), 2, 0.4, metal(c.dark)), lit = new T.ExtrudeGeometry(lane(), { depth: 1.4, bevelEnabled: false, curveSegments: 10 }).rotateX(-Math.PI / 2), light = new T.Mesh(lit, glass(lit, 0, wide, c));
    light.material.emissiveIntensity *= c.dark ? 2.6 : 4;
    bed.position.x = light.position.x = start;
    light.position.y = 1.4;
    all.add(bed, light);
  } else {
    const none = dashes(lane(), 0.7 * k, c.css("var(--mute)"));
    none.position.set(start, 2, 0);
    all.add(none);
  }
  const over = l.spots.map(() => 0), tiles = l.spots.map((p, i) => {
    const body = new T.Group(), under = shade(s, s, s * 0.22, 5, c.dark ? 0.6 : 0.36), free = dashes(plate(-s / 2, -s / 2, s, s, s * 0.225), 0.7 * k, c.css("var(--mute)"));
    under.position.set(3, 0.3, 2);
    body.add(solid(plate(-s / 2, -s / 2, s, s, s * 0.225), APP * k, 1.5, lacquer(color(c, tints[i]!))), under);
    // Its place on the other server stays marked.
    free.position.set((i < gone ? l.from : l.to) + p.x, UP * k - 1, p.z);
    all.add(body, free);
    parts.push({ key: p.key, body, up: APP * k, over: () => over[i]! });
    return body;
  });
  const fill = (n: number) => {
    const many = Math.max(1, gone - were);
    tiles.forEach((t, i) => {
      const p = l.spots[i]!, one = 1 / (1 + (many - 1) * 0.35), go = i >= gone ? 0 : i < were ? 1 : ease(Math.min(1, Math.max(0, (n - (i - were) * 0.35 * one) / one)));
      // In an arc from one to the other.
      over[i] = Math.sin(go * Math.PI) * 46 * k;
      t.position.set(l.from + p.x + (l.to - l.from) * go, top, p.z);
      t.rotation.z = -Math.sin(go * Math.PI * 2) * 0.12;
    });
  };
  fill(1);
  return { all, parts, reach: l.to + l.a, mid: UP * k, fill, pace: 0.6, drop: [0.1, 0.12], play: `${gone}` };
}
