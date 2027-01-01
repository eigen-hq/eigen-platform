// The one stage all our solid pictures stand on (E-1770): one camera, one
// light, one set of materials, so that everything drawn as it is looks like
// one family. One renderer draws them all, each into its own canvas.
import * as T from "three";
import { RoomEnvironment } from "three/addons/environments/RoomEnvironment.js";
import { byHand } from "./byhand";
import { standIn } from "./card";
import type { Look } from "./diorama";

// It runs in a worker of its own (painter.ts), never on the page's thread.
let gl: T.WebGLRenderer | undefined, room: T.Texture | undefined, soft: boolean | undefined;
const sheet = new OffscreenCanvas(1, 1);
let ink: OffscreenCanvasRenderingContext2D;
/** What draws them; nothing where there is no graphics card, then it is done by hand (byhand.ts). */
function renderer(): T.WebGLRenderer | undefined {
  if (soft !== undefined) return gl;
  const canvas = new OffscreenCanvas(1, 1), context = canvas.getContext("webgl2", { alpha: true, antialias: true, depth: true, stencil: false, failIfMajorPerformanceCaveat: true });
  soft = !context || standIn(context);
  ink = sheet.getContext("2d", { willReadFrequently: soft })!;
  if (soft || !context) return void context?.getExtension("WEBGL_lose_context")?.loseContext();
  gl = new T.WebGLRenderer({ canvas, context });
  // Asking after each shader would wait for the card.
  gl.debug.checkShaderErrors = false;
  gl.toneMapping = T.NeutralToneMapping;
  gl.shadowMap.enabled = true;
  gl.shadowMap.type = T.VSMShadowMap;
  gl.shadowMap.autoUpdate = false;
  const env = new T.PMREMGenerator(gl);
  room = env.fromScene(new RoomEnvironment(), 0.03).texture;
  env.dispose();
  return gl;
}

// How fast the graphics card is through with a picture. It says nothing by
// itself and takes on more than it can do; then every window on the screen
// waits with it (E-1910). So it never has more than two before it, and while things
// move a slow card draws them less finely.
let slow = 0, drawn = 0, took = 0, fast = 1, busy = Promise.resolve(), before = busy;
/** Whether this computer can move them: else they stand still. */
export const nimble = () => !!renderer() && slow < 3;
/** Once the one before the last picture is done: while the card is at one, the next is laid ready. */
export const done = () => before;
async function watch(g: WebGL2RenderingContext): Promise<void> {
  const fence = g.fenceSync(g.SYNC_GPU_COMMANDS_COMPLETE, 0), began = performance.now();
  g.flush();
  let ms = 0;
  while (fence && ms < 1000 && !g.isContextLost() && g.getSyncParameter(fence, g.SYNC_STATUS) !== g.SIGNALED) {
    await new Promise((r) => setTimeout(r, 1));
    ms = performance.now() - began;
  }
  g.deleteSync(fence);
  // The first ones take long everywhere: the card learns the materials.
  if (++drawn < 12) return;
  slow = ms > 150 ? slow + 1 : nimble() ? 0 : slow;
  took += (ms - took) * 0.2;
  if (took > 14 && fast > 0.5) [fast, took] = [Math.max(0.5, fast * 0.85), 7];
}

