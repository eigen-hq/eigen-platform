// The databases of one server, standing on it (E-1820).
import type { Look, Set } from "../../ds/viz/diorama";
import { color, slab, store } from "../../ds/viz/parts";
import { T } from "../../ds/viz/stage";
import { PLATE, type Board } from "./drumplan";

export type Drums = { board: Board; /** Each drum's lid, in their order. */ colors: string[] };

export function build({ board: p, colors }: Drums, c: Look): Set {
  const all = new T.Group(), top = PLATE - 2.4, fills: ((k: number) => void)[] = [];
  all.add(slab(p.a, p.b, PLATE, c));
  const parts = p.drums.map((d, i) => {
    const o = store({ r: d.r, h: d.h, full: d.full, lid: color(c, colors[i]!), short: (d.full ?? 0) >= 0.9 }, c, d.x, -p.a / 2, p.a);
    o.body.position.set(d.x, top, d.z);
    all.add(o.body);
    fills.push(o.fill);
    return { key: d.key, body: o.body, up: o.up };
  });
  const high = Math.max(0, ...p.drums.map((d) => d.h));
  return { all, parts, reach: Math.max(p.a, 160) * 0.95, mid: (PLATE + high) / 2, fill: (k) => fills.forEach((f) => f(k)) };
}
