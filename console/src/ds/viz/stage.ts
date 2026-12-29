// The one stage all our solid pictures stand on (E-1770): one camera, one
// light, one set of materials, so that everything drawn as it is looks like
// one family. One renderer draws them all, each into its own canvas.
import * as T from "three";
import { RoomEnvironment } from "three/addons/environments/RoomEnvironment.js";
import { type Paint, along, spark } from "../motion";

let gl: T.WebGLRenderer | undefined, room: T.Texture | undefined;
function renderer(): T.WebGLRenderer {
  if (gl) return gl;
  gl = new T.WebGLRenderer({ antialias: true, alpha: true });
  gl.toneMapping = T.NeutralToneMapping;
  gl.shadowMap.enabled = true;
  gl.shadowMap.type = T.PCFShadowMap;
  gl.shadowMap.autoUpdate = false;
  const env = new T.PMREMGenerator(gl);
  room = env.fromScene(new RoomEnvironment(), 0.03).texture;
  env.dispose();
  return gl;
}

export type Stage = { scene: T.Scene; key: T.DirectionalLight; /** Draws it into the canvas; moved says that shadows fall elsewhere now. */ draw(out: HTMLCanvasElement, w: number, h: number, dpr: number, moved: boolean): void; dispose(): void };
/** An empty stage with its light. rise is how steeply the camera looks down, reach how far the light has to go. */
export function stage(rise: number, reach: number, dark: boolean): Stage {
  const r = renderer(), scene = new T.Scene(), cam = new T.OrthographicCamera(-1, 1, 1, -1, 1, 6000);
  scene.environment = room!;
  scene.environmentIntensity = dark ? 0.62 : 0.66;
  cam.position.set(0, Math.sin(rise) * 2500, Math.cos(rise) * 2500);
  cam.lookAt(0, 0, 0);
  const key = new T.DirectionalLight(0xffffff, dark ? 2.4 : 2.3);
  key.position.set(-460, 900, -150);
  key.castShadow = true;
  key.shadow.mapSize.set(2048, 2048);
  Object.assign(key.shadow.camera, { left: -reach, right: reach, top: reach, bottom: -reach, near: 100, far: 2200 });
  key.shadow.radius = 9;
  key.shadow.bias = -0.0005;
  key.shadow.normalBias = 0.6;
  key.shadow.camera.updateProjectionMatrix();
  scene.add(key, new T.HemisphereLight(0xffffff, dark ? 0x0c0d10 : 0xdfe3ea, dark ? 0.3 : 0.5));
  const ground = new T.Mesh(new T.PlaneGeometry(reach * 6, reach * 6), new T.ShadowMaterial({ opacity: dark ? 0.42 : 0.2 }));
  ground.rotation.x = -Math.PI / 2;
  ground.receiveShadow = true;
  scene.add(ground);
  return {
    scene,
    key,
    draw(out, w, h, dpr, moved) {
      const W = Math.round(w * dpr), H = Math.round(h * dpr), size = r.getSize(new T.Vector2());
      if (!W || !H) return;
      if (size.x < W || size.y < H) r.setSize(Math.max(size.x, W), Math.max(size.y, H), false);
      Object.assign(cam, { left: -w / 2, right: w / 2, top: h / 2, bottom: -h / 2 });
      cam.updateProjectionMatrix();
      r.setViewport(0, 0, W, H);
      r.setScissor(0, 0, W, H);
      r.setScissorTest(true);
      r.shadowMap.needsUpdate = moved;
      r.render(scene, cam);
      const x = out.getContext("2d")!;
      x.setTransform(1, 0, 0, 1, 0, 0);
      x.clearRect(0, 0, W, H);
      x.drawImage(r.domElement, 0, r.domElement.height - H, W, H, 0, 0, W, H);
    },
    dispose() {
      scene.traverse((o) => {
        const m = o as T.Mesh;
        m.geometry?.dispose();
        for (const x of [m.material].flat()) {
          (x as T.MeshBasicMaterial | undefined)?.map?.dispose();
          x?.dispose();
        }
      });
      key.dispose();
    },
  };
}

