// An app on its server, solid (E-1822): the app and the light that runs
// to its stores.
import type { Look, Set } from "../../../ds/viz/diorama";
import { color, slab, store, trace } from "../../../ds/viz/parts";
import { dashes, lacquer, plate, shade, solid, T } from "../../../ds/viz/stage";
import { middle, PLATE, TILE, type Built } from "./builtplan";

export type Scene = { plan: Built; /** The app's own color. */ tint: string; /** It rests: no light runs. */ rest?: boolean; /** Not there yet: only its outline. */ ghost?: boolean };

export function build({ plan: p, tint, rest, ghost }: Scene, c: Look): Set {
  const all = new T.Group(), top = PLATE - 2.4, fills: ((k: number) => void)[] = [], mid = middle(p), reach = Math.max(p.a, 160) * 0.95;
  if (ghost) return all.add(dashes(plate(-p.a / 2, -p.b / 2, p.a, p.b, Math.min(22, p.b * 0.2)), 0.9, c.css("var(--mute)"))), { all, parts: [], reach, mid };
  all.add(slab(p.a, p.b, PLATE, c, rest ? c.css("var(--hl3)") : undefined));
  const parts = [];
  if (p.app) {
    const { s, x } = p.app, g = new T.Group(), under = shade(s, s, s * 0.22, 7, c.dark ? 0.65 : 0.4);
    under.position.set(3, 0.3, 2);
    g.position.set(x, top, 0);
    g.add(solid(plate(-s / 2, -s / 2, s, s, s * 0.225), TILE, 1.6, lacquer(color(c, tint))), under);
    all.add(g);
    parts.push({ key: "app", body: g, up: TILE });
    const last = p.stores.at(-1);
    if (last && !rest) all.add(trace([[x, 0], [last.x, 0]], top + 0.4, c, -p.a / 2, p.a));
  }
  for (const o of p.stores) {
    const s = store({ ...o, lid: color(c, "var(--app-mono)"), short: !o.grows && (o.full ?? 0) >= 0.9 }, c, o.x, -p.a / 2, p.a);
    s.body.position.set(o.x, top, 0);
    all.add(s.body);
    fills.push(s.fill);
    parts.push({ key: o.key, body: s.body, up: s.up });
  }
  return { all, parts, reach, mid, fill: (k) => fills.forEach((f) => f(k)) };
}
