// Draws a stage without a graphics card (E-1829). The browser's own stand-in
// for one works in the process that also puts the page on the screen, and
// holds that up for seconds. This does the same work here, in the painter's
// worker, and disturbs nobody. It knows what our parts are made of and nothing
// else: triangles, the two materials, one light with its shadow, a pale room.
import * as T from "three";

const { min, max, floor, ceil, sqrt } = Math;
const linear = Float32Array.from({ length: 256 }, (_, i) => (i <= 10.31 ? i / 255 / 12.92 : ((i / 255 + 0.055) / 1.055) ** 2.4));
const coded = Float32Array.from({ length: 4097 }, (_, i) => 255 * (i / 4096 <= 0.0031308 ? (i / 4096) * 12.92 : 1.055 * (i / 4096) ** (1 / 2.4) - 0.055));
const code = (v: number) => coded[(min(1, max(0, v)) * 4096 + 0.5) | 0]!;

type Sheet = { w: number; h: number; d: Uint8ClampedArray; coded: boolean };
const sheets = new WeakMap<T.Texture, Sheet>();
function sheet(t: T.Texture): Sheet {
  let s = sheets.get(t);
  if (!s) {
    const c = t.image as OffscreenCanvas;
    sheets.set(t, (s = { w: c.width, h: c.height, d: c.getContext("2d")!.getImageData(0, 0, c.width, c.height).data, coded: t.colorSpace === T.SRGBColorSpace }));
  }
  return s;
}
const texel = new Float32Array(4);
function look(s: Sheet, u: number, v: number): void {
  const x = min(s.w - 1, max(0, u * s.w - 0.5)), y = min(s.h - 1, max(0, (1 - v) * s.h - 0.5)), x0 = floor(x), y0 = floor(y), fx = x - x0, fy = y - y0;
  const a = (y0 * s.w + x0) * 4, r = x0 + 1 < s.w ? 4 : 0, b = y0 + 1 < s.h ? s.w * 4 : 0;
  for (let k = 0; k < 4; k++) {
    const m = (s.d[a + k]! * (1 - fx) + s.d[a + r + k]! * fx) * (1 - fy) + (s.d[a + b + k]! * (1 - fx) + s.d[a + b + r + k]! * fx) * fy;
    texel[k] = k < 3 && s.coded ? linear[(m + 0.5) | 0]! : m / 255;
  }
}