/** What changed since a picture was drawn: nothing, only from where one looks, or what stands there. */
export type Moved = "" | "view" | "parts";
export type Stage = { scene: T.Scene; key: T.DirectionalLight; /** As if it turned by so much: one walks around it, so its light and shadows stay. */ look(turn: number): void; /** Once the graphics card knows how all of it is drawn: it learns that beside the page, not in its way. */ ready(): Promise<unknown>; /** Draws it, if something moved or it has another size; finer once it stands. */ draw(w: number, h: number, dpr: number, moved: Moved, stands: boolean): ImageBitmap | undefined; dispose(): void };
/** An empty stage with its light. rise is how steeply the camera looks down, reach how far the light has to go. */
export function stage(rise: number, reach: number, dark: boolean): Stage {
  const r = renderer(), scene = new T.Scene(), cam = new T.OrthographicCamera(-1, 1, 1, -1, 1, 6000);
  scene.environment = room ?? null;
  scene.environmentIntensity = dark ? 0.62 : 0.66;
  const look = (turn: number) => {
    cam.position.set(-Math.sin(turn) * Math.cos(rise) * 2500, Math.sin(rise) * 2500, Math.cos(turn) * Math.cos(rise) * 2500);
    cam.lookAt(0, 0, 0);
  };
  look(0);
  const key = new T.DirectionalLight(0xffffff, dark ? 2.4 : 2.3);
  key.position.set(-460, 900, -150);
  key.castShadow = true;
  // A small picture needs no large shadow, and that is most of the work.
  const map = reach > 300 ? 2048 : 1024;
  key.shadow.mapSize.set(map, map);
  Object.assign(key.shadow.camera, { left: -reach, right: reach, top: reach, bottom: -reach, near: 100, far: 2200 });
  key.shadow.radius = (5 * map) / 2048;
  key.shadow.blurSamples = map > 1024 ? 11 : 7;
  key.shadow.bias = -0.0004;
  key.shadow.camera.updateProjectionMatrix();
  scene.add(key, new T.HemisphereLight(0xffffff, dark ? 0x0c0d10 : 0xdfe3ea, dark ? 0.3 : 0.5));
  let was = "";
  return {
    scene,
    key,
    look,
    ready: async () => r && Promise.race([r.compileAsync(scene, cam), new Promise((ok) => setTimeout(ok, 2000))]),
    draw(w, h, dpr, moved, stands) {
      // Drawn larger than it is shown: every edge comes out smooth. What moves needs less, nobody sees the difference.
      const fine = stands || !r ? (dpr < 2 ? 2 : 1.5) : dpr < 2 ? Math.max(1, 1.5 * fast) : fast, W = Math.round(w * dpr * fine), H = Math.round(h * dpr * fine);
      if (!W || !H || (!moved && was === `${W} ${H}`)) return;
      const first = !was;
      was = `${W} ${H}`;
      Object.assign(cam, { left: -w / 2, right: w / 2, top: h / 2, bottom: -h / 2 });
      cam.updateProjectionMatrix();
      [sheet.width, sheet.height] = [Math.round(w * dpr), Math.round(h * dpr)];
      ink.imageSmoothingQuality = "high";
      if (r) {
        const size = r.getSize(new T.Vector2());
        if (size.x < W || size.y < H) r.setSize(Math.max(size.x, W), Math.max(size.y, H), false);
        r.setViewport(0, 0, W, H);
        r.setScissor(0, 0, W, H);
        r.setScissorTest(true);
        // The light stands still: where only the view turns, the shadows stay.
        r.shadowMap.needsUpdate = first || moved === "parts";
        r.render(scene, cam);
        ink.drawImage(r.domElement, 0, r.domElement.height - H, W, H, 0, 0, sheet.width, sheet.height);
        [before, busy] = [busy, watch(r.getContext() as WebGL2RenderingContext)];
      } else {
        const large = new OffscreenCanvas(W, H);
        large.getContext("2d", { willReadFrequently: true })!.putImageData(byHand(scene, cam, key, W, H), 0, 0);
        ink.drawImage(large, 0, 0, sheet.width, sheet.height);
      }
      return sheet.transferToImageBitmap();
    },
    dispose() {
      // Not the materials: the graphics card would forget how each is drawn, and learn it anew with the next picture. There are a dozen kinds of them, whatever is built.
      scene.traverse((o) => {
        const m = o as T.Mesh;
        m.geometry?.dispose();
        for (const x of [m.material].flat()) (x as T.MeshBasicMaterial | undefined)?.map?.dispose();
      });
      key.dispose();
    },
  };
}

/** A rounded rectangle on the ground, from its left front corner; each corner may have a radius of its own, from there to the right and round. */
export function plate(x: number, y: number, w: number, h: number, r: number | number[]): T.Shape {
  return outline([[x, y], [x + w, y], [x + w, y + h], [x, y + h]], r);
}
/** Any outline with right angles, each corner rounded with a true arc, inner ones too. */
export function outline(p: [number, number][], r: number | number[]): T.Shape {
  const s = new T.Shape(), n = p.length;
  for (let i = 0; i < n; i++) {
    const a = p[(i + n - 1) % n]!, b = p[i]!, c = p[(i + 1) % n]!;
    const d1 = Math.hypot(b[0] - a[0], b[1] - a[1]), d2 = Math.hypot(c[0] - b[0], c[1] - b[1]), k = Math.max(0.01, Math.min(typeof r === "number" ? r : r[i]!, d1 / 2, d2 / 2));
    const u: [number, number] = [(b[0] - a[0]) / d1, (b[1] - a[1]) / d1], v: [number, number] = [(c[0] - b[0]) / d2, (c[1] - b[1]) / d2];
    const from: [number, number] = [b[0] - u[0] * k, b[1] - u[1] * k], mid: [number, number] = [from[0] + v[0] * k, from[1] + v[1] * k];
    if (i) s.lineTo(...from);
    else s.moveTo(...from);
    const at = Math.atan2(from[1] - mid[1], from[0] - mid[0]), left = u[0] * v[1] - u[1] * v[0] > 0;
    s.absarc(mid[0], mid[1], k, at, at + ((left ? 1 : -1) * Math.PI) / 2, !left);
  }
  s.closePath();
  return s;
}
/** Something solid of this outline, standing on the ground, its edges softly broken as on a milled part. */
export function solid(shape: T.Shape, high: number, edge: number, material: T.Material | T.Material[]): T.Mesh {
  const g = new T.ExtrudeGeometry(shape, { depth: high - 2 * edge, bevelEnabled: edge > 0, bevelThickness: edge, bevelSize: edge, bevelOffset: -edge, bevelSegments: 5, curveSegments: 14 });
  g.rotateX(-Math.PI / 2);
  g.translate(0, edge, 0);
  const m = new T.Mesh(g, material);
  m.castShadow = m.receiveShadow = true;
  return m;
}

