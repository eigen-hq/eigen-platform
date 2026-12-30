// The parts our solid pictures are made of (E-1770, E-1820): the plate of a
// server, a drum of data. Each is the same everywhere it stands.
import type { Look } from "./diorama";
import { bow, floor, glass, lacquer, metal, plate, seam, shade, shine, solid, T } from "./stage";

export const color = (c: Look, css: string) => {
  const [r, g, b] = c.css(css), k = Math.min(r, g, b) > 220 ? 262 : 300;
  return new T.Color().setRGB(r / k, g / k, b / k, T.SRGBColorSpace);
};

/** A server from above: a slab of metal with a sunken floor, a line of light around it. Its top is at `high`. */
export function slab(a: number, b: number, high: number, c: Look, tone?: [number, number, number]): T.Group {
  const g = new T.Group(), R = Math.min(22, b * 0.2), rim = 5, body = metal(c.dark), wall = plate(-a / 2, -b / 2, a, b, R);
  g.add(solid(plate(-a / 2, -b / 2, a, b, R), high - 3, 1, body));
  wall.holes.push(new T.Path(plate(-a / 2 + rim, -b / 2 + rim, a - 2 * rim, b - 2 * rim, R - rim).getPoints(14).reverse()));
  const ground = solid(plate(-a / 2 + rim - 1, -b / 2 + rim - 1, a - 2 * rim + 2, b - 2 * rim + 2, R - rim), 1, 0, floor(c.dark)), line = seam(plate(-a / 2, -b / 2, a, b, R), 1.1, c, tone), under = shade(a, b, R, 11, c.dark ? 0.55 : 0.3);
  ground.position.y = high - 3.4;
  line.position.y = high * 0.45;
  under.position.set(high * 0.3, 0.2, high * 0.16);
  g.add(solid(wall, high, 1.2, body), ground, line, under);
  if (!tone) g.add(shine(a, b, R, c));
  return g;
}

/** Something turned on a lathe: its outline from the bottom to the top, as [radius, height]. */
function turned(p: [number, number][], m: T.Material): T.Mesh {
  const o = new T.Mesh(new T.LatheGeometry(p.map(([r, y]) => new T.Vector2(r, y)), 72), m);
  o.castShadow = o.receiveShadow = true;
  return o;
}
/** A round slab with softly broken edges. */
const coin = (r: number, high: number, edge: number, m: T.Material) => {
  const n = 5, q = Math.PI / 2, up = Array.from({ length: n + 1 }, (_, i): [number, number] => [r - edge + Math.cos(-q + (q * i) / n) * edge, edge + Math.sin(-q + (q * i) / n) * edge]);
  return turned([[0, 0], ...up, ...up.toReversed().map(([x, y]): [number, number] => [x, high - y]), [0, high]], m);
};

