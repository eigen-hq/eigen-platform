// The apps on their way, solid (E-1827): what is finished fills them from the ground.
import type { Look, Set } from "../../ds/viz/diorama";
import { color, slab, store } from "../../ds/viz/parts";
import { T } from "../../ds/viz/stage";
import { PLATE, type Yard } from "./crateplan";

export type Crates = { yard: Yard; /** Each app's own color, in their order. */ tints: string[] };

export function build({ yard: y, tints }: Crates, c: Look): Set {
  const all = new T.Group(), fills: ((k: number) => void)[] = [];
  all.add(slab(y.a, y.b, PLATE, c));
  const parts = y.crates.map((d, i) => {
    const s = store({ r: d.r, d: d.d, h: d.h, full: d.full, lid: color(c, tints[i]!) }, c, d.x, -y.a / 2, y.a);
    s.body.position.set(d.x, PLATE - 2.4, d.z);
    all.add(s.body);
    fills.push(s.fill);
    return { key: d.key, body: s.body, up: s.up };
  });
  return { all, parts, reach: Math.max(y.a, 160) * 0.95, mid: (PLATE + Math.max(0, ...y.crates.map((d) => d.h)) * 0.7) / 2, fill: (k) => fills.forEach((f) => f(k)) };
}