export const metal = (dark: boolean) => new T.MeshPhysicalMaterial(dark ? { color: 0x5a5e66, metalness: 0.7, roughness: 0.42 } : { color: 0xc9ced8, metalness: 0.45, roughness: 0.38 });
export const floor = (dark: boolean) => new T.MeshPhysicalMaterial({ color: dark ? 0x0d0e10 : 0xb3b8c2, roughness: 0.55, specularIntensity: dark ? 0.35 : 1 });
/** What an app is made of: the lacquer of its icon, its sides a little darker, so that a white one keeps its edges. */
export const lacquer = (color: T.Color, side = 0.8) => [color, color.clone().multiplyScalar(side)].map((c) => new T.MeshPhysicalMaterial({ color: c, roughness: 0.42, clearcoat: 0.8, clearcoatRoughness: 0.22 }));
/** Clear glass one looks through, so dense on dark and on light. */
export const clear = (c: Look, dark: number, light: number, side: T.Side = T.DoubleSide) => new T.MeshPhysicalMaterial({ color: c.dark ? 0x9fb0c4 : 0xffffff, transparent: true, opacity: c.dark ? dark : light, roughness: 0.06, metalness: 0, clearcoat: 1, clearcoatRoughness: 0.04, depthWrite: false, side });
/** The colors of the look a picture is made of, from the first one to its blue: the same way in both tones. */
export function bow(look: Look, k: number): [number, number, number] {
  const n = look.ramp.length - 1, at = Math.max(0, Math.min(1, k)) * 0.7 * n, i = Math.min(n - 1, Math.floor(at)), a = look.ramp[i]!, b = look.ramp[i + 1]!;
  return [0, 1, 2].map((c) => a[c]! + (b[c]! - a[c]!) * (at - i)) as [number, number, number];
}
/** Glass with light in it, colored along the look's gradient from left to right over the whole width. */
export function glass(g: T.BufferGeometry, from: number, wide: number, look: Look): T.MeshPhysicalMaterial {
  const p = g.getAttribute("position"), uv = new Float32Array(p.count * 2), n = 256, c = new OffscreenCanvas(n, 1);
  for (let i = 0; i < p.count; i++) uv.set([(p.getX(i) - from) / wide, 0.5], i * 2);
  g.setAttribute("uv", new T.BufferAttribute(uv, 2));
  const x = c.getContext("2d")!;
  for (let i = 0; i < n; i++) ((x.fillStyle = `rgb(${bow(look, i / (n - 1)).map(Math.round).join()})`), x.fillRect(i, 0, 1, 1));
  const map = new T.CanvasTexture(c);
  map.colorSpace = T.SRGBColorSpace;
  return new T.MeshPhysicalMaterial({ map, emissiveMap: map, emissive: 0xffffff, emissiveIntensity: look.dark ? 0.22 : 0.06, color: look.dark ? 0x9a9fa8 : 0xe4e7ec, roughness: 0.34, clearcoat: 1, clearcoatRoughness: 0.12, dithering: true });
}
const tone = (c: [number, number, number]) => new T.Color().setRGB(c[0] / 255, c[1] / 255, c[2] / 255, T.SRGBColorSpace);
type Flat = { x: number; y: number };
/** Lines on the ground, round as a cable, as one mesh: many of them cost no more than one (E-1910). An outline's x and y are its x and -z. */
export function cable(lines: Flat[][], thick: number, closed: boolean, paint: { look: Look; from: number; wide: number } | [number, number, number]): T.Mesh {
  const AROUND = 8, at: number[] = [], to: number[] = [], color: number[] = [], graded = !Array.isArray(paint), one = new T.Color();
  for (const line of lines) {
    const n = line.length, start = at.length / 3;
    line.forEach((p, i) => {
      const a = line[closed ? (i + n - 1) % n : Math.max(0, i - 1)]!, b = line[closed ? (i + 1) % n : Math.min(n - 1, i + 1)]!, u = [p.x - a.x, p.y - a.y], v = [b.x - p.x, b.y - p.y], ul = Math.hypot(...u), vl = Math.hypot(...v);
      // Across the line, halfway between the two pieces that meet here.
      let x = -(u[1]! / (ul || 1) + v[1]! / (vl || 1)), y = u[0]! / (ul || 1) + v[0]! / (vl || 1);
      const l = Math.hypot(x, y) || 1;
      (x /= l), (y /= l);
      if (graded) one.copy(tone(bow(paint.look, (p.x - paint.from) / paint.wide)));
      for (let k = 0; k < AROUND; k++) {
        const w = (k / AROUND) * 2 * Math.PI, out = Math.cos(w) * thick;
        at.push(p.x + x * out, Math.sin(w) * thick, -(p.y + y * out));
        if (graded) color.push(one.r, one.g, one.b);
      }
      if (!closed && i === n - 1) return;
      const r = start + i * AROUND, q = start + ((i + 1) % n) * AROUND;
      for (let k = 0; k < AROUND; k++) {
        const m = (k + 1) % AROUND;
        to.push(r + k, r + m, q + k, r + m, q + m, q + k);
      }
    });
  }
  const g = new T.BufferGeometry();
  g.setAttribute("position", new T.Float32BufferAttribute(at, 3));
  if (graded) g.setAttribute("color", new T.Float32BufferAttribute(color, 3));
  g.setIndex(to);
  return new T.Mesh(g, new T.MeshBasicMaterial({ toneMapped: false, vertexColors: graded, color: graded ? 0xffffff : tone(paint) }));
}
/** More points along the straight parts, so that a gradient has where to change. */
export function fine(line: Flat[], closed: boolean, step = 24): Flat[] {
  return line.flatMap((p, i) => {
    const q = line[(i + 1) % line.length]!, n = !closed && i === line.length - 1 ? 1 : Math.max(1, Math.ceil(Math.hypot(q.x - p.x, q.y - p.y) / step));
    return Array.from({ length: n }, (_, k) => ({ x: p.x + ((q.x - p.x) * k) / n, y: p.y + ((q.y - p.y) * k) / n }));
  });
}
/** A line of light around it: along the gradient, or in one color. */
export function seam(shape: T.Shape, thick: number, look: Look, one?: [number, number, number]): T.Mesh {
  const at = shape.getPoints(14).filter((p, i, all) => p.distanceTo(all[(i + 1) % all.length]!) > 0.01), xs = at.map((p) => p.x), from = Math.min(...xs);
  return cable([fine(at, true)], thick, true, one ?? { look, from, wide: Math.max(...xs) - from });
}
/** The soft shadow of something of this ground: where it touches what it stands on, fading out all around. */
export function shade(w: number, h: number, r: number, soft: number, dark: number): T.Mesh {
  const pad = soft * 3, c = new OffscreenCanvas(w + 2 * pad, h + 2 * pad), x = c.getContext("2d")!;
  x.filter = `blur(${soft}px)`;
  x.beginPath();
  x.roundRect(pad, pad, w, h, r);
  x.fill();
  const m = new T.Mesh(new T.PlaneGeometry(c.width, c.height), new T.MeshBasicMaterial({ map: new T.CanvasTexture(c), transparent: true, opacity: dark, depthWrite: false, toneMapped: false }));
  m.rotation.x = -Math.PI / 2;
  return m;
}
/** The light it throws on the table it stands on. */
export function shine(w: number, h: number, r: number, look: Look): T.Mesh {
  const pad = 64, c = new OffscreenCanvas(w + 2 * pad, h + 2 * pad), x = c.getContext("2d")!;
  const g = x.createLinearGradient(pad, 0, pad + w, 0), css = (k: [number, number, number]) => `rgb(${k.map(Math.round).join()})`;
  for (let i = 0; i <= 8; i++) g.addColorStop(i / 8, css(bow(look, i / 8)));
  x.filter = "blur(18px)";
  x.strokeStyle = g;
  x.lineWidth = 20;
  x.beginPath();
  x.roundRect(pad, pad, w, h, r);
  x.stroke();
  const map = new T.CanvasTexture(c);
  map.colorSpace = T.SRGBColorSpace;
  const m = new T.Mesh(new T.PlaneGeometry(c.width, c.height), new T.MeshBasicMaterial({ map, transparent: true, opacity: look.dark ? 0.42 : 0.26, depthWrite: false, toneMapped: false }));
  m.rotation.x = -Math.PI / 2;
  m.position.y = 0.4;
  return m;
}
/** What stands there but nobody can see into: its outline in dashes. */
export function dashes(shape: T.Shape, thick: number, color: [number, number, number]): T.Group {
  const n = Math.round(shape.getLength() / 13), at = shape.getSpacedPoints(n * 8);
  const line = cable(Array.from({ length: n }, (_, i) => Array.from({ length: 5 }, (_, k) => at[(i * 8 + k) % (n * 8)]!)), thick, false, color);
  line.userData.outline = true;
  return new T.Group().add(line);
}
export { T };