/** Every triangle of a mesh: per corner its place on the picture and its depth, then whatever else it carries. */
type Mesh = T.Mesh<T.BufferGeometry, T.Material | T.Material[]>;
const v = new T.Vector3();
function placed(m: Mesh, to: T.Matrix4): Float32Array {
  const p = m.geometry.getAttribute("position"), out = new Float32Array(p.count * 3), all = to.clone().multiply(m.matrixWorld);
  for (let i = 0; i < p.count; i++) v.fromBufferAttribute(p, i).applyMatrix4(all).toArray(out, i * 3);
  return out;
}
function runs(m: Mesh): { of: T.Material; from: number; to: number }[] {
  const n = m.geometry.index?.count ?? m.geometry.getAttribute("position").count;
  return Array.isArray(m.material) ? m.geometry.groups.map((g) => ({ of: (m.material as T.Material[])[g.materialIndex ?? 0]!, from: g.start, to: min(n, g.start + g.count) })) : [{ of: m.material, from: 0, to: n }];
}
/** Walks the pixels of one triangle; w0 to w2 say how near each corner is. */
function walk(p: Float32Array, a: number, b: number, c: number, W: number, H: number, side: T.Side, hit: (i: number, w0: number, w1: number, w2: number, turned: boolean) => void): void {
  const ax = p[a * 3]!, ay = p[a * 3 + 1]!, bx = p[b * 3]!, by = p[b * 3 + 1]!, cx = p[c * 3]!, cy = p[c * 3 + 1]!, area = (bx - ax) * (cy - ay) - (by - ay) * (cx - ax);
  // The picture's y runs down, so what faces us runs the other way round.
  const turned = area > 0;
  if (!area || (side === T.FrontSide && turned) || (side === T.BackSide && !turned)) return;
  const x0 = max(0, ceil(min(ax, bx, cx) - 0.5)), x1 = min(W - 1, floor(max(ax, bx, cx) - 0.5)), y0 = max(0, ceil(min(ay, by, cy) - 0.5)), y1 = min(H - 1, floor(max(ay, by, cy) - 0.5));
  const k = 1 / area, d0 = (by - cy) * k, d1 = (cy - ay) * k, d2 = (ay - by) * k, e0 = (cx - bx) * k, e1 = (ax - cx) * k;
  // An edge two triangles share belongs to one of them.
  const own = (dx: number, dy: number) => dx > 0 || (dx === 0 && dy > 0), o0 = own(d0, e0), o1 = own(d1, e1), o2 = own(d2, (bx - ax) * k);
  for (let y = y0; y <= y1; y++) {
    const px = x0 + 0.5, py = y + 0.5;
    let w0 = (px - bx) * d0 + (py - by) * e0, w1 = (px - cx) * d1 + (py - cy) * e1;
    for (let x = x0; x <= x1; x++, w0 += d0, w1 += d1) {
      const w2 = 1 - w0 - w1;
      if ((w0 > 0 || (w0 === 0 && o0)) && (w1 > 0 || (w1 === 0 && o1)) && (w2 > 0 || (w2 === 0 && o2))) hit(y * W + x, w0, w1, w2, turned);
    }
  }
}

/** What the light sees: how far it gets. */
function shadows(key: T.DirectionalLight, casts: Mesh[], n: number): { far: Float32Array; to: T.Matrix4 } {
  key.shadow.updateMatrices(key);
  const to = new T.Matrix4().makeScale(n, n, 1).multiply(key.shadow.matrix), far = new Float32Array(n * n).fill(1);
  for (const m of casts) {
    const p = placed(m, to), idx = m.geometry.index?.array;
    for (const r of runs(m))
      for (let t = r.from; t < r.to; t += 3) {
        const [a, b, c] = idx ? [idx[t]!, idx[t + 1]!, idx[t + 2]!] : [t, t + 1, t + 2];
        walk(p, a, b, c, n, n, T.DoubleSide, (i, w0, w1, w2) => {
          const z = p[a * 3 + 2]! * w0 + p[b * 3 + 2]! * w1 + p[c * 3 + 2]! * w2;
          if (z < far[i]!) far[i] = z;
        });
      }
  }
  return { far, to };
}

/** The pale room around it: how bright it is that way, evenly and as it shows in a surface. */
const ROOM = { low: 0.8, high: 1.15 };
const around = (y: number) => ROOM.low + (ROOM.high - ROOM.low) * (0.5 + 0.5 * y);