/** A rounded rectangle on the ground, from its left front corner. */
export function plate(x: number, y: number, w: number, h: number, r: number): T.Shape {
  return outline([[x, y], [x + w, y], [x + w, y + h], [x, y + h]], r);
}
/** Any outline with right angles, each corner rounded with a true arc, inner ones too. */
export function outline(p: [number, number][], r: number): T.Shape {
  const s = new T.Shape(), n = p.length;
  for (let i = 0; i < n; i++) {
    const a = p[(i + n - 1) % n]!, b = p[i]!, c = p[(i + 1) % n]!;
    const d1 = Math.hypot(b[0] - a[0], b[1] - a[1]), d2 = Math.hypot(c[0] - b[0], c[1] - b[1]), k = Math.min(r, d1 / 2, d2 / 2);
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
export function solid(shape: T.Shape, high: number, edge: number, material: T.Material): T.Mesh {
  const g = new T.ExtrudeGeometry(shape, { depth: high - 2 * edge, bevelEnabled: edge > 0, bevelThickness: edge, bevelSize: edge, bevelOffset: -edge, bevelSegments: 5, curveSegments: 14 });
  g.rotateX(-Math.PI / 2);
  g.translate(0, edge, 0);
  const m = new T.Mesh(g, material);
  m.castShadow = m.receiveShadow = true;
  return m;
}

export const metal = (dark: boolean) => new T.MeshPhysicalMaterial(dark ? { color: 0x5a5e66, metalness: 0.7, roughness: 0.42 } : { color: 0xc9ced8, metalness: 0.45, roughness: 0.38 });
export const floor = (dark: boolean) => new T.MeshPhysicalMaterial({ color: dark ? 0x0d0e10 : 0xe9ebf0, roughness: 0.55, specularIntensity: dark ? 0.35 : 1 });
/** What an app is made of: the lacquer of its icon. */
export const lacquer = (color: T.ColorRepresentation) => new T.MeshPhysicalMaterial({ color, roughness: 0.42, clearcoat: 0.8, clearcoatRoughness: 0.22 });
/** Glass that light runs through, colored along the look's gradient from left to right over the whole width. */
export function glass(g: T.BufferGeometry, from: number, wide: number, look: Paint): T.MeshPhysicalMaterial {
  const p = g.getAttribute("position"), uv = new Float32Array(p.count * 2), c = document.createElement("canvas"), n = 64;
  for (let i = 0; i < p.count; i++) uv.set([(p.getX(i) - from) / wide, 0.5], i * 2);
  g.setAttribute("uv", new T.BufferAttribute(uv, 2));
  c.width = n;
  c.height = 1;
  const x = c.getContext("2d")!;
  for (let i = 0; i < n; i++) ((x.fillStyle = `rgb(${along(look.ramp, i / (n - 1)).map(Math.round).join()})`), x.fillRect(i, 0, 1, 1));
  const map = new T.CanvasTexture(c);
  map.colorSpace = T.SRGBColorSpace;
  return new T.MeshPhysicalMaterial({ map, emissiveMap: map, emissive: 0xffffff, emissiveIntensity: look.dark ? 0.22 : 0.12, color: look.dark ? 0x767b85 : 0xffffff, roughness: 0.28, clearcoat: 1, clearcoatRoughness: 0.1, transparent: true, opacity: look.dark ? 0.88 : 0.78 });
}
const tone = (c: [number, number, number]) => new T.Color().setRGB(c[0] / 255, c[1] / 255, c[2] / 255, T.SRGBColorSpace);
/** The same gradient, point by point, for a line. */
function graded(g: T.BufferGeometry, from: number, wide: number, look: Paint): void {
  const p = g.getAttribute("position"), out = new Float32Array(p.count * 3);
  for (let i = 0; i < p.count; i++) tone(along(look.ramp, (p.getX(i) - from) / wide)).toArray(out, i * 3);
  g.setAttribute("color", new T.BufferAttribute(out, 3));
}
/** A line of light around it: along the gradient, or in one color. */
export function seam(shape: T.Shape, thick: number, look: Paint, bad: boolean): T.Mesh {
  const at = shape.getPoints(24).map((p) => new T.Vector3(p.x, 0, -p.y)), path = new T.CurvePath<T.Vector3>();
  if (at[0]!.distanceTo(at.at(-1)!) < 0.01) at.pop();
  at.forEach((p, i) => path.add(new T.LineCurve3(p, at[(i + 1) % at.length]!)));
  const g = new T.TubeGeometry(path as unknown as T.Curve<T.Vector3>, 700, thick, 8, true), xs = at.map((p) => p.x), left = Math.min(...xs);
  if (!bad) graded(g, left, Math.max(...xs) - left, look);
  return new T.Mesh(g, new T.MeshBasicMaterial({ toneMapped: false, vertexColors: !bad, color: bad ? tone(look.bad) : 0xffffff }));
}
/** The light it throws on the table it stands on. */
export function shine(w: number, h: number, r: number, look: Paint, bad: boolean): T.Mesh {
  const pad = 64, c = document.createElement("canvas"), x = ((c.width = w + 2 * pad), (c.height = h + 2 * pad), c.getContext("2d")!);
  const g = x.createLinearGradient(pad, 0, pad + w, 0), css = (k: [number, number, number]) => `rgb(${k.map(Math.round).join()})`;
  for (let i = 0; i <= 8; i++) g.addColorStop(i / 8, css(bad ? look.bad : along(look.ramp, i / 8)));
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
/** Points of light, for what is alive in it. */
export function motes(n: number, look: Paint, size: number): T.Points<T.BufferGeometry, T.PointsMaterial> {
  const g = new T.BufferGeometry(), map = new T.CanvasTexture(spark([255, 255, 255], 0.1));
  g.setAttribute("position", new T.BufferAttribute(new Float32Array(n * 3), 3));
  const p = new T.Points(g, new T.PointsMaterial({ map, size, sizeAttenuation: false, transparent: true, opacity: look.dark ? 0.75 : 0.9, depthWrite: false, toneMapped: false, blending: look.dark ? T.AdditiveBlending : T.NormalBlending }));
  p.frustumCulled = false;
  return p;
}
export { T };
