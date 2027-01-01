// The nights and where they are kept, solid (E-1831).
import type { Look, Part, Set } from "../../ds/viz/diorama";
import { color, slab } from "../../ds/viz/parts";
import { bow, dashes, lacquer, metal, plate, shade, shine, solid, T } from "../../ds/viz/stage";
import { APP, FOOT, type Nights } from "./nightplan";

/** Whether there is a copy of a night. */
export type How = "ok" | "miss";
export type Scene = { plan: Nights; /** From the oldest at the bottom to the picked one. */ nights: How[]; /** Each app's color; "out" where it is not in the copy, "soon" where that is still to come. */ tints: string[]; keys: string[]; /** Per place, which nights arrived; none is a place still free. */ places: (How[] | undefined)[] };

export function build({ plan: l, nights, tints, keys, places }: Scene, c: Look): Set {
  const all = new T.Group(), parts: Part[] = [], n = nights.length, warn = c.css("var(--warn)"), mute = c.css("var(--mute)");
  const tone = (rgb: number[]) => new T.Color().setRGB(rgb[0]! / 255, rgb[1]! / 255, rgb[2]! / 255, T.SRGBColorSpace);
  const off = (i: number) => tints[i] === "out" || tints[i] === "soon";
  /** Nights of one size: each its color by its age, dashes where there is no copy. */
  const night = (a: number, b: number, thick: number) => {
    const shape = plate(-a / 2, -b / 2, a, b, Math.min(18, b * 0.16)), all = solid(shape, thick, Math.min(1.2, thick / 4), metal(c.dark));
    return (how: How, age: number) => {
      if (how === "miss") return dashes(shape, Math.max(0.6, thick * 0.08), warn);
      const t = tone(bow(c, age)), one = all.clone();
      one.material = new T.MeshPhysicalMaterial({ color: t.clone().multiplyScalar(c.dark ? 0.62 : 0.9), emissive: t, emissiveIntensity: c.dark ? 0.16 : 0.05, roughness: 0.36, clearcoat: 1, clearcoatRoughness: 0.15 });
      return one;
    };
  };
  const ground = shine(l.a, l.b, 18, c), under = shade(l.a, l.b, 18, 10, c.dark ? 0.5 : 0.26);
  ground.position.set(l.x, 0.4, l.z);
  under.position.set(l.x + 5, 0.2, l.z + 3);
  all.add(ground, under);
  // They come down one after the other as they were made, the apps onto the newest; meanwhile the places fill.
  const main = night(l.a, l.b, l.thick), small = night(l.small.a, l.small.a, l.small.thick), pause = Math.min(0.06, 0.8 / n), built = 0.1 + n * pause;
  nights.forEach((how, i) => {
    const o = main(how, (n - 1 - i) / Math.max(1, n - 1));
    o.position.set(l.x, i * l.step, l.z);
    all.add(o);
    parts.push({ key: `night/${i}`, body: o, base: true, at: 0.1 + i * pause });
  });
  const top = (n - 1) * l.step + l.thick;
  l.apps.forEach((p, i) => {
    const g = new T.Group(), s = l.tile, shape = plate(-s / 2, -s / 2, s, s, s * 0.225);
    g.position.set(p.x, top, p.z);
    if (off(i)) {
      const o = dashes(shape, 1.1, tints[i] === "out" ? warn : mute);
      o.position.y = 1;
      g.add(o);
    } else {
      const soft = shade(s, s, s * 0.22, 4, 0.4);
      soft.position.set(2, 0.3, 1.5);
      g.add(solid(shape, APP, 1.4, lacquer(color(c, tints[i]!))), soft);
    }
    all.add(g);
    parts.push({ key: keys[i]!, body: g, up: off(i) ? 1.5 : APP, at: built + 0.1 + i * Math.min(0.03, 0.5 / l.apps.length) });
  });
  l.places.forEach((p, i) => {
    const g = new T.Group(), has = places[i];
    g.position.set(p.x, 0, p.z);
    if (!has) g.add(dashes(plate(-l.plate / 2, -l.plate / 2, l.plate, l.plate, l.plate * 0.2), 0.9, mute));
    else {
      g.add(slab(l.plate, l.plate, FOOT, c));
      has.forEach((how, j) => {
        // Of the nights that did not arrive only the last one is drawn: so high it should be.
        if (how === "miss" && has[j + 1] === "miss") return;
        const o = small(how, (has.length - 1 - j) / Math.max(1, has.length - 1));
        o.position.y = FOOT - 2 + j * l.small.step;
        g.add(o);
        parts.push({ key: `place/${i}/${j}`, body: o, base: true, at: 0.35 + i * 0.12 + j * pause });
      });
    }
    all.add(g);
    // A free place has a button of its own.
    parts.push({ key: `place/${i}`, body: g, base: !has, at: 0.15 + i * 0.12 });
  });
  return { all, parts, reach: Math.max(l.a, l.b) * 1.35, mid: l.mid };
}
