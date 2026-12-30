// Something on its way, solid (E-1880): a mail that stops at the glass in
// front of who gets it, or a page that stops where the way ends. Once it is
// put right the glass sinks into the ground, or the way is there, and it
// arrives.
import type { Look, Part, Set } from "../../ds/viz/diorama";
import { color, slab } from "../../ds/viz/parts";
import { bow, dashes, glass, lacquer, metal, plate, shade, solid, T } from "../../ds/viz/stage";
import { APP, BOX, MAIL, PAGE, PANE, placed, UP, type Way } from "./wayplan";

export type Scene = { l: Way; open: boolean; what: typeof MAIL | typeof PAGE | typeof BOX; /** No glass: the way itself is missing. */ gap: boolean; /** The colors of the two tiles. */ tints: [string, string]; /** Counts the tries: with each one the mail sets out again. */ tries: number };

const ease = (n: number) => (n < 0.5 ? 4 * n ** 3 : 1 - (-2 * n + 2) ** 3 / 2);
const part = (n: number, from: number, to: number) => ease(Math.min(1, Math.max(0, (n - from) / (to - from))));

export function build({ l, open, what, gap, tints, tries }: Scene, c: Look): Set {
  const all = new T.Group(), parts: Part[] = [], { k } = l, warn = c.css("var(--warn)");
  const rgb = (v: number[]) => new T.Color().setRGB(v[0]! / 255, v[1]! / 255, v[2]! / 255, T.SRGBColorSpace);
  [l.from, l.to].forEach((x, i) => {
    const g = new T.Group(), tile = new T.Group(), s = l.tile, under = shade(s, s, s * 0.22, 5, c.dark ? 0.6 : 0.36);
    under.position.set(3, 0.3, 2);
    g.add(slab(l.a, i ? l.deep : l.b, UP * k, c));
    g.position.x = x;
    all.add(g);
    tile.position.set(x, UP * k - 2.4, i ? placed(l).tile : 0);
    tile.add(solid(plate(-s / 2, -s / 2, s, s, s * 0.225), APP * k, 1.5, lacquer(color(c, tints[i]!))), under);
    all.add(tile);
    parts.push({ key: i ? "to" : "from", body: tile, up: APP * k });
  });

  // The way lies in the ground, lit as far as the mail gets.
  const start = l.from + l.a / 2 + 7 * k, end = l.to - l.a / 2 - 7 * k, wide = end - start, r = 3.2 * k;
  const lane = (from: number, to: number) => plate(from, -r, to - from, 2 * r, r);
  const bed = solid(lane(start, gap && !open ? l.stop - 6 * k : end), 2, 0.4, metal(c.dark));
  const lit = new T.ExtrudeGeometry(lane(0, wide), { depth: 1.4, bevelEnabled: false, curveSegments: 10 }).rotateX(-Math.PI / 2), light = new T.Mesh(lit, glass(lit, 0, wide, c));
  light.material.emissiveIntensity *= c.dark ? 2.6 : 4;
  light.position.set(start, 1.4, 0);
  all.add(bed, light);
  if (gap && !open) {
    const none = dashes(lane(l.stop + 14 * k, end), 0.7 * k, warn);
    none.position.y = 2;
    all.add(none);
  }

  // The check.
  const pane = new T.Group(), deep = l.b * 0.92, d = 9 * k, high = PANE * k, shape = (less: number) => plate(-d / 2 + less, -deep / 2 + less, d - 2 * less, deep - 2 * less, d / 2 - less);
  const body = new T.ExtrudeGeometry(shape(0.8), { depth: high - 3, bevelEnabled: false, curveSegments: 14 }).rotateX(-Math.PI / 2);
  const front = new T.Mesh(body, new T.MeshPhysicalMaterial({ color: c.dark ? 0x9fb0c4 : 0xffffff, transparent: true, opacity: c.dark ? 0.2 : 0.46, roughness: 0.06, metalness: 0, clearcoat: 1, clearcoatRoughness: 0.04, depthWrite: false, side: T.DoubleSide }));
  front.renderOrder = 2;
  const rail = new T.ExtrudeGeometry(shape(0), { depth: 3.6 * k, bevelEnabled: false, curveSegments: 14 }).rotateX(-Math.PI / 2), tone = open ? rgb(bow(c, 1)) : rgb(warn);
  const edge = new T.Mesh(rail, new T.MeshBasicMaterial({ color: tone, toneMapped: false }));
  edge.position.y = high - 3.6 * k;
  pane.add(front, edge);
  pane.position.x = l.stop + 26 * k;
  const foot = solid(plate(-d / 2 - 3, -deep / 2 - 3, d + 6, deep + 6, d / 2 + 3), 4, 1, metal(c.dark)), dark = shade(d, deep, d / 2, 7, c.dark ? 0.55 : 0.28);
  foot.position.x = pane.position.x;
  dark.position.set(pane.position.x + 4, 0.2, 3);
  if (!gap) all.add(pane, foot, dark);

  // The mail: an envelope, its flap a little raised, leaning so that one sees its front.
  const mail = new T.Group(), w = 70 * k, h = 48 * k, paper = new T.Color(c.dark ? 0xe9ebf0 : 0xffffff), [top] = lacquer(paper), thick = 5 * k;
  const flap = new T.Shape([new T.Vector2(-w / 2 + 2, h / 2 - 1), new T.Vector2(0, -h * 0.08), new T.Vector2(w / 2 - 2, h / 2 - 1)]);
  const fold = solid(flap, 2 * k, 0.6, lacquer(rgb(bow(c, open ? 1 : 0.25)), 0.9));
  fold.position.y = thick - 0.4;
  if (what === BOX) {
    // A backup: closed on all sides, a band around it.
    const a = 50 * k, band = solid(plate(-a / 2 - 0.6, -a * 0.13, a + 1.2, a * 0.26, 2), 27 * k, 0.6, lacquer(rgb(bow(c, 1)), 0.86));
    mail.add(solid(plate(-a / 2, -a / 2, a, a, 7 * k), 26 * k, 1.4, [top!, lacquer(paper, 0.8)[1]!]), band);
  } else mail.add(solid(plate(-w / 2, -h / 2, w, h, 5 * k), thick, 1.2, [top!, lacquer(paper, 0.86)[1]!]));
  if (what === MAIL) mail.add(fold);
  else if (what === PAGE) {
    // A browser's window: its bar, and what stands on the page.
    const tone = lacquer(rgb(bow(c, open ? 1 : 0.25)), 0.9), grey = lacquer(new T.Color(c.dark ? 0xb4bac6 : 0xd5dae3), 0.9);
    const line = (x: number, y: number, a: number, b: number, m: T.Material[]) => {
      const o = solid(plate(x, y, a, b, b / 3), 1.6 * k, 0.4, m);
      o.position.y = thick - 0.3;
      mail.add(o);
    };
    line(-w / 2 + 5 * k, h / 2 - 14 * k, w - 10 * k, 9 * k, tone);
    line(-w / 2 + 5 * k, -h / 2 + 6 * k, w * 0.36, 22 * k, grey);
    line(-w / 2 + w * 0.36 + 10 * k, -h / 2 + 19 * k, w * 0.42, 9 * k, grey);
    line(-w / 2 + w * 0.36 + 10 * k, -h / 2 + 6 * k, w * 0.3, 9 * k, grey);
  }
  const soft = shade(w, h, 6, 7, c.dark ? 0.5 : 0.24);
  all.add(mail, soft);
  const home = l.from + l.tile * 0.2, goal = l.to, lies = placed(l).mail;
  if (!open) {
    // Where it would lie: its place is still empty.
    const free = dashes(plate(-w / 2, -h / 2, w, h, 5 * k), 0.8 * k, c.css("var(--mute)"));
    free.position.set(goal, UP * k - 1, lies);
    all.add(free);
  }
  const fill = (n: number) => {
    const go = open ? part(n, 0.3, 1) : part(n, 0, 0.82), from = open ? l.stop - 18 * k : home, x = from + ((open ? goal : l.stop - 18 * k) - from) * go;
    // It bumps against the glass and swings back a little.
    const bump = open || n < 0.82 ? 0 : Math.sin(((n - 0.82) / 0.18) * Math.PI) * 9 * k, on = 1 - part(go, 0, 0.4);
    const y = open ? 26 * k + Math.sin(go * Math.PI) * 34 * k + (UP * k - 3 - 26 * k) * go : (26 + on * (UP + APP + 6)) * k;
    mail.position.set(x - bump, y, open ? part(go, 0.3, 1) * lies : 0);
    mail.rotation.set(open ? 0.5 * (1 - go) : 0.5, 0, open ? 0.12 * (1 - go) : 0.12 + bump * 0.006);
    soft.position.set(x + 8 * k, open && go > 0.6 ? UP * k + 0.4 : 3.6, mail.position.z + 6 * k);
    pane.scale.y = open ? Math.max(0.03, 1 - part(n, 0, 0.34)) : 1;
    light.scale.x = Math.max(0.01, Math.min(1, (x - start + (open ? w / 2 : 0)) / wide));
  };
  fill(1);
  return { all, parts, reach: l.to + l.a, mid: l.mid, fill, pace: open ? 0.55 : 0.6, drop: [0.1, 0.12], play: `${open} ${tries}` };
}