export function byHand(scene: T.Scene, cam: T.OrthographicCamera, key: T.DirectionalLight, W: number, H: number): ImageData {
  scene.updateMatrixWorld();
  cam.updateMatrixWorld();
  const solid: Mesh[] = [], clear: Mesh[] = [], casts: Mesh[] = [];
  let sky: T.HemisphereLight | undefined;
  scene.traverseVisible((o) => {
    if ((o as T.HemisphereLight).isHemisphereLight) sky = o as T.HemisphereLight;
    if (!(o as T.Mesh).isMesh) return;
    const m = o as Mesh;
    ([m.material].flat()[0]!.transparent ? clear : solid).push(m);
    if (m.castShadow) casts.push(m);
  });
  const n = 1024, { far, to } = shadows(key, casts, n), view = new T.Matrix4().makeScale(W / 2, -H / 2, 1).setPosition(W / 2, H / 2, 0).multiply(cam.projectionMatrix).multiply(cam.matrixWorldInverse);
  const deep = (m: Mesh) => v.setFromMatrixPosition(m.matrixWorld).applyMatrix4(view).z;
  solid.sort((a, b) => deep(a) - deep(b));
  clear.sort((a, b) => a.renderOrder - b.renderOrder || deep(b) - deep(a));
  const L = key.getWorldPosition(new T.Vector3()).normalize(), V = new T.Vector3(0, 0, 1).transformDirection(cam.matrixWorld), half = L.clone().add(V).normalize();
  const vh = max(0, V.dot(half)), nearF = (1 - vh) ** 5, sun = key.intensity, up = sky!.color.clone().multiplyScalar(sky!.intensity), down = sky!.groundColor.clone().multiplyScalar(sky!.intensity), room = scene.environmentIntensity;
  const zs = new Float32Array(W * H).fill(1), out = new Float32Array(W * H * 4), nm = new T.Matrix3(), rgb = new Float32Array(3);
  /** How the light itself glints on a surface this rough. */
  const glint = (nh: number, nl: number, nv: number, rough: number) => {
    const a = rough * rough, a2 = a * a, d = nh * nh * (a2 - 1) + 1;
    return ((a2 / (Math.PI * d * d)) * 0.5 * nl) / max(1e-4, nl * sqrt(a2 + (1 - a2) * nv * nv) + nv * sqrt(a2 + (1 - a2) * nl * nl));
  };
  for (const m of [...solid, ...clear]) {
    const g = m.geometry, p = placed(m, view), s = m.receiveShadow ? placed(m, to) : undefined, idx = g.index?.array, uv = g.getAttribute("uv"), paint = g.getAttribute("color"), normal = g.getAttribute("normal"), ns = new Float32Array(p.length);
    nm.getNormalMatrix(m.matrixWorld);
    if (normal) for (let i = 0; i < normal.count; i++) v.fromBufferAttribute(normal, i).applyMatrix3(nm).normalize().toArray(ns, i * 3);
    for (const r of runs(m)) {
      const of = r.of as T.MeshPhysicalMaterial, lit = !!of.isMeshStandardMaterial, map = of.map ? sheet(of.map) : undefined, own = of.color, glow = lit ? of.emissive : undefined, open = of.transparent, metal = lit ? of.metalness : 0, coat = lit ? of.clearcoat : 0;
      const rough = max(0.05, of.roughness), sheen = max(0.05, of.clearcoatRoughness);
      for (let t = r.from; t < r.to; t += 3) {
        const [a, b, c] = idx ? [idx[t]!, idx[t + 1]!, idx[t + 2]!] : [t, t + 1, t + 2], mix = (q: ArrayLike<number>, size: number, k: number, w0: number, w1: number, w2: number) => q[a * size + k]! * w0 + q[b * size + k]! * w1 + q[c * size + k]! * w2;
        walk(p, a, b, c, W, H, of.side, (i, w0, w1, w2, turned) => {
          const z = mix(p, 3, 2, w0, w1, w2);
          if (z >= zs[i]!) return;
          let R = own.r, G = own.g, B = own.b, A = open ? of.opacity : 1, tr = 1, tg = 1, tb = 1;
          if (map) {
            look(map, mix(uv!.array, 2, 0, w0, w1, w2), mix(uv!.array, 2, 1, w0, w1, w2));
            ((tr = texel[0]!), (tg = texel[1]!), (tb = texel[2]!));
            ((R *= tr), (G *= tg), (B *= tb));
            if (open) A *= texel[3]!;
          }
          if (of.vertexColors) ((R *= mix(paint!.array, 3, 0, w0, w1, w2)), (G *= mix(paint!.array, 3, 1, w0, w1, w2)), (B *= mix(paint!.array, 3, 2, w0, w1, w2)));
          if (lit) {
            let nx = mix(ns, 3, 0, w0, w1, w2), ny = mix(ns, 3, 1, w0, w1, w2), nz = mix(ns, 3, 2, w0, w1, w2);
            const l = (turned ? -1 : 1) / (sqrt(nx * nx + ny * ny + nz * nz) || 1);
            ((nx *= l), (ny *= l), (nz *= l));
            const nl = max(0, nx * L.x + ny * L.y + nz * L.z), nv = max(0.02, nx * V.x + ny * V.y + nz * V.z), nh = max(0, nx * half.x + ny * half.y + nz * half.z);
            let light = 1;
            if (s && nl > 0) {
              const sx = floor(mix(s, 3, 0, w0, w1, w2)), sy = floor(mix(s, 3, 1, w0, w1, w2)), sz = mix(s, 3, 2, w0, w1, w2) - 0.0016;
              if (sx > 2 && sy > 2 && sx < n - 3 && sy < n - 3) {
                light = 0;
                for (let y = -2; y <= 2; y++) for (let x = -2; x <= 2; x++) if (sz <= far[(sy + y) * n + sx + x]!) light += 0.04;
              }
            }
            const h = 0.5 + 0.5 * ny, beam = (sun * light * nl) / Math.PI, shows = around(2 * nv * ny - V.y) * room, even = around(ny) * room;
            const edge = (1 - nv) ** 5, spot = sun * light * nl ? sun * light * glint(nh, nl, nv, rough) : 0, cf = coat * (0.04 + 0.96 * edge), cspot = coat && nl ? sun * light * glint(nh, nl, nv, sheen) * coat * (0.04 + 0.96 * nearF) : 0;
            const f = (x: number, u: number, d: number, e: number) => {
              const f0 = 0.04 * of.specularIntensity * (1 - metal) + x * metal, fr = f0 + (max(1 - rough, f0) - f0) * edge;
              return (x * (1 - metal) * (beam + (d + (u - d) * h) / Math.PI + even) + spot * (f0 + (1 - f0) * nearF) + shows * fr + e) * (1 - cf) + cspot + shows * cf;
            };
            const e = of.emissiveIntensity, onGlow = of.emissiveMap;
            rgb[0] = f(R, up.r, down.r, glow!.r * e * (onGlow ? tr : 1));
            rgb[1] = f(G, up.g, down.g, glow!.g * e * (onGlow ? tg : 1));
            rgb[2] = f(B, up.b, down.b, glow!.b * e * (onGlow ? tb : 1));
            neutral(rgb);
            ((R = rgb[0]), (G = rgb[1]), (B = rgb[2]));
          }
          const o = i * 4, rest = 1 - A;
          out[o] = code(R) * A + out[o]! * rest;
          out[o + 1] = code(G) * A + out[o + 1]! * rest;
          out[o + 2] = code(B) * A + out[o + 2]! * rest;
          out[o + 3] = 255 * A + out[o + 3]! * rest;
          if (of.depthWrite) zs[i] = z;
        });
      }
    }
  }
  const done = new ImageData(W, H), d = done.data;
  for (let o = 0; o < out.length; o += 4) {
    const a = out[o + 3]!;
    if (!a) continue;
    for (let k = 0; k < 3; k++) d[o + k] = (out[o + k]! * 255) / a;
    d[o + 3] = a;
  }
  return done;
}
/** The same tones as with a graphics card: bright light turns pale, everything else keeps its color (Khronos PBR Neutral). */
function neutral(c: Float32Array): void {
  const x = min(c[0]!, c[1]!, c[2]!), off = x < 0.08 ? x - 6.25 * x * x : 0.04, peak = max(c[0]!, c[1]!, c[2]!) - off;
  for (let k = 0; k < 3; k++) c[k]! -= off;
  if (peak < 0.76) return;
  const top = 1 - 0.0576 / (peak + 0.24 - 0.76), g = 1 - 1 / (0.15 * (peak - top) + 1);
  for (let k = 0; k < 3; k++) c[k] = c[k]! * (top / peak) * (1 - g) + top * g;
}