export type StoreLook = { r: number; /** Its depth where it is a box; a drum without one. */ d?: number; h: number; /** 0 to 1. */ full?: number; /** What its lid is made of. */ lid: T.Color; short?: boolean };
/** A store of data, a drum or a box: a foot and a lid, glass between them, the light in it as high as it is full. */
export function store(d: StoreLook, c: Look, at: number, from: number, wide: number): { body: T.Group; up: number; fill: (k: number) => void } {
  const g = new T.Group(), foot = Math.max(2.4, d.h * 0.06), cap = Math.max(4, d.h * 0.13), room = d.h - foot - cap, body = metal(c.dark), box = d.d !== undefined, w = 2 * d.r, deep = d.d ?? w, R = box ? Math.min(9, deep * 0.16) : d.r;
  /** Its ground, that much smaller on every side. */
  const flat = (less: number) => plate(-w / 2 + less, -deep / 2 + less, w - 2 * less, deep - 2 * less, Math.max(1, R - less));
  const disc = (high: number, edge: number, m: T.Material) => (box ? solid(flat(0), high, edge, m) : coin(d.r, high, edge, m));
  const wall = (less: number) => {
    if (!box) return new T.CylinderGeometry(d.r - less, d.r - less, room, 72, 1, true).translate(0, room / 2, 0);
    const e = new T.ExtrudeGeometry(flat(less), { depth: room, bevelEnabled: false, curveSegments: 14 });
    // Only its sides: lid and foot close it.
    const side = e.groups[1]!;
    for (const k of ["position", "normal", "uv"]) {
      const a = e.getAttribute(k);
      e.setAttribute(k, new T.BufferAttribute(a.array.slice(side.start * a.itemSize, (side.start + side.count) * a.itemSize), a.itemSize));
    }
    e.clearGroups();
    return e.rotateX(-Math.PI / 2);
  };
  const base = disc(foot, 1, body), lid = disc(cap, Math.min(1.6, cap / 3), lacquer(d.lid)[0]!);
  lid.position.y = d.h - cap;
  const dark = shade(w, deep, R, 5, c.dark ? 0.6 : 0.36);
  dark.position.set(3, 0.3, 2);
  g.add(base, lid, dark);
  // The back of the glass is smoked, its front only catches the light.
  const back = new T.Mesh(wall(1.2), new T.MeshPhysicalMaterial({ color: c.dark ? 0x1a1d22 : 0xc3c9d4, roughness: 0.5, side: T.BackSide }));
  const front = new T.Mesh(wall(0.8), new T.MeshPhysicalMaterial({ color: c.dark ? 0x9fb0c4 : 0xffffff, transparent: true, opacity: c.dark ? 0.16 : 0.3, roughness: 0.06, metalness: 0, clearcoat: 1, clearcoatRoughness: 0.04, specularIntensity: 1, depthWrite: false }));
  back.position.y = front.position.y = foot;
  front.renderOrder = 2;
  g.add(back, front);
  let fill = (_: number) => {};
  if (d.full !== undefined) {
    const high = Math.max(2.2, d.full * (room - 1)), [r, gr, b] = d.short ? c.css("var(--warn)") : bow(c, (at - from) / wide), tone = new T.Color().setRGB(r / 255, gr / 255, b / 255, T.SRGBColorSpace);
    const inner = new T.ExtrudeGeometry(flat(2.6), { depth: 1, bevelEnabled: false, curveSegments: 40 }).rotateX(-Math.PI / 2);
    const light = new T.Mesh(inner, d.short ? new T.MeshPhysicalMaterial({ color: tone.clone().multiplyScalar(0.82), emissive: tone, emissiveIntensity: 0.25, roughness: 0.34, clearcoat: 1 }) : glass(inner, from - at, wide, c));
    light.material.emissiveIntensity *= c.dark ? 1.6 : 1.2;
    // Its surface is the brightest: that is the level one reads.
    const edge = flat(2.6);
    edge.holes.push(new T.Path(flat(3.7).getPoints(40).reverse()));
    const top = new T.Mesh(new T.ShapeGeometry(edge, 40), new T.MeshBasicMaterial({ color: tone.clone().lerp(new T.Color(0xffffff), c.dark ? 0.45 : 0.2), toneMapped: false }));
    top.rotation.x = -Math.PI / 2;
    light.position.y = foot;
    g.add(light, top);
    fill = (k) => ((light.scale.y = Math.max(0.01, high * k)), (top.position.y = foot + high * k + 0.15));
    fill(1);
  }
  return { body: g, up: d.h, fill };
}

/** Light that runs in the ground from one part to another. */
export function trace(points: [number, number][], y: number, c: Look, from: number, wide: number): T.Mesh {
  const path = new T.CurvePath<T.Vector3>(), v = points.map(([x, z]) => new T.Vector3(x, y, z));
  v.slice(1).forEach((p, i) => path.add(new T.LineCurve3(v[i]!, p)));
  const g = new T.TubeGeometry(path as unknown as T.Curve<T.Vector3>, 60, 1.2, 8), p = g.getAttribute("position"), out = new Float32Array(p.count * 3);
  for (let i = 0; i < p.count; i++) new T.Color().setRGB(...(bow(c, (p.getX(i) - from) / wide).map((n) => n / 255) as [number, number, number]), T.SRGBColorSpace).toArray(out, i * 3);
  g.setAttribute("color", new T.BufferAttribute(out, 3));
  return new T.Mesh(g, new T.MeshBasicMaterial({ vertexColors: true, toneMapped: false }));
}
